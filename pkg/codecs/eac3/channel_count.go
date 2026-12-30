package eac3

import (
	"fmt"
	"math/bits"
)

var acmodChannels = [...]int{2, 1, 2, 3, 3, 4, 4, 5}

// ChannelCount returns the number of channels in one programme.
// Specification: ETSI TS 102 366 V1.4.1, sections 4.4.2.3, E.2.8.2 and F.6.2.13.
// acmod is assumed to be <= 7.
// chanLoc is assumed to be <= 511.
func ChannelCount(acmod uint8, lfeOn bool, chanLoc uint16) (int, error) {
	channels := acmodChannels[acmod]

	if lfeOn {
		channels++
	}

	const pairLocations = 0b001110011   // Lc/Rc, Lrs/Rrs, Lsd/Rsd, Lw/Rw, Lvh/Rvh
	const singleLocations = 0b110001100 // Cs, Ts, Cvh, LFE2
	channels += 2*bits.OnesCount16(chanLoc&pairLocations) + bits.OnesCount16(chanLoc&singleLocations)
	if channels > 16 {
		return 0, fmt.Errorf("invalid E-AC-3 channel count: %d", channels)
	}

	return channels, nil
}
