package automation

import (
	"time"
)

type Motion struct {
	LastMotion    Time `cel:"last_motion"`
	LastStillness Time `cel:"last_stillness"`
	Occupied      bool `cel:"occupied"`
}

func (m Motion) Set(occupied bool, now time.Time) Motion {
	if occupied {
		m.LastMotion = NewTime(now.Local())
		m.Occupied = true
	} else {
		m.LastStillness = NewTime(now.Local())
		m.Occupied = false
	}
	return m
}

func init() {
	RegisterCustomType[Motion]("automation.Motion")
}
