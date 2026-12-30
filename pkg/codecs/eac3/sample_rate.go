package eac3

import "github.com/bluenviron/mediacommon/v2/pkg/codecs/ac3"

// SampleRate returns the sample rate.
// Specification: ETSI TS 102 366 V1.4.1, section E.1.3.1.4 (Table E.1.2, full-rate codes).
// fscod is assumed to be <= 3.
// fscod2 is assumed to be <= 2.
func SampleRate(fscod, fscod2 uint8) int {
	if fscod == 3 {
		n := ac3.SampleRate(fscod2)
		return n / 2
	}

	return ac3.SampleRate(fscod)
}
