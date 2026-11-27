package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"time"

	"github.com/zored/d100h/proto"
	"github.com/zored/d100h/transport"
)

const muteUsage = 0xe2

func probeButtonAction(window time.Duration) action {
	return func(ctx context.Context, s *session) error {
		hid, err := transport.Open(false, -1)
		if err != nil {
			return fmt.Errorf("open passive HID listener: %w", err)
		}
		defer hid.Close()

		capture := func(phase string) (uint16, error) {
			if err := s.out.Encode(record{Phase: phase + " / нажми верхнюю левую кнопку один раз"}); err != nil {
				return 0, err
			}
			usage, err := waitConsumerUsage(ctx, hid.Reports(), window)
			if err != nil {
				return 0, err
			}
			if usage == 0 {
				return 0, s.out.Encode(record{Phase: phase, Status: "no_hid_action"})
			}
			return usage, s.out.Encode(record{Phase: phase, Status: fmt.Sprintf("consumer_usage_0x%04x", usage)})
		}

		var baseline, remapped uint16
		var changed bool
		err = s.withSetting(ctx, proto.ButtonFunction, 0x04, []byte{0, 1}, 4, func(original []byte, set func([]byte) error) error {
			if value := binary.LittleEndian.Uint32(original); value != 0x09 {
				return s.out.Encode(record{Phase: "BTN-BASELINE", Status: fmt.Sprintf("index_01_is_%02x_not_09_no_write", value)})
			}
			var err error
			baseline, err = capture("BTN-BASELINE")
			if err != nil || baseline == 0 {
				return err
			}
			if baseline == muteUsage {
				return s.out.Encode(record{Phase: "BTN-BASELINE", Status: "already_mute_no_write"})
			}
			if err := set(binary.LittleEndian.AppendUint32(nil, 0x0b)); err != nil {
				return err
			}
			changed = true
			remapped, err = capture("BTN-REMAPPED")
			return err
		})
		if err != nil || !changed {
			return err
		}
		restored, err := capture("BTN-RESTORED")
		if err != nil {
			return err
		}
		status := "inconclusive"
		switch {
		case remapped == muteUsage && restored == baseline:
			status = "action_changed_and_restored"
		case remapped == baseline && restored == baseline:
			status = "same_action_in_all_phases"
		}
		return s.out.Encode(record{Phase: "BTN-RESULT", Status: status})
	}
}

func waitConsumerUsage(ctx context.Context, reports <-chan transport.Report, window time.Duration) (uint16, error) {
	timer := time.NewTimer(window)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-timer.C:
			return 0, nil
		case report, ok := <-reports:
			if !ok {
				return 0, io.EOF
			}
			if report.Err != nil {
				return 0, report.Err
			}
			if usage := consumerUsage(report); usage != 0 {
				return usage, nil
			}
		}
	}
}

func consumerUsage(report transport.Report) uint16 {
	if report.ID != 0x02 {
		return 0
	}
	data := report.Data
	if len(data) == 3 && data[0] == 0x02 {
		data = data[1:]
	}
	if len(data) != 2 {
		return 0
	}
	return binary.LittleEndian.Uint16(data)
}
