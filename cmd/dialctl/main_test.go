package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/zored/d100h/proto"
	"github.com/zored/d100h/transport"
)

type motorLink struct {
	reports   chan transport.Report
	commands  [][]byte
	strength  byte
	failGet   bool
	failApply bool
}

func (m *motorLink) FrameSize() int                   { return proto.HIDSize }
func (m *motorLink) Reports() <-chan transport.Report { return m.reports }
func (m *motorLink) Close()                           {}

func (m *motorLink) Send(frame []byte) error {
	plain, err := proto.DecodeFrame(frame)
	if err != nil {
		return err
	}
	m.commands = append(m.commands, plain[:6])
	if plain[3] == 1 && m.failGet {
		return errors.New("GET failed")
	}
	if plain[3] == 4 {
		m.strength = plain[4]
		if m.failApply && m.strength == 64 {
			return errors.New("SET failed after device applied it")
		}
	}
	reply, err := proto.Frame(proto.Motor.Command(plain[3]|0x10, m.strength, 0), proto.HIDSize)
	if err != nil {
		return err
	}
	m.reports <- transport.Report{ID: 0xfb, Data: reply}
	return nil
}

func TestMotorExperimentRestoresOriginal(t *testing.T) {
	for _, tc := range []struct {
		name         string
		failGet      bool
		failApply    bool
		wantCommands [][]byte
	}{
		{"success", false, false, [][]byte{{1, 6, 64, 1, 0, 0}, {1, 6, 64, 4, 64, 0}, {1, 6, 64, 1, 0, 0}, {1, 6, 64, 4, 255, 0}, {1, 6, 64, 1, 0, 0}}},
		{"failed GET", true, false, [][]byte{{1, 6, 64, 1, 0, 0}}},
		{"failed SET after apply", false, true, [][]byte{{1, 6, 64, 1, 0, 0}, {1, 6, 64, 4, 64, 0}, {1, 6, 64, 4, 255, 0}, {1, 6, 64, 1, 0, 0}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			link := &motorLink{reports: make(chan transport.Report, 1), strength: 255, failGet: tc.failGet, failApply: tc.failApply}
			probe := temporary(proto.Motor, 4, nil, []byte{64, 0}, time.Millisecond, false)
			err := probe(context.Background(), &session{link, json.NewEncoder(io.Discard)})
			if (err != nil) != (tc.failGet || tc.failApply) {
				t.Fatalf("unexpected error: %v", err)
			}
			if link.strength != 255 {
				t.Fatalf("motor strength not restored: %d", link.strength)
			}
			if len(link.commands) != len(tc.wantCommands) {
				t.Fatalf("commands = %x; want %x", link.commands, tc.wantCommands)
			}
			for i, cmd := range link.commands {
				if !bytes.Equal(cmd, tc.wantCommands[i]) {
					t.Fatalf("command %d = %x; want %x", i, cmd, tc.wantCommands[i])
				}
			}
		})
	}
}
