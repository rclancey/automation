package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"maps"
	"math"
	"path"
	"reflect"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/types"
	"github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"
	"github.com/theory/jsonpath"
)

var ErrVariableExists = errors.New("variable already exists")

type VariableSetter struct {
	Topic   string `json:"topic"`
	Expr    string `json:"expr"`
	Verify  bool   `json:"verify,omitempty"`
	Timeout string `json:"timeout,omitempty"`
	Retries int    `json:"retries,omitempty"`

	prog cel.Program
}

type Variable struct {
	Name   string          `json:"-"`
	Type   string          `json:"type"`
	Topic  string          `json:"topic,omitempty"`
	Expr   string          `json:"expr,omitempty"`
	Path   string          `json:"path,omitempty"`
	Scale  float64         `json:"scale,omitempty"`
	Offset float64         `json:"offset,omitempty"`
	Setter *VariableSetter `json:"set,omitempty"`

	updater     func(ctx context.Context, msg mqtt.Message) error
	setter      func(ctx context.Context, value ...any) error
	lastValue   *atomic.Pointer[any]
	mutex       *sync.Mutex
	subscribers map[string]chan struct{}
}

func NewVariable(varType string) *Variable {
	return &Variable{Type: varType}
}

func (v *Variable) Init(ctx context.Context) error {
	v.lastValue = &atomic.Pointer[any]{}
	v.mutex = &sync.Mutex{}
	v.subscribers = map[string]chan struct{}{}
	if v.Topic == "" {
		v.Topic = path.Join("automation", "variables", v.Name, "set")
	}
	if v.Expr != "" {
		expr := NewExpression(v.Expr)
		err := expr.Init(
			ctx,
			cel.Variable("topic", types.StringType),
			cel.Variable("payload", types.StringType),
		)
		if err != nil {
			return err
		}
		v.updater = func(ctx context.Context, msg mqtt.Message) error {
			input := map[string]any{
				"topic":   msg.Topic(),
				"payload": string(msg.Payload()),
			}
			val, err := expr.Evaluate(ctx, input)
			if err != nil {
				return fmt.Errorf("cel eval error: %w", err)
			}
			return v.directSet(ctx, val)
		}
	} else if v.Path != "" {
		jp, err := jsonpath.Parse(v.Path)
		if err != nil {
			return err
		}
		v.updater = func(ctx context.Context, msg mqtt.Message) error {
			var obj any
			err := json.Unmarshal(msg.Payload(), &obj)
			if err != nil {
				return err
			}
			results := jp.Select(obj)
			return v.directSet(ctx, results)
		}
	} else {
		v.updater = func(ctx context.Context, msg mqtt.Message) error {
			var obj any
			err := json.Unmarshal(msg.Payload(), &obj)
			if err != nil {
				return err
			}
			return v.directSet(ctx, obj)
		}
	}
	if v.Setter != nil && v.Setter.Topic != "" && v.Setter.Expr != "" {
		expr := NewExpression(v.Setter.Expr)
		err := expr.Init(ctx, cel.Variable("args", types.NewListType(types.DynType)))
		if err != nil {
			return err
		}
		topic := v.Setter.Topic
		verify := v.Setter.Verify
		retries := v.Setter.Retries
		var timeout time.Duration
		if verify && v.Setter.Timeout != "" {
			timeout, err = time.ParseDuration(v.Setter.Timeout)
			if err != nil {
				return fmt.Errorf("invalid timeout %s (%w)", v.Setter.Timeout, err)
			}
		}
		if verify && timeout <= 0 {
			timeout = 5 * time.Second
		}
		v.setter = func(ctx context.Context, args ...any) error {
			input := map[string]any{
				"args": args,
			}
			val, err := expr.Evaluate(ctx, input)
			if err != nil {
				return err
			}
			if verify && len(args) == 1 {
				ch := make(chan struct{}, 1)
				unsub := v.Subscribe(ch)
				defer func() {
					unsub()
					close(ch)
				}()
				for range retries + 1 {
					SendMessage(ctx, topic, val)
					timer := time.NewTimer(timeout)
					for {
						select {
						case <-timer.C:
							timer.Stop()
							break
						case <-ch:
							if v.is(args[0]) {
								timer.Stop()
								return nil
							}
						}
					}
				}
				return fmt.Errorf("unable to set variable %s verifiably (%#v != %#v)", v.Name, v.Value(), args[0])
			}
			SendMessage(ctx, topic, val)
			return nil
		}
	} else {
		v.setter = func(ctx context.Context, value ...any) error {
			if len(value) != 1 {
				return fmt.Errorf("plain variables can only accept a single value")
			}
			return v.directSet(ctx, value[0])
		}
	}
	var tval any
	switch v.Type {
	case "number":
		tval = math.NaN()
	case "bool":
		tval = false
	case "string":
		tval = ""
	case "motion":
		tval = Motion{}
	case "contact":
		tval = Contact{}
	case "time":
		clock := clockFromContext(ctx)
		tval = NewTime(clock.Now().Local())
	}
	v.lastValue.Store(&tval)
	return nil
}

func (v *Variable) Subscribe(ch chan struct{}) func() {
	id := uuid.NewString()
	v.mutex.Lock()
	v.subscribers[id] = ch
	v.mutex.Unlock()
	return func() {
		v.mutex.Lock()
		delete(v.subscribers, id)
		v.mutex.Unlock()
	}
}

func (v *Variable) Set(ctx context.Context, val ...any) error {
	return v.setter(ctx, val...)
}

func (v *Variable) load() any {
	ptr := v.lastValue.Load()
	if ptr == nil {
		return nil
	}
	return *ptr
}

func (v *Variable) directSet(ctx context.Context, val any) error {
	defer func() {
		v.mutex.Lock()
		for _, ch := range v.subscribers {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
		v.mutex.Unlock()
	}()
	var tval any
	var err error
	switch v.Type {
	case "any", "dynamic":
		tval = val
	case "array":
		tval, err = asArrayOrError(val)
	case "motion":
		var b bool
		b, err = asBoolOrError(val)
		if err == nil {
			last, _ := v.load().(Motion)
			clock := clockFromContext(ctx)
			tval = last.Set(b, clock.Now().Local())
		}
	case "contact":
		var b bool
		b, err = asBoolOrError(val)
		if err == nil {
			last, _ := v.load().(Contact)
			clock := clockFromContext(ctx)
			tval = last.Set(b, clock.Now().Local())
		}
	case "time":
		tval, err = asTimeOrError(val)
	default:
		rv := reflect.ValueOf(val)
		if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
			if rv.Len() > 0 {
				return v.directSet(ctx, rv.Index(0).Interface())
			}
			tval = nil
		}
		switch v.Type {
		case "string":
			tval, err = asStringOrError(val)
		case "number":
			num, err := asNumberOrError(val)
			if err == nil {
				if v.Scale != 0 {
					num *= v.Scale
				}
				tval = num + v.Offset
			}
		case "bool":
			tval, err = asBoolOrError(val)
		case "object":
			tval, err = asObjectOrError(val)
		default:
			return fmt.Errorf("unknown variable type %s can't receive %T", v.Type, val)
		}
	}
	if err != nil {
		return err
	}
	v.lastValue.Store(&tval)
	return nil
}

func (v *Variable) is(val any) bool {
	switch v.Type {
	case "string":
		return asString(v.load()) == asString(val)
	case "number":
		return asNumber(v.load()) == asNumber(val)
	case "bool":
		return asBool(v.load()) == asBool(val)
	}
	return false
}

func (v *Variable) CelType() *types.Type {
	switch v.Type {
	case "any":
		return types.AnyType
	case "dynamic":
		return types.DynType
	case "string":
		return types.StringType
	case "number":
		return types.DoubleType
	case "bool":
		return types.BoolType
	case "array":
		return types.ListType
	case "object":
		return types.MapType
	case "motion":
		return cel.ObjectType("automation.Motion")
	case "contact":
		return cel.ObjectType("automation.Contact")
	case "time":
		return cel.ObjectType("automation.Time")
	default:
		return types.UnknownType
	}
}

func (v *Variable) Value() any {
	return v.load()
}

type VariableConfig struct {
	byName  map[string]*Variable
	byTopic map[string][]*Variable
	mutex   *sync.Mutex
}

func NewVariableConfig() *VariableConfig {
	return &VariableConfig{
		byName:  map[string]*Variable{},
		byTopic: map[string][]*Variable{},
		mutex:   &sync.Mutex{},
	}
}

func (vc *VariableConfig) AddVariable(name string, v *Variable) error {
	v.Name = name
	vc.mutex.Lock()
	defer vc.mutex.Unlock()
	_, ok := vc.byName[name]
	if ok {
		return fmt.Errorf("%w: %s", ErrVariableExists, name)
	}
	vc.byName[name] = v
	vc.byTopic[v.Topic] = append(vc.byTopic[v.Topic], v)
	return nil
}

func (vc *VariableConfig) Update(ctx context.Context, msg mqtt.Message) error {
	vc.mutex.Lock()
	byTopic := vc.byTopic[msg.Topic()]
	vc.mutex.Unlock()
	if len(byTopic) == 0 {
		return nil
	}
	for _, v := range byTopic {
		if v.updater != nil {
			v.updater(ctx, msg)
		}
	}
	return nil
}

func (vc *VariableConfig) GetVariable(name string) *Variable {
	vc.mutex.Lock()
	defer vc.mutex.Unlock()
	return vc.byName[name]
}

func (vc *VariableConfig) GetValue(name string) any {
	v := vc.GetVariable(name)
	if v == nil {
		return nil
	}
	return v.load()
}

func (vc *VariableConfig) SetValue(ctx context.Context, name string, value any) error {
	v := vc.GetVariable(name)
	if v == nil {
		return nil
	}
	return v.setter(ctx, value)
}

func (vc *VariableConfig) GetType(name string) string {
	v := vc.GetVariable(name)
	if v == nil {
		return "null"
	}
	return v.Type
}

func (vc *VariableConfig) Names() []string {
	vc.mutex.Lock()
	names := make([]string, 0, len(vc.byName))
	for name := range vc.byName {
		names = append(names, name)
	}
	vc.mutex.Unlock()
	sort.Strings(names)
	return names
}

func (vc *VariableConfig) Variables() iter.Seq[*Variable] {
	return maps.Values(vc.byName)
}

func (vc *VariableConfig) Topics() map[string]byte {
	topics := make(map[string]byte, len(vc.byTopic))
	for topic := range vc.byTopic {
		topics[topic] = 0
	}
	return topics
}

func (vc *VariableConfig) Init(ctx context.Context) error {
	names := vc.Names()
	for _, name := range names {
		v := vc.GetVariable(name)
		if v == nil {
			continue
		}
		err := v.Init(ctx)
		if err != nil {
			return err
		}
	}
	return nil
}

type SetVariableCommand struct {
	BaseCommand
	Name  string `json:"name"`
	Value any    `json:"value"`
}

func (cmd SetVariableCommand) GetType() string {
	return "set_variable"
}

func (cmd SetVariableCommand) Exec(ctx context.Context) error {
	vars := variablesFromContext(ctx)
	return vars.SetValue(ctx, cmd.Name, cmd.Value)
}

type SetNumberCommand struct {
	BaseCommand
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

func (cmd SetNumberCommand) GetType() string {
	return "set_number"
}

func (cmd SetNumberCommand) Exec(ctx context.Context) error {
	vars := variablesFromContext(ctx)
	return vars.SetValue(ctx, cmd.Name, cmd.Value)
}

type SetStringCommand struct {
	BaseCommand
	Name  string `json:"name"`
	Value string `json:"value"`
}

func (cmd SetStringCommand) GetType() string {
	return "set_string"
}

func (cmd SetStringCommand) Exec(ctx context.Context) error {
	vars := variablesFromContext(ctx)
	return vars.SetValue(ctx, cmd.Name, cmd.Value)
}

type SetBooleanCommand struct {
	BaseCommand
	Name  string `json:"name"`
	Value bool   `json:"value"`
}

func (cmd SetBooleanCommand) GetType() string {
	return "set_bool"
}

func (cmd SetBooleanCommand) Exec(ctx context.Context) error {
	vars := variablesFromContext(ctx)
	return vars.SetValue(ctx, cmd.Name, cmd.Value)
}

func init() {
	registerCommandType(SetVariableCommand{})
	registerCommandType(SetNumberCommand{})
	registerCommandType(SetStringCommand{})
	registerCommandType(SetBooleanCommand{})
}
