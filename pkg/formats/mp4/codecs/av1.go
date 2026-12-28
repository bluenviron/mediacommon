package codecs

// AV1 is the AV1 codec.
type AV1 struct {
	// a valid AV1 sequence header.
	SequenceHeader []byte
}

// IsVideo implements Codec.
func (*AV1) IsVideo() bool {
	return true
}

func (*AV1) isCodec() {}
