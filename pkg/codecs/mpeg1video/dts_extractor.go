// Package mpeg1video contains utilities to work with the MPEG-1/2 Video codec.
package mpeg1video

import "bytes"

const pictureTypeB = 3

type pictureInfo struct {
	temporalReference uint16
	isB               bool
	isField           bool
}

// parses the first picture of an access unit.
func parsePicture(frame []byte) *pictureInfo {
	i := bytes.Index(frame, []byte{0, 0, 1, 0x00})
	if i < 0 || len(frame) < i+6 {
		return nil
	}

	p := &pictureInfo{
		temporalReference: uint16(frame[i+4])<<2 | uint16(frame[i+5])>>6,
		isB:               (frame[i+5]>>3)&0b111 == pictureTypeB,
	}

	// search picture_coding_extension (MPEG-2 only) between picture header and first slice.
	rest := frame[i+4:]
	for {
		j := bytes.Index(rest, []byte{0, 0, 1})
		if j < 0 || len(rest) < j+8 {
			return p
		}
		code := rest[j+3]
		if code >= 0x01 && code <= 0xAF { // slice
			return p
		}
		if code == 0xB5 && rest[j+4]>>4 == 8 {
			p.isField = (rest[j+6] & 0b11) != 0b11
			return p
		}
		rest = rest[j+3:]
	}
}

// DTSExtractor computes DTS from PTS.
//
// In MPEG-1/2 Video, B pictures are never used as reference, therefore they are displayed
// as soon as they are decoded (DTS = PTS), while a reference picture (I, P) is decoded
// when the previous reference picture is displayed (DTS = PTS of the previous reference picture).
type DTSExtractor struct {
	refCount   int
	refPTS     int64
	refTempRef uint16
	refIsField bool
	prevFilled bool
	prevDTS    int64
}

// Extract extracts the DTS of an access unit.
// When the returned flag is false, the access unit must be skipped. This happens with B pictures received before
// both of their reference pictures (they cannot be decoded) and with corrupted access units.
func (d *DTSExtractor) Extract(frame []byte, pts int64) (int64, bool) {
	p := parsePicture(frame)
	if p == nil {
		return 0, false
	}

	var dts int64

	switch {
	case p.isB:
		if d.refCount < 2 {
			return 0, false
		}
		dts = pts

	// second field of a reference picture.
	case p.isField && d.refIsField && d.refCount != 0 && p.temporalReference == d.refTempRef:
		dts = d.prevDTS + 1
		d.refIsField = false

	default:
		if d.refCount == 0 {
			dts = pts
		} else {
			dts = d.refPTS
		}
		if d.refCount < 2 {
			d.refCount++
		}
		d.refPTS = pts
		d.refTempRef = p.temporalReference
		d.refIsField = p.isField
	}

	// the DTS might be in the past at the beginning of the stream or when some reference pictures are lost.
	if d.prevFilled && dts <= d.prevDTS {
		dts = d.prevDTS + 1
	}

	if dts > pts {
		return 0, false
	}

	d.prevDTS = dts
	d.prevFilled = true

	return dts, true
}
