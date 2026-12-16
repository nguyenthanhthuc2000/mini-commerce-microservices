package messaging

import (
	"context"
	"errors"
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

var errRejected = errors.New("rejected by the broker")

// Message is one message to publish.
type Message struct {
	Exchange   string
	RoutingKey string
	amqp.Publishing
}

// Publisher publishes batches with publisher confirms. It is not safe for concurrent use.
type Publisher struct {
	ch      *amqp.Channel
	returns chan amqp.Return
}

// NewPublisher puts the channel in confirm mode.
func NewPublisher(ch *amqp.Channel, maxBatch int) (*Publisher, error) {
	if err := ch.Confirm(false); err != nil {
		return nil, fmt.Errorf("enable publisher confirms: %w", err)
	}
	// Room for a whole batch: a full Go channel would block the reader of the connection
	return &Publisher{ch: ch, returns: ch.NotifyReturn(make(chan amqp.Return, maxBatch))}, nil
}

// Publish returns one result per message; nil means the broker has stored it in a queue.
// After a timeout, close the publisher: late answers would be mixed up with the next batch.
func (p *Publisher) Publish(ctx context.Context, messages []Message) []error {
	results := make([]error, len(messages))
	confirms := make([]*amqp.DeferredConfirmation, len(messages))
	for i := range messages {
		m := &messages[i]
		// mandatory: a message that matches no queue comes back instead of disappearing
		confirms[i], results[i] = p.ch.PublishWithDeferredConfirmWithContext(ctx, m.Exchange, m.RoutingKey, true, false, m.Publishing)
	}
	for i, confirm := range confirms {
		if results[i] != nil {
			continue
		}
		acked, err := confirm.WaitContext(ctx)
		switch {
		case err != nil:
			results[i] = fmt.Errorf("wait for confirm: %w", err)
		case !acked:
			results[i] = errRejected
		}
	}

	// The broker sends a return before the confirm of the same message, so all of them are here
	returned := map[string]string{}
	for len(p.returns) > 0 {
		r := <-p.returns
		returned[r.MessageId] = r.ReplyText
	}
	for i := range messages {
		if text, ok := returned[messages[i].MessageId]; ok {
			results[i] = fmt.Errorf("unroutable: %s", text)
		}
	}
	return results
}

// Closed reports whether the channel is gone, for example with the connection.
func (p *Publisher) Closed() bool { return p.ch.IsClosed() }

// Close closes the channel.
func (p *Publisher) Close() { _ = p.ch.Close() }
