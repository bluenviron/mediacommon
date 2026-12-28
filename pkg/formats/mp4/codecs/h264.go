package codecs

// H264 is the H264 codec.
type H264 struct {
	// a valid SPS with size >= 1 and <= 65535.
	SPS []byte

	// >= 1 and <= 65535.
	PPS []byte
}

// IsVideo implements Codec.
func (*H264) IsVideo() bool {
	return true
}

func (*H264) isCodec() {}
