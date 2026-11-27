package proto

import (
	"encoding/binary"
	"fmt"
)

const (
	HIDSize            = 64
	GATTSize           = 20
	gattPayload        = 16
	delta       uint32 = 0x9e3779b9
)

var key = [4]uint32{0xcaa5baca, 0xbc2a8a6d, 0xca5a9eba, 0x9bb88bca}

func mix(v, sum, left, right uint32) uint32 {
	return ((v << 4) + left) ^ (v + sum) ^ ((v >> 5) + right)
}

func EncryptBlock(block [8]byte) [8]byte {
	left := binary.LittleEndian.Uint32(block[:4])
	right := binary.LittleEndian.Uint32(block[4:])
	var sum uint32
	for range 32 {
		sum += delta
		left += mix(right, sum, key[0], key[1])
		right += mix(left, sum, key[2], key[3])
	}
	binary.LittleEndian.PutUint32(block[:4], left)
	binary.LittleEndian.PutUint32(block[4:], right)
	return block
}

func DecryptBlock(block [8]byte) [8]byte {
	left := binary.LittleEndian.Uint32(block[:4])
	right := binary.LittleEndian.Uint32(block[4:])
	sum := uint32(0xc6ef3720)
	for range 32 {
		right -= mix(left, sum, key[2], key[3])
		left -= mix(right, sum, key[0], key[1])
		sum -= delta
	}
	binary.LittleEndian.PutUint32(block[:4], left)
	binary.LittleEndian.PutUint32(block[4:], right)
	return block
}

func payloadSize(size int) (int, error) {
	switch size {
	case HIDSize:
		return HIDSize, nil
	case GATTSize:
		return gattPayload, nil
	default:
		return 0, fmt.Errorf("unsupported frame size %d", size)
	}
}

func Frame(plain []byte, size int) ([]byte, error) {
	payload, err := payloadSize(size)
	if err != nil {
		return nil, err
	}
	if len(plain) > payload {
		return nil, fmt.Errorf("plaintext length %d exceeds payload size %d", len(plain), payload)
	}
	frame := make([]byte, size)
	copy(frame, plain)
	for i := 0; i < payload; i += 8 {
		block := EncryptBlock([8]byte(frame[i : i+8]))
		copy(frame[i:], block[:])
	}
	return frame, nil
}

func DecodeFrame(frame []byte) ([]byte, error) {
	payload, err := payloadSize(len(frame))
	if err != nil {
		return nil, err
	}
	plain := make([]byte, payload)
	for i := 0; i < payload; i += 8 {
		block := DecryptBlock([8]byte(frame[i : i+8]))
		copy(plain[i:], block[:])
	}
	return plain, nil
}
