package mpeg1video_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg1video"
)

const (
	pictureTypeI = 1
	pictureTypeP = 2
	pictureTypeB = 3
)

// frame builds a frame holding an optional sequence header (29.97 fps), an optional GOP header and a picture header.
func frame(typ byte, sequence bool) []byte {
	var f []byte
	if sequence {
		// 1920x1080, aspect 16:9, frame_rate_code 4 (29.97)
		f = append(f, 0, 0, 1, 0xB3, 0x78, 0x04, 0x38, 0x34, 0xFF, 0xFF, 0xE0, 0x18)
		f = append(f, 0, 0, 1, 0xB8, 0x00, 0x08, 0x00, 0x00)
	}
	// temporal_reference = 0, picture_coding_type = typ
	f = append(f, 0, 0, 1, 0x00, 0x00, typ<<3, 0xFF, 0xF8)
	return append(f, 0, 0, 1, 0x01, 0xAA, 0xBB)
}

func TestDTSExtractorClosedGOP(t *testing.T) {
	const d = 3003
	// decode order I P B B P B B, display order I B B P B B P
	frames := []struct {
		typ byte
		pts int64
		dts int64
	}{
		{pictureTypeI, 1 * d, 0},
		{pictureTypeP, 4 * d, 1 * d},
		{pictureTypeB, 2 * d, 2 * d},
		{pictureTypeB, 3 * d, 3 * d},
		{pictureTypeP, 7 * d, 4 * d},
		{pictureTypeB, 5 * d, 5 * d},
		{pictureTypeB, 6 * d, 6 * d},
	}

	var ex mpeg1video.DTSExtractor
	ex.Initialize()

	for i, f := range frames {
		dts, err := ex.Extract(frame(f.typ, i == 0), f.pts)
		require.NoError(t, err)
		require.Equal(t, f.dts, dts, "frame %d", i)
	}
}

func TestDTSExtractorOpenGOPLeadingBFrames(t *testing.T) {
	const d = 3003
	var ex mpeg1video.DTSExtractor
	ex.Initialize()

	dts, err := ex.Extract(frame(pictureTypeI, true), 10*d)
	require.NoError(t, err)
	require.Equal(t, int64(9*d), dts)

	// leading B-frames reference the previous GOP, which was never received
	_, err = ex.Extract(frame(pictureTypeB, false), 8*d)
	require.ErrorIs(t, err, mpeg1video.ErrUndecodableFrame)
	_, err = ex.Extract(frame(pictureTypeB, false), 9*d)
	require.ErrorIs(t, err, mpeg1video.ErrUndecodableFrame)

	dts, err = ex.Extract(frame(pictureTypeP, false), 13*d)
	require.NoError(t, err)
	require.Equal(t, int64(10*d), dts)

	dts, err = ex.Extract(frame(pictureTypeB, false), 11*d)
	require.NoError(t, err)
	require.Equal(t, int64(11*d), dts)

	// next GOP is open: its leading B-frames are now decodable
	dts, err = ex.Extract(frame(pictureTypeI, true), 16*d)
	require.NoError(t, err)
	require.Equal(t, int64(13*d), dts)

	dts, err = ex.Extract(frame(pictureTypeB, false), 14*d)
	require.NoError(t, err)
	require.Equal(t, int64(14*d), dts)
}

func TestDTSExtractorNoBFrames(t *testing.T) {
	const d = 3600
	var ex mpeg1video.DTSExtractor
	ex.Initialize()

	f := frame(pictureTypeI, true)
	f[7] = (f[7] & 0xF0) | 3 // 25 fps (frame_rate_code, byte 7 of the sequence header)
	dts, err := ex.Extract(f, 5*d)
	require.NoError(t, err)
	require.Equal(t, int64(4*d), dts)

	for i := int64(6); i < 10; i++ {
		dts, err = ex.Extract(frame(pictureTypeP, false), i*d)
		require.NoError(t, err)
		require.Equal(t, (i-1)*d, dts)
	}
}
