package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/types"
	exprpb "google.golang.org/genproto/googleapis/api/expr/v1alpha1"
)

type Expression struct {
	expr          string
	env           *cel.Env
	ast           *cel.Ast
	outputType    *cel.Type
	prog          cel.Program
	vars          map[string]struct{}
	timePrecision time.Duration
	currentState  *atomic.Bool
}

func NewExpression(expr string) *Expression {
	return &Expression{expr: expr}
}

func (expr *Expression) UnmarshalJSON(data []byte) error {
	var s string
	err := json.Unmarshal(data, &s)
	if err != nil {
		return err
	}
	*expr = Expression{expr: s}
	return nil
}

func (expr *Expression) MarshalJSON() ([]byte, error) {
	return json.Marshal(expr.expr)
}

func (expr *Expression) String() string {
	return expr.expr
}

func (expr *Expression) Init(ctx context.Context, opts ...cel.EnvOption) error {
	vars := variablesFromContext(ctx)
	// compile once with the full variable set
	fullOpts := []cel.EnvOption{}
	fullOpts = append(fullOpts, customTypes...)
	for v := range vars.Variables() {
		fullOpts = append(fullOpts, cel.Variable(v.Name, v.CelType()))
	}
	fullOpts = append(fullOpts, cel.Variable("now", cel.ObjectType("automation.Time")))
	fullOpts = append(fullOpts, extOpts...)
	fullOpts = append(fullOpts, customFuncs...)
	fullOpts = append(fullOpts, opts...)
	env, err := cel.NewEnv(fullOpts...)
	if err != nil {
		return fmt.Errorf("error creating cel environment: %w", err)
	}
	ast, iss := env.Compile(expr.expr)
	if iss.Err() != nil {
		return fmt.Errorf("error parsing expression `%s`: %w", expr, iss.Err())
	}

	// now find the variables that are actually used
	xast, err := cel.AstToParsedExpr(ast)
	if err != nil {
		return fmt.Errorf("error parsing ast from `%s`: %w", expr, err)
	}
	usedVars := map[string]struct{}{}
	err = findVarsInExpr(xast.Expr, vars, usedVars)
	if err != nil {
		return err
	}
	dur, err := findTimePrecisionInExpr(xast.Expr)
	if err != nil {
		return err
	}

	fullOpts = []cel.EnvOption{}
	fullOpts = append(fullOpts, customTypes...)
	for name := range usedVars {
		v := vars.GetVariable(name)
		if v != nil {
			fullOpts = append(fullOpts, cel.Variable(v.Name, v.CelType()))
		}
	}
	fullOpts = append(fullOpts, cel.Variable("now", cel.ObjectType("automation.Time")))
	fullOpts = append(fullOpts, extOpts...)
	fullOpts = append(fullOpts, customFuncs...)
	fullOpts = append(fullOpts, opts...)
	env, err = cel.NewEnv(fullOpts...)
	if err != nil {
		return fmt.Errorf("error creating cel environment: %w", err)
	}
	ast, iss = env.Compile(expr.expr)
	if iss.Err() != nil {
		return fmt.Errorf("error parsing expression `%s`: %w", expr, iss.Err())
	}
	prog, err := env.Program(ast)
	if err != nil {
		return fmt.Errorf("error compiling program `%s`: %w", expr, err)
	}

	*expr = Expression{
		expr:          expr.expr,
		env:           env,
		ast:           ast,
		outputType:    ast.OutputType(),
		prog:          prog,
		vars:          usedVars,
		timePrecision: dur,
	}
	return nil
}

func (e *Expression) Evaluate(ctx context.Context, input map[string]any) (any, error) {
	clock := clockFromContext(ctx)
	vars := variablesFromContext(ctx)
	realInput := map[string]any{}
	for name := range e.vars {
		v := vars.GetVariable(name)
		if v != nil {
			realInput[name] = v.Value()
		}
	}
	realInput["now"] = NewTime(clock.Now().Local())
	if input != nil {
		for k, v := range input {
			realInput[k] = v
		}
	}
	out, _, err := e.prog.Eval(realInput)
	if err != nil {
		return nil, err
	}
	if out == nil {
		return nil, err
	}
	return out.Value(), nil
}

func (e *Expression) Updates(ctx context.Context) chan struct{} {
	ch := make(chan struct{}, 1)
	go func() {
		select {
		case <-ctx.Done():
			return
		case ch <- struct{}{}:
		default:
		}
		clock := clockFromContext(ctx)
		vars := variablesFromContext(ctx)
		var unsubs []func()
		for name := range e.vars {
			v := vars.GetVariable(name)
			if v != nil {
				unsubs = append(unsubs, v.Subscribe(ch))
			}
		}
		defer func() {
			for _, unsub := range unsubs {
				unsub()
			}
			close(ch)
		}()
		precision := e.timePrecision
		if precision <= 0 {
			precision = time.Second
		}
		now := clock.Now()
		next := now.Truncate(precision).Add(precision)
		timer := time.NewTimer(next.Sub(now))
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case t := <-timer.C:
				select {
				case <-ctx.Done():
					return
				case ch <- struct{}{}:
				default:
				}
				for next.Before(t) {
					next = next.Add(precision)
				}
				timer.Reset(next.Sub(t))
			}
		}
	}()
	return ch
}

func (e *Expression) EvaluateUntilTrue(ctx context.Context) error {
	if e.outputType.Kind() != types.BoolKind {
		return fmt.Errorf("expression %s returns %s, not boolean", e.expr, e.outputType.String())
	}
	se := NewStreamingEvaluator[bool](ctx, e)
	defer se.Close()
	for {
		b, ok := <-se.C()
		if !ok {
			return se.Err()
		}
		if b {
			return nil
		}
	}
}

type StreamingEvaluator[T any] struct {
	ch     chan T
	last   *atomic.Pointer[T]
	err    *atomic.Pointer[error]
	cancel func()
}

func NewStreamingEvaluator[T any](ctx context.Context, expr *Expression) *StreamingEvaluator[T] {
	output := make(chan T, 100)
	subctx, cancel := context.WithCancel(ctx)
	updates := expr.Updates(subctx)
	se := &StreamingEvaluator[T]{
		ch:     output,
		last:   &atomic.Pointer[T]{},
		err:    &atomic.Pointer[error]{},
		cancel: cancel,
	}
	go func() {
		defer func() {
			cancel()
			close(output)
		}()
		for {
			select {
			case <-subctx.Done():
				se.setErr(subctx.Err())
				return
			case <-updates:
				res, err := expr.Evaluate(subctx, nil)
				if err != nil {
					se.setErr(subctx.Err())
					return
				}
				v, ok := res.(T)
				if !ok {
					se.setErr(fmt.Errorf("streaming result %T is not %T", res, v))
					return
				}
				se.last.Store(&v)
				select {
				case output <- v:
				default:
				}
			}
		}
	}()
	return se
}

func (se *StreamingEvaluator[T]) C() <-chan T {
	return se.ch
}

func (se *StreamingEvaluator[T]) CurrentValue() T {
	ptr := se.last.Load()
	if ptr == nil {
		var zero T
		return zero
	}
	return *ptr
}

func (se *StreamingEvaluator[T]) Err() error {
	errptr := se.err.Load()
	if errptr == nil {
		return nil
	}
	return *errptr
}

func (se *StreamingEvaluator[T]) Close() error {
	se.cancel()
	return nil
}

func (se *StreamingEvaluator[T]) setErr(err error) {
	if err == nil {
		return
	}
	se.err.Store(&err)
}

func findVarsInExpr(expr *exprpb.Expr, vars *VariableConfig, usedVars map[string]struct{}) error {
	if expr == nil {
		return nil
	}
	switch kind := expr.ExprKind.(type) {
	case *exprpb.Expr_ConstExpr:
		return nil
	case *exprpb.Expr_IdentExpr:
		ident := kind.IdentExpr.Name
		if vars.GetVariable(ident) != nil {
			usedVars[ident] = struct{}{}
		}
		return nil
	case *exprpb.Expr_SelectExpr:
		return findVarsInExpr(kind.SelectExpr.Operand, vars, usedVars)
	case *exprpb.Expr_CallExpr:
		err := findVarsInExpr(kind.CallExpr.Target, vars, usedVars)
		if err != nil {
			return err
		}
		for _, arg := range kind.CallExpr.Args {
			err := findVarsInExpr(arg, vars, usedVars)
			if err != nil {
				return err
			}
		}
		return nil
	case *exprpb.Expr_ListExpr:
		for _, elem := range kind.ListExpr.Elements {
			err := findVarsInExpr(elem, vars, usedVars)
			if err != nil {
				return err
			}
		}
		return nil
	case *exprpb.Expr_StructExpr:
		for _, entry := range kind.StructExpr.Entries {
			err := findVarsInExpr(entry.Value, vars, usedVars)
			if err != nil {
				return err
			}
		}
		return nil
	case *exprpb.Expr_ComprehensionExpr:
		comp := kind.ComprehensionExpr
		err := findVarsInExpr(comp.IterRange, vars, usedVars)
		if err != nil {
			return err
		}
		err = findVarsInExpr(comp.AccuInit, vars, usedVars)
		if err != nil {
			return err
		}
		err = findVarsInExpr(comp.LoopCondition, vars, usedVars)
		if err != nil {
			return err
		}
		err = findVarsInExpr(comp.LoopStep, vars, usedVars)
		if err != nil {
			return err
		}
		err = findVarsInExpr(comp.Result, vars, usedVars)
		if err != nil {
			return err
		}
		return nil
	default:
		return fmt.Errorf("unexpected AST expr type %T", expr)
	}
}

func minNonZeroDur(durs ...time.Duration) time.Duration {
	var minDur time.Duration
	for _, d := range durs {
		if d > 0 && (minDur == 0 || d < minDur) {
			minDur = d
		}
	}
	return minDur
}

func findTimePrecisionInExpr(expr *exprpb.Expr) (time.Duration, error) {
	if expr == nil {
		return 0, nil
	}
	switch kind := expr.ExprKind.(type) {
	case *exprpb.Expr_ConstExpr:
		return 0, nil
	case *exprpb.Expr_IdentExpr:
		if kind.IdentExpr.Name == "time" {
			return time.Millisecond, nil
		}
		return 0, nil
	case *exprpb.Expr_SelectExpr:
		ident, ok := kind.SelectExpr.Operand.ExprKind.(*exprpb.Expr_IdentExpr)
		if ok && ident.IdentExpr.Name == "now" {
			switch kind.SelectExpr.Field {
			case "ns":
				return time.Nanosecond, nil
			case "us":
				return time.Microsecond, nil
			case "ms":
				return time.Millisecond, nil
			case "cs":
				return time.Millisecond * 10, nil
			case "ds":
				return time.Millisecond * 100, nil
			case "qs":
				return time.Millisecond * 250, nil
			case "ss":
				return time.Millisecond * 500, nil
			case "s":
				return time.Second, nil
			case "year":
				return time.Hour, nil
			case "month":
				return time.Hour, nil
			case "day":
				return time.Hour, nil
			case "hour":
				return time.Hour, nil
			case "minute":
				return time.Minute, nil
			case "second":
				return time.Second, nil
			case "weekday":
				return time.Hour, nil
			case "date":
				return time.Hour, nil
			case "time":
				return time.Second, nil
			case "month_day":
				return time.Hour, nil
			case "hour_minute":
				return time.Minute, nil
			case "month_name":
				return time.Hour, nil
			case "weekday_name":
				return time.Hour, nil
			default:
				return time.Second, nil
			}
		}
		return 0, nil
	case *exprpb.Expr_CallExpr:
		durs := make([]time.Duration, 0, len(kind.CallExpr.Args)+1)
		d, err := findTimePrecisionInExpr(kind.CallExpr.Target)
		if err != nil {
			return 0, err
		}
		durs = append(durs, d)
		for _, arg := range kind.CallExpr.Args {
			d, err := findTimePrecisionInExpr(arg)
			if err != nil {
				return 0, err
			}
			durs = append(durs, d)
		}
		return minNonZeroDur(durs...), nil
	case *exprpb.Expr_ListExpr:
		durs := make([]time.Duration, 0, len(kind.ListExpr.Elements))
		for _, elem := range kind.ListExpr.Elements {
			d, err := findTimePrecisionInExpr(elem)
			if err != nil {
				return 0, err
			}
			durs = append(durs, d)
		}
		return minNonZeroDur(durs...), nil
	case *exprpb.Expr_StructExpr:
		durs := make([]time.Duration, 0, len(kind.StructExpr.Entries))
		for _, entry := range kind.StructExpr.Entries {
			d, err := findTimePrecisionInExpr(entry.Value)
			if err != nil {
				return 0, err
			}
			durs = append(durs, d)
		}
		return minNonZeroDur(durs...), nil
	case *exprpb.Expr_ComprehensionExpr:
		durs := make([]time.Duration, 0, 5)
		comp := kind.ComprehensionExpr
		d, err := findTimePrecisionInExpr(comp.IterRange)
		if err != nil {
			return 0, err
		}
		durs = append(durs, d)
		d, err = findTimePrecisionInExpr(comp.AccuInit)
		if err != nil {
			return 0, err
		}
		durs = append(durs, d)
		d, err = findTimePrecisionInExpr(comp.LoopCondition)
		if err != nil {
			return 0, err
		}
		durs = append(durs, d)
		d, err = findTimePrecisionInExpr(comp.LoopStep)
		if err != nil {
			return 0, err
		}
		durs = append(durs, d)
		d, err = findTimePrecisionInExpr(comp.Result)
		if err != nil {
			return 0, err
		}
		durs = append(durs, d)
		return minNonZeroDur(durs...), nil
	default:
		return 0, fmt.Errorf("unexpected AST expr type %T", expr)
	}
}
