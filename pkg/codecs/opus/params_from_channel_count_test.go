package opus_test

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/opus"
)

func TestParamsFromChannelCount(t *testing.T) {
	for _, ca := range []struct {
		channelCount int
		streamCount  uint8
		coupledCount uint8
		mapping      []uint8
	}{
		{1, 0, 0, nil},
		{2, 0, 0, nil},
		{3, 2, 1, []uint8{0, 2, 1}},
		{4, 2, 2, []uint8{0, 1, 2, 3}},
		{5, 3, 2, []uint8{0, 4, 1, 2, 3}},
		{6, 4, 2, []uint8{0, 4, 1, 2, 3, 5}},
		{7, 4, 3, []uint8{0, 4, 1, 2, 3, 5, 6}},
		{8, 5, 3, []uint8{0, 6, 1, 2, 3, 4, 5, 7}},
	} {
		t.Run(strconv.Itoa(ca.channelCount), func(t *testing.T) {
			got, err := opus.ParamsFromChannelCount(ca.channelCount)
			require.NoError(t, err)
			want := opus.ParamsFromChannelCountRes{
				StreamCount:    ca.streamCount,
				CoupledCount:   ca.coupledCount,
				ChannelMapping: ca.mapping,
			}
			if ca.mapping != nil {
				want.ChannelMappingFamily = 1
			}
			require.Equal(t, want, got)

			if ca.mapping != nil {
				got.ChannelMapping[0] = 255
				got, err = opus.ParamsFromChannelCount(ca.channelCount)
				require.NoError(t, err)
				require.Equal(t, want, got)
			}
		})
	}
}

func TestParamsFromChannelCountErrors(t *testing.T) {
	for _, count := range []int{0, 9} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			_, err := opus.ParamsFromChannelCount(count)
			require.EqualError(t, err, "invalid channel count: "+strconv.Itoa(count))
		})
	}
}
