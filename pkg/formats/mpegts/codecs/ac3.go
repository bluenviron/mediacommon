package codecs

// AC3 is an AC-3 codec.
// Specification: ISO 13818-1
type AC3 struct {
	// either 32000, 44100, or 48000.
	// When writing, this is ignored.
	SampleRate int

	// >= 1 and <= 6.
	ChannelCount int
}

// IsVideo implements Codec.
func (*AC3) IsVideo() bool {
	return false
}

func (*AC3) isCodec() {}
