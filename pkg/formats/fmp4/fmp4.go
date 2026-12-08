// Package fmp4 contains a fragmented-MP4 reader and writer.
package fmp4

const (
	// max tracks in a fMP4 init/part file.
	maxTracks = 64

	// max samples of all tracks in a fMP4 part.
	maxSamplesPerPart = 4 * 120 * 60 // 4 tracks * 120fps * 60 seconds
)
