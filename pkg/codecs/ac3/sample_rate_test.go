package ac3_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/ac3"
)

func TestSampleRate(t *testing.T) {
	for fscod, rate := range []int{48000, 44100, 32000} {
		require.Equalf(t, rate, ac3.SampleRate(uint8(fscod)), "fscod=%d", fscod)
	}
}
