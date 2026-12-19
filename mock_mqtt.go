package automation

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	//"cel.dev/cel-go/cel"
	//"cel.dev/cel-go/common/types"
	//"cel.dev/cel-go/common/types/ref"
	"github.com/eclipse/paho.mqtt.golang"
	//"github.com/stretchr/testify/mock"
)

type MockMqttMessage struct {
	topic    string
	qos      byte
	retained bool
	payload  []byte
}

func NewMockMqttMessage(topic string, qos byte, retained bool, payload []byte) *MockMqttMessage {
	return &MockMqttMessage{
		topic:    topic,
		qos:      qos,
		retained: retained,
		payload:  payload,
	}
}

func (m *MockMqttMessage) Duplicate() bool {
	return false
}

func (m *MockMqttMessage) Qos() byte {
	return m.qos
}

func (m *MockMqttMessage) Retained() bool {
	return m.retained
}

func (m *MockMqttMessage) Topic() string {
	return m.topic
}

func (m *MockMqttMessage) MessageID() uint16 {
	return 1
}

func (m *MockMqttMessage) Payload() []byte {
	return m.payload
}

func (m *MockMqttMessage) Ack() {
}

type MockMqttToken struct {
	err error
}

func (m *MockMqttToken) Wait() bool {
	return true
}

func (m *MockMqttToken) WaitTimeout(time.Duration) bool {
	return true
}

func (m *MockMqttToken) Done() <-chan struct{} {
	ch := make(chan struct{}, 1)
	close(ch)
	return ch
}

func (m *MockMqttToken) Error() error {
	return m.err
}

type MockMqttClient struct {
	mutex          *sync.Mutex
	opts           *mqtt.ClientOptions
	connected      bool
	published      []*MockMqttMessage
	retained       map[string]*MockMqttMessage
	subs           map[string]mqtt.MessageHandler
	defaultHandler mqtt.MessageHandler
}

func NewMockMqttClient() *MockMqttClient {
	return &MockMqttClient{
		mutex:    &sync.Mutex{},
		retained: map[string]*MockMqttMessage{},
		subs:     map[string]mqtt.MessageHandler{},
	}
}

func (m *MockMqttClient) Factory() func(opts *mqtt.ClientOptions) mqtt.Client {
	return func(opts *mqtt.ClientOptions) mqtt.Client {
		m.opts = opts
		return m
	}
}

func (m *MockMqttClient) IsConnected() bool {
	return m.connected
}

func (m *MockMqttClient) IsConnectionOpen() bool {
	return m.connected
}

func (m *MockMqttClient) Connect() mqtt.Token {
	if m.connected {
		return &MockMqttToken{nil}
	}
	if m.opts == nil {
		m.opts = mqtt.NewClientOptions()
	}
	m.connected = true
	if m.opts.OnConnect != nil {
		go m.opts.OnConnect(m)
	}
	return &MockMqttToken{nil}
}

func (m *MockMqttClient) Disconnect(quiesce uint) {
	m.connected = false
}

func (m *MockMqttClient) matchSub(topic, sub string) bool {
	if topic == sub {
		return true
	}
	topicParts := strings.Split(topic, "/")
	subParts := strings.Split(sub, "/")
	for len(subParts) > 0 && len(topicParts) > 0 {
		switch subParts[0] {
		case "#":
			return true
		case "+", topicParts[0]:
			subParts = subParts[1:]
			topicParts = topicParts[1:]
		default:
			return false
		}
	}
	return true
}

func (m *MockMqttClient) Publish(topic string, qos byte, retained bool, payload any) mqtt.Token {
	var data []byte
	switch xpayload := payload.(type) {
	case []byte:
		data = xpayload
	case string:
		data = []byte(xpayload)
	default:
		data, _ = json.Marshal(xpayload)
	}
	msg := NewMockMqttMessage(topic, qos, retained, data)
	m.mutex.Lock()
	m.published = append(m.published, msg)
	if retained {
		m.retained[topic] = msg
	}
	m.mutex.Unlock()
	go func() {
		m.mutex.Lock()
		defer m.mutex.Unlock()
		matched := false
		for subTopic, handler := range m.subs {
			if m.matchSub(topic, subTopic) {
				matched = true
				handler(m, msg)
			}
		}
		if !matched && m.defaultHandler != nil {
			m.defaultHandler(m, msg)
		}
	}()
	return &MockMqttToken{nil}
}

func (m *MockMqttClient) Subscribe(topic string, qos byte, callback mqtt.MessageHandler) mqtt.Token {
	m.mutex.Lock()
	m.subs[topic] = callback
	m.mutex.Unlock()
	go func() {
		m.mutex.Lock()
		defer m.mutex.Unlock()
		for _, msg := range m.retained {
			if m.matchSub(msg.Topic(), topic) {
				callback(m, msg)
			}
		}
	}()
	return &MockMqttToken{nil}
}

func (m *MockMqttClient) SubscribeMultiple(filters map[string]byte, callback mqtt.MessageHandler) mqtt.Token {
	m.mutex.Lock()
	for topic := range filters {
		m.subs[topic] = callback
	}
	m.mutex.Unlock()
	go func() {
		m.mutex.Lock()
		defer m.mutex.Unlock()
		for _, msg := range m.retained {
			matched := false
			for topic := range filters {
				if m.matchSub(msg.Topic(), topic) {
					matched = true
					break
				}
			}
			if matched {
				callback(m, msg)
			}
		}
	}()
	return &MockMqttToken{nil}
}

func (m *MockMqttClient) Unsubscribe(topics ...string) mqtt.Token {
	m.mutex.Lock()
	for _, topic := range topics {
		delete(m.subs, topic)
	}
	m.mutex.Unlock()
	return &MockMqttToken{nil}
}

func (m *MockMqttClient) AddRoute(topic string, callback mqtt.MessageHandler) {
	m.mutex.Lock()
	m.subs[topic] = callback
	m.mutex.Unlock()
}

func (m *MockMqttClient) DeleteRoute(topic string) {
	m.mutex.Lock()
	delete(m.subs, topic)
	m.mutex.Unlock()
}

func (m *MockMqttClient) OptionsReader() mqtt.ClientOptionsReader {
	return mqtt.NewOptionsReader(m.opts)
}
