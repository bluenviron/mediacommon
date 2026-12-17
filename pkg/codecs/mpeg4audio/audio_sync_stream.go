package mpeg4audio

import (
	"encoding/binary"
	"fmt"
)

const audioSyncWord = 0x2B7

// AudioSyncStream is an AudioSyncStream.
// Specification: ISO 14496-3, Table 1.36
type AudioSyncStream struct {
	// guaranteed to contain at least 1 byte.
	AudioMuxElements [][]byte
}

// Unmarshal decodes an AudioSyncStream.
func (s *AudioSyncStream) Unmarshal(buf []byte) error {
	for {
		if len(buf) < 3 {
			return fmt.Errorf("buffer is too short")
		}

		syncWord := binary.BigEndian.Uint16(buf) >> 5
		if syncWord != audioSyncWord {
			return fmt.Errorf("invalid syncword")
		}

		le := binary.BigEndian.Uint16(buf[1:]) & 0x1FFF

		if le == 0 {
			return fmt.Errorf("empty frames are not supported")
		}

		if len(buf) < (3 + int(le)) {
			return fmt.Errorf("buffer is too short")
		}

		raw := buf[3 : 3+le]
		buf = buf[3+le:]

		s.AudioMuxElements = append(s.AudioMuxElements, raw)

		if len(buf) == 0 {
			return nil
		}
	}
}

func (s AudioSyncStream) marshalSize() int {
	n := 3 * len(s.AudioMuxElements)
	for _, el := range s.AudioMuxElements {
		n += len(el)
	}
	return n
}

// Marshal encodes an AudioSyncStream.
func (s AudioSyncStream) Marshal() ([]byte, error) {
	buf := make([]byte, s.marshalSize())
	n := 0

	for _, el := range s.AudioMuxElements {
		buf[n] = audioSyncWord >> 3
		binary.BigEndian.PutUint16(buf[n+1:], (audioSyncWord&0x7)<<13|uint16(len(el)))
		n += 3

		n += copy(buf[n:], el)
	}

	return buf, nil
}
