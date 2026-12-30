package ac3

// ChannelCount returns the number of channels from the audio coding mode and LFE flag.
// Specification: ETSI TS 102 366, section 4.4.2.3 (Table 4.3) and section 4.4.2.7.
// acmod is assumed to be <= 7.
func ChannelCount(acmod uint8, lfeOn bool) int {
	var n int
	switch acmod {
	case 0b001:
		n = 1
	case 0b010, 0b000:
		n = 2
	case 0b011, 0b100:
		n = 3
	case 0b101, 0b110:
		n = 4
	default:
		n = 5
	}

	if lfeOn {
		return n + 1
	}

	return n
}
