package ac3_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/ac3"
)

func TestChannelCount(t *testing.T) {
	for acmod, n := range []int{2, 1, 2, 3, 3, 4, 4, 5} {
		require.Equalf(t, n, ac3.ChannelCount(uint8(acmod), false), "acmod=%d without LFE", acmod)
		require.Equalf(t, n+1, ac3.ChannelCount(uint8(acmod), true), "acmod=%d with LFE", acmod)
	}
}
