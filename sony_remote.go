package automation

import (
	"encoding/json"
	"errors"
	"fmt"
)

var ErrUnknownCode = errors.New("unknown remote code")

type IREmitter struct {
	Modulation  int     `json:"modulation"`
	RepeatCount int     `json:"repeat_count"`
	Timings     []int16 `json:"timings"`
}

type IREmitterPayload struct {
	IREmitter IREmitter `json:"ir_emitter"`
}

type SonyRemoteKey struct {
	DeviceID    uint8
	CommandCode uint8
}

const SonyPulseWidth = 600

func NewSonyRemoteKey(deviceId, commandCode uint8) SonyRemoteKey {
	return SonyRemoteKey{
		DeviceID:    deviceId,
		CommandCode: commandCode,
	}
}

func irBits(bitCount, val int, pulseWidth int16) []int16 {
	bits := make([]int16, 0, bitCount*2+1)
	bits = append(bits, 4*pulseWidth)
	for i := range bitCount {
		if val&(1<<i) == 0 {
			bits = append(bits, -pulseWidth, pulseWidth)
		} else {
			bits = append(bits, -pulseWidth, 2*pulseWidth)
		}
	}
	return bits
}

func (key SonyRemoteKey) IRTimings() []int16 {
	val := int(key.CommandCode) + (int(key.DeviceID) << 7)
	bitCount := 7
	if key.DeviceID < 32 {
		bitCount += 5
	} else {
		bitCount += 8
	}
	return irBits(bitCount, val, SonyPulseWidth)
}

type SonyRemoteKeySequence []SonyRemoteKey

func (keys *SonyRemoteKeySequence) UnmarshalJSON(data []byte) error {
	var names []string
	err := json.Unmarshal(data, &names)
	if err != nil {
		return err
	}
	objs := make(SonyRemoteKeySequence, len(names))
	for i, name := range names {
		key, ok := SonyCodes[name]
		if !ok {
			return fmt.Errorf("%w '%s'", ErrUnknownCode, name)
		}
		objs[i] = key
	}
	*keys = objs
	return nil
}

func (keys SonyRemoteKeySequence) IRTimings() []int16 {
	var bits []int16
	for i, key := range keys {
		if i > 0 {
			bits = append(bits, 20*SonyPulseWidth)
		}
		bits = append(bits, key.IRTimings()...)
	}
	return bits
}

func (keys SonyRemoteKeySequence) IREmitter() IREmitterPayload {
	return IREmitterPayload{
		IREmitter: IREmitter{
			Modulation:  38000,
			RepeatCount: 0,
			Timings:     keys.IRTimings(),
		},
	}
}

func (keys SonyRemoteKeySequence) IRCommand() []byte {
	data, _ := json.Marshal(keys.IREmitter())
	return data
}

var SonyCodes = map[string]SonyRemoteKey{
	"1":            NewSonyRemoteKey(0x01, 0x00),
	"2":            NewSonyRemoteKey(0x01, 0x01),
	"3":            NewSonyRemoteKey(0x01, 0x02),
	"4":            NewSonyRemoteKey(0x01, 0x03),
	"5":            NewSonyRemoteKey(0x01, 0x04),
	"6":            NewSonyRemoteKey(0x01, 0x05),
	"7":            NewSonyRemoteKey(0x01, 0x06),
	"8":            NewSonyRemoteKey(0x01, 0x07),
	"9":            NewSonyRemoteKey(0x01, 0x08),
	"0":            NewSonyRemoteKey(0x01, 0x09),
	"enter":        NewSonyRemoteKey(0x01, 0x0B),
	"channel_up":   NewSonyRemoteKey(0x01, 0x10),
	"channel_down": NewSonyRemoteKey(0x01, 0x11),
	"volume_up":    NewSonyRemoteKey(0x01, 0x12),
	"volume_down":  NewSonyRemoteKey(0x01, 0x13),
	"mute":         NewSonyRemoteKey(0x01, 0x14),
	"power":        NewSonyRemoteKey(0x01, 0x15),
	"input":        NewSonyRemoteKey(0x01, 0x25),
	"power_on":     NewSonyRemoteKey(0x01, 0x2E),
	"power_off":    NewSonyRemoteKey(0x01, 0x2F),
	"right":        NewSonyRemoteKey(0x01, 0x33),
	"left":         NewSonyRemoteKey(0x01, 0x34),
	"display":      NewSonyRemoteKey(0x01, 0x3A),
	"jump":         NewSonyRemoteKey(0x01, 0x3B),
	"home":         NewSonyRemoteKey(0x01, 0x60),
	"center":       NewSonyRemoteKey(0x01, 0x65),
	"up":           NewSonyRemoteKey(0x01, 0x74),
	"down":         NewSonyRemoteKey(0x01, 0x75),
	"dot":          NewSonyRemoteKey(0x97, 0x1D),
	"return":       NewSonyRemoteKey(0x97, 0x23),
	"options":      NewSonyRemoteKey(0x97, 0x36),
	"cc":           NewSonyRemoteKey(0xA4, 0x10),
	"wide_mode":    NewSonyRemoteKey(0xA4, 0x3D),
}
