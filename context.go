package automation

import (
	"context"
)

type contextKey string

const (
	clockContextKey          = contextKey("clock")
	publisherContextKey      = contextKey("publisher")
	subscriberContextKey     = contextKey("subscriber")
	variablesContextKey      = contextKey("variables")
	sequenceRunnerContextKey = contextKey("runner")
)

func ContextWithClock(ctx context.Context, clock Clock) context.Context {
	return context.WithValue(ctx, clockContextKey, clock)
}

func clockFromContext(ctx context.Context) Clock {
	val := ctx.Value(clockContextKey)
	if val == nil {
		return SystemClock{}
	}
	clock, ok := val.(Clock)
	if !ok || clock == nil {
		return SystemClock{}
	}
	return clock
}

func ContextWithPublisher(ctx context.Context, publisher Publisher) context.Context {
	return context.WithValue(ctx, publisherContextKey, publisher)
}

func publisherFromContext(ctx context.Context) Publisher {
	val := ctx.Value(publisherContextKey)
	if val == nil {
		return nil
	}
	publisher, ok := val.(Publisher)
	if !ok {
		return nil
	}
	return publisher
}

func ContextWithSubscriber(ctx context.Context, subscriber Subscriber) context.Context {
	return context.WithValue(ctx, subscriberContextKey, subscriber)
}

func subscriberFromContext(ctx context.Context) Subscriber {
	val := ctx.Value(subscriberContextKey)
	if val == nil {
		return nil
	}
	subscriber, ok := val.(Subscriber)
	if !ok {
		return nil
	}
	return subscriber
}

func ContextWithVariables(ctx context.Context, variables *VariableConfig) context.Context {
	return context.WithValue(ctx, variablesContextKey, variables)
}

func variablesFromContext(ctx context.Context) *VariableConfig {
	val := ctx.Value(variablesContextKey)
	if val == nil {
		return NewVariableConfig()
	}
	vc, ok := val.(*VariableConfig)
	if !ok {
		return NewVariableConfig()
	}
	return vc
}

type SequenceRunner interface {
	StartSequence(ctx context.Context, name string) error
	RunSequence(ctx context.Context, name string) error
	AbortSequence(ctx context.Context, name string) error
}

func ContextWithSequenceRunner(ctx context.Context, runner SequenceRunner) context.Context {
	return context.WithValue(ctx, sequenceRunnerContextKey, runner)
}

func sequenceRunnerFromContext(ctx context.Context) SequenceRunner {
	val := ctx.Value(sequenceRunnerContextKey)
	if val == nil {
		return NewSequences()
	}
	runner, ok := val.(SequenceRunner)
	if !ok {
		return NewSequences()
	}
	return runner
}
