package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/zored/d100h/proto"
	"github.com/zored/d100h/transport"
)

func probeMode(window time.Duration) action {
	return func(ctx context.Context, s *session) error {
		hid, err := transport.Open(false, -1)
		if err != nil {
			return fmt.Errorf("open passive HID listener: %w", err)
		}
		defer hid.Close()

		observeVolume := func(phase string) error {
			if err := s.out.Encode(record{Phase: phase + " / поверни крутилку на один щелчок"}); err != nil {
				return err
			}
			usage, err := waitConsumerUsage(ctx, hid.Reports(), window)
			if err != nil {
				return err
			}
			status := "no_hid_volume"
			switch usage {
			case 0xe9, 0xea:
				status = fmt.Sprintf("hid_volume_0x%04x", usage)
			case 0:
			default:
				status = fmt.Sprintf("other_hid_usage_0x%04x", usage)
			}
			return s.out.Encode(record{Phase: phase, Status: status})
		}

		if err := observeVolume("MODE-BASELINE"); err != nil {
			return err
		}
		if err := s.observeVendorMode(ctx, hid.Reports(), window); err != nil {
			return err
		}
		if err := s.out.Encode(record{Phase: "MODE-STOP / keep-alive выключен, пока не крути"}); err != nil {
			return err
		}
		settle := time.NewTimer(5 * time.Second)
		defer settle.Stop()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-settle.C:
				return observeVolume("MODE-RESTORED")
			case report, ok := <-hid.Reports():
				if !ok {
					return io.EOF
				}
				if report.Err != nil {
					return report.Err
				}
			}
		}
	}
}

func (s *session) observeVendorMode(ctx context.Context, hid <-chan transport.Report, window time.Duration) error {
	if _, err := s.exchange(ctx, proto.KeepAlive()); err != nil {
		return fmt.Errorf("verify GATT keep-alive: %w", err)
	}
	if err := s.out.Encode(record{Phase: "MODE-ACTIVE / поверни в обе стороны, затем держи крутилку нажатой 2 секунды и отпусти"}); err != nil {
		return err
	}
	timer := time.NewTimer(window)
	defer timer.Stop()
	ticker := time.NewTicker(1020 * time.Millisecond)
	defer ticker.Stop()

	var turns, volumeReports int
	var pressedAt time.Time
	hold := time.Duration(-1)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			holdStatus := "no_press_release_pair"
			if hold >= 0 {
				holdStatus = fmt.Sprintf("press_release_%.1f_ms", float64(hold)/float64(time.Millisecond))
			}
			if err := s.out.Encode(record{Phase: "KNOB-HOLD", Status: holdStatus}); err != nil {
				return err
			}
			return s.out.Encode(record{Phase: "MODE-ACTIVE", Status: fmt.Sprintf("gatt_turns=%d hid_volume=%d", turns, volumeReports)})
		case <-ticker.C:
			if err := s.send(proto.KeepAlive()); err != nil {
				return err
			}
		case report, ok := <-hid:
			if !ok {
				return io.EOF
			}
			if report.Err != nil {
				return report.Err
			}
			if usage := consumerUsage(report); usage == 0xe9 || usage == 0xea {
				volumeReports++
			}
		case report, ok := <-s.Reports():
			if !ok {
				return io.EOF
			}
			arrived := time.Now()
			if _, err := s.print(report); err != nil {
				return err
			}
			event, ok := proto.DecodeEvent(report.Data)
			if !ok {
				continue
			}
			switch {
			case event.Kind == "turn":
				turns++
			case event.Button == 8 && event.Kind == "press" && pressedAt.IsZero():
				pressedAt = arrived
			case event.Button == 8 && event.Kind == "release" && !pressedAt.IsZero() && hold < 0:
				hold = arrived.Sub(pressedAt)
			}
		}
	}
}
