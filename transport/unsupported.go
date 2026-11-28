//go:build !windows && (!darwin || !cgo)

package transport

import "errors"

func Open(bool, int) (ITransport, error) {
	return nil, errors.New("dial transport requires macOS with cgo")
}

func InputMonitoring() string { return "unavailable" }
