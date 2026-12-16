package messaging

import (
	"errors"
	"io"
	"net"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// ErrNotConnected means there is no connection to RabbitMQ right now.
var ErrNotConnected = errors.New("not connected to RabbitMQ")

// PermanentError marks a message that can never be handled: it goes straight to the DLQ.
type PermanentError struct{ err error }

// Permanent wraps an error that retrying cannot fix.
func Permanent(err error) error { return &PermanentError{err} }

func (e *PermanentError) Error() string { return e.err.Error() }
func (e *PermanentError) Unwrap() error { return e.err }

// UnavailableError marks a dependency that is down: the consumer pauses and uses no retry.
type UnavailableError struct{ err error }

// Unavailable wraps an error caused by a dependency that is down.
func Unavailable(err error) error { return &UnavailableError{err} }

func (e *UnavailableError) Error() string { return "dependency unavailable: " + e.err.Error() }
func (e *UnavailableError) Unwrap() error { return e.err }

// databaseDown recognizes a lost or refused database connection.
func databaseDown(err error) bool {
	var connect *pgconn.ConnectError
	var network *net.OpError
	if errors.As(err, &connect) || errors.As(err, &network) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return false
	}
	switch pg.Code {
	case "57P01", "57P02", "57P03": // shutting down, crashed, starting up
		return true
	default:
		return strings.HasPrefix(pg.Code, "08") // connection exceptions
	}
}
