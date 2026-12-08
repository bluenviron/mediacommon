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
	require.Equal(t, false, r.Tracks()[0].Codec.IsVideo())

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

func TestReaderSMPTE302MErrors(t *testing.T) {
	track := &mpegts.Track{PID: 257, Codec: &codecs.SMPTE302M{BitDepth: 16, ChannelCount: 2}}

	var buf bytes.Buffer
	w := &mpegts.Writer{W: &buf, Tracks: []*mpegts.Track{track}}
	err := w.Initialize()
	require.NoError(t, err)

	err = w.WriteSMPTE302M(track, 0, []byte{1, 2, 3})
	require.EqualError(t, err, "invalid samples size")

	err = w.WriteSMPTE302M(track, 0, make([]byte, 400))
	require.NoError(t, err)

	err = w.WriteH264(track, 1800, 900, [][]byte{{5, 1}}) // PTS is not equal to DTS
	require.NoError(t, err)

	err = w.WriteMPEG1Video(track, 2700, []byte{1, 2}) // invalid packet
	require.NoError(t, err)

	track.Codec = &codecs.SMPTE302M{BitDepth: 24, ChannelCount: 2} // different parameters

	for range 2 {
		err = w.WriteSMPTE302M(track, 3600, make([]byte, 600))
		require.NoError(t, err)
	}

	r := &mpegts.Reader{R: &buf}
	err = r.Initialize()
	require.NoError(t, err)

	var errs []string
	r.OnDecodeError(func(err error) {
		errs = append(errs, err.Error())
	})

	r.OnDataSMPTE302M(r.Tracks()[0], func(_ int64, _ []byte) error {
		return nil
	})

	for len(errs) < 3 {
		err = r.Read()
		require.NoError(t, err)
	}

	require.Equal(t, []string{
		"PTS is not equal to DTS",
		"buffer is too short",
		"dynamic SMPTE 302M parameters are not supported",
	}, errs)
}

func TestReaderSMPTE302MInvalid(t *testing.T) {
	track := &mpegts.Track{PID: 257, Codec: &codecs.SMPTE302M{BitDepth: 16, ChannelCount: 2}}

	var buf bytes.Buffer
	w := &mpegts.Writer{W: &buf, Tracks: []*mpegts.Track{track}}
	err := w.Initialize()
	require.NoError(t, err)

	for range 2 {
		err = w.WriteMPEG1Video(track, 0, []byte{1, 2})
		require.NoError(t, err)
	}

	r := &mpegts.Reader{R: &buf}
	err = r.Initialize()
	require.EqualError(t, err, "unable to decode SMPTE 302M: buffer is too short")
}
