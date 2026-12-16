//go:build integration

package messaging_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/testmq"
)

const dlq = messaging.Queue + ".dlq"

func databaseUp(context.Context) error { return nil }

func send(t *testing.T, ch *amqp.Channel, body string) {
	t.Helper()
	require.NoError(t, ch.PublishWithContext(t.Context(), "", messaging.Queue, true, false,
		amqp.Publishing{MessageId: "m-1", Type: "test.event", DeliveryMode: amqp.Persistent, Body: []byte(body)}))
}

func event(t *testing.T) string {
	t.Helper()
	e, err := messaging.NewEnvelope("test.event", "corr-1", map[string]string{"order_id": uuid.NewString()})
	require.NoError(t, err)
	body, err := json.Marshal(e)
	require.NoError(t, err)
	return string(body)
}

func receiveDead(t *testing.T, ch *amqp.Channel) amqp.Delivery {
	t.Helper()
	var d amqp.Delivery
	require.Eventually(t, func() bool {
		var ok bool
		var err error
		d, ok, err = ch.Get(dlq, true)
		require.NoError(t, err)
		return ok
	}, 25*time.Second, 50*time.Millisecond)
	return d
}

func TestConsumer_TransientError_RetriesThenSucceeds(t *testing.T) {
	broker := testmq.New(t)
	ch := broker.Channel(t)
	var calls atomic.Int32
	handle := func(_ context.Context, e *messaging.Envelope) error {
		require.Equal(t, "test.event", e.EventType, "unchanged after a retry")
		if calls.Add(1) == 1 {
			return errors.New("deadlock")
		}
		return nil
	}
	testmq.Start(t, messaging.NewConsumer(broker.Connect(t), handle, databaseUp).Run)
	send(t, ch, event(t))
	require.Eventually(t, func() bool { return calls.Load() == 2 }, 15*time.Second, 50*time.Millisecond)
	require.Never(t, func() bool { return calls.Load() > 2 || testmq.Depth(t, ch, dlq) > 0 }, time.Second, 100*time.Millisecond)
}

func TestConsumer_LastingError_ReachesDLQAfterThreeRetries(t *testing.T) {
	broker := testmq.New(t)
	ch := broker.Channel(t)
	var calls atomic.Int32
	handle := func(context.Context, *messaging.Envelope) error {
		if calls.Add(1) == 2 {
			panic("a panic counts as a failure as well")
		}
		return errors.New("still broken")
	}
	testmq.Start(t, messaging.NewConsumer(broker.Connect(t), handle, databaseUp).Run)
	body := event(t)
	send(t, ch, body)
	dead := receiveDead(t, ch)
	require.EqualValues(t, 4, calls.Load())
	require.Equal(t, body, string(dead.Body))
	require.Equal(t, "m-1", dead.MessageId)
	require.Equal(t, "still broken", dead.Headers["x-error"])
	require.NotContains(t, dead.Headers, "x-death", "a replayed message gets all its retries again")
}

func TestConsumer_MalformedMessages_GoToDLQImmediately(t *testing.T) {
	broker := testmq.New(t)
	ch := broker.Channel(t)
	handle := func(context.Context, *messaging.Envelope) error {
		t.Error("must not be called")
		return nil
	}
	testmq.Start(t, messaging.NewConsumer(broker.Connect(t), handle, databaseUp).Run)
	for name, body := range map[string]string{
		"bad JSON":        `{`,
		"no event id":     `{"version":1}`,
		"unknown version": `{"event_id":"` + uuid.NewString() + `","version":2}`,
	} {
		start := time.Now()
		send(t, ch, body)
		require.Equal(t, body, string(receiveDead(t, ch).Body), name)
		require.Less(t, time.Since(start), 4*time.Second, "no retry")
	}
}

func TestConsumer_DatabaseDown_PausesWithoutUsingRetries(t *testing.T) {
	for name, failure := range map[string]error{
		"refused": &pgconn.ConnectError{Config: &pgconn.Config{}},
		"stopped": &pgconn.PgError{Code: "57P01"},
		"hanging": context.DeadlineExceeded, // only the ping can tell
	} {
		t.Run(name, func(t *testing.T) {
			broker := testmq.New(t)
			ch := broker.Channel(t)
			var down atomic.Bool
			down.Store(true)
			var handled, failed atomic.Int32
			handle := func(context.Context, *messaging.Envelope) error {
				if down.Load() {
					failed.Add(1)
					return failure
				}
				handled.Add(1)
				return nil
			}
			ping := func(context.Context) error {
				if down.Load() {
					return errors.New("down")
				}
				return nil
			}
			consumer := messaging.NewConsumer(broker.Connect(t), handle, ping)
			testmq.Start(t, consumer.Run)
			for range 5 {
				send(t, ch, event(t))
			}
			require.Eventually(t, func() bool {
				return failed.Load() > 0 && !consumer.Ready() && testmq.Depth(t, ch, messaging.Queue) == 5
			}, 10*time.Second, 20*time.Millisecond, "paused, with every message back in the queue")
			require.Zero(t, testmq.Depth(t, ch, messaging.Queue+".retry")+testmq.Depth(t, ch, dlq))

			down.Store(false)
			require.Eventually(t, func() bool { return handled.Load() == 5 && consumer.Ready() }, 10*time.Second, 20*time.Millisecond)
			require.Zero(t, testmq.Depth(t, ch, messaging.Queue+".retry")+testmq.Depth(t, ch, dlq))
		})
	}
}

func TestConsumer_Shutdown_FinishesTheMessageInProgress(t *testing.T) {
	broker := testmq.New(t)
	ch := broker.Channel(t)
	started, finish := make(chan struct{}), make(chan struct{})
	var finished atomic.Bool
	handle := func(ctx context.Context, _ *messaging.Envelope) error {
		close(started)
		<-finish
		finished.Store(true)
		return ctx.Err()
	}
	consumer := messaging.NewConsumer(broker.Connect(t), handle, databaseUp)
	stop := testmq.Start(t, consumer.Run)
	send(t, ch, event(t))
	<-started
	time.AfterFunc(300*time.Millisecond, func() { close(finish) })
	stop()
	require.True(t, finished.Load())
	require.False(t, consumer.Ready())
	require.Zero(t, testmq.Depth(t, ch, messaging.Queue), "acknowledged, not returned to the queue")
}

func TestConnection_BrokerRestart_ReconnectsAndSubscribesAgain(t *testing.T) {
	broker := testmq.New(t)
	conn := broker.Connect(t)
	var handled atomic.Int32
	handle := func(context.Context, *messaging.Envelope) error { handled.Add(1); return nil }
	consumer := messaging.NewConsumer(conn, handle, databaseUp)
	testmq.Start(t, consumer.Run)
	require.Eventually(t, consumer.Ready, 5*time.Second, 10*time.Millisecond)

	broker.Ctl(t, "stop_app")
	require.Eventually(t, func() bool { return !conn.Ready() && !consumer.Ready() }, 10*time.Second, 10*time.Millisecond)
	_, err := conn.Channel()
	require.ErrorIs(t, err, messaging.ErrNotConnected)
	broker.Ctl(t, "start_app")
	require.Eventually(t, func() bool { return conn.Ready() && consumer.Ready() }, 40*time.Second, 50*time.Millisecond)

	send(t, broker.Channel(t), event(t))
	require.Eventually(t, func() bool { return handled.Load() == 1 }, 5*time.Second, 10*time.Millisecond)
}
