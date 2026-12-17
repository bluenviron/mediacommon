package substructs

import (
	"encoding/binary"
	"fmt"
	"math/bits"
)

const smpte302mHeaderSize = 4

// SMPTE302MBlockSize is the number of audio frames in an AES3 block.
const SMPTE302MBlockSize = 192

func smpte302mSampleSize(bitDepth int) int {
	if bitDepth == 16 {
		return 2
	}
	return 3
}

// size of a pair of samples, each one followed by 4 bits (V, U, C, F).
func smpte302mPairSize(bitDepth int) int {
	return (bitDepth + 4) / 4
}

// SMPTE302MPacket is a SMPTE 302M packet.
// Specification: SMPTE ST 302
type SMPTE302MPacket struct {
	// 16, 20 or 24.
	BitDepth int

	// 2, 4, 6 or 8.
	ChannelCount int

	// Interleaved, big endian samples.
	// Samples with a bit depth of 20 are stored in 24 bits, left-aligned.
	Samples []byte

	// Position of the first audio frame inside the AES3 block. Used by Marshal only.
	BlockPos int
}

// Unmarshal decodes a SMPTE302MPacket.
func (p *SMPTE302MPacket) Unmarshal(buf []byte) error {
	if len(buf) < smpte302mHeaderSize {
		return fmt.Errorf("buffer is too short")
	}

	size := int(binary.BigEndian.Uint16(buf))
	p.ChannelCount = (int(buf[2]>>6) + 1) * 2
	p.BitDepth = 16 + int((buf[3]>>4)&0b11)*4

	if p.BitDepth > 24 {
		return fmt.Errorf("invalid bit depth")
	}

	buf = buf[smpte302mHeaderSize:]

	if len(buf) < size {
		return fmt.Errorf("buffer is too short")
	}
	buf = buf[:size]

	ps := smpte302mPairSize(p.BitDepth)

	if size == 0 || (size%(ps*p.ChannelCount/2)) != 0 {
		return fmt.Errorf("invalid size")
	}

	p.Samples = make([]byte, 0, size/ps*2*smpte302mSampleSize(p.BitDepth))

	for ; len(buf) > 0; buf = buf[ps:] {
		// samples are transmitted starting from the least significant bit.
		var r [7]byte
		for i := range ps {
			r[i] = bits.Reverse8(buf[i])
		}

		switch p.BitDepth {
		case 16:
			p.Samples = append(p.Samples,
				r[1], r[0],
				r[4]<<4|r[3]>>4, r[3]<<4|r[2]>>4)

		case 20:
			p.Samples = append(p.Samples,
				r[2]<<4|r[1]>>4, r[1]<<4|r[0]>>4, r[0]<<4,
				r[5]<<4|r[4]>>4, r[4]<<4|r[3]>>4, r[3]<<4)

		default:
			p.Samples = append(p.Samples,
				r[2], r[1], r[0],
				r[6]<<4|r[5]>>4, r[5]<<4|r[4]>>4, r[4]<<4|r[3]>>4)
		}
	}

	return nil
}

// FrameCount returns the number of audio frames (one sample for each channel).
func (p SMPTE302MPacket) FrameCount() int {
	return len(p.Samples) / (smpte302mSampleSize(p.BitDepth) * p.ChannelCount)
}

func (p SMPTE302MPacket) marshalSize() int {
	return len(p.Samples) / (smpte302mSampleSize(p.BitDepth) * 2) * smpte302mPairSize(p.BitDepth)
}

// Marshal encodes a SMPTE302MPacket.
func (p SMPTE302MPacket) Marshal() ([]byte, error) {
	if p.BitDepth != 16 && p.BitDepth != 20 && p.BitDepth != 24 {
		return nil, fmt.Errorf("invalid bit depth: %d", p.BitDepth)
	}

	if p.ChannelCount != 2 && p.ChannelCount != 4 && p.ChannelCount != 6 && p.ChannelCount != 8 {
		return nil, fmt.Errorf("invalid channel count: %d", p.ChannelCount)
	}

	ss := smpte302mSampleSize(p.BitDepth)

	if len(p.Samples) == 0 || (len(p.Samples)%(ss*p.ChannelCount)) != 0 {
		return nil, fmt.Errorf("invalid samples size")
	}

	size := p.marshalSize()
	if size > 0xFFFF {
		return nil, fmt.Errorf("packet is too big")
	}

	buf := make([]byte, smpte302mHeaderSize, smpte302mHeaderSize+size)
	binary.BigEndian.PutUint16(buf, uint16(size))
	buf[2] = byte(p.ChannelCount/2-1) << 6
	buf[3] = byte((p.BitDepth-16)/4) << 4

	s := p.Samples

	for frame := range p.FrameCount() {
		for range p.ChannelCount / 2 {
			// F bit of both samples, marks the beginning of a block.
			// Bytes are reversed, therefore it is the most significant of the 4 bits.
			var f byte
			if (p.BlockPos+frame)%SMPTE302MBlockSize == 0 {
				f = 0b1000
			}

			var r [7]byte

			switch p.BitDepth {
			case 16:
				r = [7]byte{s[1], s[0], s[3]<<4 | f, s[2]<<4 | s[3]>>4, f<<4 | s[2]>>4}

			case 20:
				r = [7]byte{
					s[1]<<4 | s[2]>>4, s[0]<<4 | s[1]>>4, f<<4 | s[0]>>4,
					s[4]<<4 | s[5]>>4, s[3]<<4 | s[4]>>4, f<<4 | s[3]>>4,
				}

			default:
				r = [7]byte{s[2], s[1], s[0], s[5]<<4 | f, s[4]<<4 | s[5]>>4, s[3]<<4 | s[4]>>4, f<<4 | s[3]>>4}
			}

			for i := range smpte302mPairSize(p.BitDepth) {
				buf = append(buf, bits.Reverse8(r[i]))
			}

			s = s[ss*2:]
		}
	}

	return buf, nil
}
