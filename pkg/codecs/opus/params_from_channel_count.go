package opus

import "fmt"

// ParamsFromChannelCountRes is the result of ParamsFromChannelCount().
type ParamsFromChannelCountRes struct {
	ChannelMappingFamily uint8
	StreamCount          uint8
	CoupledCount         uint8
	ChannelMapping       []uint8
}

// ParamsFromChannelCount guesses Opus parameters from the channel count.
func ParamsFromChannelCount(channelCount int) (ParamsFromChannelCountRes, error) {
	const family = 1

	switch channelCount {
	case 1, 2:
		return ParamsFromChannelCountRes{}, nil
	case 3:
		return ParamsFromChannelCountRes{family, 2, 1, []uint8{0, 2, 1}}, nil
	case 4:
		return ParamsFromChannelCountRes{family, 2, 2, []uint8{0, 1, 2, 3}}, nil
	case 5:
		return ParamsFromChannelCountRes{family, 3, 2, []uint8{0, 4, 1, 2, 3}}, nil
	case 6:
		return ParamsFromChannelCountRes{family, 4, 2, []uint8{0, 4, 1, 2, 3, 5}}, nil
	case 7:
		return ParamsFromChannelCountRes{family, 4, 3, []uint8{0, 4, 1, 2, 3, 5, 6}}, nil
	case 8:
		return ParamsFromChannelCountRes{family, 5, 3, []uint8{0, 6, 1, 2, 3, 4, 5, 7}}, nil
	default:
		return ParamsFromChannelCountRes{}, fmt.Errorf("invalid channel count: %d", channelCount)
	}
}
