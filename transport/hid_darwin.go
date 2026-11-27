//go:build darwin && cgo

package transport

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation -framework CoreBluetooth -framework Foundation
#include "hid_darwin.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime"
	"runtime/cgo"
	"sync"
	"time"
	"unsafe"

	"github.com/zored/d100h/proto"
)

type nativeTransport struct {
	size    int
	reports chan Report
	send    chan sendRequest
	stop    chan struct{}
	done    chan struct{}
	close   sync.Once
}

type sendRequest struct {
	frame  []byte
	result chan error
}

var _ ITransport = (*nativeTransport)(nil)

func Open(gatt bool, usagePage int) (ITransport, error) {
	t := &nativeTransport{
		size:    proto.HIDSize,
		reports: make(chan Report, 128),
		send:    make(chan sendRequest),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	if gatt {
		t.size = proto.GATTSize
	}
	ready := make(chan error, 1)
	go t.run(gatt, usagePage, ready)
	if err := <-ready; err != nil {
		<-t.done
		return nil, err
	}
	return t, nil
}

func InputMonitoring() string {
	switch C.dial_hid_access() {
	case 0:
		return "granted"
	case 1:
		return "denied"
	default:
		return "unknown"
	}
}

func (t *nativeTransport) run(gatt bool, usagePage int, ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)
	defer close(t.reports)
	handle := cgo.NewHandle(t)
	defer handle.Delete()
	var msg [512]C.char
	var hid *C.DialHID
	var ble unsafe.Pointer
	if gatt {
		ble = C.dial_gatt_open(C.uintptr_t(handle), &msg[0], C.size_t(len(msg)))
	} else {
		hid = C.dial_hid_open(C.int(usagePage), C.uintptr_t(handle), &msg[0], C.size_t(len(msg)))
	}
	if hid == nil && ble == nil {
		ready <- errors.New(C.GoString(&msg[0]))
		return
	}
	var poll <-chan time.Time
	if hid != nil {
		defer C.dial_hid_close(hid)
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		poll = ticker.C
	} else {
		defer C.dial_gatt_close(ble)
	}
	ready <- nil
	for {
		select {
		case <-t.stop:
			return
		case <-poll:
			C.dial_hid_poll()
		case req := <-t.send:
			var err error
			frame := (*C.uchar)(unsafe.Pointer(&req.frame[0]))
			if hid != nil {
				if result := C.dial_hid_send(hid, frame); result != 0 {
					err = fmt.Errorf("HID output 0xFB: 0x%08x", uint32(result))
				}
			} else if C.dial_gatt_send(ble, frame, &msg[0], C.size_t(len(msg))) != 0 {
				err = errors.New(C.GoString(&msg[0]))
			}
			req.result <- err
		}
	}
}

func (t *nativeTransport) FrameSize() int         { return t.size }
func (t *nativeTransport) Reports() <-chan Report { return t.reports }

func (t *nativeTransport) Send(frame []byte) error {
	if len(frame) != t.size {
		return fmt.Errorf("frame length %d; want %d", len(frame), t.size)
	}
	req := sendRequest{frame: frame, result: make(chan error, 1)}
	select {
	case t.send <- req:
		return <-req.result
	case <-t.stop:
		return errors.New("transport closed")
	}
}

func (t *nativeTransport) Close() {
	t.close.Do(func() { close(t.stop) })
	<-t.done
}

func deliver(handle C.uintptr_t, report Report) {
	t := cgo.Handle(handle).Value().(*nativeTransport)
	select {
	case t.reports <- report:
	default:
		select {
		case <-t.reports:
		default:
		}
		t.reports <- Report{Err: errors.New("input report queue overflow")}
	}
}

//export dialReport
func dialReport(handle C.uintptr_t, id C.uint32_t, data unsafe.Pointer, size C.int) {
	deliver(handle, Report{ID: uint32(id), Data: C.GoBytes(data, size)})
}

//export dialError
func dialError(handle C.uintptr_t, message *C.char) {
	deliver(handle, Report{Err: errors.New(C.GoString(message))})
}
