package codecs

// MPEG1Audio is a MPEG-1 Audio codec.
type MPEG1Audio struct {
	// >= 1 and <= 65535.
	SampleRate int

	// >= 1 and <= 65535.
	ChannelCount int
}

// IsVideo implements Codec.
func (*MPEG1Audio) IsVideo() bool {
	return false
}

func (*MPEG1Audio) isCodec() {}
