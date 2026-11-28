package transport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"syscall"
	"time"

	"github.com/zored/d100h/proto"
	"tinygo.org/x/bluetooth"
)

var dialAddress = regexp.MustCompile(`(?im)^BTHLE\\DEV_([0-9a-f]{12})\\`)

type windowsGATT struct {
	device  bluetooth.Device
	write   func([]byte) (int, error)
	reports chan Report
	writeMu sync.Mutex
	mu      sync.Mutex
	closed  bool
}

var _ ITransport = (*windowsGATT)(nil)

func Open(gatt bool, _ int) (ITransport, error) {
	if !gatt {
		return nil, errors.New("Windows dial transport requires -gatt")
	}
	mac, err := pairedDial()
	if err != nil {
		return nil, err
	}
	adapter := bluetooth.DefaultAdapter
	if err := adapter.Enable(); err != nil {
		return nil, fmt.Errorf("enable Bluetooth: %w", err)
	}
	address := bluetooth.Address{MACAddress: bluetooth.MACAddress{MAC: mac}}
	device, err := adapter.Connect(address, bluetooth.ConnectionParams{})
	if err != nil {
		return nil, fmt.Errorf("connect to Ulanzi Dial: %w", err)
	}
	link, err := openWindowsGATT(device)
	if err != nil {
		return nil, errors.Join(err, device.Disconnect())
	}
	return link, nil
}

func pairedDial() (bluetooth.MAC, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		`$ErrorActionPreference = 'Stop'; Get-PnpDevice -PresentOnly -Class Bluetooth | Where-Object FriendlyName -eq 'Ulanzi Dial' | Select-Object -ExpandProperty InstanceId`)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := command.Output()
	if err != nil {
		return bluetooth.MAC{}, fmt.Errorf("list paired Bluetooth devices: %w", err)
	}
	matches := dialAddress.FindAllSubmatch(output, -1)
	switch len(matches) {
	case 0:
		return bluetooth.MAC{}, errors.New("no paired Ulanzi Dial found in Windows")
	case 1:
		return bluetooth.ParseMAC(string(matches[0][1]))
	default:
		return bluetooth.MAC{}, errors.New("multiple paired Ulanzi Dial devices found in Windows")
	}
}

func openWindowsGATT(device bluetooth.Device) (*windowsGATT, error) {
	serviceID := bluetooth.New16BitUUID(0x1971)
	writeID := bluetooth.New16BitUUID(0xfd01)
	notifyID := bluetooth.New16BitUUID(0xfd00)
	services, err := device.DiscoverServices([]bluetooth.UUID{serviceID})
	if err != nil {
		return nil, fmt.Errorf("discover GATT service 1971: %w", err)
	}
	if len(services) != 1 || services[0].UUID() != serviceID {
		return nil, errors.New("GATT service 1971 not found")
	}
	characteristics, err := services[0].DiscoverCharacteristics([]bluetooth.UUID{writeID, notifyID})
	if err != nil {
		return nil, fmt.Errorf("discover GATT FD01/FD00: %w", err)
	}
	link := &windowsGATT{device: device, reports: make(chan Report, 128)}
	var notify *bluetooth.DeviceCharacteristic
	const writeWithResponse = 0x08
	const writeWithoutResponse = 0x04
	for i := range characteristics {
		characteristic := &characteristics[i]
		switch characteristic.UUID() {
		case writeID:
			if characteristic.Properties()&writeWithResponse != 0 {
				link.write = characteristic.Write
			} else if characteristic.Properties()&writeWithoutResponse != 0 {
				link.write = characteristic.WriteWithoutResponse
			}
		case notifyID:
			notify = characteristic
		}
	}
	if link.write == nil || notify == nil {
		return nil, errors.New("GATT FD01/FD00: write or notify characteristic missing")
	}
	if err := notify.EnableNotifications(link.receive); err != nil {
		return nil, fmt.Errorf("subscribe to GATT FD00: %w", err)
	}
	return link, nil
}

func InputMonitoring() string { return "unavailable" }

func (t *windowsGATT) FrameSize() int         { return proto.GATTSize }
func (t *windowsGATT) Reports() <-chan Report { return t.reports }

func (t *windowsGATT) Send(frame []byte) error {
	if len(frame) != t.FrameSize() {
		return fmt.Errorf("frame length %d; want %d", len(frame), t.FrameSize())
	}
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return errors.New("transport closed")
	}
	t.mu.Unlock()
	n, err := t.write(frame)
	if err != nil {
		return fmt.Errorf("write GATT FD01: %w", err)
	}
	if n != len(frame) {
		return fmt.Errorf("write GATT FD01: wrote %d of %d bytes", n, len(frame))
	}
	return nil
}

func (t *windowsGATT) receive(data []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	select {
	case t.reports <- Report{Data: bytes.Clone(data)}:
	default:
		select {
		case <-t.reports:
		default:
		}
		t.reports <- Report{Err: errors.New("input report queue overflow")}
	}
}

func (t *windowsGATT) Close() {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	close(t.reports)
	t.mu.Unlock()
	if err := t.device.Disconnect(); err != nil {
		fmt.Fprintln(os.Stderr, "disconnect from Ulanzi Dial:", err)
	}
}
