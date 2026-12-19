package automation

import (
	"context"
	"encoding/json"
	"fmt"
	//"strings"
	//"cel.dev/cel-go/cel"
	//"cel.dev/cel-go/common/types"
)

type Condition struct {
	expr string
	eval func() (bool, error)
}

func (c *Condition) UnmarshalJSON(data []byte) error {
	var s string
	err := json.Unmarshal(data, &s)
	if err != nil {
		return err
	}
	c.expr = s
	c.eval = nil
	return nil
}

func (c *Condition) Init(ctx context.Context, auto *Automation) error {
	expr := NewExpression(c.expr)
	err := expr.Init(ctx)
	if err != nil {
		return err
	}
	c.eval = func() (bool, error) {
		v, err := expr.Evaluate(ctx, nil)
		if err != nil {
			return false, err
		}
		b, ok := v.(bool)
		if !ok {
			return false, fmt.Errorf("eval result is %T not %T", v, false)
		}
		return b, nil
	}
	/*
		env, err := auto.CelEnv()
		if err != nil {
			return err
		}
		ast, iss := env.Compile(c.expr)
		if iss.Err() != nil {
			return fmt.Errorf("error parsing expression `%s`: %w", c.expr, iss.Err())
		}
		if !ast.OutputType().IsExactType(types.BoolType) {
			return fmt.Errorf("expression `%s` result type is %s, not %s", c.expr, ast.OutputType().String(), types.BoolType.String())
		}
		prog, err := env.Program(ast)
		if err != nil {
			return fmt.Errorf("error compiling program `%s`: %w", c.expr, err)
		}
		c.eval = func() (bool, error) {
			input := map[string]any{}
			for v := range auto.Variables.Variables() {
				input[v.Name] = v.Value()
			}
			out, _, err := prog.Eval(input)
			if err != nil {
				return false, err
			}
			iVal := out.Value()
			val, ok := iVal.(bool)
			if !ok {
				return false, fmt.Errorf("eval result is %T not %T", iVal, false)
			}
			return val, nil
		}
	*/
	return nil
}

func (c *Condition) Evaluate() (bool, error) {
	return c.eval()
}
