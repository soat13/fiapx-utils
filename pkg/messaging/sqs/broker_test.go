package sqs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/soat13/fiapx-utils/pkg/messaging"
	"github.com/soat13/fiapx-utils/pkg/messaging/sqs"
)

func TestSyncBrokerSend(t *testing.T) {
	t.Run("dispatches to matching subscribers", func(t *testing.T) {
		broker := sqs.NewSyncBroker()
		ctx := context.Background()
		var handled []messaging.Message

		broker.Subscribe("order.created", func(_ context.Context, msg messaging.Message) error {
			handled = append(handled, msg)
			return nil
		})
		broker.Subscribe("order.cancelled", func(_ context.Context, _ messaging.Message) error {
			t.Fatal("handler for another topic should not be called")
			return nil
		})

		err := broker.Send(ctx, messaging.QueueMessage{
			EventName: "order.created",
			Payload: map[string]string{
				"id": "123",
			},
		})

		require.NoError(t, err)
		require.Len(t, handled, 1)
		assert.JSONEq(t, `{"id":"123"}`, string(handled[0].Payload))
	})

	t.Run("returns handler error", func(t *testing.T) {
		broker := sqs.NewSyncBroker()
		expectedErr := errors.New("handler failed")

		broker.Subscribe("order.created", func(_ context.Context, _ messaging.Message) error {
			return expectedErr
		})

		err := broker.Send(context.Background(), messaging.QueueMessage{
			EventName: "order.created",
			Payload:   map[string]string{"id": "123"},
		})

		require.ErrorIs(t, err, expectedErr)
	})

	t.Run("returns encode error", func(t *testing.T) {
		broker := sqs.NewSyncBroker()

		err := broker.Send(context.Background(), messaging.QueueMessage{
			EventName: "order.created",
			Payload:   func() {},
		})

		require.Error(t, err)
	})
}
