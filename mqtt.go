package automation

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/eclipse/paho.mqtt.golang"
)

var ErrNoMqttClient = errors.New("no mqtt client configured")

type Publisher interface {
	Publish(topic string, qos byte, retained bool, payload any) mqtt.Token
}

type Subscriber interface {
	Subscribe(topic string, qos byte, handler mqtt.MessageHandler) mqtt.Token
}

func SendMessage(ctx context.Context, topic string, value any) error {
	publisher := publisherFromContext(ctx)
	if publisher == nil {
		slog.Error("no mqtt client")
		return ErrNoMqttClient
	}
	var payload []byte
	switch tval := value.(type) {
	case string:
		payload = []byte(tval)
	case []byte:
		payload = tval
	default:
		payload, _ = json.Marshal(value)
	}
	token := publisher.Publish(topic, 2, false, payload)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-token.Done():
		return token.Error()
	}
}
