package av1

import (
	"fmt"
)

// Bitstream is an AV1 bitstream.
// Specification: AV1 Bitstream & Decoding Process, section 5.2
type Bitstream [][]byte

// Unmarshal decodes a Bitstream.
func (bs *Bitstream) Unmarshal(buf []byte) error {
	for {
		var h OBUHeader
		err := h.Unmarshal(buf)
		if err != nil {
			return err
		}

		if !h.HasSize {
			return fmt.Errorf("OBU size not present")
		}

		var size LEB128
		n, err := size.Unmarshal(buf[1:])
		if err != nil {
			return err
		}

		payload := buf[1+n:]
		if uint64(size) > uint64(len(payload)) {
			return fmt.Errorf("not enough bytes")
		}

		payloadSize := int(size)
		obu := make([]byte, 1+payloadSize)
		obu[0] = buf[0] & 0b11111101
		copy(obu[1:], payload)

		buf = payload[payloadSize:]

		*bs = append(*bs, obu)

		if len(buf) == 0 {
			break
		}
	}

	return nil
}

func (bs Bitstream) marshalSize() (int, error) {
	n := 0

	for _, obu := range bs {
		n += len(obu)

		var h OBUHeader
		err := h.Unmarshal(obu)
		if err != nil {
			return 0, err
		}

		if !h.HasSize {
			size := len(obu) - 1
			n += LEB128(uint32(size)).MarshalSize()
		}
	}

	return n, nil
}

// Marshal encodes a Bitstream.
func (bs Bitstream) Marshal() ([]byte, error) {
	n, err := bs.marshalSize()
	if err != nil {
		return nil, err
	}

	buf := make([]byte, n)
	n = 0

	for _, obu := range bs {
		var h OBUHeader
		h.Unmarshal(obu) //nolint:errcheck

		if !h.HasSize {
			buf[n] = obu[0] | 0b00000010
			n++
			size := len(obu) - 1
			n += LEB128(uint32(size)).MarshalTo(buf[n:])
			n += copy(buf[n:], obu[1:])
		} else {
			n += copy(buf[n:], obu)
		}
	}

	return buf, nil
}
