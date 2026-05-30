package sns_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/soat13/fiapx-utils/pkg/awscfg"
	"github.com/soat13/fiapx-utils/pkg/messaging"
	"github.com/soat13/fiapx-utils/pkg/messaging/sns"
)

func TestPublisherPublish(t *testing.T) {
	t.Run("publishes message to topic ARN", func(t *testing.T) {
		var form url.Values
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, r.ParseForm())
			form = r.PostForm

			w.Header().Set("Content-Type", "text/xml")
			_, err := w.Write([]byte(`<PublishResponse xmlns="http://sns.amazonaws.com/doc/2010-03-31/"><PublishResult><MessageId>message-id</MessageId></PublishResult><ResponseMetadata><RequestId>request-id</RequestId></ResponseMetadata></PublishResponse>`))
			require.NoError(t, err)
		}))
		defer server.Close()

		publisher, err := sns.NewPublisher(context.Background(), awscfg.Config{
			Region:          "us-east-1",
			AccessKeyID:     "access-key",
			SecretAccessKey: "secret-key",
			EndpointURL:     server.URL,
		}, "arn:aws:sns:us-east-1:000000000000:")

		require.NoError(t, err)

		err = publisher.Publish(context.Background(), messaging.TopicMessage{
			EventName: "order-created",
			Payload: map[string]string{
				"id": "123",
			},
		})

		require.NoError(t, err)
		assert.Equal(t, "Publish", form.Get("Action"))
		assert.Equal(t, "arn:aws:sns:us-east-1:000000000000:order-created", form.Get("TopicArn"))
		assert.JSONEq(t, `{"id":"123"}`, form.Get("Message"))
	})
}
