package mpeg1video

import (
	"bytes"
	"fmt"
)

const (
	pictureStartCode  = 0x00
	sequenceStartCode = 0xB3

	pictureTypeI = 1
	pictureTypeP = 2
	pictureTypeB = 3
)

// frame durations in 90 kHz units, indexed by frame_rate_code (ISO 13818-2, table 6-4).
var frameDurations = [...]int64{
	0,    // forbidden
	3754, // 23.976
	3750, // 24
	3600, // 25
	3003, // 29.97
	3000, // 30
	1800, // 50
	1502, // 59.94
	1500, // 60
}

// pictureCodingType returns the picture_coding_type of the first picture in a frame.
func pictureCodingType(frame []byte) (int, error) {
	start := 0
	for {
		i := bytes.Index(frame[start:], []byte{0, 0, 1, pictureStartCode})
		if i < 0 {
			return 0, fmt.Errorf("picture header not found")
		}
		i += start

		// temporal_reference (10 bits), picture_coding_type (3 bits)
		if len(frame) < i+6 {
			return 0, fmt.Errorf("picture header is too short")
		}

		typ := int((frame[i+5] >> 3) & 0x07)
		if typ >= pictureTypeI && typ <= pictureTypeB {
			return typ, nil
		}
		if typ == 4 { // D picture (MPEG-1 only), decoded in order
			return pictureTypeI, nil
		}

		start = i + 4
	}
}

// frameDuration returns the frame duration declared by a sequence header in a frame, or 0.
func frameDuration(frame []byte) int64 {
	i := bytes.Index(frame, []byte{0, 0, 1, sequenceStartCode})
	if i < 0 || len(frame) < i+8 {
		return 0
	}

	code := int(frame[i+7] & 0x0F)
	if code >= len(frameDurations) {
		return 0
	}
	return frameDurations[code]
}

// DTSExtractor computes DTS of MPEG-1/2 Video frames, given their PTS.
//
// Frames must be provided in decode order. In MPEG-1/2 Video, B-frames are not used as references,
// therefore a B-frame is decoded and displayed at the same time (DTS = PTS), while a reference frame (I or P)
// is decoded when the previous reference frame is displayed (DTS = PTS of the previous reference frame).
type DTSExtractor struct {
	frameDuration    int64
	prevRefPTS       int64
	prevRefPTSFilled bool
	refCount         int
	prevDTS          int64
	prevDTSFilled    bool
}

// Initialize initializes a DTSExtractor.
func (d *DTSExtractor) Initialize() {
	d.frameDuration = 0
	d.prevRefPTSFilled = false
	d.refCount = 0
	d.prevDTSFilled = false
}

// ErrUndecodableFrame is returned when a frame cannot be decoded because it references
// a frame that came before the first frame passed to the extractor (leading B-frame of an open GOP).
// The frame should be discarded.
var ErrUndecodableFrame = fmt.Errorf("frame references a frame received before the first one")

func (d *DTSExtractor) extractInner(frame []byte, pts int64) (int64, error) {
	if dur := frameDuration(frame); dur != 0 {
		d.frameDuration = dur
	}

	typ, err := pictureCodingType(frame)
	if err != nil {
		return 0, err
	}

	if typ == pictureTypeB {
		// a B-frame references the two reference frames around it. Before the second reference frame,
		// it can only be a leading B-frame of an open GOP, whose earlier reference was never received.
		if d.refCount < 2 {
			return 0, ErrUndecodableFrame
		}
		return pts, nil
	}

	var dts int64
	if d.prevRefPTSFilled {
		dts = d.prevRefPTS
	} else {
		// first reference frame: decode it one frame before it is displayed,
		// leaving room for the B-frames that will follow.
		dur := d.frameDuration
		if dur == 0 {
			dur = 1
		}
		dts = pts - dur
	}

	d.prevRefPTS = pts
	d.prevRefPTSFilled = true
	if d.refCount < 2 {
		d.refCount++
	}

	return dts, nil
}

// Extract extracts the DTS of a frame.
func (d *DTSExtractor) Extract(frame []byte, pts int64) (int64, error) {
	dts, err := d.extractInner(frame, pts)
	if err != nil {
		return 0, err
	}

	if dts > pts {
		return 0, fmt.Errorf("DTS is greater than PTS")
	}

	if d.prevDTSFilled && dts <= d.prevDTS {
		return 0, fmt.Errorf("DTS is not monotonically increasing, was %v, now is %v",
			d.prevDTS, dts)
	}

	d.prevDTS = dts
	d.prevDTSFilled = true

	return dts, nil
}
