package mpegts_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts/codecs"
)

func TestWriterReaderSMPTE302M(t *testing.T) {
	track := &mpegts.Track{PID: 257, Codec: &codecs.SMPTE302M{BitDepth: 24, ChannelCount: 4}}

	var buf bytes.Buffer
	w := &mpegts.Writer{W: &buf, Tracks: []*mpegts.Track{track}}
	err := w.Initialize()
	require.NoError(t, err)

	samples := make([]byte, 480*4*3)
	for i := range samples {
		samples[i] = byte(i * 7)
	}

	for i := range 5 {
		err = w.WriteSMPTE302M(track, 90000+int64(i)*900, samples)
		require.NoError(t, err)
	}

	r := &mpegts.Reader{R: &buf}
	err = r.Initialize()
	require.NoError(t, err)
	require.Equal(t, track.Codec, r.Tracks()[0].Codec)

	n := 0
	r.OnDataSMPTE302M(r.Tracks()[0], func(pts int64, dec []byte) error {
		require.Equal(t, 90000+int64(n)*900, pts)
		require.Equal(t, samples, dec)
		n++
		return nil
	})

	for n < 4 {
		err = r.Read()
		require.NoError(t, err)
	}
}
