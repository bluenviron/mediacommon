package eac3_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/eac3"
)

func TestSampleRate(t *testing.T) {
	for fscod, rate := range []int{48000, 44100, 32000} {
		require.Equalf(t, rate, eac3.SampleRate(uint8(fscod), 0), "fscod=%d", fscod)
	}

	for fscod2, rate := range []int{24000, 22050, 16000} {
		require.Equalf(t, rate, eac3.SampleRate(3, uint8(fscod2)), "fscod2=%d", fscod2)
	}
}
