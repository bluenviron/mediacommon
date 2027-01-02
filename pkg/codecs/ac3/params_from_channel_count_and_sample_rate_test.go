package ac3_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/ac3"
)

func TestParamsFromChannelCountAndSampleRate(t *testing.T) {
	for i, acmod := range []uint8{1, 2, 3, 6, 7, 7} {
		count := i + 1
		for fscod, rate := range []int{48000, 44100, 32000} {
			p, err := ac3.ParamsFromChannelCountAndSampleRate(count, rate)
			require.NoError(t, err)
			require.Equal(t, ac3.ParamsFromChannelCountAndSampleRateRes{
				Fscod: uint8(fscod),
				Acmod: acmod,
				LfeOn: count == 6,
			}, p)
			require.Equal(t, count, ac3.ChannelCount(p.Acmod, p.LfeOn))
			require.Equal(t, rate, ac3.SampleRate(p.Fscod))
		}
	}

	_, err := ac3.ParamsFromChannelCountAndSampleRate(0, 48000)
	require.EqualError(t, err, "unsupported channel count: 0")
	_, err = ac3.ParamsFromChannelCountAndSampleRate(7, 48000)
	require.EqualError(t, err, "unsupported channel count: 7")
	_, err = ac3.ParamsFromChannelCountAndSampleRate(2, 96000)
	require.EqualError(t, err, "unsupported sample rate: 96000")
}
