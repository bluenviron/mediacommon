package codecs

// SMPTE302M is a SMPTE 302M codec.
// Specification: SMPTE ST 302
type SMPTE302M struct {
	BitDepth     int
	ChannelCount int
}

// IsVideo implements Codec.
func (*SMPTE302M) IsVideo() bool {
	return false
}

func (*SMPTE302M) isCodec() {}
