package eac3_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/eac3"
)

func TestParamsFromChannelCountAndSampleRate(t *testing.T) {
	for _, ca := range []struct {
		count int
		rate  int
		want  eac3.ParamsFromChannelCountAndSampleRateRes
	}{
		{1, 32000, eac3.ParamsFromChannelCountAndSampleRateRes{Fscod: 2, Acmod: 1}},
		{2, 44100, eac3.ParamsFromChannelCountAndSampleRateRes{Fscod: 1, Acmod: 2}},
		{6, 48000, eac3.ParamsFromChannelCountAndSampleRateRes{Acmod: 7, LfeOn: true}},
		{7, 48000, eac3.ParamsFromChannelCountAndSampleRateRes{Acmod: 7, LfeOn: true, NumDepSub: 1, ChanLoc: 1 << 2}},
		{8, 48000, eac3.ParamsFromChannelCountAndSampleRateRes{Acmod: 7, LfeOn: true, NumDepSub: 1, ChanLoc: 1 << 1}},
	} {
		p, err := eac3.ParamsFromChannelCountAndSampleRate(ca.count, ca.rate)
		require.NoError(t, err)
		require.Equal(t, ca.want, p)
		count, err := eac3.ChannelCount(p.Acmod, p.LfeOn, p.ChanLoc)
		require.NoError(t, err)
		require.Equal(t, ca.count, count)
		require.Equal(t, ca.rate, eac3.SampleRate(p.Fscod, 0))
	}

	_, err := eac3.ParamsFromChannelCountAndSampleRate(9, 48000)
	require.EqualError(t, err, "unsupported channel count: 9")
	_, err = eac3.ParamsFromChannelCountAndSampleRate(8, 24000)
	require.EqualError(t, err, "unsupported sample rate: 24000")
}
