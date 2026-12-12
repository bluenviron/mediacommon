package substructs_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts/substructs"
)

var cases = []struct {
	name string
	enc  []byte
	dec  substructs.SMPTE302MPacket
}{
	{
		"16 bits, 2 channels",
		[]byte{
			0x00, 0x0a, 0x00, 0x00, 0x60, 0x84, 0x02, 0x10,
			0xf0, 0x46, 0xee, 0x0c, 0xf0, 0xf0,
		},
		substructs.SMPTE302MPacket{
			BitDepth:     16,
			ChannelCount: 2,
			Samples: []byte{
				0x21, 0x06, 0xf0, 0x84, 0x77, 0x62, 0xf0, 0xf3,
			},
		},
	},
	{
		"24 bits, 2 channels",
		[]byte{
			0x00, 0x0e, 0x00, 0x20, 0xbb, 0xdf, 0xb1, 0x02,
			0x6f, 0x70, 0xd0, 0xc7, 0x2c, 0x92, 0x0e, 0x4c,
			0x74, 0xb0,
		},
		substructs.SMPTE302MPacket{
			BitDepth:     24,
			ChannelCount: 2,
			Samples: []byte{
				0x8d, 0xfb, 0xdd, 0xb0, 0xef, 0x64, 0x49, 0x34,
				0xe3, 0xd2, 0xe3, 0x27,
			},
		},
	},
	{
		"24 bits, 4 channels",
		[]byte{
			0x00, 0x1c, 0x40, 0x20, 0xf0, 0x4c, 0xfd, 0x0a,
			0x90, 0xc9, 0x20, 0x5f, 0xa7, 0x69, 0x05, 0x8e,
			0x9f, 0x10, 0x4e, 0xb1, 0xdb, 0x0c, 0xf5, 0xef,
			0x20, 0xe0, 0x04, 0x7d, 0x00, 0x99, 0xb5, 0xf0,
		},
		substructs.SMPTE302MPacket{
			BitDepth:     24,
			ChannelCount: 4,
			Samples: []byte{
				0xbf, 0x32, 0x0f, 0x49, 0x30, 0x95, 0x96, 0xe5,
				0xfa, 0x8f, 0x97, 0x1a, 0xdb, 0x8d, 0x72, 0x4f,
				0x7a, 0xf3, 0xbe, 0x20, 0x07, 0xfa, 0xd9, 0x90,
			},
		},
	},
	{
		"20 bits, 2 channels",
		[]byte{
			0x00, 0x0c, 0x00, 0x10, 0xca, 0xa5, 0x70, 0x8d,
			0xc3, 0x20, 0x6e, 0x20, 0xd0, 0x3b, 0xbd, 0x90,
		},
		substructs.SMPTE302MPacket{
			BitDepth:     20,
			ChannelCount: 2,
			Samples: []byte{
				0xea, 0x55, 0x30, 0x4c, 0x3b, 0x10, 0xb0, 0x47,
				0x60, 0x9b, 0xdd, 0xc0,
			},
		},
	},
}

func TestPacketUnmarshal(t *testing.T) {
	for _, ca := range cases {
		t.Run(ca.name, func(t *testing.T) {
			var p substructs.SMPTE302MPacket
			err := p.Unmarshal(ca.enc)
			require.NoError(t, err)
			require.Equal(t, ca.dec, p)
		})
	}
}

func TestPacketMarshal(t *testing.T) {
	for _, ca := range cases {
		t.Run(ca.name, func(t *testing.T) {
			p := ca.dec
			p.BlockPos = 1
			buf, err := p.Marshal()
			require.NoError(t, err)
			require.Equal(t, ca.enc, buf)
		})
	}
}

func TestPacketMarshalBlockStart(t *testing.T) {
	for _, bitDepth := range []int{16, 20, 24} {
		size := 3
		if bitDepth == 16 {
			size = 2
		}

		p := substructs.SMPTE302MPacket{BitDepth: bitDepth, ChannelCount: 2, Samples: make([]byte, size*2*193)}

		buf, err := p.Marshal()
		require.NoError(t, err)

		// F bit is the last bit of both samples, in the first audio frame of every block.
		pair := (bitDepth + 4) / 4
		for i := range 193 {
			for sample := range 2 {
				pos := (sample+1)*(bitDepth+4) - 1
				bit := (buf[4+i*pair+pos/8] >> (7 - pos%8)) & 1
				require.Equal(t, i == 0 || i == 192, bit == 1)
			}
		}

		var dec substructs.SMPTE302MPacket
		err = dec.Unmarshal(buf)
		require.NoError(t, err)
		require.Equal(t, p, dec)
	}
}

func TestPacketErrors(t *testing.T) {
	var p substructs.SMPTE302MPacket
	require.EqualError(t, p.Unmarshal([]byte{0, 5}), "buffer is too short")
	require.EqualError(t, p.Unmarshal([]byte{0, 5, 0, 0, 1}), "buffer is too short")
	require.EqualError(t, p.Unmarshal([]byte{0, 0, 0, 0}), "invalid size")
	require.EqualError(t, p.Unmarshal([]byte{0, 0, 0, 0x30}), "invalid bit depth")

	_, err := substructs.SMPTE302MPacket{BitDepth: 24, ChannelCount: 3, Samples: make([]byte, 9)}.Marshal()
	require.EqualError(t, err, "invalid channel count: 3")

	_, err = substructs.SMPTE302MPacket{BitDepth: 8, ChannelCount: 2, Samples: make([]byte, 2)}.Marshal()
	require.EqualError(t, err, "invalid bit depth: 8")

	_, err = substructs.SMPTE302MPacket{BitDepth: 24, ChannelCount: 2, Samples: make([]byte, 7)}.Marshal()
	require.EqualError(t, err, "invalid samples size")

	_, err = substructs.SMPTE302MPacket{BitDepth: 24, ChannelCount: 2, Samples: make([]byte, 6*10000)}.Marshal()
	require.EqualError(t, err, "packet is too big")
}

func FuzzPacket(f *testing.F) {
	for _, ca := range cases {
		f.Add(ca.enc)
	}

	f.Fuzz(func(t *testing.T, buf []byte) {
		var p substructs.SMPTE302MPacket
		err := p.Unmarshal(buf)
		if err != nil {
			t.Skip()
		}

		_, err = p.Marshal()
		require.NoError(t, err)
	})
}
