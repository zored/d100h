package main

import (
	"context"
	"testing"
	"time"

	"github.com/zored/d100h/proto"
	"github.com/zored/d100h/transport"
)

func TestDialTUITracksWireEvents(t *testing.T) {
	model := &dialTUI{gain: 1}
	start := time.Unix(1, 0)
	deliver := func(offset time.Duration, fields ...byte) {
		t.Helper()
		frame, err := proto.Frame(fields, proto.GATTSize)
		if err != nil {
			t.Fatal(err)
		}
		model.Update(tuiReport{report: transport.Report{ID: 0xfd00, Data: frame}, at: start.Add(offset)})
	}

	deliver(0, 6, 1, 0x23, 0x10, 1)
	if !model.lastAck.Equal(start) {
		t.Fatalf("heartbeat was not recorded: %v", model.lastAck)
	}
	for _, turn := range []struct {
		offset   time.Duration
		code     byte
		gain     int
		steps    int
		position int
	}{
		{time.Second, 0x0a, 1, 1, 1},
		{1120 * time.Millisecond, 0x0a, 2, 2, 3},
		{1170 * time.Millisecond, 0x0a, 4, 3, 7},
		{1220 * time.Millisecond, 0x09, 1, 2, 6},
		{1500 * time.Millisecond, 0x09, 1, 1, 5},
	} {
		deliver(turn.offset, 0x8b, 0x10, turn.code, 1)
		if model.gain != turn.gain || model.steps != turn.steps || model.position != turn.position {
			t.Fatalf("at %s: gain=%d steps=%d position=%d; want %d %d %d",
				turn.offset, model.gain, model.steps, model.position, turn.gain, turn.steps, turn.position)
		}
	}

	deliver(2*time.Second, 0x8b, 0x10, 0x07, 1)
	deliver(2*time.Second+time.Millisecond, 0x8b, 0x10, 0x07, 0)
	if knob := model.buttons[7]; knob.pressed || knob.count != 1 {
		t.Fatalf("knob state after press/release: %+v", knob)
	}
}

func TestDialTUIKeepAliveDoesNotWriteSettings(t *testing.T) {
	link := &motorLink{frameSize: proto.GATTSize, reports: make(chan transport.Report, 1)}
	model := &dialTUI{ctx: context.Background(), session: &session{ITransport: link}}
	result := model.heartbeat(0)().(tuiHeartbeat)
	if result.err != nil {
		t.Fatal(result.err)
	}
	if len(link.commands) != 1 || string(link.commands[0][:5]) != string(proto.KeepAlive()) {
		t.Fatalf("commands = %x; want only keep-alive", link.commands)
	}
}
