package pmp4_test

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/formats/pmp4"
)

// Replace the single-chunk stco table of a generated MP4 with co64.
// The test controls the media location rather than needing a camera fixture.
func co64Fixture(t *testing.T, offset uint64, count uint32) (header, media []byte) {
	t.Helper()
	p := pmp4.Presentation{Tracks: []*pmp4.Track{newSingleSampleTrack(1)}}
	var buf bytes.Buffer
	require.NoError(t, p.Marshal(&buf))
	data := buf.Bytes()
	at := bytes.Index(data, []byte("stco")) - 4
	require.GreaterOrEqual(t, at, 0)
	size := int(binary.BigEndian.Uint32(data[at:]))
	require.Equal(t, 20, size)
	mdat := bytes.Index(data, []byte("mdat")) - 4
	require.Greater(t, mdat, at)
	header = append([]byte(nil), data[:at]...)
	box := binary.BigEndian.AppendUint32(nil, 24)
	box = append(box, []byte("co64")...)
	box = binary.BigEndian.AppendUint32(box, 0) // version and flags
	box = binary.BigEndian.AppendUint32(box, count)
	box = binary.BigEndian.AppendUint64(box, offset)
	header = append(header, box...)
	header = append(header, data[at+size:mdat]...)
	for _, typ := range []string{"moov", "trak", "mdia", "minf", "stbl"} {
		i := bytes.Index(header, []byte(typ)) - 4
		require.GreaterOrEqual(t, i, 0)
		binary.BigEndian.PutUint32(header[i:], binary.BigEndian.Uint32(header[i:])+4)
	}
	return header, data[mdat:]
}

func TestPresentationUnmarshalCo64(t *testing.T) {
	header, _ := co64Fixture(t, 0, 1)
	header, media := co64Fixture(t, uint64(len(header)+8), 1)
	var p pmp4.Presentation
	require.NoError(t, p.Unmarshal(bytes.NewReader(append(header, media...))))
	payload, err := p.Tracks[0].Samples[0].GetPayload()
	require.NoError(t, err)
	require.Equal(t, []byte{1, 2}, payload)
}

func TestPresentationUnmarshalCo64LargeOffset(t *testing.T) {
	const mediaAt = int64(1<<32 + 64)
	header, media := co64Fixture(t, uint64(mediaAt+8), 1)
	f, err := os.CreateTemp(t.TempDir(), "co64-*.mp4")
	require.NoError(t, err)
	defer f.Close()
	_, err = f.Write(header)
	require.NoError(t, err)
	// A large free box makes the sparse gap a valid MP4 box.
	free := binary.BigEndian.AppendUint32(nil, 1)
	free = append(free, []byte("free")...)
	free = binary.BigEndian.AppendUint64(free, uint64(mediaAt-int64(len(header))))
	_, err = f.Write(free)
	require.NoError(t, err)
	_, err = f.Seek(mediaAt, io.SeekStart)
	require.NoError(t, err)
	_, err = f.Write(media)
	require.NoError(t, err)
	_, err = f.Seek(0, io.SeekStart)
	require.NoError(t, err)
	var p pmp4.Presentation
	require.NoError(t, p.Unmarshal(f))
	payload, err := p.Tracks[0].Samples[0].GetPayload()
	require.NoError(t, err)
	require.Equal(t, []byte{1, 2}, payload)
}

func TestPresentationUnmarshalCo64Invalid(t *testing.T) {
	for _, ca := range []struct {
		name   string
		offset uint64
		count  uint32
		want   string
	}{
		{"wrong count", 0, 0, "invalid co64"},
		{"beyond EOF", 1 << 32, 1, "invalid sample size"},
		{"overflow", ^uint64(0), 1, "invalid sample size"},
	} {
		t.Run(ca.name, func(t *testing.T) {
			header, media := co64Fixture(t, ca.offset, ca.count)
			var p pmp4.Presentation
			require.ErrorContains(t, p.Unmarshal(bytes.NewReader(append(header, media...))), ca.want)
		})
	}
}
