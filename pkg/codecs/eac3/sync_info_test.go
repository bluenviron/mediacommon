package eac3_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/eac3"
)

var eac3Cases = []struct {
	name         string
	enc          []byte
	syncInfo     eac3.SyncInfo
	frameSizes   int
	sampleRate   int
	channelCount int
	numBlocks    int
}{
	{
		"fscod 0",
		[]byte{
			0x0B, 0x77, // sync word
			0x01, 0xFF, // strmtyp=0, substreamid=0, frmsiz=0x1FF
			0x3F,       // fscod=0, numblkscod=3, acmod=7, lfeon=1
			0x80,       // bsid=16
			0x00, 0x00, // padding
		},
		eac3.SyncInfo{
			Strmtyp:     0,
			Substreamid: 0,
			Frmsiz:      0x1FF,
			Fscod:       0,
			Numblkscod:  3,
			Acmod:       7,
			Lfeon:       true,
			Bsid:        16,
		},
		1024,
		48000,
		6,
		6,
	},
	{
		"fscod 2",
		[]byte{
			0x0B, 0x77, // sync word
			0x01, 0xFF, // strmtyp=0, substreamid=0, frmsiz=0x1FF
			0xC4, // fscod=3, fscod2=0, acmod=2, lfeon=0
			0x80, // bsid=16
			0x00, 0x00,
		},
		eac3.SyncInfo{
			Strmtyp:     0,
			Substreamid: 0,
			Frmsiz:      0x1FF,
			Fscod:       3,
			Fscod2:      0,
			Numblkscod:  3,
			Acmod:       2,
			Lfeon:       false,
			Bsid:        16,
		},
		1024,
		24000,
		2,
		6,
	},
}

func TestSyncInfoUnmarshal(t *testing.T) {
	for _, ca := range eac3Cases {
		t.Run(ca.name, func(t *testing.T) {
			var s eac3.SyncInfo
			err := s.Unmarshal(ca.enc)
			require.NoError(t, err)

			require.Equal(t, ca.syncInfo, s)

			require.Equal(t, ca.frameSizes, s.FrameSize())

			require.Equal(t, ca.sampleRate, eac3.SampleRate(s.Fscod, s.Fscod2))

			channelCount, err := eac3.ChannelCount(s.Acmod, s.Lfeon, 0)
			require.NoError(t, err)
			require.Equal(t, ca.channelCount, channelCount)
			require.Equal(t, ca.numBlocks, s.NumBlocks())
		})
	}
}

func TestSyncInfoUnmarshalInvalidFscod2(t *testing.T) {
	var syncInfo eac3.SyncInfo
	err := syncInfo.Unmarshal([]byte{0x0B, 0x77, 0x01, 0xFF, 0xF4, 0x80, 0, 0}) // fscod=3, fscod2=3
	require.EqualError(t, err, "invalid fscod2")
}

func FuzzSyncInfoUnmarshal(f *testing.F) {
	for _, ca := range eac3Cases {
		f.Add(ca.enc)
	}

	f.Fuzz(func(t *testing.T, b []byte) {
		var syncInfo eac3.SyncInfo
		err := syncInfo.Unmarshal(b)
		if err != nil {
			return
		}

		require.Positive(t, syncInfo.FrameSize())
		require.Positive(t, eac3.SampleRate(syncInfo.Fscod, syncInfo.Fscod2))

		channelCount, err := eac3.ChannelCount(syncInfo.Acmod, syncInfo.Lfeon, 0)
		require.NoError(t, err)
		require.Positive(t, channelCount)
		require.Positive(t, syncInfo.NumBlocks())
	})
}
