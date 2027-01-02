package codecs

// Opus is the Opus codec.
type Opus struct {
	// number of output channels. >= 1 and <= 255.
	ChannelCount int

	// either 0, 1 or 255.
	ChannelMappingFamily uint8

	// when ChannelMappingFamily != 0, != 0.
	StreamCount uint8

	// when ChannelMappingFamily != 0, <= StreamCount.
	CoupledCount uint8

	// when ChannelMappingFamily != 0, len(ChannelMapping) == ChannelCount.
	ChannelMapping []uint8
}

// IsVideo implements Codec.
func (*Opus) IsVideo() bool {
	return false
}

func (*Opus) isCodec() {}
