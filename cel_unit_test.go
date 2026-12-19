package automation

import (
	"context"
	//"encoding/json"
	"testing"
	"time"

	//"cel.dev/cel-go/cel"
	//"cel.dev/cel-go/common/types"
	//"cel.dev/cel-go/common/types/ref"
	"github.com/eclipse/paho.mqtt.golang"
	"github.com/stretchr/testify/suite"
)

type CelTestSuite struct {
	suite.Suite
	clock      *MockClock
	mqttClient *MockMqttClient
}

func TestCelTestSuite(t *testing.T) {
	suite.Run(t, new(CelTestSuite))
}

func (s *CelTestSuite) SetupTest() {
	s.clock = NewMockClock(time.Date(2026, time.December, 13, 22, 45, 0, 0, time.Local))
	s.mqttClient = NewMockMqttClient()
}

func (s *CelTestSuite) makeAuto() *Automation {
	auto, err := NewAutomation(
		WithMqttClientFactory(s.mqttClient.Factory()),
		WithClock(s.clock),
	)
	s.Require().NoError(err)
	return auto
}

type exprHandlerCase struct {
	varType    string
	expr       string
	payload    string
	expVal     any
	expInitErr error
	expEvalErr error
}

func (s *CelTestSuite) testExprHandlerCase(tc exprHandlerCase) {
	auto := s.makeAuto()
	ctx := auto.Context(context.Background())
	v := NewVariable(tc.varType)
	v.Name = "testvar"
	v.Topic = "some/topic"
	v.Expr = tc.expr
	auto.AddVariable(v)
	err := auto.Init(ctx)
	if tc.expInitErr != nil {
		s.Error(err)
		s.ErrorContains(err, tc.expInitErr.Error())
		return
	}
	s.Require().NoError(err)
	err = v.updater(ctx, NewMockMqttMessage("some/topic", 0, true, []byte(tc.payload)))
	if tc.expEvalErr != nil {
		s.Error(err)
		s.ErrorContains(err, tc.expEvalErr.Error())
		return
	}
	s.Require().NoError(err)
	s.Equal(tc.expVal, v.Value())
}

func (s *CelTestSuite) TestMqttExprHandlerNumber() {
	s.testExprHandlerCase(exprHandlerCase{
		varType: "number",
		expr:    "double(json.parse(payload).state.value()) / 100.0",
		payload: `{"state": 50}`,
		expVal:  0.5,
	})
}

func (s *CelTestSuite) TestMqttExprHandlerString() {
	s.testExprHandlerCase(exprHandlerCase{
		varType: "string",
		expr:    "jsonString(payload, '$.state.names[1]')",
		payload: `{"state": {"names": ["on", "off"]}}`,
		expVal:  "off",
	})
}

func (s *CelTestSuite) TestMqttExprHandlerBool() {
	s.testExprHandlerCase(exprHandlerCase{
		varType: "bool",
		expr:    "jsonBool(payload, '$.state')",
		payload: `{"state": true}`,
		expVal:  true,
	})
}

func (s *CelTestSuite) TestMqttSetExprHandler() {
	auto := s.makeAuto()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx = auto.Context(ctx)
	v := NewVariable("any")
	v.Name = "testvar"
	v.Setter = &VariableSetter{
		Topic: "some/topic/set",
		Expr:  `json.encode({'num': args[0], 'str': args[1], 'bool': args[2], 'map': {'foo': 'bar', 'baz': null}})`,
	}
	auto.AddVariable(v)
	err := auto.Init(ctx)
	auto.Start(ctx)
	s.Require().NoError(err)
	messages := make(chan mqtt.Message, 1)
	s.mqttClient.Subscribe("some/topic/set", 0, func(c mqtt.Client, msg mqtt.Message) {
		messages <- msg
	})
	v.Set(ctx, 123.45, "fake st", true)
	select {
	case <-time.NewTimer(time.Second).C:
		s.Fail("timeout")
	case msg := <-messages:
		s.JSONEq(`{"num": 123.45, "str": "fake st", "bool": true, "map": { "foo": "bar", "baz": null }}`, string(msg.Payload()))
	}
}

func (s *CelTestSuite) TestConditionExprHandler() {
	auto := s.makeAuto()
	ctx := auto.Context(context.Background())
	auto.AddVariable(&Variable{
		Name: "state",
		Type: "string",
	})
	auto.AddVariable(&Variable{
		Name: "brightness",
		Type: "number",
	})
	auto.AddVariable(&Variable{
		Name: "door",
		Type: "contact",
	})
	auto.AddVariable(&Variable{
		Name: "motion",
		Type: "motion",
	})
	err := auto.Init(ctx)
	s.Require().NoError(err)

	expr := NewExpression(
		`state == 'vacation' ? now.month_day < 103 || now.month_day >= 1125 : now.ms - motion.last_motion.ms > 60000 && brightness < 100.0`,
	)
	err = expr.Init(ctx)
	s.Require().NoError(err)

	s.clock.Set(time.Date(2026, time.December, 9, 12, 15, 0, 0, time.Local))
	s.clock.Tick(15 * time.Second)
	auto.Variables.SetValue(ctx, "state", "vacation")
	auto.Variables.SetValue(ctx, "brightness", 10)
	auto.Variables.SetValue(ctx, "motion", true)

	ok, err := expr.Evaluate(ctx, nil)
	s.NoError(err)
	s.Equal(true, ok)

	s.clock.Tick(15 * time.Second)
	auto.Variables.SetValue(ctx, "state", "home")
	auto.Variables.SetValue(ctx, "motion", false)

	ok, err = expr.Evaluate(ctx, nil)
	s.NoError(err)
	s.Equal(false, ok)

	s.clock.Tick(61 * time.Second)
	auto.Variables.SetValue(ctx, "motion", false)

	ok, err = expr.Evaluate(ctx, nil)
	s.NoError(err)
	s.Equal(true, ok)
}
