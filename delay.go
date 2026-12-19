package automation

import (
	"encoding/json"
	"math/rand/v2"
	"time"
)

type Delay struct {
	Mean string `json:"mean,omitempty"`
	Min  string `json:"min,omitempty"`
	Max  string `json:"max,omitempty"`

	meanDur *time.Duration
	minDur  *time.Duration
	maxDur  *time.Duration
}

func (d *Delay) UnmarshalJSON(data []byte) error {
	type tmpType Delay
	var tmp tmpType
	err := json.Unmarshal(data, &tmp)
	if err != nil {
		return err
	}
	if tmp.Mean != "" {
		dur, err := time.ParseDuration(tmp.Mean)
		if err != nil {
			return err
		}
		tmp.meanDur = &dur
	}
	if tmp.Min != "" {
		dur, err := time.ParseDuration(tmp.Min)
		if err != nil {
			return err
		}
		tmp.minDur = &dur
	}
	if tmp.Max != "" {
		dur, err := time.ParseDuration(tmp.Max)
		if err != nil {
			return err
		}
		tmp.maxDur = &dur
	}
	*d = Delay(tmp)
	return nil
}

func (d *Delay) Duration() time.Duration {
	if d.meanDur != nil {
		if d.minDur == nil && d.maxDur == nil {
			return *d.meanDur
		}
		delay := *d.meanDur
		r := rand.NormFloat64()
		var w time.Duration
		if d.minDur == nil {
			w = *d.maxDur - *d.meanDur
		} else if d.maxDur == nil {
			w = *d.meanDur - *d.minDur
		} else if *d.maxDur == *d.meanDur || *d.minDur == *d.meanDur {
			w = max(*d.maxDur-*d.meanDur, *d.meanDur-*d.maxDur)
		} else {
			w = min(*d.maxDur-*d.meanDur, *d.meanDur-*d.maxDur)
		}
		delay += time.Duration(0.5 * float64(w) * r)
		if d.minDur != nil && delay < *d.minDur {
			return *d.minDur
		}
		if d.maxDur != nil && delay > *d.maxDur {
			return *d.maxDur
		}
		return delay
	}
	if d.minDur != nil && d.maxDur != nil {
		delay := (*d.minDur + *d.maxDur) / 2
		r := rand.NormFloat64()
		w := *d.maxDur - delay
		delay += time.Duration(0.5 * float64(w) * r)
		if delay < *d.minDur {
			return *d.minDur
		}
		if delay > *d.maxDur {
			return *d.maxDur
		}
		return delay
	}
	return 0
}
