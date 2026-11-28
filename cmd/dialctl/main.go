package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/zored/d100h/proto"
	"github.com/zored/d100h/transport"
)

const replyWindow = 1500 * time.Millisecond

var errNoReply = errors.New("no matching reply")

type settingReadbackMismatch struct {
	actual, expected []byte
}

func (e *settingReadbackMismatch) Error() string {
	return fmt.Sprintf("read back %x; expected %x", e.actual, e.expected)
}

type session struct {
	transport.ITransport
	out *json.Encoder
}

type record struct {
	Time      string       `json:"time,omitempty"`
	Command   string       `json:"command,omitempty"`
	Phase     string       `json:"phase,omitempty"`
	Status    string       `json:"status,omitempty"`
	ReportID  string       `json:"report_id,omitempty"`
	Raw       string       `json:"raw,omitempty"`
	Plaintext string       `json:"plaintext,omitempty"`
	Event     *proto.Event `json:"event,omitempty"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("dialctl", flag.ContinueOnError)
	gatt := flags.Bool("gatt", false, "use BLE GATT service 1971 instead of HID")
	usagePage := flags.String("usage-page", "", "match a HID usage page (hex, e.g. fffd)")
	duration := flags.Duration("duration", 0, "listen duration or time to observe a temporary setting")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "usage: dialctl [flags] tui | listen | send <hex> | buzz [time intensity] | buzz-series [time intensity] | haptic <0-255> | haptic-sweep | probe-mode | probe-settings [button-table|button-write|button-action|brightness] | info | battery | caps | led <mode> | standby | hooks <mode> | access")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() == 0 || *duration < 0 || *gatt && *usagePage != "" {
		flags.Usage()
		return errors.New("missing command or invalid flags")
	}
	command, params := flags.Arg(0), flags.Args()[1:]
	action, err := parse(command, params, *duration)
	if err != nil {
		return err
	}
	if command == "access" {
		fmt.Printf("Input Monitoring: %s\n", transport.InputMonitoring())
		return nil
	}
	if (command == "haptic-sweep" || command == "probe-settings" || command == "buzz-series" || command == "probe-mode" || command == "tui" || command == "battery") && !*gatt {
		return fmt.Errorf("%s requires -gatt", command)
	}
	page := -1
	if *usagePage != "" {
		parsed, err := strconv.ParseUint(strings.TrimPrefix(*usagePage, "0x"), 16, 16)
		if err != nil {
			return fmt.Errorf("invalid HID usage page: %w", err)
		}
		page = int(parsed)
	}
	link, err := transport.Open(*gatt, page)
	if err != nil {
		return err
	}
	defer link.Close()
	return action(ctx, &session{link, json.NewEncoder(os.Stdout)})
}

type action func(context.Context, *session) error

func parse(command string, args []string, duration time.Duration) (action, error) {
	single := func(plain []byte) action {
		return func(ctx context.Context, s *session) error { return s.query(ctx, plain) }
	}
	usage := func() (action, error) { return nil, fmt.Errorf("invalid arguments for %s; see dialctl -h", command) }

	switch command {
	case "access", "listen", "info", "battery", "caps", "standby", "haptic-sweep", "probe-mode", "tui":
		if len(args) != 0 {
			return usage()
		}
	case "send", "haptic", "led", "hooks":
		if len(args) != 1 {
			return usage()
		}
	case "buzz", "buzz-series":
		if len(args) != 0 && len(args) != 2 {
			return usage()
		}
	case "probe-settings":
		if len(args) > 1 {
			return usage()
		}
	default:
		return nil, fmt.Errorf("unknown command %q; see dialctl -h", command)
	}
	switch command {
	case "access":
		return nil, nil
	case "tui":
		return runDialTUI, nil
	case "listen":
		return func(ctx context.Context, s *session) error { return s.listen(ctx, duration, true) }, nil
	case "probe-mode":
		if duration == 0 {
			duration = 25 * time.Second
		}
		return probeMode(duration), nil
	case "haptic-sweep":
		if duration == 0 {
			duration = 2 * time.Minute
		}
		return func(ctx context.Context, s *session) error { return s.hapticSweep(ctx, duration, os.Stdout) }, nil
	case "probe-settings":
		if len(args) == 0 {
			return probeSettings, nil
		}
		switch args[0] {
		case "button-table":
			return probeButtonTable, nil
		case "button-write":
			return probeButtonWrite, nil
		case "button-action":
			if duration == 0 {
				duration = 25 * time.Second
			}
			return probeButtonAction(duration), nil
		case "brightness":
			if duration == 0 {
				duration = 25 * time.Second
			}
			return probeBrightness(duration), nil
		default:
			return usage()
		}
	case "info":
		return queries(proto.Firmware, proto.Hardware, proto.Battery, proto.Charging), nil
	case "battery":
		return readBattery, nil
	case "caps":
		return queries(proto.ButtonSupport, proto.LEDSupport, proto.MicSupport), nil
	case "send":
		plain, err := hex.DecodeString(strings.Join(strings.Fields(args[0]), ""))
		if err != nil {
			return nil, err
		}
		if err := proto.CheckRawCommand(plain); err != nil {
			return nil, err
		}
		return single(plain), nil
	case "buzz", "buzz-series":
		if command == "buzz-series" && len(args) == 0 {
			return buzzSeries(nil), nil
		}
		var pulse uint64 = 10
		var intensity uint64 = 255
		if len(args) == 2 {
			var err error
			pulse, err = strconv.ParseUint(args[0], 10, 32)
			if err != nil {
				return nil, err
			}
			intensity, err = strconv.ParseUint(args[1], 10, 8)
			if err != nil {
				return nil, err
			}
		}
		plain := proto.Buzz(uint32(pulse), byte(intensity))
		if command == "buzz-series" {
			return buzzSeries(plain), nil
		}
		return single(plain), nil
	case "standby":
		if duration == 0 {
			duration = 200 * time.Second
		}
		return temporary(proto.Standby, 0x02, nil, binary.LittleEndian.AppendUint32(nil, 0), duration, true), nil
	}

	value, err := strconv.ParseUint(args[0], 10, 8)
	if err != nil {
		return nil, err
	}
	if duration == 0 {
		duration = 10 * time.Second
	}
	switch command {
	case "haptic":
		return temporary(proto.Motor, 0x04, nil, proto.MotorStrength(uint16(value))[4:], duration, false), nil
	case "led":
		return temporary(proto.Indicator, 0x04, []byte{1, 0}, proto.IndicatorMode(byte(value))[6:], duration, false), nil
	default:
		return temporary(proto.Hooks, 0x04, nil, []byte{byte(value)}, duration, false), nil
	}
}

func queries(properties ...proto.Property) action {
	return func(ctx context.Context, s *session) error {
		for _, property := range properties {
			if err := s.query(ctx, property.Get()); err != nil {
				return err
			}
		}
		return nil
	}
}

func readBattery(ctx context.Context, s *session) error {
	probe := session{s.ITransport, json.NewEncoder(io.Discard)}
	payload, err := probe.exchange(ctx, proto.Battery.Get())
	if err != nil {
		return fmt.Errorf("read battery: %w", err)
	}
	if len(payload) < 3 || payload[2] > 100 {
		return fmt.Errorf("invalid battery payload %x", payload)
	}
	return s.out.Encode(struct {
		Percent int `json:"percent"`
	}{int(payload[2])})
}

func (s *session) send(plain []byte) error {
	frame, err := proto.Frame(plain, s.FrameSize())
	if err != nil {
		return err
	}
	return s.Send(frame)
}

func (s *session) print(report transport.Report) ([]byte, error) {
	if report.Err != nil {
		return nil, report.Err
	}
	entry := record{
		Time:     time.Now().Format(time.RFC3339Nano),
		ReportID: fmt.Sprintf("0x%02x", report.ID),
		Raw:      hex.EncodeToString(report.Data),
	}
	cipher := report.Data
	var plain []byte
	if s.FrameSize() == proto.GATTSize || report.ID == 0xfb || report.ID == 0xfc {
		if len(cipher) == proto.HIDSize+1 && cipher[0] == byte(report.ID) {
			cipher = cipher[1:]
		}
		if len(cipher) == s.FrameSize() {
			plain, _ = proto.DecodeFrame(cipher)
			entry.Plaintext = hex.EncodeToString(plain)
		}
		if event, ok := proto.DecodeEvent(cipher); ok {
			entry.Event = &event
		}
	}
	return plain, s.out.Encode(entry)
}

func (s *session) exchange(ctx context.Context, command []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.send(command); err != nil {
		return nil, err
	}
	header := [4]byte(command)
	header[3] |= 0x10
	timer := time.NewTimer(replyWindow)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			return nil, errNoReply
		case report, ok := <-s.Reports():
			if !ok {
				return nil, io.EOF
			}
			plain, err := s.print(report)
			if err != nil {
				return nil, err
			}
			if bytes.HasPrefix(plain, header[:]) {
				return plain[4:], nil
			}
		}
	}
}

func (s *session) query(ctx context.Context, command []byte) error {
	if err := s.out.Encode(record{Command: hex.EncodeToString(command), Phase: "send"}); err != nil {
		return err
	}
	_, err := s.exchange(ctx, command)
	if errors.Is(err, errNoReply) {
		return s.out.Encode(record{Command: hex.EncodeToString(command), Status: "no_reply"})
	}
	return err
}

func (s *session) listen(ctx context.Context, duration time.Duration, heartbeat bool) error {
	if duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, duration)
		defer cancel()
	}
	var ticks <-chan time.Time
	if heartbeat {
		if err := s.send(proto.KeepAlive()); err != nil {
			return err
		}
		ticker := time.NewTicker(1020 * time.Millisecond)
		defer ticker.Stop()
		ticks = ticker.C
	}
	if err := s.out.Encode(record{Status: "listening", Time: time.Now().Format(time.RFC3339Nano)}); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticks:
			if err := s.send(proto.KeepAlive()); err != nil {
				return err
			}
		case report, ok := <-s.Reports():
			if !ok {
				return io.EOF
			}
			if _, err := s.print(report); err != nil {
				return err
			}
		}
	}
}

func temporary(property proto.Property, kind byte, selector, value []byte, duration time.Duration, heartbeat bool) action {
	return func(ctx context.Context, s *session) error {
		return s.withSetting(ctx, property, kind, selector, len(value), func(_ []byte, set func([]byte) error) error {
			if err := set(value); err != nil {
				return err
			}
			return s.listen(ctx, duration, heartbeat)
		})
	}
}

func (s *session) withSetting(ctx context.Context, property proto.Property, kind byte, selector []byte, valueSize int, run func([]byte, func([]byte) error) error) (err error) {
	read := func(ctx context.Context) ([]byte, error) {
		reply, err := s.exchange(ctx, property.Get(selector...))
		if err != nil {
			return nil, err
		}
		size := len(selector) + valueSize
		if len(reply) < size || !bytes.HasPrefix(reply, selector) {
			return nil, fmt.Errorf("unexpected GET payload %x", reply)
		}
		return reply[len(selector):size], nil
	}
	write := func(ctx context.Context, data []byte) error {
		command := property.Command(kind, selector...)
		_, err := s.exchange(ctx, append(command, data...))
		if err != nil && !errors.Is(err, errNoReply) {
			return err
		}
		got, err := read(ctx)
		if err != nil {
			return err
		}
		if !bytes.Equal(got, data) {
			return &settingReadbackMismatch{actual: got, expected: data}
		}
		return nil
	}
	old, err := read(ctx)
	if err != nil {
		return fmt.Errorf("read original %x before SET: %w; nothing written", property, err)
	}
	restore := append(property.Command(kind, selector...), old...)
	if _, err := fmt.Fprintf(os.Stderr, "Original %x: %x; restore command %x\n", property, old, restore); err != nil {
		return fmt.Errorf("log original before SET: %w; nothing written", err)
	}
	current := old
	attempted := false
	defer func() {
		if !attempted {
			return
		}
		restoreCtx, cancel := context.WithTimeout(context.Background(), 2*replyWindow+time.Second)
		defer cancel()
		if bytes.Equal(current, old) {
			fmt.Fprintf(os.Stderr, "Restored and verified %x: %x\n", property, old)
			return
		}
		if restoreErr := write(restoreCtx, old); restoreErr != nil {
			err = errors.Join(err, fmt.Errorf("restore %x failed: %w", restore, restoreErr))
		} else {
			fmt.Fprintf(os.Stderr, "Restored and verified %x: %x\n", property, old)
		}
	}()
	set := func(value []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if bytes.Equal(current, value) {
			return nil
		}
		if _, err := fmt.Fprintf(os.Stderr, "Before SET %x: %x; requested %x\n", property, current, value); err != nil {
			return fmt.Errorf("log value before SET: %w; nothing written", err)
		}
		attempted = true
		current = nil
		if err := write(ctx, value); err != nil {
			return fmt.Errorf("apply %x: %w", property, err)
		}
		current = value
		return nil
	}
	return run(old, set)
}
