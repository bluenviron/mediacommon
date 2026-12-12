package mpegts_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts/codecs"
)

func makePSIPacket(pid uint16, payload []byte) []byte {
	pkt := bytes.Repeat([]byte{0xff}, 188)
	pkt[0] = 0x47
	pkt[1] = 0x40 | byte(pid>>8)
	pkt[2] = byte(pid)
	pkt[3] = 0x10
	copy(pkt[4:], payload)
	return pkt
}

func TestReaderPSITrailingBytes(t *testing.T) {
	pat := []byte{
		0x00, 0x00, 0xb0, 0x0d, 0x00, 0x01, 0xc1, 0x00, 0x00, 0x00, 0x01, 0xef, 0xff, 0x36, 0x90, 0xe2, 0x3d,
		0x00, 0x2f, 0x44, 0xb9, 0x9b,
	}

	pmt := []byte{
		0x00, 0x02, 0xb0, 0x12, 0x00, 0x01, 0xc1, 0x00, 0x00, 0xe1, 0x00, 0xf0, 0x00,
		0x1b, 0xe1, 0x00, 0xf0, 0x00, 0x15, 0xbd, 0x4d, 0x56,
		0x00, 0x2f, 0x44, 0xb9, 0x9b,
	}

	var stream []byte
	stream = append(stream, makePSIPacket(0, pat)...)
	stream = append(stream, makePSIPacket(0x0fff, pmt)...)

	r := &mpegts.Reader{R: bytes.NewReader(stream)}
	err := r.Initialize()
	require.NoError(t, err)

	require.Equal(t, []*mpegts.Track{{PID: 0x100, Codec: &codecs.H264{}}}, r.Tracks())
}
