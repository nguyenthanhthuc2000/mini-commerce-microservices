package messaging_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/messaging"
)

// roundTrip fails if the struct misses a field of the sample, or writes one the sample lacks.
func roundTrip[T any](t *testing.T, sample string) {
	t.Helper()
	body, err := os.ReadFile("../../../../contracts/events/" + sample + ".v1.json")
	require.NoError(t, err)
	event, err := messaging.ParseEnvelope(body)
	require.NoError(t, err)
	require.Equal(t, sample, event.EventType)
	data, err := messaging.ParseData[T](event)
	require.NoError(t, err)

	event.Data, err = json.Marshal(data)
	require.NoError(t, err)
	written, err := json.Marshal(event)
	require.NoError(t, err)
	require.JSONEq(t, string(body), string(written))
}

func TestContractSamples(t *testing.T) {
	roundTrip[messaging.OrderCreated](t, messaging.EventOrderCreated)
	roundTrip[messaging.OrderCancelled](t, messaging.EventOrderCancelled)
	roundTrip[messaging.InventoryReserved](t, messaging.EventInventoryReserved)
	roundTrip[messaging.ReservationFailed](t, messaging.EventReservationFailed)
}

func TestParseEnvelope_IgnoresUnknownFieldsAndRejectsLongCorrelationID(t *testing.T) {
	const id = `"event_id":"019a1234-0000-7000-8000-000000000001","version":1`
	_, err := messaging.ParseEnvelope([]byte(`{` + id + `,"new_field":true}`))
	require.NoError(t, err)
	_, err = messaging.ParseEnvelope([]byte(`{` + id + `,"correlation_id":"` + strings.Repeat("a", 65) + `"}`))
	var permanent *messaging.PermanentError
	require.ErrorAs(t, err, &permanent)
}
