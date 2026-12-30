package codecs

// VP9 is the VP9 codec.
type VP9 struct {
	// >= 1 and <= 65535.
	Width int

	// >= 1 and <= 65535.
	Height int

	// >= 0 and <= 3.
	Profile uint8

	// either 8, 10, or 12.
	BitDepth uint8

	// >= 0 and <= 3.
	ChromaSubsampling uint8

	ColorRange bool
}

// IsVideo implements Codec.
func (*VP9) IsVideo() bool {
	return true
}

func (*VP9) isCodec() {}
