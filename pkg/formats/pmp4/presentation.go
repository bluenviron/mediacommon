package pmp4

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	amp4 "github.com/abema/go-mp4"

	imp4 "github.com/bluenviron/mediacommon/v2/internal/mp4"
	"github.com/bluenviron/mediacommon/v2/pkg/seekablebuffer"
)

const (
	globalTimescale = 1000
)

func durationMp4ToGo(v int64, timeScale uint32) time.Duration {
	timeScale64 := int64(timeScale)
	secs := v / timeScale64
	dec := v % timeScale64
	return time.Duration(secs)*time.Second + time.Duration(dec)*time.Second/time.Duration(timeScale64)
}

func readerSize(r io.Seeker) (uint64, error) {
	curPos, err := r.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, err
	}

	size, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}

	_, err = r.Seek(curPos, io.SeekStart)
	if err != nil {
		return 0, err
	}

	return uint64(size), nil
}

func totalSamples(tracks []*Track) int {
	n := 0
	for _, t := range tracks {
		n += len(t.Samples)
	}
	return n
}

func boundedExpand(h *amp4.ReadHandle) ([]any, error) {
	if len(h.Path) >= 20 {
		return nil, fmt.Errorf("maximum MP4 box depth exceeded")
	}

	return h.Expand()
}

func safeReadSampleTablePayload(
	h *amp4.ReadHandle,
	r io.ReadSeeker,
	entrySize uint64,
	minEntries int,
	maxEntries int,
) (amp4.IBox, error) {
	// Check the table size and entry count before ReadPayload allocates the entries.
	var buf [12]byte
	prefix := buf[:8] // version and flags, then entry count
	isStsz := h.BoxInfo.Type == amp4.BoxTypeStsz()
	if isStsz {
		prefix = buf[:] // stsz also has a sample_size field before the count
	}

	if h.BoxInfo.Size < h.BoxInfo.HeaderSize+uint64(len(prefix)) {
		return nil, fmt.Errorf("invalid %v", h.BoxInfo.Type)
	}

	if _, err := h.BoxInfo.SeekToPayload(r); err != nil {
		return nil, err
	}

	if _, err := io.ReadFull(r, prefix); err != nil {
		return nil, err
	}

	count := uint64(binary.BigEndian.Uint32(prefix[len(prefix)-4:]))
	if count < uint64(minEntries) || count > uint64(maxEntries) {
		return nil, fmt.Errorf("invalid %v", h.BoxInfo.Type)
	}

	if isStsz && binary.BigEndian.Uint32(prefix[4:8]) != 0 {
		entrySize = 0 // constant-size samples have no per-sample entries
	}

	payloadSize := uint64(len(prefix)) + count*entrySize
	if h.BoxInfo.Size != h.BoxInfo.HeaderSize+payloadSize {
		return nil, fmt.Errorf("invalid %v", h.BoxInfo.Type)
	}

	box, n, err := h.ReadPayload()
	if err != nil {
		return nil, err
	}

	// ReadPayload re-reads the prefix, so check that it decoded the full table.
	if n != payloadSize {
		return nil, fmt.Errorf("invalid %v", h.BoxInfo.Type)
	}

	return box, nil
}

// Presentation is timed sequence of video/audio samples.
type Presentation struct {
	Tracks []*Track
}

// Unmarshal decodes a Presentation.
func (p *Presentation) Unmarshal(r io.ReadSeeker) error {
	type readState int

	const (
		waitingMoov readState = iota
		waitingMvhd
		waitingTrak
		waitingEdts
		waitingElst
		waitingTkhd
		waitingMdhd
		waitingStsd
		readingCodec
		waitingSamples
		waitingSampleProps
	)

	type chunk struct {
		sampleCount int
		offset      uint64
	}

	var state readState
	var stscReceived bool
	var stszReceived bool
	var stcoReceived bool
	var trackDuration uint64
	var trackDurationV1 bool
	var curTrack *Track
	var codecBoxesReader *imp4.CodecBoxesReader
	var curChunks []*chunk
	var curSampleSizes []uint32

	fileSize, err := readerSize(r)
	if err != nil {
		return err
	}

	if _, err = r.Seek(4, io.SeekStart); err != nil {
		return err
	}

	var magicBytes [4]byte
	if _, err = io.ReadFull(r, magicBytes[:]); err != nil {
		return err
	}

	if string(magicBytes[:]) != "ftyp" {
		return fmt.Errorf("invalid magic bytes: %v", magicBytes)
	}

	_, err = amp4.ReadBoxStructure(r, func(h *amp4.ReadHandle) (any, error) {
		if state == readingCodec {
			ret, err2 := codecBoxesReader.Read(h)
			if err2 != nil {
				if errors.Is(err2, imp4.ErrReadEnded) {
					if codecBoxesReader.Codec != nil {
						curTrack.Codec = codecBoxesReader.Codec
					} else {
						p.Tracks = p.Tracks[:len(p.Tracks)-1]
					}
					state = waitingSamples
				} else {
					return nil, err2
				}
			} else {
				return ret, nil
			}
		}

		switch h.BoxInfo.Type.String() {
		case "ftyp":
			if h.BoxInfo.Offset != 0 {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

		case "moov":
			if state != waitingMoov {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			state = waitingMvhd
			return boundedExpand(h)

		case "mvhd":
			if state != waitingMvhd {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			state = waitingTrak
			return boundedExpand(h)

		case "trak":
			if state != waitingTrak && (state != waitingSampleProps || !stcoReceived) {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			if len(p.Tracks) >= maxTracks {
				return nil, fmt.Errorf("too many tracks")
			}

			curTrack = &Track{}
			curChunks = nil
			curSampleSizes = nil
			p.Tracks = append(p.Tracks, curTrack)
			state = waitingTkhd
			stscReceived = false
			stszReceived = false
			stcoReceived = false
			return boundedExpand(h)

		case "tkhd":
			if state != waitingTkhd {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			box, _, err2 := h.ReadPayload()
			if err2 != nil {
				return nil, err2
			}
			tkhd := box.(*amp4.Tkhd)

			curTrack.ID = int(tkhd.TrackID)
			state = waitingEdts

		case "edts":
			if state != waitingEdts {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			state = waitingElst
			return boundedExpand(h)

		case "elst":
			if state != waitingElst {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			state = waitingMdhd

		case "mdia":
			// edts is optional (ISO/IEC 14496-12, 8.6.5)
			if state != waitingEdts && state != waitingMdhd {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			state = waitingMdhd
			return boundedExpand(h)

		case "mdhd":
			if state != waitingMdhd {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			box, _, err2 := h.ReadPayload()
			if err2 != nil {
				return nil, err2
			}
			mdhd := box.(*amp4.Mdhd)

			if mdhd.Timescale == 0 {
				return nil, fmt.Errorf("invalid timescale")
			}

			curTrack.TimeScale = mdhd.Timescale
			trackDuration = mdhd.GetDuration()
			trackDurationV1 = mdhd.GetVersion() == 1
			state = waitingStsd

		case "minf", "stbl":
			if state != waitingStsd {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			return boundedExpand(h)

		case "stsd":
			if state != waitingStsd {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			codecBoxesReader = &imp4.CodecBoxesReader{}
			state = readingCodec
			return boundedExpand(h)

		case "stts":
			if state != waitingSamples {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			box, err2 := safeReadSampleTablePayload(h, r, 8, 0, maxSamples)
			if err2 != nil {
				return nil, err2
			}
			stts := box.(*amp4.Stts)

			total := uint64(totalSamples(p.Tracks))

			for _, entry := range stts.Entries {
				total += uint64(entry.SampleCount)
				if total > maxSamples {
					return nil, fmt.Errorf("max samples reached")
				}

				for range entry.SampleCount {
					curTrack.Samples = append(curTrack.Samples, &Sample{
						Duration: entry.SampleDelta,
					})
				}
			}

			sampleDuration := uint64(0)
			for _, sa := range curTrack.Samples {
				sampleDuration += uint64(sa.Duration)
			}

			curTrack.TimeOffset = int32(trackDuration) - int32(sampleDuration)

			// check only version 1 durations, since version 0 durations
			// written by previous versions of Marshal may have wrapped around.
			if trackDurationV1 {
				timeOffset := int64(trackDuration) - int64(sampleDuration)
				if trackDuration > math.MaxInt64 || timeOffset < math.MinInt32 || timeOffset > math.MaxInt32 {
					return nil, fmt.Errorf("invalid duration")
				}
			}

			state = waitingSampleProps

		case "stss":
			if state != waitingSampleProps {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			box, err2 := safeReadSampleTablePayload(h, r, 4, 0, len(curTrack.Samples))
			if err2 != nil {
				return nil, err2
			}
			stss := box.(*amp4.Stss)

			for _, sample := range curTrack.Samples {
				sample.IsNonSyncSample = true
			}

			for _, number := range stss.SampleNumber {
				if number == 0 || uint64(number) > uint64(len(curTrack.Samples)) {
					return nil, fmt.Errorf("invalid stss")
				}
				curTrack.Samples[number-1].IsNonSyncSample = false
			}

		case "ctts":
			if state != waitingSampleProps {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			box, err2 := safeReadSampleTablePayload(h, r, 8, 0, len(curTrack.Samples))
			if err2 != nil {
				return nil, err2
			}
			ctts := box.(*amp4.Ctts)

			n := 0

			for i, entry := range ctts.Entries {
				if (n + int(entry.SampleCount)) > len(curTrack.Samples) {
					return nil, fmt.Errorf("invalid ctts")
				}

				for range entry.SampleCount {
					curTrack.Samples[n].PTSOffset = int32(ctts.GetSampleOffset(i))
					n++
				}
			}

		case "stsc":
			if state != waitingSampleProps || stscReceived {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			box, err2 := safeReadSampleTablePayload(h, r, 12, 0, len(curTrack.Samples))
			if err2 != nil {
				return nil, err2
			}
			stsc := box.(*amp4.Stsc)

			if len(stsc.Entries) != 0 {
				sampleCount := 0

				for i, entry := range stsc.Entries {
					if entry.SamplesPerChunk == 0 {
						return nil, fmt.Errorf("invalid stsc")
					}

					var chunkCount uint32
					if i != (len(stsc.Entries) - 1) {
						chunkCount = stsc.Entries[i+1].FirstChunk - entry.FirstChunk
					} else {
						remaining := len(curTrack.Samples) - sampleCount
						if (remaining % int(entry.SamplesPerChunk)) != 0 {
							return nil, fmt.Errorf("invalid stsc")
						}
						chunkCount = uint32(remaining / int(entry.SamplesPerChunk))
					}

					if (uint64(len(curChunks)) + uint64(chunkCount)) > uint64(len(curTrack.Samples)) {
						return nil, fmt.Errorf("invalid stsc")
					}

					for range chunkCount {
						if (sampleCount + int(entry.SamplesPerChunk)) > len(curTrack.Samples) {
							return nil, fmt.Errorf("invalid stsc")
						}

						curChunks = append(curChunks, &chunk{
							sampleCount: int(entry.SamplesPerChunk),
						})

						sampleCount += int(entry.SamplesPerChunk)
					}
				}
			}

			stscReceived = true

		case "stsz":
			if state != waitingSampleProps || stszReceived {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			sampleCount := len(curTrack.Samples)

			box, err2 := safeReadSampleTablePayload(h, r, 4, sampleCount, sampleCount)
			if err2 != nil {
				return nil, err2
			}
			stsz := box.(*amp4.Stsz)

			if int(stsz.SampleCount) != len(curTrack.Samples) {
				return nil, fmt.Errorf("invalid stsz")
			}

			if stsz.SampleSize != 0 {
				curSampleSizes = make([]uint32, stsz.SampleCount)
				for i := range curSampleSizes {
					curSampleSizes[i] = stsz.SampleSize
				}
			} else {
				curSampleSizes = stsz.EntrySize
			}

			stszReceived = true

		case "stco", "co64":
			if state != waitingSampleProps || !stszReceived || stcoReceived {
				return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
			}

			entrySize := uint64(4)
			if h.BoxInfo.Type == amp4.BoxTypeCo64() {
				entrySize = 8
			}
			chunkCount := len(curChunks)

			box, err2 := safeReadSampleTablePayload(h, r, entrySize, chunkCount, chunkCount)
			if err2 != nil {
				return nil, err2
			}

			switch b := box.(type) {
			case *amp4.Stco:
				for i, chunk := range curChunks {
					chunk.offset = uint64(b.ChunkOffset[i])
				}

			case *amp4.Co64:
				for i, chunk := range curChunks {
					chunk.offset = b.ChunkOffset[i]
				}
			}

			i := 0

			for _, chunk := range curChunks {
				off := chunk.offset

				for range chunk.sampleCount {
					sampleSize := curSampleSizes[i]
					sampleOffset := off

					if sampleSize == 0 || sampleOffset > fileSize || uint64(sampleSize) > fileSize-sampleOffset {
						return nil, fmt.Errorf("invalid sample size")
					}

					curTrack.Samples[i].PayloadSize = sampleSize

					curTrack.Samples[i].GetPayload = func() ([]byte, error) {
						_, err3 := r.Seek(int64(sampleOffset), io.SeekStart)
						if err3 != nil {
							return nil, err3
						}

						buf := make([]byte, sampleSize)
						_, err3 = io.ReadFull(r, buf)
						return buf, err3
					}

					off += uint64(sampleSize)
					i++
				}
			}

			stcoReceived = true

		case "mvex":
			return nil, fmt.Errorf("fragmented MP4 files are not supported")
		}

		return nil, nil
	})
	if err != nil {
		return err
	}

	if state != waitingTrak && (state != waitingSampleProps || !stcoReceived) {
		return fmt.Errorf("parse error")
	}

	if len(p.Tracks) == 0 {
		return fmt.Errorf("no tracks found")
	}

	return nil
}

// Marshal encodes a Presentation.
func (p Presentation) Marshal(w io.Writer) error {
	/*
		|ftyp|
		|moov|
		|    |mvhd|
		|    |trak|
		|    |trak|
		|    |....|
		|mdat|
	*/

	dataSize, sortedSamples := p.sortSamples()

	err := p.marshalFtypAndMoov(w)
	if err != nil {
		return err
	}

	return p.marshalMdat(w, dataSize, sortedSamples)
}

func (p *Presentation) sortSamples() (uint32, []*Sample) {
	sampleCount := 0
	for _, track := range p.Tracks {
		sampleCount += len(track.Samples)
	}

	processedSamples := make([]int, len(p.Tracks))
	elapsed := make([]int64, len(p.Tracks))
	offset := uint32(0)
	sortedSamples := make([]*Sample, sampleCount)
	pos := 0

	for i, track := range p.Tracks {
		elapsed[i] = int64(track.TimeOffset)
	}

	for {
		bestTrack := -1
		var bestElapsed time.Duration

		for i, track := range p.Tracks {
			if processedSamples[i] < len(track.Samples) {
				elapsedGo := durationMp4ToGo(elapsed[i], track.TimeScale)

				if bestTrack == -1 || elapsedGo < bestElapsed {
					bestTrack = i
					bestElapsed = elapsedGo
				}
			}
		}

		if bestTrack == -1 {
			break
		}

		sample := p.Tracks[bestTrack].Samples[processedSamples[bestTrack]]
		sample.offset = offset

		processedSamples[bestTrack]++
		elapsed[bestTrack] += int64(sample.Duration)
		offset += sample.PayloadSize
		sortedSamples[pos] = sample
		pos++
	}

	return offset, sortedSamples
}

func (p *Presentation) marshalFtypAndMoov(w io.Writer) error {
	var outBuf seekablebuffer.Buffer
	mw := &imp4.Writer{W: &outBuf}
	mw.Initialize()

	_, err := mw.WriteBox(&amp4.Ftyp{ // <ftyp/>
		MajorBrand:   [4]byte{'i', 's', 'o', 'm'},
		MinorVersion: 1,
		CompatibleBrands: []amp4.CompatibleBrandElem{
			{CompatibleBrand: [4]byte{'i', 's', 'o', 'm'}},
			{CompatibleBrand: [4]byte{'i', 's', 'o', '2'}},
			{CompatibleBrand: [4]byte{'m', 'p', '4', '1'}},
			{CompatibleBrand: [4]byte{'m', 'p', '4', '2'}},
		},
	})
	if err != nil {
		return err
	}

	_, err = mw.WriteBoxStart(&amp4.Moov{}) // <moov>
	if err != nil {
		return err
	}

	mvhd := &amp4.Mvhd{ // <mvhd/>
		Timescale:   globalTimescale,
		Rate:        65536,
		Volume:      256,
		Matrix:      [9]int32{0x00010000, 0, 0, 0, 0x00010000, 0, 0, 0, 0x40000000},
		NextTrackID: uint32(len(p.Tracks) + 1),
	}
	mvhdOffset, err := mw.WriteBox(mvhd)
	if err != nil {
		return err
	}

	stcos := make([]*amp4.Stco, len(p.Tracks))
	stcosOffsets := make([]int, len(p.Tracks))

	for i, track := range p.Tracks {
		var res *headerTrackMarshalResult
		res, err = track.marshal(mw)
		if err != nil {
			return err
		}

		stcos[i] = res.stco
		stcosOffsets[i] = res.stcoOffset

		if res.presentationDuration > mvhd.DurationV0 {
			mvhd.DurationV0 = res.presentationDuration
		}
	}

	err = mw.RewriteBox(mvhdOffset, mvhd)
	if err != nil {
		return err
	}

	err = mw.WriteBoxEnd() // </moov>
	if err != nil {
		return err
	}

	moovEndOffset, err := outBuf.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}

	dataOffset := moovEndOffset + 8

	for i := range p.Tracks {
		for j := range stcos[i].ChunkOffset {
			stcos[i].ChunkOffset[j] += uint32(dataOffset)
		}

		err = mw.RewriteBox(stcosOffsets[i], stcos[i])
		if err != nil {
			return err
		}
	}

	_, err = w.Write(outBuf.Bytes())
	return err
}

func (p *Presentation) marshalMdat(w io.Writer, dataSize uint32, sortedSamples []*Sample) error {
	mdatSize := uint32(8) + dataSize

	var buf [4]byte
	binary.BigEndian.PutUint32(buf[:], mdatSize)
	_, err := w.Write(buf[:])
	if err != nil {
		return err
	}

	_, err = w.Write([]byte{'m', 'd', 'a', 't'})
	if err != nil {
		return err
	}

	for _, sa := range sortedSamples {
		var pl []byte
		pl, err = sa.GetPayload()
		if err != nil {
			return err
		}

		_, err = w.Write(pl)
		if err != nil {
			return err
		}
	}

	return nil
}
