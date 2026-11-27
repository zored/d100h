package proto

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestVectors(t *testing.T) {
	vectors := []struct {
		name   string
		plain  []byte
		cipher string
	}{
		{"keep-alive", KeepAlive(), "24569ef228e145a1"},
		{"zero", nil, "3890c499a360aaad"},
		{"haptic on", MotorStrength(255), "39b056afd36f9abf"},
		{"haptic off", MotorStrength(0), "5f4e1d1371b29a76"},
	}
	for _, v := range vectors {
		t.Run(v.name, func(t *testing.T) {
			frame, err := Frame(v.plain, HIDSize)
			if err != nil {
				t.Fatal(err)
			}
			want := v.cipher + "3890c499a360aaad"
			for range 6 {
				want += "3890c499a360aaad"
			}
			if got := hex.EncodeToString(frame); got != want {
				t.Fatalf("frame = %s; want %s", got, want)
			}
			plain, err := DecodeFrame(frame)
			if err != nil {
				t.Fatal(err)
			}
			expected := make([]byte, HIDSize)
			copy(expected, v.plain)
			if !bytes.Equal(plain, expected) {
				t.Fatalf("plaintext = %x; want %x", plain, expected)
			}
		})
	}
}

func TestGATTFrameAndEvent(t *testing.T) {
	frame, err := Frame([]byte{0x8b, 0x10, 0x42, 1}, GATTSize)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(frame[8:]); got != "3890c499a360aaad00000000" {
		t.Fatalf("GATT padding = %s", got)
	}
	event, ok := DecodeEvent(frame)
	if !ok || event.Kind != "press" || event.Function == nil || *event.Function != 0x42 {
		t.Fatalf("event = %+v, %v", event, ok)
	}
}

func TestRawCommandGuard(t *testing.T) {
	for _, cmd := range [][]byte{
		MotorStrength(64), IndicatorMode(1), Standby.Command(0x02, 0),
		Serial.Command(0x04), {1, 1, 0x0a, 4}, {1, 1, 0x0c, 0}, {6, 9, 0, 1},
	} {
		if CheckRawCommand(cmd) == nil {
			t.Fatalf("unguarded command accepted: %x", cmd)
		}
	}
	for _, cmd := range [][]byte{KeepAlive(), Buzz(10, 255), Motor.Get(), Serial.Get()} {
		if err := CheckRawCommand(cmd); err != nil {
			t.Fatalf("command %x rejected: %v", cmd, err)
		}
	}
}
