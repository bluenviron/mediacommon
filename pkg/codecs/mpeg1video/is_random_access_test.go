package mpeg1video_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg1video"
)

func TestIsRandomAccess(t *testing.T) {
	cases := []struct {
		name  string
		frame []byte
		out   bool
	}{
		{
			name:  "sequence header",
			frame: []byte{0, 0, 1, 0xB3, 0x78, 0x04, 0x38, 0x34, 0, 0, 1, 0x00, 0x00, 0x08},
			out:   true,
		},
		{
			name:  "group of pictures header",
			frame: []byte{0, 0, 1, 0xB8, 0x00, 0x08, 0x00, 0x00, 0, 0, 1, 0x00, 0x00, 0x08},
			out:   true,
		},
		{
			name:  "picture only",
			frame: []byte{0, 0, 1, 0x00, 0x00, 0x10},
		},
	}

	for _, ca := range cases {
		t.Run(ca.name, func(t *testing.T) {
			require.Equal(t, ca.out, mpeg1video.IsRandomAccess(ca.frame))
		})
	}
}
