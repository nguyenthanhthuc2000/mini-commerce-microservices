//go:build integration

// Package testmq runs a real RabbitMQ with the project's topology for integration tests.
package testmq

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/messaging"
)

// Broker is a running RabbitMQ.
type Broker struct {
	URL       string
	container testcontainers.Container
}

// One broker per package, removed by testcontainers afterwards.
var server = sync.OnceValues(func() (*Broker, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	_, file, _, _ := runtime.Caller(0)
	config := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "infrastructure", "rabbitmq")
	container, err := testcontainers.Run(ctx, "rabbitmq:4.1-management-alpine",
		testcontainers.WithEnv(map[string]string{"COMMERCE_RABBITMQ_USER": "test", "COMMERCE_RABBITMQ_PASSWORD": "test"}),
		testcontainers.WithFiles(
			testcontainers.ContainerFile{HostFilePath: filepath.Join(config, "definitions.json"), ContainerFilePath: "/etc/rabbitmq/definitions.d/definitions.json", FileMode: 0o644},
			testcontainers.ContainerFile{HostFilePath: filepath.Join(config, "rabbitmq.conf"), ContainerFilePath: "/etc/rabbitmq/conf.d/20-mini-commerce.conf", FileMode: 0o644},
			testcontainers.ContainerFile{HostFilePath: filepath.Join(config, "entrypoint.sh"), ContainerFilePath: "/usr/local/bin/commerce-entrypoint.sh", FileMode: 0o755},
		),
		testcontainers.WithEntrypoint("/usr/local/bin/commerce-entrypoint.sh"),
		testcontainers.WithCmd("rabbitmq-server"),
		testcontainers.WithExposedPorts("5672/tcp"),
		testcontainers.WithWaitStrategyAndDeadline(2*time.Minute, wait.ForLog("Server startup complete")),
	)
	if err != nil {
		return nil, fmt.Errorf("start rabbitmq: %w", err)
	}
	endpoint, err := container.PortEndpoint(ctx, "5672/tcp", "")
	if err != nil {
		return nil, fmt.Errorf("find port: %w", err)
	}
	return &Broker{URL: "amqp://test:test@" + endpoint + "/", container: container}, nil
})

// New returns the broker with empty queues. Tests that use it must not run in parallel.
func New(t *testing.T) *Broker {
	t.Helper()
	b, err := server()
	require.NoError(t, err)
	ch := b.Channel(t)
	for _, queue := range []string{"inventory.order-events", "order.inventory-events"} {
		for _, suffix := range []string{"", ".retry", ".dlq"} {
			_, err := ch.QueuePurge(queue+suffix, false)
			require.NoError(t, err)
		}
	}
	return b
}

// Channel opens a separate connection for the test itself.
func (b *Broker) Channel(t *testing.T) *amqp.Channel {
	t.Helper()
	conn, err := amqp.Dial(b.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	ch, err := conn.Channel()
	require.NoError(t, err)
	return ch
}

// Ctl runs rabbitmqctl, for example to stop and start the broker.
func (b *Broker) Ctl(t *testing.T, args ...string) {
	t.Helper()
	code, output, err := b.container.Exec(t.Context(), append([]string{"rabbitmqctl"}, args...))
	require.NoError(t, err)
	text, _ := io.ReadAll(output)
	require.Zero(t, code, "%s", text)
}

// Connect runs a connection for the duration of the test.
func (b *Broker) Connect(t *testing.T) *messaging.Connection {
	t.Helper()
	conn := messaging.NewConnection(b.URL)
	Start(t, conn.Run)
	require.Eventually(t, conn.Ready, 10*time.Second, 10*time.Millisecond)
	return conn
}

// Start runs a worker. The returned function stops it and waits; the end of the test does too.
func Start(t *testing.T, run func(context.Context)) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		run(ctx)
	}()
	stop = func() {
		cancel()
		<-done
	}
	t.Cleanup(stop)
	return stop
}

// Depth returns the number of waiting messages.
func Depth(t *testing.T, ch *amqp.Channel, queue string) int {
	t.Helper()
	q, err := ch.QueueDeclarePassive(queue, true, false, false, false, nil)
	require.NoError(t, err)
	return q.Messages
}
