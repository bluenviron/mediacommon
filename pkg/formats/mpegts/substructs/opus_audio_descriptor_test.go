package substructs_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts/substructs"
)

var audioDescriptorCases = []struct {
	name         string
	enc          []byte
	desc         *substructs.OpusAudioDescriptor
	channelCount int
}{
	// pre-defined channel_config_codes (Table 4-3)
	{
		"dual mono (0x00)",
		[]byte{0x00},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 0x00,
		},
		2,
	},
	{
		"mono (0x01)",
		[]byte{0x01},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 1,
		},
		1,
	},
	{
		"stereo (0x02)",
		[]byte{0x02},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 2,
		},
		2,
	},
	{
		"3ch surround (0x03)",
		[]byte{0x03},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 3,
		},
		3,
	},
	{
		"quad (0x04)",
		[]byte{0x04},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 4,
		},
		4,
	},
	{
		"5ch (0x05)",
		[]byte{0x05},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 5,
		},
		5,
	},
	{
		"5.1 (0x06)",
		[]byte{0x06},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 6,
		},
		6,
	},
	{
		"6.1 (0x07)",
		[]byte{0x07},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 7,
		},
		7,
	},
	{
		"7.1 (0x08)",
		[]byte{0x08},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 8,
		},
		8,
	},
	{
		"dual mono alias (0x80)",
		[]byte{0x80},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 0x80,
		},
		2,
	},
	{
		"0x82 - 2ch",
		[]byte{0x82},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 0x82,
		},
		2,
	},
	{
		"0x83 - 3ch",
		[]byte{0x83},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 0x83,
		},
		3,
	},
	{
		"0x84 - 4ch",
		[]byte{0x84},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 0x84,
		},
		4,
	},
	{
		"0x85 - 5ch",
		[]byte{0x85},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 0x85,
		},
		5,
	},
	{
		"0x86 - 6ch",
		[]byte{0x86},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 0x86,
		},
		6,
	},
	{
		"0x87 - 7ch",
		[]byte{0x87},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 0x87,
		},
		7,
	},
	{
		"0x88 - 8ch",
		[]byte{0x88},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode: 0x88,
		},
		8,
	},
	//  explicit configuration (channel_config_code == 0x81)
	{
		// mapping_family=0, mono: no bit-packed fields.
		"explicit mono mapping_family 0",
		[]byte{0x81, 0x01, 0x00},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode:    0x81,
			ExplicitChannelCount: 1,
		},
		1,
	},
	{
		// mapping_family=0, stereo: no bit-packed fields.
		"explicit stereo mapping_family 0",
		[]byte{0x81, 0x02, 0x00},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode:    0x81,
			ExplicitChannelCount: 2,
		},
		2,
	},
	{
		// mapping_family=1, 1ch:
		//   bitsForStreamCountMinus1 = ceil(log2(1)) = 0 → stream_count=1
		//   bitsForCoupled           = ceil(log2(2)) = 1 → coupled=0  (bit: 0)
		//   bitsPerMapping           = ceil(log2(2)) = 1 → mapping[0]=0 (bit: 0)
		//   total: 2 bits → padded to 1 byte → 0x00
		"explicit 1ch mapping_family 1",
		[]byte{0x81, 0x01, 0x01, 0x00},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode:    0x81,
			ExplicitChannelCount: 1,
			MappingFamily:        1,
			StreamCount:          1,
			CoupledStreamCount:   0,
			ChannelMapping:       []byte{0}, //nolint:staticcheck
			ChannelMapping2:      []uint16{0},
		},
		1,
	},
	{
		"explicit mono with silence",
		[]byte{0x81, 0x01, 0xFF, 0x40},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode:    0x81,
			ExplicitChannelCount: 1,
			MappingFamily:        255,
			StreamCount:          1,
			ChannelMapping:       []byte{1}, //nolint:staticcheck
			ChannelMapping2:      []uint16{1},
		},
		1,
	},
	{
		// mapping_family=1, 6ch, 5.1 layout: stream_count=4, coupled=2, mapping={0,4,1,2,3,5}
		//   bitsForStreamCountMinus1 = ceil(log2(6)) = 3 → encode 3 → 011
		//   bitsForCoupled           = ceil(log2(5)) = 3 → encode 2 → 010
		//   bitsPerMapping           = ceil(log2(7)) = 3
		//   mapping bytes: 011 010 | 000 100 0 | 01 010 01 | 1 101 000(pad)
		//   → 0x68, 0x42, 0x9D
		"explicit 5.1 mapping_family 1",
		[]byte{0x81, 0x06, 0x01, 0x68, 0x42, 0x9D},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode:    0x81,
			ExplicitChannelCount: 6,
			MappingFamily:        1,
			StreamCount:          4,
			CoupledStreamCount:   2,
			ChannelMapping:       []byte{0, 4, 1, 2, 3, 5}, //nolint:staticcheck
			ChannelMapping2:      []uint16{0, 4, 1, 2, 3, 5},
		},
		6,
	},
	{
		"explicit 7.1 mapping_family 1",
		[]byte{0x81, 0x08, 0x01, 0x8C, 0x18, 0x48, 0xD1, 0x5C},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode:    0x81,
			ExplicitChannelCount: 8,
			MappingFamily:        1,
			StreamCount:          5,
			CoupledStreamCount:   3,
			ChannelMapping:       []byte{0, 6, 1, 2, 3, 4, 5, 7}, //nolint:staticcheck
			ChannelMapping2:      []uint16{0, 6, 1, 2, 3, 4, 5, 7},
		},
		8,
	},
	{
		"explicit 9ch mapping_family 255",
		[]byte{0x81, 0x09, 0xFF, 0x00, 0x00},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode:    0x81,
			ExplicitChannelCount: 9,
			MappingFamily:        255,
			StreamCount:          1,
			ChannelMapping:       make([]byte, 9), //nolint:staticcheck
			ChannelMapping2:      make([]uint16, 9),
		},
		9,
	},
	{
		// Two streams and no coupling: each mapping uses two bits, and 3 signals silence.
		"explicit mapping with silence",
		[]byte{0x81, 0x02, 0xFF, 0x86},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode:    0x81,
			ExplicitChannelCount: 2,
			MappingFamily:        255,
			StreamCount:          2,
			ChannelMapping:       []byte{0, 3}, //nolint:staticcheck
			ChannelMapping2:      []uint16{0, 3},
		},
		2,
	},
	{
		// mapping_family=255, 3ch application-defined: stream_count=3, coupled=0, mapping={0,1,2}
		//   bitsForStreamCountMinus1 = ceil(log2(3)) = 2 → encode 2 → 10
		//   bitsForCoupled           = ceil(log2(4)) = 2 → encode 0 → 00
		//   bitsPerMapping           = ceil(log2(4)) = 2
		//   mapping: 00 01 10 → packed: 1000 0110 (pad 6 bits) → 0x81 0x80
		"explicit 3ch mapping_family 255",
		[]byte{0x81, 0x03, 0xFF, 0x81, 0x80},
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode:    0x81,
			ExplicitChannelCount: 3,
			MappingFamily:        255,
			StreamCount:          3,
			CoupledStreamCount:   0,
			ChannelMapping:       []byte{0, 1, 2}, //nolint:staticcheck
			ChannelMapping2:      []uint16{0, 1, 2},
		},
		3,
	},
	{
		// 129 fully coupled streams give 258 coded channels. The first two
		// nine-bit entries are channel 256 and silence (511); the rest are zero.
		"explicit nine-bit channel mapping",
		append([]byte{0x81, 0x81, 0xFF, 0x80, 0x81, 0x80, 0x7F, 0xC0}, make([]byte, 143)...),
		&substructs.OpusAudioDescriptor{
			ChannelConfigCode:    0x81,
			ExplicitChannelCount: 129,
			MappingFamily:        255,
			StreamCount:          129,
			CoupledStreamCount:   129,
			ChannelMapping2:      append([]uint16{256, 511}, make([]uint16, 127)...),
			ChannelMapping:       append([]byte{0x00, 0xFF}, make([]byte, 127)...), //nolint:staticcheck
		},
		129,
	},
}

func TestOpusAudioDescriptorUnmarshal(t *testing.T) {
	for _, ca := range audioDescriptorCases {
		t.Run(ca.name, func(t *testing.T) {
			desc := &substructs.OpusAudioDescriptor{}
			err := desc.Unmarshal(ca.enc)
			require.NoError(t, err)
			require.Equal(t, ca.desc, desc)
			require.Equal(t, ca.channelCount, desc.ChannelCount())
		})
	}
}

func TestOpusAudioDescriptorMarshal(t *testing.T) {
	for _, ca := range audioDescriptorCases {
		t.Run(ca.name, func(t *testing.T) {
			enc, err := ca.desc.Marshal()
			require.NoError(t, err)
			require.Equal(t, ca.enc, enc)
		})
	}
}

func TestOpusAudioDescriptorMarshalChannelMappingFallback(t *testing.T) {
	desc := substructs.OpusAudioDescriptor{
		ChannelConfigCode:    0x81,
		ExplicitChannelCount: 1,
		MappingFamily:        255,
		StreamCount:          1,
		ChannelMapping:       []byte{0}, //nolint:staticcheck
	}

	enc, err := desc.Marshal()
	require.NoError(t, err)
	require.Equal(t, []byte{0x81, 0x01, 0xFF, 0x00}, enc)

	desc.ChannelMapping2 = []uint16{1}
	enc, err = desc.Marshal()
	require.NoError(t, err)
	require.Equal(t, []byte{0x81, 0x01, 0xFF, 0x40}, enc)

	desc.ChannelMapping2 = []uint16{}
	_, err = desc.Marshal()
	require.EqualError(t, err, "invalid Opus channel mapping length: 0, expected 1")
}

func TestOpusAudioDescriptorMarshalErrors(t *testing.T) {
	for _, ca := range []struct {
		name string
		desc substructs.OpusAudioDescriptor
		err  string
	}{
		{
			"too many channels for mapping family 1",
			substructs.OpusAudioDescriptor{
				ChannelConfigCode:    0x81,
				ExplicitChannelCount: 9,
				MappingFamily:        1,
				StreamCount:          1,
				ChannelMapping2:      make([]uint16, 9),
			},
			"invalid Opus channel count for mapping family 1: 9",
		},
		{
			"short channel mapping",
			substructs.OpusAudioDescriptor{
				ChannelConfigCode:    0x81,
				ExplicitChannelCount: 2,
				MappingFamily:        1,
				StreamCount:          2,
				ChannelMapping2:      []uint16{0},
			},
			"invalid Opus channel mapping length: 1, expected 2",
		},
		{
			"reserved mapping family 2",
			substructs.OpusAudioDescriptor{
				ChannelConfigCode:    0x81,
				ExplicitChannelCount: 1,
				MappingFamily:        2,
				StreamCount:          1,
				ChannelMapping2:      []uint16{0},
			},
			"reserved Opus mapping family: 2",
		},
		{
			"reserved mapping family 254",
			substructs.OpusAudioDescriptor{
				ChannelConfigCode:    0x81,
				ExplicitChannelCount: 1,
				MappingFamily:        254,
				StreamCount:          1,
				ChannelMapping2:      []uint16{0},
			},
			"reserved Opus mapping family: 254",
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			enc, err := ca.desc.Marshal()
			require.EqualError(t, err, ca.err)
			require.Nil(t, enc)
		})
	}
}

func TestOpusAudioDescriptorUnmarshalErrors(t *testing.T) {
	for _, ca := range []struct {
		name string
		enc  []byte
		err  string
	}{
		{
			"too many channels for mapping family 1",
			[]byte{0x81, 0x09, 0x01, 0x00, 0x00},
			"unsupported channel_count for mapping_family 1: 9",
		},
		{
			"too many streams for the output channel count",
			[]byte{0x81, 0x03, 0xFF, 0xC0, 0x00},
			"stream_count exceeds channel_count",
		},
		{
			"too many coupled streams for the stream count",
			[]byte{0x81, 0x02, 0xFF, 0xE0, 0x00},
			"coupled_stream_count exceeds stream_count",
		},
		{
			"mapping index is neither a coded channel nor silence",
			[]byte{0x81, 0x02, 0xFF, 0x84},
			"invalid channel_mapping entry: 2",
		},
		{
			"reserved mapping family 2",
			[]byte{0x81, 0x01, 0x02, 0x00},
			"reserved Opus mapping family: 2",
		},
		{
			"reserved mapping family 254",
			[]byte{0x81, 0x01, 0xFE, 0x00},
			"reserved Opus mapping family: 254",
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			var desc substructs.OpusAudioDescriptor
			require.EqualError(t, desc.Unmarshal(ca.enc), ca.err)
		})
	}
}

func FuzzOpusAudioDescriptorUnmarshal(f *testing.F) {
	for _, ca := range audioDescriptorCases {
		f.Add(ca.enc)
	}

	f.Fuzz(func(t *testing.T, b []byte) {
		var h substructs.OpusAudioDescriptor
		err := h.Unmarshal(b)
		if err != nil {
			return
		}

		_, err = h.Marshal()
		require.NoError(t, err)
	})
}
