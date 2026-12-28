package codecs

// EAC3 is the E-AC-3 (Enhanced AC-3 / Dolby Digital Plus) codec.
// Specification: ETSI TS 102 366 V1.4.1, Annex F.
type EAC3 struct {
	// <= 8191.
	DataRate uint16

	// Fields below are for the first (primary) independent substream.
	// For multi-substream content, additional parsing would be needed.

	// <= 2.
	Fscod uint8

	Asvc bool

	// <= 7.
	Bsmod uint8

	// <= 7.
	Acmod uint8

	LfeOn bool

	// <= 8.
	NumDepSub uint8

	// <= 511. Must be zero when NumDepSub is zero.
	ChanLoc uint16

	// Deprecated: use Fscod instead.
	SampleRate int

	// Deprecated: use Acmod, LfeOn and ChanLoc instead.
	ChannelCount int
}

// IsVideo implements Codec.
func (EAC3) IsVideo() bool {
	return false
}

func (*EAC3) isCodec() {}
