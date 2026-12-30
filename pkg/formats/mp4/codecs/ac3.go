package codecs

// AC3 is the AC-3 codec.
type AC3 struct {
	// <= 2.
	Fscod uint8

	// <= 8.
	Bsid uint8

	// <= 7.
	Bsmod uint8

	// <= 7.
	Acmod uint8

	LfeOn bool

	// <= 18.
	BitRateCode uint8

	// Deprecated: use Fscod instead.
	SampleRate int

	// Deprecated: use Acmod and LfeOn instead.
	ChannelCount int
}

// IsVideo implements Codec.
func (*AC3) IsVideo() bool {
	return false
}

func (*AC3) isCodec() {}
