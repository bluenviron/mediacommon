package mpeg1video_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg1video"
)

// typ: 1=I, 2=P, 3=B; structure: 1=top field, 2=bottom field, 3=frame.
func pic(tempRef int, typ byte, structure byte) []byte {
	return []byte{
		0, 0, 1, 0x00, byte(tempRef >> 2), byte(tempRef<<6) | typ<<3, 0xff, 0xf8,
		0, 0, 1, 0xB5, 0x8f, 0xff, 0xf0 | structure, 0x80, 0x00,
		0, 0, 1, 0x01, 0x11, 0x22,
	}
}

func TestDTSExtractor(t *testing.T) {
	type au struct {
		data []byte
		pts  int64
		dts  int64
		skip bool
	}

	for _, ca := range []struct {
		name string
		aus  []au
	}{
		{
			"b-frames, open gop",
			[]au{
				{data: pic(2, 1, 3), pts: 90000, dts: 90000},
				{data: pic(0, 3, 3), pts: 82800, skip: true}, // not decodable
				{data: pic(1, 3, 3), pts: 86400, skip: true},
				{data: pic(5, 2, 3), pts: 100800, dts: 90001},
				{data: pic(3, 3, 3), pts: 93600, dts: 93600},
				{data: pic(4, 3, 3), pts: 97200, dts: 97200},
				{data: pic(2, 1, 3), pts: 111600, dts: 100800},
				{data: pic(0, 3, 3), pts: 104400, dts: 104400},
				{data: pic(1, 3, 3), pts: 108000, dts: 108000},
			},
		},
		{
			"no b-frames",
			[]au{
				{data: pic(0, 1, 3), pts: 90000, dts: 90000},
				{data: pic(1, 2, 3), pts: 93600, dts: 90001},
				{data: pic(2, 2, 3), pts: 97200, dts: 93600},
			},
		},
		{
			"field pictures",
			[]au{
				{data: pic(0, 1, 1), pts: 90000, dts: 90000},
				{data: pic(0, 2, 2), pts: 91800, dts: 90001},
				{data: pic(2, 2, 1), pts: 97200, dts: 90002},
				{data: pic(2, 2, 2), pts: 99000, dts: 90003},
				{data: pic(1, 3, 1), pts: 93600, dts: 93600},
				{data: pic(1, 3, 2), pts: 95400, dts: 95400},
				{data: pic(3, 2, 1), pts: 100800, dts: 97200},
			},
		},
		{
			"lost reference picture",
			[]au{
				{data: pic(0, 1, 3), pts: 90000, dts: 90000},
				{data: pic(3, 2, 3), pts: 100800, dts: 90001},
				{data: pic(1, 3, 3), pts: 93600, dts: 93600},
				{data: pic(2, 3, 3), pts: 97200, dts: 97200},
				// pic(6) is lost
				{data: pic(4, 3, 3), pts: 104400, dts: 104400},
				{data: pic(5, 3, 3), pts: 108000, dts: 108000},
				{data: pic(9, 2, 3), pts: 122400, dts: 108001},
				{data: pic(7, 3, 3), pts: 115200, dts: 115200},
			},
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			var e mpeg1video.DTSExtractor
			for _, a := range ca.aus {
				dts, ok := e.Extract(a.data, a.pts)
				require.Equal(t, !a.skip, ok)
				if ok {
					require.Equal(t, a.dts, dts)
				}
			}
		})
	}
}

func TestDTSExtractorCorrupted(t *testing.T) {
	var e mpeg1video.DTSExtractor
	_, ok := e.Extract([]byte{0, 0, 1, 0xB3, 1, 2, 3, 4}, 0)
	require.Equal(t, false, ok)
}

func TestDTSExtractorMPEG1(t *testing.T) {
	// no picture_coding_extension
	mpeg1 := func(typ byte) []byte {
		return []byte{
			0, 0, 1, 0x00, 0, typ << 3, 0xff, 0xf8,
			0, 0, 1, 0xB2, 1, 2, 3, 4, // user data
			0, 0, 1, 0x01, 0x11, 0x22, 0x33, 0x44, // slice
		}
	}

	var e mpeg1video.DTSExtractor

	for _, au := range []struct {
		data []byte
		pts  int64
		dts  int64
	}{
		{mpeg1(1), 90000, 90000},
		{mpeg1(2), 97200, 90001},
		{mpeg1(3), 93600, 93600},
		{mpeg1(2)[:8], 100800, 97200}, // no slices
	} {
		dts, ok := e.Extract(au.data, au.pts)
		require.Equal(t, true, ok)
		require.Equal(t, au.dts, dts)
	}
}

func TestDTSExtractorPTSInThePast(t *testing.T) {
	var e mpeg1video.DTSExtractor

	for i := range 3 {
		_, ok := e.Extract(pic(i, 2, 3), 90000+int64(i)*3600)
		require.Equal(t, true, ok)
	}

	_, ok := e.Extract(pic(3, 3, 3), 1000)
	require.Equal(t, false, ok)
}

func FuzzDTSExtractor(f *testing.F) {
	f.Add(pic(0, 1, 3), pic(1, 3, 1))
	f.Fuzz(func(_ *testing.T, a []byte, b []byte) {
		var e mpeg1video.DTSExtractor
		e.Extract(a, 90000)
		e.Extract(b, 93600)
	})
}
