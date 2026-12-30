package codecs

// SMPTE302M is a SMPTE 302M codec.
// Specification: SMPTE ST 302
type SMPTE302M struct {
	// Either 16, 20 or 24.
	BitDepth int

	// Either 2, 4, 6 or 8.
	ChannelCount int
}

// IsVideo implements Codec.
func (*SMPTE302M) IsVideo() bool {
	return false
}

func (*SMPTE302M) isCodec() {}
