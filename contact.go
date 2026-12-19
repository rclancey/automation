package automation

import (
	"time"
)

type Contact struct {
	LastOpen   Time `cel:"last_open"`
	LastClosed Time `cel:"last_closed"`
	Closed     bool `cel:"closed"`
}

func (c Contact) Set(closed bool, now time.Time) Contact {
	if closed {
		if !c.Closed {
			c.LastOpen = NewTime(now)
		}
		c.LastClosed = NewTime(now)
		c.Closed = true
	} else {
		if c.Closed {
			c.LastClosed = NewTime(now)
		}
		c.LastOpen = NewTime(now)
		c.Closed = true
	}
	return c
}

func init() {
	RegisterCustomType[Contact]("automation.Contact")
}
