package fmp4

import (
	"io"

	amp4 "github.com/abema/go-mp4"

	imp4 "github.com/bluenviron/mediacommon/v2/internal/mp4"
)

const (
	trunFlagDataOffsetPreset                       = 0x01
	trunFlagFirstSampleFlagsPresent                = 0x04
	trunFlagSampleDurationPresent                  = 0x100
	trunFlagSampleSizePresent                      = 0x200
	trunFlagSampleFlagsPresent                     = 0x400
	trunFlagSampleCompositionTimeOffsetPresentOrV1 = 0x800

	sampleFlagIsNonSyncSample = 1 << 16

	// data_offset follows the box header (8 bytes), version and flags (4 bytes), and sample_count (4 bytes).
	trunDataOffsetFieldPosition = 8 + 4 + 4
)

// Part is a fMP4 part.
type Part struct {
	SequenceNumber uint32
	Tracks         []*PartTrack
}

// Marshal encodes a fMP4 part.
func (p Part) Marshal(w io.WriteSeeker) error {
	/*
		|moof|
		|    |mfhd|
		|    |traf|
		|    |traf|
		|    |....|
		|mdat|
	*/

	mw := &imp4.Writer{W: w}
	mw.Initialize()

	moofOffset, err := mw.WriteBoxStart(&amp4.Moof{}) // <moof>
	if err != nil {
		return err
	}

	_, err = mw.WriteBox(&amp4.Mfhd{ // <mfhd/>
		SequenceNumber: p.SequenceNumber,
	})
	if err != nil {
		return err
	}

	trackLen := len(p.Tracks)
	truns := make([]*amp4.Trun, trackLen)
	trunOffsets := make([]int, trackLen)
	dataOffsets := make([]int, trackLen)
	dataSize := 0

	for i, track := range p.Tracks {
		var trun *amp4.Trun
		var trunOffset int
		trun, trunOffset, err = track.marshal(mw)
		if err != nil {
			return err
		}

		dataOffsets[i] = dataSize

		for _, sample := range track.Samples {
			dataSize += len(sample.Payload)
		}

		truns[i] = trun
		trunOffsets[i] = trunOffset
	}

	err = mw.WriteBoxEnd() // </moof>
	if err != nil {
		return err
	}

	mdatOffset, err := mw.WriteBoxStart(&amp4.Mdat{}) // <mdat>
	if err != nil {
		return err
	}

	for _, track := range p.Tracks {
		for _, sample := range track.Samples {
			_, err = mw.Write(sample.Payload)
			if err != nil {
				return err
			}
		}
	}

	err = mw.WriteBoxEnd() // </mdat>
	if err != nil {
		return err
	}

	for i := range p.Tracks {
		truns[i].DataOffset = int32(dataOffsets[i] + mdatOffset - moofOffset + 8)

		err = mw.RewriteUint32(trunOffsets[i]+trunDataOffsetFieldPosition, uint32(truns[i].DataOffset))
		if err != nil {
			return err
		}
	}

	return nil
}
