package ac3

import "fmt"

// ParamsFromChannelCountAndSampleRateRes is the result of ParamsFromChannelCountAndSampleRate().
type ParamsFromChannelCountAndSampleRateRes struct {
	Fscod uint8
	Acmod uint8
	LfeOn bool
}

// ParamsFromChannelCountAndSampleRate guesses parameters from channel count and sample rate.
func ParamsFromChannelCountAndSampleRate(channelCount, sampleRate int) (ParamsFromChannelCountAndSampleRateRes, error) {
	var p ParamsFromChannelCountAndSampleRateRes

	switch channelCount {
	case 1:
		p.Acmod = 1 // 1/0
	case 2:
		p.Acmod = 2 // 2/0
	case 3:
		p.Acmod = 3 // 3/0
	case 4:
		p.Acmod = 6 // 2/2
	case 5, 6:
		p.Acmod = 7 // 3/2
		p.LfeOn = channelCount == 6
	default:
		return ParamsFromChannelCountAndSampleRateRes{}, fmt.Errorf("unsupported channel count: %d", channelCount)
	}

	switch sampleRate {
	case 48000:
		p.Fscod = 0
	case 44100:
		p.Fscod = 1
	case 32000:
		p.Fscod = 2
	default:
		return ParamsFromChannelCountAndSampleRateRes{}, fmt.Errorf("unsupported sample rate: %d", sampleRate)
	}

	return p, nil
}
