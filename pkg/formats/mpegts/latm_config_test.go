package mpegts_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts/codecs"
)

// the stream is joined between two configurations.
func TestReaderMPEG4AudioLATMJoin(t *testing.T) {
	conf := mpeg4audio.StreamMuxConfig{
		Programs: []*mpeg4audio.StreamMuxConfigProgram{{
			Layers: []*mpeg4audio.StreamMuxConfigLayer{{
				AudioSpecificConfig: &mpeg4audio.AudioSpecificConfig{
					Type:          2,
					SampleRate:    48000,
					ChannelConfig: 2,
				},
				LatmBufferFullness: 255,
			}},
		}},
	}

	element := func(same bool) []byte {
		byts, err := mpeg4audio.AudioMuxElement{
			MuxConfigPresent: true,
			UseSameStreamMux: same,
			StreamMuxConfig:  &conf,
			Payloads:         [][][][]byte{{{{1, 2, 3, 4}}}},
		}.Marshal()
		require.NoError(t, err)
		return byts
	}

	track := &mpegts.Track{PID: 256, Codec: &codecs.MPEG4AudioLATM{StreamMuxConfig: conf}}

	var buf bytes.Buffer
	w := &mpegts.Writer{W: &buf, Tracks: []*mpegts.Track{track}}
	err := w.Initialize()
	require.NoError(t, err)

	// not an AudioSyncStream
	err = w.WriteOpus(track, 0, [][]byte{{1, 2, 3, 4}})
	require.NoError(t, err)

	for i := range 10 {
		err = w.WriteMPEG4AudioLATM(track, int64(i)*1920, [][]byte{element(i != 5)})
		require.NoError(t, err)
	}

	r := &mpegts.Reader{R: &buf}
	err = r.Initialize()
	require.NoError(t, err)
	require.IsType(t, &codecs.MPEG4AudioLATM{}, r.Tracks()[0].Codec)
}

func TestReaderMPEG4AudioLATMMissingConfig(t *testing.T) {
	track := &mpegts.Track{PID: 256, Codec: &codecs.MPEG4AudioLATM{}}

	var buf bytes.Buffer
	w := &mpegts.Writer{W: &buf, Tracks: []*mpegts.Track{track}}
	err := w.Initialize()
	require.NoError(t, err)

	for i := range 300 {
		err = w.WriteMPEG4AudioLATM(track, int64(i)*1920, [][]byte{{0x80, 1, 2, 3}})
		require.NoError(t, err)
	}

	r := &mpegts.Reader{R: &buf}
	err = r.Initialize()
	require.EqualError(t, err, "unable to decode LATM: no StreamMuxConfig available")
}
