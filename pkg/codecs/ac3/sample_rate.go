package ac3

// SampleRate returns the sample rate.
// Specification: ETSI TS 102 366, section 4.4.1.3 (Table 4.1).
// fscod is assumed to be <= 2.
func SampleRate(fscod uint8) int {
	switch fscod {
	case 0:
		return 48000
	case 1:
		return 44100
	default: // 2
		return 32000
	}
}
