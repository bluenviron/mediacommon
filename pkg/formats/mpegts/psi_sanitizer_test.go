package mpegts_test

import (
	"bytes"
	"slices"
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

func mpegCRC32(buf []byte) []byte {
	crc := uint32(0xffffffff)
	for _, b := range buf {
		crc ^= uint32(b) << 24
		for range 8 {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04c11db7
			} else {
				crc <<= 1
			}
		}
	}
	return []byte{byte(crc >> 24), byte(crc >> 16), byte(crc >> 8), byte(crc)}
}

func withCRC(sec []byte) []byte {
	return slices.Concat(sec, mpegCRC32(sec))
}

func makePMTSection(program byte, esPID byte) []byte {
	return withCRC([]byte{
		0x02, 0xb0, 0x12, 0x00, program, 0xc1, 0x00, 0x00, 0xe0, esPID, 0xf0, 0x00,
		0x1b, 0xe0, esPID, 0xf0, 0x00,
	})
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

	stream := slices.Concat(makePSIPacket(0, pat), makePSIPacket(0x0fff, pmt))

	r := &mpegts.Reader{R: bytes.NewReader(stream)}
	err := r.Initialize()
	require.NoError(t, err)

	require.Equal(t, []*mpegts.Track{{PID: 0x100, Codec: &codecs.H264{}}}, r.Tracks())
}

func makePATSection(sectionNumber byte, program byte, pmtPID byte) []byte {
	return withCRC([]byte{
		0x00, 0xb0, 0x0d, 0x00, 0x01, 0xc1, sectionNumber, 0x01,
		0x00, program, 0xe0, pmtPID,
	})
}

func TestReaderPSIMultipleSectionsPreserved(t *testing.T) {
	pat := slices.Concat(
		[]byte{0x00},
		makePATSection(0, 1, 0xfe),
		makePATSection(1, 2, 0xff),
		[]byte{0x00, 0x2f, 0x44, 0xb9, 0x9b},
	)

	pmt := slices.Concat([]byte{0x00}, makePMTSection(2, 0x20))

	stream := slices.Concat(makePSIPacket(0, pat), makePSIPacket(0x00ff, pmt))

	r := &mpegts.Reader{R: bytes.NewReader(stream)}
	err := r.Initialize()
	require.NoError(t, err)

	require.Equal(t, []*mpegts.Track{{PID: 0x20, Codec: &codecs.H264{}}}, r.Tracks())
}
