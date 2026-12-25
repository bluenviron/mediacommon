package fmp4

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"

	amp4 "github.com/abema/go-mp4"
)

func readTrunSampleCount(rawBox []byte, headerSize int) (uint32, bool) {
	offset := headerSize + 4 // skip version and flags
	if len(rawBox) < offset+4 {
		return 0, false
	}
	return binary.BigEndian.Uint32(rawBox[offset:]), true
}

// Parts is a sequence of fMP4 parts.
type Parts []*Part

// Unmarshal decodes one or more fMP4 parts.
func (ps *Parts) Unmarshal(byts []byte) error {
	type readState int

	const (
		waitingMoof readState = iota
		waitingMfhd
		waitingTraf
		waitingTfdtTfhdTrun
	)

	state := waitingMoof
	var curPart *Part
	var moofOffset uint64
	var curTrack *PartTrack
	var tfdt *amp4.Tfdt
	var tfhd *amp4.Tfhd
	var partSamples uint64

	_, err := amp4.ReadBoxStructure(bytes.NewReader(byts), func(h *amp4.ReadHandle) (any, error) {
		if h.BoxInfo.IsSupportedType() {
			switch h.BoxInfo.Type.String() {
			case "moof":
				if state != waitingMoof {
					return nil, fmt.Errorf("unexpected moof")
				}

				curPart = &Part{}
				partSamples = 0
				*ps = append(*ps, curPart)
				moofOffset = h.BoxInfo.Offset
				state = waitingMfhd
				return boundedExpand(h)

			case "mfhd":
				if state != waitingMfhd {
					return nil, fmt.Errorf("unexpected mfhd")
				}

				box, _, err := h.ReadPayload()
				if err != nil {
					return nil, err
				}
				mfhd := box.(*amp4.Mfhd)

				curPart.SequenceNumber = mfhd.SequenceNumber
				state = waitingTraf

			case "traf":
				if state != waitingTraf && state != waitingTfdtTfhdTrun {
					return nil, fmt.Errorf("unexpected traf")
				}

				if curTrack != nil {
					if tfdt == nil || tfhd == nil {
						return nil, fmt.Errorf("parse error")
					}
				}

				if len(curPart.Tracks) >= maxTracks {
					return nil, fmt.Errorf("too many tracks")
				}

				curTrack = &PartTrack{}
				curPart.Tracks = append(curPart.Tracks, curTrack)
				tfdt = nil
				tfhd = nil
				state = waitingTfdtTfhdTrun
				return boundedExpand(h)

			case "tfhd":
				if state != waitingTfdtTfhdTrun || tfhd != nil {
					return nil, fmt.Errorf("unexpected tfhd")
				}

				box, _, err := h.ReadPayload()
				if err != nil {
					return nil, err
				}
				tfhd = box.(*amp4.Tfhd)

				curTrack.ID = int(tfhd.TrackID)

			case "tfdt":
				if state != waitingTfdtTfhdTrun || tfdt != nil {
					return nil, fmt.Errorf("unexpected tfdt")
				}

				box, _, err := h.ReadPayload()
				if err != nil {
					return nil, err
				}
				tfdt = box.(*amp4.Tfdt)

				curTrack.BaseTime = tfdt.GetBaseMediaDecodeTime()

			case "trun":
				if state != waitingTfdtTfhdTrun || tfhd == nil {
					return nil, fmt.Errorf("unexpected trun")
				}

				// prevent RAM exhaustion due to unlimited Trun unmarshaling
				rawBox := byts[h.BoxInfo.Offset:]
				sampleCount, ok := readTrunSampleCount(rawBox, int(h.BoxInfo.HeaderSize))
				if !ok {
					return nil, fmt.Errorf("invalid trun box")
				}

				if partSamples+uint64(sampleCount) > maxSamplesPerPart {
					return nil, fmt.Errorf("sample count (%d) exceeds maximum (%d)",
						partSamples+uint64(sampleCount), maxSamplesPerPart)
				}

				box, _, err := h.ReadPayload()
				if err != nil {
					return nil, err
				}
				trun := box.(*amp4.Trun)
				partSamples += uint64(len(trun.Entries))

				if len(trun.Entries) != 0 {
					trunFlags := trun.GetFlags()
					if (trunFlags & trunFlagDataOffsetPreset) == 0 {
						return nil, fmt.Errorf("unsupported flags")
					}

					existing := len(curTrack.Samples)
					tmp := make([]*Sample, existing+len(trun.Entries))
					copy(tmp, curTrack.Samples)
					curTrack.Samples = tmp

					pos := uint64(trun.DataOffset) + moofOffset
					if uint64(len(byts)) < pos {
						return nil, fmt.Errorf("invalid data_offset / moof_offset")
					}

					ptr := byts[pos:]

					for i, e := range trun.Entries {
						s := &Sample{}

						if (trunFlags & trunFlagSampleDurationPresent) != 0 {
							s.Duration = e.SampleDuration
						} else {
							s.Duration = tfhd.DefaultSampleDuration
						}

						if trun.Version == 0 {
							s.PTSOffset = int32(e.SampleCompositionTimeOffsetV0)
						} else {
							s.PTSOffset = e.SampleCompositionTimeOffsetV1
						}

						var sampleFlags uint32
						switch {
						case (trunFlags & trunFlagSampleFlagsPresent) != 0:
							sampleFlags = e.SampleFlags
						case i == 0 && (trunFlags&trunFlagFirstSampleFlagsPresent) != 0:
							sampleFlags = trun.FirstSampleFlags
						default:
							sampleFlags = tfhd.DefaultSampleFlags
						}
						s.IsNonSyncSample = ((sampleFlags & sampleFlagIsNonSyncSample) != 0)

						var size uint32
						if (trunFlags & trunFlagSampleSizePresent) != 0 {
							size = e.SampleSize
						} else {
							size = tfhd.DefaultSampleSize
						}

						if size == 0 || len(ptr) < int(size) {
							return nil, fmt.Errorf("invalid sample size")
						}

						s.Payload = ptr[:size]
						ptr = ptr[size:]

						curTrack.Samples[existing+i] = s
					}
				}

			case "mdat":
				if state != waitingTraf && state != waitingTfdtTfhdTrun {
					return nil, fmt.Errorf("unexpected mdat")
				}

				if curTrack != nil {
					if tfdt == nil || tfhd == nil {
						return nil, fmt.Errorf("parse error")
					}
				}

				state = waitingMoof
			}
		}

		return nil, nil
	})
	if err != nil {
		return err
	}

	if state != waitingMoof {
		return fmt.Errorf("decode error")
	}

	return nil
}

// Marshal encodes a one or more fMP4 part.
func (ps Parts) Marshal(w io.WriteSeeker) error {
	for _, p := range ps {
		err := p.Marshal(w)
		if err != nil {
			return err
		}
	}
	return nil
}
