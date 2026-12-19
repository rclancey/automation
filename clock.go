package automation

import (
	"time"
)

type Clock interface {
	Now() time.Time
}

type SystemClock struct{}

func NewSystemClock() SystemClock {
	return SystemClock{}
}

func (sc SystemClock) Now() time.Time {
	return time.Now()
}

type MockClock struct {
	now time.Time
}

func NewMockClock(now time.Time) *MockClock {
	return &MockClock{now}
}

func (mc *MockClock) Now() time.Time {
	return mc.now
}

func (mc *MockClock) Set(t time.Time) {
	mc.now = t
}

func (mc *MockClock) Tick(d time.Duration) {
	mc.now = mc.now.Add(d)
}
