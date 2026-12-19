package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cel.dev/cel-go/cel"
	//"cel.dev/cel-go/common/types"
	//"cel.dev/cel-go/common/types/ref"
	//"cel.dev/cel-go/ext"
	"github.com/eclipse/paho.mqtt.golang"
)

type Automation struct {
	Variables *VariableConfig
	Sequences *Sequences

	clock                   Clock
	mqttClientFactory       func(*mqtt.ClientOptions) mqtt.Client
	mqttClientOpts          *mqtt.ClientOptions
	mqttHost                string
	mqttClient              mqtt.Client
	subMutex                *sync.Mutex
	subTopics               map[string]byte
	variableUpdateMessages  chan mqtt.Message
	variableCreateMessages  chan mqtt.Message
	sequenceControlMessages chan mqtt.Message
	sequenceCreateMessages  chan mqtt.Message
}

type Option func(auto *Automation) error

func WithClock(clock Clock) Option {
	return func(auto *Automation) error {
		auto.clock = clock
		return nil
	}
}

func WithMqttClientFactory(factory func(*mqtt.ClientOptions) mqtt.Client) Option {
	return func(auto *Automation) error {
		auto.mqttClientFactory = factory
		return nil
	}
}

func WithMqttHost(host string) Option {
	return func(auto *Automation) error {
		auto.mqttHost = host
		return nil
	}
}

func WithMqttOptions(opts *mqtt.ClientOptions) Option {
	return func(auto *Automation) error {
		auto.mqttClientOpts = opts
		return nil
	}
}

func WithIoDirectory(dirname string) Option {
	return func(auto *Automation) error {
		dfs := os.DirFS(dirname).(fs.ReadDirFS)
		entries, err := dfs.ReadDir(".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			err := WithIoFile(filepath.Join(dirname, entry.Name()))(auto)
			if err != nil {
				return err
			}
		}
		return nil
	}
}

func WithIoFile(fn string) Option {
	dir, base := filepath.Split(fn)
	dfs := os.DirFS(dir)
	return func(auto *Automation) error {
		vars, err := loadJsonFile[map[string]*Variable](dfs, base)
		if err != nil {
			return err
		}
		for k, v := range vars {
			v.Name = k
			auto.AddVariable(v)
		}
		return nil
	}
}

func WithVariables(vars ...*Variable) Option {
	return func(auto *Automation) error {
		for _, v := range vars {
			auto.AddVariable(v)
		}
		return nil
	}
}

func WithSequenceDirectory(dirname string) Option {
	return func(auto *Automation) error {
		dfs := os.DirFS(dirname).(fs.ReadDirFS)
		entries, err := dfs.ReadDir(".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			err := WithSequenceFile(filepath.Join(dirname, entry.Name()))(auto)
			if err != nil {
				return err
			}
		}
		return nil
	}
}

func WithSequenceFile(fn string) Option {
	dir, base := filepath.Split(fn)
	dfs := os.DirFS(dir)
	return func(auto *Automation) error {
		seq, err := loadJsonFile[*Sequence](dfs, base)
		if err != nil {
			return err
		}
		seq.Name = strings.TrimSuffix(base, ".json")
		auto.AddSequence(seq)
		return nil
	}
}

func WithSequence(seq *Sequence) Option {
	return func(auto *Automation) error {
		auto.AddSequence(seq)
		return nil
	}
}

func NewAutomation(opts ...Option) (*Automation, error) {
	auto := &Automation{
		Variables:               NewVariableConfig(),
		Sequences:               NewSequences(),
		clock:                   NewSystemClock(),
		mqttClientFactory:       mqtt.NewClient,
		mqttClientOpts:          mqtt.NewClientOptions(),
		mqttHost:                "127.0.0.1",
		subMutex:                &sync.Mutex{},
		variableUpdateMessages:  make(chan mqtt.Message, 100),
		variableCreateMessages:  make(chan mqtt.Message, 10),
		sequenceControlMessages: make(chan mqtt.Message, 10),
		sequenceCreateMessages:  make(chan mqtt.Message, 10),
	}
	for _, opt := range opts {
		err := opt(auto)
		if err != nil {
			return nil, err
		}
	}

	auto.mqttClientOpts.AddBroker(fmt.Sprintf("tcp://%s:1883", auto.mqttHost)).
		SetAutoReconnect(true).
		SetClientID("automation").
		SetConnectRetry(true).
		SetConnectRetryInterval(5*time.Second).
		SetMaxReconnectInterval(5*time.Second).
		SetOnConnectHandler(func(c mqtt.Client) {
			topics := auto.Variables.Topics()
			auto.subTopics = topics
			c.SubscribeMultiple(topics, func(xc mqtt.Client, msg mqtt.Message) {
				auto.variableUpdateMessages <- msg
			})
			c.Subscribe("automation/variable/+/create", 2, func(xc mqtt.Client, msg mqtt.Message) {
				auto.variableCreateMessages <- msg
			})
			c.Subscribe("automation/sequences/+/cmd", 2, func(xc mqtt.Client, msg mqtt.Message) {
				auto.sequenceControlMessages <- msg
			})
			c.Subscribe("automation/sequences/+/create", 2, func(xc mqtt.Client, msg mqtt.Message) {
				auto.sequenceCreateMessages <- msg
			})
		}).
		SetWill("automation/status", "offline", 0, true)
	auto.mqttClient = auto.mqttClientFactory(auto.mqttClientOpts)
	return auto, nil
}

func (auto *Automation) Init(ctx context.Context) error {
	err := auto.Variables.Init(ctx)
	if err != nil {
		return err
	}
	err = auto.Sequences.Init(ctx)
	if err != nil {
		return err
	}
	return nil
}

func (auto *Automation) Clock() Clock {
	return auto.clock
}

func (auto *Automation) AddVariable(v *Variable) error {
	return auto.Variables.AddVariable(v.Name, v)
}

func (auto *Automation) AddSequence(s *Sequence) error {
	return auto.Sequences.AddSequence(s.Name, s)
}

func (auto *Automation) Send(topic string, value any) {
	var payload []byte
	switch tval := value.(type) {
	case string:
		payload = []byte(tval)
	case []byte:
		payload = tval
	default:
		payload, _ = json.Marshal(value)
	}
	auto.mqttClient.Publish(topic, 2, false, payload)
}

func (auto *Automation) Context(ctx context.Context) context.Context {
	ctx = ContextWithClock(ctx, auto.clock)
	ctx = ContextWithPublisher(ctx, auto.mqttClient)
	ctx = ContextWithSubscriber(ctx, auto.mqttClient)
	ctx = ContextWithVariables(ctx, auto.Variables)
	ctx = ContextWithSequenceRunner(ctx, auto.Sequences)
	return ctx
}

func (auto *Automation) Start(ctx context.Context) error {
	token := auto.mqttClient.Connect()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-token.Done():
		err := token.Error()
		if err != nil {
			return err
		}
	}
	ctx = auto.Context(ctx)
	for _, name := range auto.Sequences.Names() {
		seq := auto.Sequences.GetSequence(name)
		if seq != nil {
			topic := path.Join("sequences", seq.Name, "state")
			SendMessage(ctx, topic, "idle")
			seq.StartOnTrigger(ctx)
		}
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-auto.variableUpdateMessages:
				if !ok {
					return
				}
				name := path.Base(msg.Topic())
				v := auto.Variables.GetVariable(name)
				if v == nil {
					return
				}
				var val any
				err := json.Unmarshal(msg.Payload(), &val)
				if err != nil {
					slog.Error("error parsing set var payload", "name", name, "payload", string(msg.Payload()), "err", err)
					return
				}
				err = v.Set(ctx, val)
				if err != nil {
					slog.Error("error setting variable", "name", name, "payload", string(msg.Payload()), "err", err)
				}
			case msg, ok := <-auto.variableCreateMessages:
				// automation/variable/+/create
				if !ok {
					return
				}
				name := path.Base(path.Dir(msg.Topic()))
				v := &Variable{}
				err := json.Unmarshal(msg.Payload(), v)
				if err != nil {
					slog.Error("error parsing variable", "name", name, "err", err)
					return
				}
				err = v.Init(ctx)
				if err != nil {
					slog.Error("error initializing variable", "name", name, "err", err)
					return
				}
				err = auto.Variables.AddVariable(name, v)
				if err != nil {
					slog.Error("error adding variable", "name", name, "err", err)
					return
				}
				topic := v.Topic
				auto.subMutex.Lock()
				_, ok = auto.subTopics[topic]
				if !ok {
					auto.subTopics[topic] = 0
					auto.subMutex.Unlock()
					auto.mqttClient.Subscribe(topic, 0, func(xc mqtt.Client, msg mqtt.Message) {
						auto.variableUpdateMessages <- msg
					})
				} else {
					auto.subMutex.Unlock()
				}
			case msg, ok := <-auto.sequenceControlMessages:
				// automation/sequences/+/cmd
				if !ok {
					return
				}
				name := path.Base(path.Dir(msg.Topic()))
				switch string(msg.Payload()) {
				case "start":
					auto.Sequences.StartSequence(ctx, name)
				case "abort":
					auto.Sequences.AbortSequence(ctx, name)
				}
			case msg, ok := <-auto.sequenceCreateMessages:
				// automation/sequences/+/create
				if !ok {
					return
				}
				name := path.Base(path.Dir(msg.Topic()))
				seq := &Sequence{}
				err := json.Unmarshal(msg.Payload(), seq)
				if err != nil {
					slog.Error("error parsing sequence", "name", name, "err", err)
					return
				}
				err = seq.Init(ctx)
				if err != nil {
					slog.Error("error initializing sequence", "name", name, "err", err)
					return
				}
				auto.Sequences.AddSequence(name, seq)
			}
		}
	}()
	return nil
}

func (auto *Automation) CelEnv(opts ...cel.EnvOption) (*cel.Env, error) {
	fullOpts := []cel.EnvOption{}
	fullOpts = append(fullOpts, customTypes...)
	for v := range auto.Variables.Variables() {
		fullOpts = append(fullOpts, cel.Variable(v.Name, v.CelType()))
	}
	fullOpts = append(fullOpts, extOpts...)
	fullOpts = append(fullOpts, customFuncs...)
	fullOpts = append(fullOpts, opts...)
	env, err := cel.NewEnv(fullOpts...)
	if err != nil {
		return nil, fmt.Errorf("error creating cel environment: %w", err)
	}
	return env, nil
}
