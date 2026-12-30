package opus

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

var magicSignature = []byte{'O', 'p', 'u', 's', 'H', 'e', 'a', 'd'}

// IDHeader is an Opus identification header.
// Specification: RFC7845, section 5.1
type IDHeader struct {
	ChannelCount         uint8
	PreSkip              uint16
	InputSampleRate      uint32
	OutputGain           uint16
	ChannelMappingFamily uint8
	ChannelMappingTable  []uint8

	// Deprecated: always 1, not used during marshaling.
	Version uint8
}

// Unmarshal decodes a IDHeader.
func (h *IDHeader) Unmarshal(buf []byte) error {
	if len(buf) < 19 {
		return fmt.Errorf("not enough bytes")
	}

	if !bytes.Equal(buf[:8], magicSignature) {
		return fmt.Errorf("magic signature not corresponds")
	}

	h.Version = buf[8]
	if h.Version != 1 {
		return fmt.Errorf("invalid version: %v", h.Version)
	}

	h.ChannelCount = buf[9]
	h.PreSkip = binary.BigEndian.Uint16(buf[10:])
	h.InputSampleRate = binary.BigEndian.Uint32(buf[12:])
	h.OutputGain = binary.BigEndian.Uint16(buf[16:])
	h.ChannelMappingFamily = buf[18]
	h.ChannelMappingTable = buf[19:]

	return nil
}

func (h IDHeader) marshalSize() int {
	return 19 + len(h.ChannelMappingTable)
}

func (h IDHeader) marshalTo(buf []byte) (int, error) {
	copy(buf[0:], magicSignature)
	buf[8] = 1
	buf[9] = h.ChannelCount
	binary.BigEndian.PutUint16(buf[10:], h.PreSkip)
	binary.BigEndian.PutUint32(buf[12:], h.InputSampleRate)
	binary.BigEndian.PutUint16(buf[16:], h.OutputGain)
	buf[18] = h.ChannelMappingFamily
	n := copy(buf[19:], h.ChannelMappingTable)
	return 19 + n, nil
}

// Marshal encodes a IDHeader.
func (h IDHeader) Marshal() ([]byte, error) {
	buf := make([]byte, h.marshalSize())

	_, err := h.marshalTo(buf)
	if err != nil {
		return nil, err
	}

	return buf, nil
}
