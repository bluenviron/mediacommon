package eac3

import "github.com/bluenviron/mediacommon/v2/pkg/codecs/ac3"

// ParamsFromChannelCountAndSampleRateRes is the result of ParamsFromChannelCountAndSampleRate().
type ParamsFromChannelCountAndSampleRateRes struct {
	Fscod     uint8
	Acmod     uint8
	LfeOn     bool
	NumDepSub uint8
	ChanLoc   uint16
}

// ParamsFromChannelCountAndSampleRate guesses parameters from channel count and sample rate.
func ParamsFromChannelCountAndSampleRate(channelCount, sampleRate int) (ParamsFromChannelCountAndSampleRateRes, error) {
	var p ParamsFromChannelCountAndSampleRateRes

	switch channelCount {
	case 7:
		p.ChanLoc = 1 << 2 // Cs
	case 8:
		p.ChanLoc = 1 << 1 // Lrs/Rrs
	}
	if p.ChanLoc != 0 {
		p.NumDepSub = 1
		channelCount = 6
	}

	base, err := ac3.ParamsFromChannelCountAndSampleRate(channelCount, sampleRate)
	if err != nil {
		return ParamsFromChannelCountAndSampleRateRes{}, err
	}

	p.Fscod = base.Fscod
	p.Acmod = base.Acmod
	p.LfeOn = base.LfeOn

	return p, nil
}
