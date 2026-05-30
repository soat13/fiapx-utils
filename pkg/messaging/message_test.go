package messaging_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/soat13/fiapx-utils/pkg/messaging"
)

type testPayload struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func TestDecodePayload(t *testing.T) {
	t.Run("decodes valid JSON payload", func(t *testing.T) {
		msg := messaging.Message{Payload: []byte(`{"id":"123","name":"created"}`)}

		payload, err := messaging.DecodePayload[testPayload](msg)

		require.NoError(t, err)
		require.NotNil(t, payload)
		assert.Equal(t, "123", payload.ID)
		assert.Equal(t, "created", payload.Name)
	})

	t.Run("returns error for invalid JSON", func(t *testing.T) {
		msg := messaging.Message{Payload: []byte(`{"id":`)}

		payload, err := messaging.DecodePayload[testPayload](msg)

		require.Error(t, err)
		assert.Nil(t, payload)
	})
}

func TestQueueMessageEncode(t *testing.T) {
	t.Run("encodes payload as JSON bytes", func(t *testing.T) {
		msg := messaging.QueueMessage{
			EventName: "order.created",
			Payload:   testPayload{ID: "123", Name: "created"},
		}

		encoded, err := msg.Encode()

		require.NoError(t, err)
		assert.JSONEq(t, `{"id":"123","name":"created"}`, string(encoded))
	})

	t.Run("returns error for invalid payload", func(t *testing.T) {
		msg := messaging.QueueMessage{
			EventName: "order.created",
			Payload:   func() {},
		}

		encoded, err := msg.Encode()

		require.Error(t, err)
		assert.Nil(t, encoded)
	})
}

func TestTopicMessageEncode(t *testing.T) {
	t.Run("encodes payload as JSON string", func(t *testing.T) {
		msg := messaging.TopicMessage{
			EventName: "order.created",
			Payload:   testPayload{ID: "123", Name: "created"},
		}

		encoded, err := msg.Encode()

		require.NoError(t, err)
		assert.JSONEq(t, `{"id":"123","name":"created"}`, encoded)
	})

	t.Run("returns error for invalid payload", func(t *testing.T) {
		msg := messaging.TopicMessage{
			EventName: "order.created",
			Payload:   func() {},
		}

		encoded, err := msg.Encode()

		require.Error(t, err)
		assert.Empty(t, encoded)
	})
}
