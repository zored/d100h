package proto

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

type Property [3]byte

func (p Property) Command(kind byte, data ...byte) []byte {
	return append([]byte{p[0], p[1], p[2], kind}, data...)
}

func (p Property) Get(selector ...byte) []byte { return p.Command(0x01, selector...) }

var (
	Hooks            = Property{0x01, 0x0b, 0x89}
	ButtonSupport    = Property{0x01, 0x06, 0x38}
	LEDSupport       = Property{0x01, 0x06, 0x39}
	MicSupport       = Property{0x01, 0x06, 0x37}
	Battery          = Property{0x01, 0x01, 0x02}
	Charging         = Property{0x06, 0x08, 0x02}
	Firmware         = Property{0x01, 0x04, 0x04}
	Hardware         = Property{0x01, 0x01, 0x41}
	Serial           = Property{0x01, 0x01, 0x0b}
	MAC              = Property{0x01, 0x01, 0xfa}
	Sleep            = Property{0x01, 0x01, 0x42}
	Standby          = Property{0x01, 0x01, 0x2c}
	StandbyStatus    = Property{0x01, 0x01, 0x0d}
	Motor            = Property{0x01, 0x06, 0x40}
	Vibration        = Property{0x01, 0x07, 0x33}
	WheelLevel       = Property{0x01, 0x06, 0x42}
	WheelEnable      = Property{0x01, 0x01, 0x34}
	ButtonFunction   = Property{0x01, 0x06, 0x10}
	ButtonFunctions  = Property{0x01, 0x06, 0x31}
	Shortcuts        = Property{0x01, 0x06, 0x50}
	Indicator        = Property{0x01, 0x0b, 0x88}
	MiniLED          = Property{0x01, 0x01, 0x43}
	MiniLEDHeartbeat = Property{0x01, 0x01, 0x44}
	LEDEffect        = Property{0x01, 0x06, 0x11}
	Brightness       = Property{0x01, 0x06, 0x20}
)

func KeepAlive() []byte { return []byte{0x06, 0x01, 0x23, 0x00, 0x01} }

func MotorStrength(strength uint16) []byte {
	return binary.LittleEndian.AppendUint16(Motor.Command(0x04), strength)
}

func Buzz(duration uint32, intensity byte) []byte {
	return append(binary.LittleEndian.AppendUint32(Vibration.Command(0x02), duration), intensity)
}

func IndicatorMode(mode byte) []byte { return Indicator.Command(0x04, 1, 0, mode) }

// CheckRawCommand keeps unguarded writes and undocumented commands off the wire.
func CheckRawCommand(plain []byte) error {
	if len(plain) >= 4 {
		property := Property(plain)
		params := plain[4:]
		switch {
		case bytes.Equal(plain, KeepAlive()):
			return nil
		case property == Vibration && plain[3] == 0x02 && len(params) == 5:
			return nil
		case plain[3] == 0x01:
			switch property {
			case Indicator:
				if len(params) == 0 || bytes.Equal(params, []byte{1, 0}) {
					return nil
				}
			case ButtonFunction:
				if len(params) == 0 || (len(params) == 2 && params[0] == 0) {
					return nil
				}
			case Shortcuts:
				if len(params) == 0 || len(params) == 1 {
					return nil
				}
			case Hooks, ButtonSupport, LEDSupport, MicSupport, Battery, Charging, Firmware, Hardware, Serial,
				MAC, Sleep, Standby, StandbyStatus, Motor, Vibration, WheelLevel, WheelEnable, ButtonFunctions, MiniLED, LEDEffect, Brightness:
				if len(params) == 0 {
					return nil
				}
			}
		}
	}
	return fmt.Errorf("raw command not allowed: use a documented GET or a dedicated experiment command")
}
