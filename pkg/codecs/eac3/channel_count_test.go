package eac3_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/eac3"
)

func TestChannelCount(t *testing.T) {
	for _, ca := range []struct {
		acmod   uint8
		lfeOn   bool
		chanLoc uint16
		want    int
	}{
		{1, false, 0, 1},
		{7, true, 0, 6},
		{7, true, 1<<1 | 1<<8, 9},
		{7, true, 0x73, 16},
	} {
		count, err := eac3.ChannelCount(ca.acmod, ca.lfeOn, ca.chanLoc)
		require.NoError(t, err)
		require.Equal(t, ca.want, count)
	}

	for bit, extra := range []int{2, 2, 1, 1, 2, 2, 2, 1, 1} {
		count, err := eac3.ChannelCount(7, true, 1<<bit)
		require.NoError(t, err)
		require.Equalf(t, 6+extra, count, "chan_loc bit %d", bit)
	}

	_, err := eac3.ChannelCount(7, true, 0x77)
	require.EqualError(t, err, "invalid E-AC-3 channel count: 17")
}
