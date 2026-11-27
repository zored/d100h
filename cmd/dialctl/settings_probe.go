package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/zored/d100h/proto"
)

func probeSettings(ctx context.Context, s *session) error {
	checks := []struct {
		name    string
		command []byte
	}{
		{"LED-GET / Indicator", proto.Indicator.Get()},
		{"LED-GET / MiniLED", proto.MiniLED.Get()},
		{"LED-GET / Brightness", proto.Brightness.Get()},
		{"LED-GET / Effect", proto.LEDEffect.Get()},
		{"HOOKS / Hooks mode", proto.Hooks.Get()},
	}
	for _, keepAlive := range []bool{false, true} {
		mode := "без keep-alive"
		if keepAlive {
			mode = "с keep-alive"
		}
		for _, check := range checks {
			if keepAlive {
				if _, err := s.exchange(ctx, proto.KeepAlive()); err != nil {
					return fmt.Errorf("verify keep-alive before %s: %w", check.name, err)
				}
			}
			if err := s.out.Encode(record{Phase: check.name + " (" + mode + ")"}); err != nil {
				return err
			}
			if err := s.query(ctx, check.command); err != nil {
				return err
			}
		}
	}

	if err := s.out.Encode(record{Phase: "BT-GET / Таблица назначений; переключатель не нажимать"}); err != nil {
		return err
	}
	for _, index := range []byte{0, 1, 7, 8} {
		if err := s.query(ctx, proto.ButtonFunction.Get(0, index)); err != nil {
			return err
		}
	}
	return s.query(ctx, proto.ButtonFunctions.Get())
}

func probeButtonTable(ctx context.Context, s *session) error {
	for index := range 13 {
		if err := s.query(ctx, proto.ButtonFunction.Get(0, byte(index))); err != nil {
			return err
		}
	}
	return nil
}

func probeButtonWrite(ctx context.Context, s *session) error {
	return s.withSetting(ctx, proto.ButtonFunction, 0x04, []byte{0, 1}, 4, func(original []byte, set func([]byte) error) error {
		replacement := uint32(0x0b)
		if binary.LittleEndian.Uint32(original) == replacement {
			replacement = 0x09
		}
		if err := set(binary.LittleEndian.AppendUint32(nil, replacement)); err != nil {
			return err
		}
		return s.out.Encode(record{Phase: fmt.Sprintf("BTN-WRITE / индекс 01: подтверждено 0x%02x", replacement)})
	})
}

func probeBrightness(duration time.Duration) action {
	return func(ctx context.Context, s *session) error {
		var rejected *settingReadbackMismatch
		err := s.withSetting(ctx, proto.Brightness, 0x04, nil, 1, func(original []byte, set func([]byte) error) error {
			target := byte(1)
			if original[0] == target {
				target = 2
			}
			if err := set([]byte{target}); err != nil {
				if errors.As(err, &rejected) {
					return nil
				}
				return err
			}
			if err := s.out.Encode(record{Phase: fmt.Sprintf("LED-BRIGHT / яркость %d подтверждена, смотри на верхний LED", target)}); err != nil {
				return err
			}
			return s.listen(ctx, duration, false)
		})
		if err != nil {
			return err
		}
		if rejected != nil {
			return s.out.Encode(record{
				Phase:  fmt.Sprintf("LED-BRIGHT / запросили %d, прочитали %d; исходная яркость проверена", rejected.expected[0], rejected.actual[0]),
				Status: "not_applied",
			})
		}
		return nil
	}
}
