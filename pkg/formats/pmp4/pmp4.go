// Package pmp4 contains a MP4 presentation reader and writer.
package pmp4

const (
	// max tracks in a PMP4 file.
	maxTracks = 64

	// max samples across all tracks of a PMP4 file.
	maxSamples = 30 * 60 * 60 * 48 // 30 fps @ 2 days
)
