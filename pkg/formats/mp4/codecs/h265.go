package codecs

// H265 is the H265 codec.
type H265 struct {
	// >= 1 and <= 65535.
	VPS []byte

	// a valid SPS  with size >= 1 and <= 65535.
	SPS []byte

	// >= 1 and <= 65535.
	PPS []byte
}

// IsVideo implements Codec.
func (*H265) IsVideo() bool {
	return true
}

func (*H265) isCodec() {}
