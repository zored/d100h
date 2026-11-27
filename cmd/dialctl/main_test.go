package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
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
	rejectSet bool
	frameSize int
	afterSend func([]byte)
}

func (m *motorLink) FrameSize() int {
	if m.frameSize != 0 {
		return m.frameSize
	}
	return proto.HIDSize
}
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
	if plain[3] == 4 && !m.rejectSet {
		m.strength = plain[4]
		if m.failApply && m.strength == 64 {
			return errors.New("SET failed after device applied it")
		}
	}
	response := proto.Property(plain).Command(plain[3]|0x10, m.strength, 0)
	reportID := uint32(0xfb)
	if m.FrameSize() == proto.GATTSize {
		reportID = 0xfd00
	}
	if bytes.HasPrefix(plain, proto.KeepAlive()) {
		response = append([]byte(nil), plain[:5]...)
		response[3] |= 0x10
	}
	reply, err := proto.Frame(response, m.FrameSize())
	if err != nil {
		return err
	}
	m.reports <- transport.Report{ID: reportID, Data: reply}
	if m.afterSend != nil {
		m.afterSend(plain)
	}
	return nil
}

func TestBrightnessProbeReportsRejectedWriteAndVerifiesOriginal(t *testing.T) {
	link := &motorLink{reports: make(chan transport.Report, 1), rejectSet: true}
	var output bytes.Buffer
	if err := probeBrightness(time.Second)(context.Background(), &session{link, json.NewEncoder(&output)}); err != nil {
		t.Fatal(err)
	}
	want := [][]byte{
		{1, 6, 0x20, 1, 0, 0}, {1, 6, 0x20, 4, 1, 0}, {1, 6, 0x20, 1, 0, 0},
		{1, 6, 0x20, 4, 0, 0}, {1, 6, 0x20, 1, 0, 0},
	}
	if len(link.commands) != len(want) {
		t.Fatalf("commands = %x; want %x", link.commands, want)
	}
	for i, command := range link.commands {
		if !bytes.Equal(command, want[i]) {
			t.Fatalf("command %d = %x; want %x", i, command, want[i])
		}
	}
	if !strings.Contains(output.String(), `"status":"not_applied"`) {
		t.Fatalf("missing rejected status: %s", output.String())
	}
}

func TestHapticSweepMovesBothWaysAndRestores(t *testing.T) {
	link := &motorLink{reports: make(chan transport.Report, 2), strength: 255, frameSize: proto.GATTSize}
	var strength64Reads int
	link.afterSend = func(command []byte) {
		var code byte
		switch {
		case bytes.HasPrefix(command, proto.KeepAlive()):
			code = 0x09
		case bytes.HasPrefix(command, proto.Motor.Get()) && link.strength == 255 && strength64Reads == 1:
			code = 0x09
		case bytes.HasPrefix(command, proto.Motor.Get()) && link.strength == 64:
			strength64Reads++
			code = 0x0a
			if strength64Reads == 2 {
				code = 0x07
			}
		default:
			return
		}
		frame, err := proto.Frame([]byte{0x8b, 0x10, code, 1}, proto.GATTSize)
		if err != nil {
			t.Fatal(err)
		}
		link.reports <- transport.Report{ID: 0xfd00, Data: frame}
	}
	s := &session{link, json.NewEncoder(io.Discard)}
	var output bytes.Buffer
	if err := s.hapticSweep(context.Background(), time.Second, &output); err != nil {
		t.Fatal(err)
	}
	var strengths []byte
	for _, command := range link.commands {
		if bytes.HasPrefix(command, proto.Motor.Command(4)) {
			strengths = append(strengths, command[4])
		}
	}
	if !bytes.Equal(strengths, []byte{64, 255, 64, 255}) || link.strength != 255 {
		t.Fatalf("writes = %v, final strength = %d", strengths, link.strength)
	}
	if !strings.Contains(output.String(), "Проверка «Сила 64»") || !strings.Contains(output.String(), "Проверка «Сила 255»") {
		t.Fatalf("missing setting read-back in %q", output.String())
	}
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
