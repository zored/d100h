package proto

import "encoding/hex"

type Event struct {
	Kind      string `json:"kind"`
	Button    uint8  `json:"button,omitempty"`
	Direction string `json:"direction,omitempty"`
	Function  *byte  `json:"function,omitempty"`
}

// Wire codes from ftl/hamdial's event.go (Florian Thienel, MIT).
var events = map[string]Event{
	"8e8f5e16ec67281e": {Kind: "press", Button: 1},
	"028db3660224d0c7": {Kind: "release", Button: 1},
	"22d73cfa751ffbc7": {Kind: "press", Button: 2},
	"96f6b51a60f4ff67": {Kind: "release", Button: 2},
	"983ae16d833a42a4": {Kind: "press", Button: 3},
	"abc5377eda49be8b": {Kind: "release", Button: 3},
	"3d2e482ac73d9006": {Kind: "press", Button: 4},
	"446e3a0ed925a0a2": {Kind: "release", Button: 4},
	"e6ae57c883933971": {Kind: "press", Button: 5},
	"dc24a2910177965f": {Kind: "release", Button: 5},
	"2e426bb625bb36dd": {Kind: "press", Button: 6},
	"250846c7e37615f9": {Kind: "release", Button: 6},
	"ff79b4421864a3f1": {Kind: "press", Button: 7},
	"73d198d9c446dfb2": {Kind: "release", Button: 7},
	"838cc9ca145c72ed": {Kind: "press", Button: 8},
	"85138e54a3497900": {Kind: "release", Button: 8},
	"3edd5f9e876af42c": {Kind: "turn", Direction: "cw"},
	"b06be536dbe92e9d": {Kind: "turn", Direction: "ccw"},
}

func DecodeEvent(frame []byte) (Event, bool) {
	if len(frame) < 8 {
		return Event{}, false
	}
	if event, ok := events[hex.EncodeToString(frame[:8])]; ok {
		return event, true
	}
	if len(frame) == GATTSize {
		plain, _ := DecodeFrame(frame)
		if plain[0] == 0x8b && plain[1] == 0x10 && plain[3] <= 1 {
			kind := "release"
			if plain[3] == 1 {
				kind = "press"
			}
			return Event{Kind: kind, Function: &plain[2]}, true
		}
	}
	return Event{}, false
}
