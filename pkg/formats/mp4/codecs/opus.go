package codecs

// Opus is the Opus codec.
type Opus struct {
	// >= 1 and <= 8.
	ChannelCount int
}

// IsVideo implements Codec.
func (*Opus) IsVideo() bool {
	return false
}

func (*Opus) isCodec() {}
