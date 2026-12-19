package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"path"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type Step struct {
	Delay       *Delay        `json:"delay,omitempty"`
	WaitUntil   *Expression   `json:"wait_until,omitempty"`
	Action      Commands      `json:"action,omitempty"`
	Unless      *Expression   `json:"unless,omitempty"`
	Abort       []*Expression `json:"abort,omitempty"`
	AbortAction Commands      `json:"abort_action,omitempty"`
}

func (step *Step) Init(ctx context.Context) error {
	if step.WaitUntil != nil {
		err := step.WaitUntil.Init(ctx)
		if err != nil {
			return err
		}
	}
	for _, expr := range step.Abort {
		err := expr.Init(ctx)
		if err != nil {
			return err
		}
	}
	if step.Unless != nil {
		err := step.Unless.Init(ctx)
		if err != nil {
			return err
		}
	}
	return nil
}

func (step *Step) checkAborts(ctx context.Context, seq *Sequence) chan struct{} {
	ch := make(chan struct{}, 1)
	done := make(chan struct{}, 1)
	closed := &atomic.Bool{}
	abort := func() {
		if closed.CompareAndSwap(false, true) {
			ch <- struct{}{}
			close(ch)
			close(done)
		}
	}
	exprs := make([]*Expression, len(step.Abort)+len(seq.Abort))
	n := copy(exprs, step.Abort)
	copy(exprs[n:], seq.Abort)
	for _, expr := range exprs {
		se := NewStreamingEvaluator[bool](ctx, expr)
		go func() {
			defer se.Close()
			for {
				select {
				case <-done:
					return
				case <-ctx.Done():
					abort()
					return
				case b, ok := <-se.C():
					if b || !ok {
						abort()
						return
					}
				}
			}
		}()
	}
	return ch
}

func (step *Step) waiter(ctx context.Context) chan struct{} {
	ch := make(chan struct{}, 1)
	go func() {
		defer close(ch)
		if step.Delay != nil {
			timer := time.NewTimer(step.Delay.Duration())
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
		}
		if step.WaitUntil != nil {
			se := NewStreamingEvaluator[bool](ctx, step.WaitUntil)
			defer se.Close()
			for {
				select {
				case <-ctx.Done():
					return
				case b, ok := <-se.C():
					if !ok {
						return
					}
					if b {
						ch <- struct{}{}
						return
					}
				}
			}
		}
		ch <- struct{}{}
		return
	}()
	return ch
}

func (step *Step) wait(ctx context.Context, seq *Sequence) bool {
	subctx, cancel := context.WithCancel(ctx)
	defer cancel()
	aborts := step.checkAborts(subctx, seq)
	waiter := step.waiter(subctx)
	select {
	case <-ctx.Done():
		return false
	case <-aborts:
		return false
	case <-waiter:
		return true
	}
}

func (step *Step) handleAbortAction(ctx context.Context, seq *Sequence) {
	slog.Error("sequence aborting", "sequence", seq.Name)
	actions := make(Commands, len(step.AbortAction)+len(seq.AbortAction))
	if len(actions) > 0 {
		n := copy(actions, step.AbortAction)
		copy(actions[n:], seq.AbortAction)
		err := actions.Exec(ctx)
		if err != nil {
			slog.Error("error executing abort action", "sequence", seq.Name, "err", err)
		}
	}
}

func (step *Step) Exec(ctx context.Context, seq *Sequence) bool {
	if !step.wait(ctx, seq) {
		step.handleAbortAction(ctx, seq)
		return false
	}
	if step.Unless != nil {
		res, err := step.Unless.Evaluate(ctx, nil)
		if err != nil {
			slog.Error("error checking unless expression", "err", err)
			step.handleAbortAction(ctx, seq)
			return false
		}
		if asBool(res) {
			return true
		}
	}
	if step.Action != nil {
		err := step.Action.Exec(ctx)
		if err != nil {
			slog.Error("error handling step commands", "err", err)
			step.handleAbortAction(ctx, seq)
			return false
		}
	}
	return true
}

type MaxTriggers struct {
	Span  string `json:"span"`
	Count int    `json:"count"`

	triggers []time.Time
	pos      int
	dur      time.Duration
	next     time.Time
}

func (mt *MaxTriggers) Init(ctx context.Context) error {
	mt.triggers = make([]time.Time, mt.Count)
	mt.pos = 0
	switch mt.Span {
	case "year", "quarter", "month", "week", "day":
	default:
		dur, err := time.ParseDuration(mt.Span)
		if err != nil {
			return err
		}
		mt.dur = dur
	}
	return nil
}

func (mt *MaxTriggers) RecordTrigger(t time.Time) {
	if mt == nil {
		return
	}
	t = t.Local()
	mt.triggers[mt.pos%mt.Count] = t
	mt.pos++
	if mt.pos < mt.Count {
		return
	}
	i := mt.pos - mt.Count
	first := mt.triggers[i]
	switch mt.Span {
	case "year":
		startOfYear := time.Date(t.Year(), time.January, 1, 0, 0, 0, 0, time.Local)
		if !first.Before(startOfYear) {
			mt.next = startOfYear.AddDate(1, 0, 0)
		}
	case "quarter":
		startOfQuarter := time.Date(t.Year(), 1+(t.Month()-1)/3, 1, 0, 0, 0, 0, time.Local)
		if !first.Before(startOfQuarter) {
			mt.next = startOfQuarter.AddDate(0, 3, 0)
		}
	case "month":
		startOfMonth := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.Local)
		if !first.Before(startOfMonth) {
			mt.next = startOfMonth.AddDate(0, 1, 0)
		}
	case "week":
		startOfWeek := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, int(-t.Weekday()))
		if !first.Before(startOfWeek) {
			mt.next = startOfWeek.AddDate(0, 0, 7)
		}
	case "day":
		startOfDay := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
		if !first.Before(startOfDay) {
			mt.next = startOfDay.AddDate(0, 0, 1)
		}
	default:
		start := t.Truncate(mt.dur)
		if !first.Before(start) {
			mt.next = start.Add(mt.dur)
		}
	}
}

func (mt *MaxTriggers) Next() time.Time {
	return mt.next
}

type Sequence struct {
	Name        string        `json:"-"`
	Triggers    []*Expression `json:"triggers,omitempty"`
	MaxTriggers *MaxTriggers  `json:"max_triggers,omitempty"`
	Abort       []*Expression `json:"abort,omitempty"`
	AbortAction Commands      `json:"abort_action,omitempty"`
	Steps       []*Step       `json:"steps,omitempty"`
	running     *atomic.Bool
	cancel      func()
	untrigger   func()
}

func (seq *Sequence) UnmarshalJSON(data []byte) error {
	type tmpType Sequence
	var tmp tmpType
	err := json.Unmarshal(data, &tmp)
	if err != nil {
		return err
	}
	for _, step := range tmp.Steps {
		step.Abort = append(step.Abort, tmp.Abort...)
		step.AbortAction = append(step.AbortAction, tmp.AbortAction...)
	}
	tmp.running = &atomic.Bool{}
	*seq = Sequence(tmp)
	return nil
}

func (seq *Sequence) waitForTrigger(ctx context.Context) bool {
	if len(seq.Triggers) == 0 {
		return false
	}
	if seq.MaxTriggers != nil {
		clock := clockFromContext(ctx)
		delay := seq.MaxTriggers.Next().Sub(clock.Now())
		if delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return false
			case <-timer.C:
			}
		}
	}
	subctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch := make(chan struct{}, 1)
	for _, expr := range seq.Triggers {
		se := NewStreamingEvaluator[bool](ctx, expr)
		go func() {
			defer se.Close()
			for {
				select {
				case <-subctx.Done():
					return
				case <-ctx.Done():
					cancel()
					return
				case b := <-se.C():
					if b {
						select {
						case ch <- struct{}{}:
						default:
						}
						return
					}
				}
			}
		}()
	}
	select {
	case <-subctx.Done():
		return false
	case _, ok := <-ch:
		return ok
	}
}

func (seq *Sequence) StartOnTrigger(ctx context.Context) {
	cancel := seq.untrigger
	if cancel != nil {
		cancel()
	}
	subctx, cancel := context.WithCancel(ctx)
	seq.untrigger = cancel
	go func() {
		defer cancel()
		for {
			if seq.waitForTrigger(subctx) {
				slog.Info("sequence triggered", "sequence", seq.Name)
				seq.Start(subctx)
			} else {
				return
			}
		}
	}()
}

func (seq *Sequence) Start(ctx context.Context) {
	if seq.running.Swap(true) {
		return
	}
	stateTopic := path.Join("sequences", seq.Name, "state")
	SendMessage(ctx, stateTopic, "starting")
	stepTopic := path.Join("sequences", seq.Name, "step")
	SendMessage(ctx, stepTopic, 0)
	xctx, cancel := context.WithCancel(ctx)
	seq.cancel = cancel
	go func() {
		defer seq.running.Store(false)
		SendMessage(ctx, stateTopic, "running")
		for i, step := range seq.Steps {
			SendMessage(ctx, stepTopic, i+1)
			if !step.Exec(xctx, seq) {
				cancel()
				SendMessage(ctx, stateTopic, "aborted")
				slog.Error("sequence aborted", "sequence", seq.Name, "step", i+1)
				return
			}
		}
		SendMessage(ctx, stateTopic, "complete")
		cancel()
	}()
}

func (seq *Sequence) Run(ctx context.Context) error {
	if seq.running.Swap(true) {
		return fmt.Errorf("sequence '%s' already running", seq.Name)
	}
	stateTopic := path.Join("sequences", seq.Name, "state")
	SendMessage(ctx, stateTopic, "starting")
	stepTopic := path.Join("sequences", seq.Name, "step")
	SendMessage(ctx, stepTopic, 0)
	xctx, cancel := context.WithCancel(ctx)
	seq.cancel = cancel
	defer seq.running.Store(false)
	SendMessage(ctx, stateTopic, "running")
	for i, step := range seq.Steps {
		SendMessage(ctx, stepTopic, i+1)
		if !step.Exec(xctx, seq) {
			cancel()
			SendMessage(ctx, stateTopic, "aborted")
			return fmt.Errorf("sequence '%s' aborted", seq.Name)
		}
	}
	SendMessage(ctx, stateTopic, "complete")
	cancel()
	return nil
}

func (seq *Sequence) AbortSequence() {
	cancel := seq.cancel
	if seq.running.Load() && cancel != nil {
		cancel()
	}
}

func (seq *Sequence) Running(ctx context.Context) bool {
	return seq.running.Load()
}

func (seq *Sequence) Init(ctx context.Context) error {
	for _, expr := range seq.Triggers {
		err := expr.Init(ctx)
		if err != nil {
			return err
		}
	}
	for _, cond := range seq.Abort {
		err := cond.Init(ctx)
		if err != nil {
			return err
		}
	}
	for _, step := range seq.Steps {
		err := step.Init(ctx)
		if err != nil {
			return err
		}
	}
	return nil
}

func (seq *Sequence) Close() error {
	seq.AbortSequence()
	untrigger := seq.untrigger
	if untrigger != nil {
		untrigger()
	}
	return nil
}

type Sequences struct {
	sequences map[string]*Sequence
	mutex     *sync.Mutex
}

func NewSequences() *Sequences {
	return &Sequences{
		sequences: map[string]*Sequence{},
		mutex:     &sync.Mutex{},
	}
}

func (ss *Sequences) Init(ctx context.Context) error {
	ss.mutex.Lock()
	defer ss.mutex.Unlock()
	for _, seq := range ss.sequences {
		err := seq.Init(ctx)
		if err != nil {
			return err
		}
	}
	return nil
}

func (ss *Sequences) AddSequence(name string, seq *Sequence) error {
	ss.mutex.Lock()
	defer ss.mutex.Unlock()
	orig := ss.sequences[name]
	if orig != nil {
		orig.Close()
	}
	seq.Name = name
	ss.sequences[name] = seq
	return nil
}

func (ss *Sequences) GetSequence(name string) *Sequence {
	ss.mutex.Lock()
	defer ss.mutex.Unlock()
	return ss.sequences[name]
}

func (ss *Sequences) DeleteSequence(name string) {
	ss.mutex.Lock()
	defer ss.mutex.Unlock()
	delete(ss.sequences, name)
}

func (ss *Sequences) Names() []string {
	ss.mutex.Lock()
	defer ss.mutex.Unlock()
	names := make([]string, 0, len(ss.sequences))
	for name := range ss.sequences {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (ss *Sequences) StartSequence(ctx context.Context, name string) error {
	seq := ss.GetSequence(name)
	if seq == nil {
		return fmt.Errorf("no such sequence '%s'", name)
	}
	seq.Start(ctx)
	return nil
}

func (ss *Sequences) RunSequence(ctx context.Context, name string) error {
	seq := ss.GetSequence(name)
	if seq == nil {
		return fmt.Errorf("no such sequence '%s'", name)
	}
	return seq.Run(ctx)
}

func (ss *Sequences) AbortSequence(ctx context.Context, name string) error {
	seq := ss.GetSequence(name)
	if seq == nil {
		return nil
	}
	seq.AbortSequence()
	return nil
}
