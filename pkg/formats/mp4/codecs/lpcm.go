package codecs

// LPCM is the LPCM codec.
type LPCM struct {
	LittleEndian bool

	// either 8, 16, 24 or 32.
	BitDepth int

	// >= 1 and <= 65535.
	SampleRate int

	// >= 1 and <= 65535.
	ChannelCount int
}

// IsVideo implements Codec.
func (*LPCM) IsVideo() bool {
	return false
}

func (*LPCM) isCodec() {}
