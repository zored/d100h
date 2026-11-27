package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/zored/d100h/proto"
)

func buzzSeries(pulse []byte) action {
	return func(ctx context.Context, s *session) error {
		for attempt := 1; attempt <= 3; attempt++ {
			if err := s.listen(ctx, 2*time.Second, true); err != nil {
				return err
			}
			if _, err := s.exchange(ctx, proto.KeepAlive()); err != nil {
				return fmt.Errorf("slot %d: verify keep-alive: %w", attempt, err)
			}
			if pulse == nil {
				continue
			}
			if err := s.out.Encode(record{Command: hex.EncodeToString(pulse), Phase: "send"}); err != nil {
				return err
			}
			reply, err := s.exchange(ctx, pulse)
			if err != nil {
				return fmt.Errorf("slot %d: vibration acknowledgement: %w", attempt, err)
			}
			if !bytes.HasPrefix(reply, pulse[4:]) {
				return fmt.Errorf("slot %d: unexpected vibration acknowledgement %x", attempt, reply)
			}
		}
		return s.listen(ctx, 2*time.Second, true)
	}
}
