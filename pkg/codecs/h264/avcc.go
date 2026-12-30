package h264

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// ErrAVCCNoNALUs is returned by AVCCUnmarshal when no NALUs have been decoded.
var ErrAVCCNoNALUs = errors.New("AVCC unit doesn't contain any NALU")

// AVCC is an access unit that can be decoded/encoded from/to the Annex-B stream format.
// Specification: ISO 14496-15, section 5.3.4.2.1
type AVCC [][]byte

// Unmarshal decodes an access unit from the AVCC stream format.
func (a *AVCC) Unmarshal(buf []byte) error {
	bl := len(buf)
	pos := 0
	n := 0
	var auSize uint64

	for {
		if (bl - pos) < 4 {
			return fmt.Errorf("invalid length")
		}

		l := uint64(binary.BigEndian.Uint32(buf[pos:]))
		pos += 4

		if l != 0 {
			auSize += l
			if auSize > MaxAccessUnitSize {
				return fmt.Errorf("access unit size (%d) is too big, maximum is %d", auSize, MaxAccessUnitSize)
			}

			if l > uint64(bl-pos) {
				return fmt.Errorf("invalid length")
			}

			n++
			pos += int(l)
		}

		if (bl - pos) == 0 {
			break
		}
	}

	if n == 0 {
		return ErrAVCCNoNALUs
	}

	if n > MaxNALUsPerAccessUnit {
		return fmt.Errorf("NALU count (%d) exceeds maximum allowed (%d)",
			n, MaxNALUsPerAccessUnit)
	}

	*a = make([][]byte, n)
	pos = 0

	for i := 0; i < n; {
		l := int(binary.BigEndian.Uint32(buf[pos:]))
		pos += 4

		if l != 0 {
			(*a)[i] = buf[pos : pos+l]
			pos += l
			i++
		}
	}

	return nil
}

func (a AVCC) marshalSize() int {
	n := 0
	for _, nalu := range a {
		n += 4 + len(nalu)
	}
	return n
}

// Marshal encodes an access unit into the AVCC stream format.
func (a AVCC) Marshal() ([]byte, error) {
	buf := make([]byte, a.marshalSize())
	pos := 0

	for _, nalu := range a {
		binary.BigEndian.PutUint32(buf[pos:], uint32(len(nalu)))
		pos += 4

		pos += copy(buf[pos:], nalu)
	}

	return buf, nil
}
