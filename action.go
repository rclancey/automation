package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
)

var ErrUnknownCommandType = errors.New("unknown command type")

type Command interface {
	GetType() string
	Exec(ctx context.Context) error
}

type BaseCommand struct {
	Type string `json:"type"`
}

type StartSequenceCommand struct {
	BaseCommand
	Name string `json:"name"`
}

func (cmd StartSequenceCommand) GetType() string {
	return "start_sequence"
}

func (cmd StartSequenceCommand) Exec(ctx context.Context) error {
	runner := sequenceRunnerFromContext(ctx)
	return runner.StartSequence(ctx, cmd.Name)
}

type RunSequenceCommand struct {
	BaseCommand
	Name string `json:"name"`
}

func (cmd RunSequenceCommand) GetType() string {
	return "run_sequence"
}

func (cmd RunSequenceCommand) Exec(ctx context.Context) error {
	runner := sequenceRunnerFromContext(ctx)
	return runner.RunSequence(ctx, cmd.Name)
}

type Commands []Command

var commandTypes = map[string]Command{}

func registerCommandType(cmd Command) {
	commandTypes[cmd.GetType()] = cmd
}

func init() {
	registerCommandType(StartSequenceCommand{})
	registerCommandType(RunSequenceCommand{})
}

func (cmds *Commands) UnmarshalJSON(data []byte) error {
	var tmp []json.RawMessage
	err := json.Unmarshal(data, &tmp)
	if err != nil {
		return err
	}
	out := make(Commands, len(tmp))
	for i, raw := range tmp {
		var base BaseCommand
		err = json.Unmarshal(raw, &base)
		if err != nil {
			return err
		}
		cmd, ok := commandTypes[base.Type]
		if !ok {
			return fmt.Errorf("%w '%s'", ErrUnknownCommandType, base.Type)
		}
		out[i] = cmd
	}
	*cmds = out
	return nil
}

func (cmds Commands) Exec(ctx context.Context) error {
	wg := &sync.WaitGroup{}
	errs := make([]error, len(cmds))
	for i, cmd := range cmds {
		j := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := cmd.Exec(ctx)
			if err != nil {
				errs[j] = err
			}
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}
