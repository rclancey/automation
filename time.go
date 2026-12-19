package automation

import (
	"time"
)

type Time struct {
	Ns          int64  `cel:"ns"`
	Us          int64  `cel:"us"`
	Ms          int64  `cel:"ms"`
	Cs          int64  `cel:"cs"`
	Ds          int64  `cel:"ds"`
	Qs          int64  `cel:"qs"`
	Ss          int64  `cel:"ss"`
	S           int64  `cel:"s"`
	Year        int    `cel:"year"`
	Month       int    `cel:"month"`
	Day         int    `cel:"day"`
	Hour        int    `cel:"hour"`
	Minute      int    `cel:"minute"`
	Second      int    `cel:"second"`
	Weekday     int    `cel:"weekday"`
	Date        string `cel:"date"`
	Time        string `cel:"time"`
	MonthDay    int    `cel:"month_day"`
	HourMinute  int    `cel:"hour_minute"`
	MonthName   string `cel:"month_name"`
	WeekdayName string `cel:"weekday_name"`
}

func NewTime(t time.Time) Time {
	return Time{
		Ns:          t.UnixNano(),
		Us:          t.UnixMicro(),
		Ms:          t.UnixMilli(),
		Cs:          t.UnixMilli() / 10,
		Ds:          t.UnixMilli() / 100,
		Qs:          t.UnixMilli() / 250,
		Ss:          t.UnixMilli() / 500,
		S:           t.Unix(),
		Year:        t.Year(),
		Month:       int(t.Month()),
		Day:         t.Day(),
		Hour:        t.Hour(),
		Minute:      t.Minute(),
		Second:      t.Second(),
		Weekday:     int(t.Weekday()),
		Date:        t.Format("2006-01-02"),
		Time:        t.Format("15:04:05"),
		MonthDay:    100*int(t.Month()) + t.Day(),
		HourMinute:  100*t.Hour() + t.Minute(),
		MonthName:   t.Month().String(),
		WeekdayName: t.Weekday().String(),
	}
}

func init() {
	RegisterCustomType[Time]("automation.Time")
}
