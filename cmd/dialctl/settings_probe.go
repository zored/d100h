package main

import (
	"context"
	"fmt"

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
