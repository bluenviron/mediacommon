package codecs

// EAC3 is an Enhanced AC-3 (Dolby Digital Plus) codec.
// Specification: ETSI TS 102 366 V1.4.1, Annex E
type EAC3 struct {
	// either 16000, 22050, 24000, 32000, 44100 or 48000.
	// When writing, this is ignored.
	SampleRate int

	// >= 1 and <= 6.
	ChannelCount int
}

// IsVideo implements Codec.
func (*EAC3) IsVideo() bool {
	return false
}

func (*EAC3) isCodec() {}
