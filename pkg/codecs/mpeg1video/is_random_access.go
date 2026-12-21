package mpeg1video

import (
	"bytes"
)

const (
	groupStartCode = 0xB8
)

// IsRandomAccess checks whether a frame can be decoded without previous frames,
// that is, whether it begins a sequence or a group of pictures.
func IsRandomAccess(frame []byte) bool {
	return bytes.Contains(frame, []byte{0, 0, 1, groupStartCode}) ||
		bytes.Contains(frame, []byte{0, 0, 1, sequenceStartCode})
}
