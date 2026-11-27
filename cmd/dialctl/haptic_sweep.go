package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"time"

	"github.com/zored/d100h/proto"
)

func (s *session) hapticSweep(ctx context.Context, duration time.Duration, out io.Writer) error {
	return s.withSetting(ctx, proto.Motor, 0x04, nil, 2, func(original []byte, set func([]byte) error) error {
		if _, err := s.exchange(ctx, proto.KeepAlive()); err != nil {
			return fmt.Errorf("verify keep-alive: %w", err)
		}
		strength := binary.LittleEndian.Uint16(original)
		if _, err := fmt.Fprintf(out, "Исходная сила: %d. Крути по одному шагу.\n", strength); err != nil {
			return err
		}
		deadline := time.NewTimer(duration)
		defer deadline.Stop()
		keepAlive := time.NewTicker(1020 * time.Millisecond)
		defer keepAlive.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-deadline.C:
				return nil
			case <-keepAlive.C:
				if err := s.send(proto.KeepAlive()); err != nil {
					return err
				}
			case report, ok := <-s.Reports():
				if !ok {
					return io.EOF
				}
				if report.Err != nil {
					return report.Err
				}
				event, ok := proto.DecodeEvent(report.Data)
				if !ok {
					continue
				}
				if event.Kind == "press" && event.Button == 8 {
					return nil
				}
				if event.Kind != "turn" {
					continue
				}
				next := stepMotorStrength(strength, event.Direction)
				if next == strength {
					if _, err := fmt.Fprintf(out, "Граница: сила уже %d. Крути в другую сторону.\n", strength); err != nil {
						return err
					}
					continue
				}
				if err := set(binary.LittleEndian.AppendUint16(nil, next)); err != nil {
					return err
				}
				strength = next
				if _, err := fmt.Fprintf(out, "Проверка «Сила %d»: устройство подтвердило значение.\n", strength); err != nil {
					return err
				}
			}
		}
	})
}

func stepMotorStrength(current uint16, direction string) uint16 {
	next := current
	for _, level := range [...]uint16{0, 1, 64, 255} {
		if direction == "cw" && level > current {
			return level
		}
		if direction == "ccw" && level < current {
			next = level
		}
	}
	return next
}
