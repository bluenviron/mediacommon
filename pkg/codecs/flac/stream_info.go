// Package flac contains utilities to work with the FLAC codec.
package flac

import (
	"encoding/binary"
	"fmt"
)

func bigEndianUint24(buf []byte) uint32 {
	_ = buf[2] // bounds check hint
	return uint32(buf[0])<<16 | uint32(buf[1])<<8 | uint32(buf[2])
}

func bigEndianPutUint24(buf []byte, v uint32) {
	_ = buf[2] // bounds check hint
	buf[0] = byte(v >> 16)
	buf[1] = byte(v >> 8)
	buf[2] = byte(v)
}

// StreamInfo is a STREAMINFO metadata block.
// Specification: RFC9639, section 8.2
type StreamInfo struct {
	MinBlockSize uint16

	MaxBlockSize uint16

	MinFrameSize uint32

	MaxFrameSize uint32

	// Contrarily to what the spec says, we do not allow SampleRate to be zero
	// since we're dealing with audio only.
	// >= 1 and <= 1048575.
	SampleRate uint32

	// >= 1 and <= 8.
	ChannelCount uint8

	// >= 4 and <= 32.
	BitDepth uint8

	TotalSamples uint64

	MD5 [16]byte
}

// Unmarshal decodes a StreamInfo for FLAC audio.
// It rejects a zero sample rate, which RFC 9639 permits only for non-audio data.
func (s *StreamInfo) Unmarshal(buf []byte) error {
	if len(buf) < 34 {
		return fmt.Errorf("not enough bytes")
	}

	sampleRate := bigEndianUint24(buf[10:]) >> 4
	if sampleRate == 0 {
		return fmt.Errorf("invalid sample rate: 0")
	}

	s.MinBlockSize = binary.BigEndian.Uint16(buf)
	s.MaxBlockSize = binary.BigEndian.Uint16(buf[2:])
	s.MinFrameSize = bigEndianUint24(buf[4:])
	s.MaxFrameSize = bigEndianUint24(buf[7:])
	s.SampleRate = sampleRate
	s.ChannelCount = (buf[12]>>1)&0x7 + 1

	s.BitDepth = uint8((binary.BigEndian.Uint16(buf[12:])>>4)&0x1F) + 1
	if s.BitDepth < 4 {
		return fmt.Errorf("invalid bit depth")
	}

	s.TotalSamples = uint64(buf[13]&0xF)<<32 | uint64(binary.BigEndian.Uint32(buf[14:]))
	copy(s.MD5[:], buf[18:34])

	return nil
}

func (s StreamInfo) marshalSize() int {
	return 34
}

func (s StreamInfo) marshalTo(buf []byte) (int, error) {
	if s.SampleRate < 1 || s.SampleRate >= 1<<20 {
		return 0, fmt.Errorf("invalid SampleRate: %d", s.SampleRate)
	}

	if s.ChannelCount < 1 || s.ChannelCount > 8 {
		return 0, fmt.Errorf("invalid ChannelCount: %d", s.ChannelCount)
	}

	if s.BitDepth < 4 || s.BitDepth > 32 {
		return 0, fmt.Errorf("invalid BitDepth: %d", s.BitDepth)
	}

	binary.BigEndian.PutUint16(buf, s.MinBlockSize)
	binary.BigEndian.PutUint16(buf[2:], s.MaxBlockSize)
	bigEndianPutUint24(buf[4:], s.MinFrameSize)
	bigEndianPutUint24(buf[7:], s.MaxFrameSize)
	binary.BigEndian.PutUint16(buf[10:], uint16(s.SampleRate>>4))
	buf[12] = byte(s.SampleRate&0xF)<<4 | (s.ChannelCount-1)<<1 | (s.BitDepth-1)>>4
	buf[13] = (s.BitDepth-1)&0xF<<4 | byte(s.TotalSamples>>32)&0xF
	binary.BigEndian.PutUint32(buf[14:], uint32(s.TotalSamples))
	copy(buf[18:34], s.MD5[:])

	return 34, nil
}

// Marshal encodes a StreamInfo.
func (s StreamInfo) Marshal() ([]byte, error) {
	buf := make([]byte, s.marshalSize())
	_, err := s.marshalTo(buf)
	if err != nil {
		return nil, err
	}
	return buf, nil
}
