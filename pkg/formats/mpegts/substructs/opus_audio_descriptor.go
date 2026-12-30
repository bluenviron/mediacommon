package substructs

import (
	"fmt"
	"math"

	"github.com/bluenviron/mediacommon/v2/pkg/bits"
)

func ceilLog2(n int) int {
	if n <= 1 {
		return 0
	}
	v := uint(n - 1)
	result := 0
	for v > 0 {
		v >>= 1
		result++
	}
	return result
}

// channelConfigTable maps channel_config_code to channel count.
// Values come directly from Table 4-3 of the specification.
var channelConfigTable = map[uint8]int{
	0x00: 2, // dual mono
	0x01: 1, // mono
	0x02: 2, // stereo
	0x03: 3, // 3ch surround
	0x04: 4, // quad
	0x05: 5, // 5ch
	0x06: 6, // 5.1
	0x07: 7, // 6.1
	0x08: 8, // 7.1
	// 0x09…0x7F: reserved
	0x80: 2, // dual mono, two uncoupled streams
	// 0x81: explicit configuration (parsed below)
	0x82: 2,
	0x83: 3,
	0x84: 4,
	0x85: 5,
	0x86: 6,
	0x87: 7,
	0x88: 8,
	// 0x89…0xFF: reserved
}

// OpusAudioDescriptor is the opus_audio_descriptor structure.
// Specification: ETSI TS Opus v0.1.3-draft, section 4.4.
type OpusAudioDescriptor struct {
	// either a predefined layout (including 0 for dual mono) or an explicit layout (0x81).
	ChannelConfigCode uint8

	// Only when ChannelConfigCode == 0x81. > 0 and <= 255.
	// Mapping family 0 allows at most 2 channels; mapping family 1 allows at most 8.
	ExplicitChannelCount int

	// Only when ChannelConfigCode == 0x81. Either 0, 1 and 255.
	MappingFamily int

	// Only when ChannelConfigCode == 0x81 and MappingFamily > 0. >= 1 and <= ExplicitChannelCount.
	StreamCount int

	// Only when ChannelConfigCode == 0x81 and MappingFamily > 0. >= 0 and <= StreamCount.
	CoupledStreamCount int

	// Only when ChannelConfigCode == 0x81 and MappingFamily > 0. len(ChannelMapping2) == ExplicitChannelCount
	ChannelMapping2 []uint16

	// Deprecated: use ChannelMapping2 instead.
	ChannelMapping []byte
}

// Unmarshal decodes an AudioDescriptor.
func (d *OpusAudioDescriptor) Unmarshal(buf []byte) error {
	if len(buf) < 1 {
		return fmt.Errorf("buffer is too short")
	}

	d.ChannelConfigCode = buf[0]
	d.ChannelMapping = nil
	d.ChannelMapping2 = nil

	if d.ChannelConfigCode == 0x81 {
		if len(buf) < 3 {
			return fmt.Errorf("buffer is too short")
		}

		d.ExplicitChannelCount = int(buf[1])
		if d.ExplicitChannelCount == 0 {
			return fmt.Errorf("channel_count must not be zero")
		}

		d.MappingFamily = int(buf[2])
		if d.MappingFamily >= 2 && d.MappingFamily <= 254 {
			return fmt.Errorf("reserved Opus mapping family: %d", d.MappingFamily)
		}

		buf = buf[3:]

		if d.MappingFamily == 0 {
			switch d.ExplicitChannelCount {
			case 1, 2:
			default:
				return fmt.Errorf("unsupported channel_count for mapping_family 0: %d", d.ExplicitChannelCount)
			}
			return nil
		}

		if d.MappingFamily == 1 && d.ExplicitChannelCount > 8 {
			return fmt.Errorf("unsupported channel_count for mapping_family 1: %d", d.ExplicitChannelCount)
		}

		pos := 0
		if d.ExplicitChannelCount == 1 {
			d.StreamCount = 1
		} else {
			tmp, err := bits.ReadBits(buf, &pos, ceilLog2(d.ExplicitChannelCount))
			if err != nil {
				return err
			}
			d.StreamCount = int(tmp) + 1

			if d.StreamCount > d.ExplicitChannelCount {
				return fmt.Errorf("stream_count exceeds channel_count")
			}
		}

		tmp, err := bits.ReadBits(buf, &pos, ceilLog2(d.StreamCount+1))
		if err != nil {
			return err
		}
		d.CoupledStreamCount = int(tmp)

		if d.CoupledStreamCount > d.StreamCount {
			return fmt.Errorf("coupled_stream_count exceeds stream_count")
		}

		codedChannels := d.StreamCount + d.CoupledStreamCount
		mappingBits := ceilLog2(codedChannels + 1)
		silence := (uint64(1) << mappingBits) - 1
		d.ChannelMapping2 = make([]uint16, d.ExplicitChannelCount)
		d.ChannelMapping = make([]byte, d.ExplicitChannelCount)

		for i := range d.ChannelMapping2 {
			var v uint64
			v, err = bits.ReadBits(buf, &pos, mappingBits)
			if err != nil {
				return err
			}

			if v >= uint64(codedChannels) && v != silence {
				return fmt.Errorf("invalid channel_mapping entry: %d", v)
			}

			d.ChannelMapping2[i] = uint16(v)
			d.ChannelMapping[i] = byte(v)
		}
	} else if _, ok := channelConfigTable[d.ChannelConfigCode]; !ok {
		return fmt.Errorf("unsupported channel_config_code: 0x%02X", d.ChannelConfigCode)
	}

	return nil
}

// Marshal encodes an AudioDescriptor.
func (d OpusAudioDescriptor) Marshal() ([]byte, error) {
	if d.ChannelConfigCode != 0x81 {
		if _, ok := channelConfigTable[d.ChannelConfigCode]; !ok {
			return nil, fmt.Errorf("unsupported Opus channel configuration code: 0x%02X", d.ChannelConfigCode)
		}
		return []byte{d.ChannelConfigCode}, nil
	}

	if d.ExplicitChannelCount < 1 || d.ExplicitChannelCount > math.MaxUint8 {
		return nil, fmt.Errorf("invalid Opus explicit channel count: %d", d.ExplicitChannelCount)
	}

	if d.MappingFamily < 0 || d.MappingFamily > math.MaxUint8 {
		return nil, fmt.Errorf("invalid Opus mapping family: %d", d.MappingFamily)
	}

	if d.MappingFamily >= 2 && d.MappingFamily <= 254 {
		return nil, fmt.Errorf("reserved Opus mapping family: %d", d.MappingFamily)
	}

	if d.MappingFamily == 0 {
		if d.ExplicitChannelCount > 2 {
			return nil, fmt.Errorf("invalid Opus channel count for mapping family 0: %d", d.ExplicitChannelCount)
		}

		return []byte{d.ChannelConfigCode, byte(d.ExplicitChannelCount), 0}, nil
	}

	if d.MappingFamily == 1 && d.ExplicitChannelCount > 8 {
		return nil, fmt.Errorf("invalid Opus channel count for mapping family 1: %d", d.ExplicitChannelCount)
	}

	if d.StreamCount < 1 || d.StreamCount > d.ExplicitChannelCount {
		return nil, fmt.Errorf("invalid Opus stream count: %d", d.StreamCount)
	}

	if d.CoupledStreamCount < 0 || d.CoupledStreamCount > d.StreamCount {
		return nil, fmt.Errorf("invalid Opus coupled stream count: %d", d.CoupledStreamCount)
	}

	mapping := d.ChannelMapping2
	if mapping == nil {
		mapping = make([]uint16, len(d.ChannelMapping))
		for i, v := range d.ChannelMapping {
			mapping[i] = uint16(v)
		}
	}

	if len(mapping) != d.ExplicitChannelCount {
		return nil, fmt.Errorf("invalid Opus channel mapping length: %d, expected %d",
			len(mapping), d.ExplicitChannelCount)
	}

	codedChannels := d.StreamCount + d.CoupledStreamCount
	bitsPerMapping := ceilLog2(codedChannels + 1)
	silence := (1 << bitsPerMapping) - 1

	for _, entry := range mapping {
		if int(entry) >= codedChannels && int(entry) != silence {
			return nil, fmt.Errorf("invalid Opus channel mapping entry: %d", entry)
		}
	}

	bitsForStreamCountMinus1 := ceilLog2(d.ExplicitChannelCount)
	bitsForCoupled := ceilLog2(d.StreamCount + 1)
	totalBits := bitsForStreamCountMinus1 + bitsForCoupled + d.ExplicitChannelCount*bitsPerMapping
	out := make([]byte, 3+(totalBits+7)/8)
	out[0] = d.ChannelConfigCode
	out[1] = byte(d.ExplicitChannelCount)
	out[2] = byte(d.MappingFamily)

	packed := out[3:]
	pos := 0

	if bitsForStreamCountMinus1 > 0 {
		bits.WriteBitsUnsafe(packed, &pos, uint64(d.StreamCount-1), bitsForStreamCountMinus1)
	}

	bits.WriteBitsUnsafe(packed, &pos, uint64(d.CoupledStreamCount), bitsForCoupled)

	for _, entry := range mapping {
		bits.WriteBitsUnsafe(packed, &pos, uint64(entry), bitsPerMapping)
	}

	return out, nil
}

// ChannelCount returns channel count.
func (d *OpusAudioDescriptor) ChannelCount() int {
	if d.ChannelConfigCode == 0x81 {
		return d.ExplicitChannelCount
	}

	if count, ok := channelConfigTable[d.ChannelConfigCode]; ok {
		return count
	}

	return 0
}
