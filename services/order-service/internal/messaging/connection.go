package messaging

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Exchange receives every event.
const Exchange = "commerce.events"

const (
	dialTimeout  = 5 * time.Second
	heartbeat    = 10 * time.Second
	maxReconnect = 30 * time.Second
	stableAfter  = 30 * time.Second // a connection this old resets the backoff
)

// Connection keeps one connection to RabbitMQ open, because amqp091-go does not reconnect.
type Connection struct {
	url  string
	mu   sync.Mutex
	conn *amqp.Connection
}

// NewConnection returns a connection that Run opens and maintains.
func NewConnection(url string) *Connection { return &Connection{url: url} }

// Run connects and reconnects until ctx is done, then closes the connection.
func (c *Connection) Run(ctx context.Context) {
	backoff := Backoff{Max: maxReconnect}
	for ctx.Err() == nil {
		if lasted := c.connectOnce(ctx); lasted > stableAfter {
			backoff.Reset()
		}
		Sleep(ctx, backoff.Next())
	}
}

// connectOnce returns how long the connection lasted.
func (c *Connection) connectOnce(ctx context.Context) time.Duration {
	conn, err := dial(c.url)
	if err != nil {
		slog.WarnContext(ctx, "cannot use RabbitMQ", "error", err)
		return 0
	}
	start := time.Now()
	closed := conn.NotifyClose(make(chan *amqp.Error, 1))
	c.set(conn)
	defer c.set(nil)
	slog.InfoContext(ctx, "connected to RabbitMQ")

	select {
	case <-ctx.Done():
		_ = conn.Close()
	case reason := <-closed:
		slog.WarnContext(ctx, "RabbitMQ connection lost", "reason", fmt.Sprint(reason))
	}
	return time.Since(start)
}

func (c *Connection) set(conn *amqp.Connection) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn = conn
}

// Channel opens a channel, or returns ErrNotConnected.
func (c *Connection) Channel() (*amqp.Channel, error) {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil || conn.IsClosed() {
		return nil, ErrNotConnected
	}
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("open channel: %w", err)
	}
	return ch, nil
}

// Ready reports whether the connection is open.
func (c *Connection) Ready() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil && !c.conn.IsClosed()
}

func dial(url string) (*amqp.Connection, error) {
	conn, err := amqp.DialConfig(url, amqp.Config{
		Heartbeat: heartbeat, Locale: "en_US", Dial: amqp.DefaultDial(dialTimeout),
		Properties: amqp.Table{"connection_name": producer},
	})
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if err := checkTopology(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

// checkTopology never creates anything: infrastructure/rabbitmq/definitions.json does.
func checkTopology(conn *amqp.Connection) error {
	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open channel: %w", err)
	}
	if err := ch.ExchangeDeclarePassive(Exchange, amqp.ExchangeTopic, true, false, false, false, nil); err != nil {
		return fmt.Errorf("check exchange %s: %w", Exchange, err)
	}
	for _, queue := range []string{Queue, Queue + retrySuffix, Queue + deadSuffix} {
		if _, err := ch.QueueDeclarePassive(queue, true, false, false, false, nil); err != nil {
			return fmt.Errorf("check queue %s: %w", queue, err)
		}
	}
	return ch.Close()
}
