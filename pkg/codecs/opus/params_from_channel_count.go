package opus

// ParamsFromChannelCountRes is the result of ParamsFromChannelCount().
type ParamsFromChannelCountRes struct {
	ChannelMappingFamily uint8
	StreamCount          uint8
	CoupledCount         uint8
	ChannelMapping       []uint8
}

// ParamsFromChannelCount guesses Opus parameters from the channel count.
func ParamsFromChannelCount(channelCount int) ParamsFromChannelCountRes {
	const family = 1

	switch channelCount {
	case 3:
		return ParamsFromChannelCountRes{family, 2, 1, []uint8{0, 2, 1}}
	case 4:
		return ParamsFromChannelCountRes{family, 2, 2, []uint8{0, 1, 2, 3}}
	case 5:
		return ParamsFromChannelCountRes{family, 3, 2, []uint8{0, 4, 1, 2, 3}}
	case 6:
		return ParamsFromChannelCountRes{family, 4, 2, []uint8{0, 4, 1, 2, 3, 5}}
	case 7:
		return ParamsFromChannelCountRes{family, 4, 3, []uint8{0, 4, 1, 2, 3, 5, 6}}
	case 8:
		return ParamsFromChannelCountRes{family, 5, 3, []uint8{0, 6, 1, 2, 3, 4, 5, 7}}
	default:
		return ParamsFromChannelCountRes{}
	}
}
