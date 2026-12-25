package h264

import (
	"bytes"
	"fmt"

	"github.com/bluenviron/mediacommon/v2/pkg/bits"
)

const (
	maxReorderedFrames = 10
	/*
		(max_size(first_mb_in_slice) + max_size(slice_type) + max_size(pic_parameter_set_id) +
		max_size(frame_num) + max_size(pic_order_cnt_lsb)) * 4 / 3 =
		(3 * max_size(golomb) + (max(Log2MaxFrameNumMinus4) + 4) / 8 + (max(Log2MaxPicOrderCntLsbMinus4) + 4) / 8) * 4 / 3 =
		(3 * 4 + 2 + 2) * 4 / 3 = 22,
		plus colour_plane_id (2 bits) and field_pic_flag (1 bit): 23
	*/
	maxBytesToGetPOC = 23
)

func parseSliceHeaderPrefix(buf []byte, sps *SPS) ([]byte, int, uint32, error) {
	buf = buf[1:]
	lb := min(len(buf), maxBytesToGetPOC)

	buf = EmulationPreventionRemove(buf[:lb])
	pos := 0

	_, err := bits.ReadGolombUnsigned(buf, &pos) // first_mb_in_slice
	if err != nil {
		return nil, 0, 0, err
	}

	_, err = bits.ReadGolombUnsigned(buf, &pos) // slice_type
	if err != nil {
		return nil, 0, 0, err
	}

	_, err = bits.ReadGolombUnsigned(buf, &pos) // pic_parameter_set_id
	if err != nil {
		return nil, 0, 0, err
	}

	if sps.SeparateColourPlaneFlag {
		_, err = bits.ReadBits(buf, &pos, 2) // colour_plane_id
		if err != nil {
			return nil, 0, 0, err
		}
	}

	frameNum, err := bits.ReadBits(buf, &pos, int(sps.Log2MaxFrameNumMinus4+4))
	if err != nil {
		return nil, 0, 0, err
	}

	return buf, pos, uint32(frameNum), nil
}

func parseFieldPicFlag(buf []byte, sps *SPS) (bool, error) {
	if sps.FrameMbsOnlyFlag {
		return false, nil
	}

	buf, pos, _, err := parseSliceHeaderPrefix(buf, sps)
	if err != nil {
		return false, err
	}

	return bits.ReadFlag(buf, &pos) // field_pic_flag
}

// this assumes that field_pic_flag is false.
func parseFrameNumAndPOC(buf []byte, sps *SPS, idr bool) (uint32, uint32, error) {
	buf, pos, frameNum, err := parseSliceHeaderPrefix(buf, sps)
	if err != nil {
		return 0, 0, err
	}

	if !sps.FrameMbsOnlyFlag {
		_, err = bits.ReadFlag(buf, &pos) // field_pic_flag
		if err != nil {
			return 0, 0, err
		}
	}

	if idr {
		_, err = bits.ReadGolombUnsigned(buf, &pos) // idr_pic_id
		if err != nil {
			return 0, 0, err
		}
	}

	picOrderCntLsb, err := bits.ReadBits(buf, &pos, int(sps.Log2MaxPicOrderCntLsbMinus4+4))
	if err != nil {
		return 0, 0, err
	}

	return frameNum, uint32(picOrderCntLsb), nil
}

func pictureOrderCountDiff(a uint32, b uint32, sps *SPS) int32 {
	maxVal := uint32(1 << (sps.Log2MaxPicOrderCntLsbMinus4 + 4))
	d := (a - b) & (maxVal - 1)
	if d > (maxVal / 2) {
		return int32(d) - int32(maxVal)
	}
	return int32(d)
}

// frameNumAfter returns the frame_num of the next frame. frame_num is increased after reference frames only.
func frameNumAfter(nalu []byte, frameNum uint32, sps *SPS) uint32 {
	if (nalu[0] & 0x60) == 0 { // nal_ref_idc
		return frameNum
	}
	return (frameNum + 1) & ((1 << (sps.Log2MaxFrameNumMinus4 + 4)) - 1)
}

// DTSExtractor computes DTS from PTS.
type DTSExtractor struct {
	sps           []byte
	spsp          *SPS
	prevDTSFilled bool
	prevDTS       int64

	pocInitialized  bool
	expectedPOC     uint32
	reorderedFrames int
	pause           int
	auCount         int
	pocIncrement    int
	prevPOC         uint32
	prevPrevPOC     uint32
	nextFrameNum    uint32
	ignorePOC       bool
}

// Initialize initializes a DTSExtractor.
func (d *DTSExtractor) Initialize() {
	d.pocIncrement = 2
}

// NewDTSExtractor allocates a DTSExtractor.
//
// Deprecated: replaced by DTSExtractor.Initialize.
func NewDTSExtractor() *DTSExtractor {
	d := &DTSExtractor{}
	d.Initialize()
	return d
}

func (d *DTSExtractor) resetPOCState() {
	d.pocInitialized = false
	d.expectedPOC = 0
	d.reorderedFrames = 0
	d.pause = 0
	d.auCount = 0
	d.pocIncrement = 2
	d.prevPOC = 0
	d.prevPrevPOC = 0
	d.nextFrameNum = 0
	d.ignorePOC = false
}

// dtsWithoutPOC computes DTS from PTS alone, until the next random access frame.
// It is used after lost frames, whose amount is not known, and when reordering exceeds maxReorderedFrames.
// The deeper the reordering, the slower DTS approaches PTS, in order to stay behind the next frames.
func (d *DTSExtractor) dtsWithoutPOC(pts int64) (int64, bool, error) {
	d.ignorePOC = true

	// a PTS behind the DTS means that reordering is deeper than expected.
	if pts < d.prevDTS {
		if d.reorderedFrames < maxReorderedFrames {
			d.reorderedFrames++
			d.pause++
		}
		return d.prevDTS + 90, true, nil
	}
	return d.prevDTS + (pts-d.prevDTS)/(2*int64(d.reorderedFrames)+1), false, nil
}

func (d *DTSExtractor) extractInner(au [][]byte, pts int64) (int64, bool, error) {
	var idr []byte
	var nonIDR []byte
	var seiRecoveryPoint bool
	var pictureBeforeSEIFound bool

outer:
	for _, nalu := range au {
		typ := NALUType(nalu[0] & 0x1F)

		switch typ {
		case NALUTypeSPS:
			if !bytes.Equal(d.sps, nalu) {
				var spsp SPS
				err := spsp.Unmarshal(nalu)
				if err != nil {
					return 0, false, fmt.Errorf("invalid SPS: %w", err)
				}
				d.sps = nalu
				d.spsp = &spsp
				d.resetPOCState()
			}

		case NALUTypeIDR:
			idr = nalu
			break outer

		case NALUTypeNonIDR:
			if nonIDR == nil {
				nonIDR = nalu
			}
			if seiRecoveryPoint && !pictureBeforeSEIFound {
				break outer
			}
			pictureBeforeSEIFound = true

		case NALUTypeSEI:
			if !pictureBeforeSEIFound && isSEIRecoveryPoint(nalu) {
				seiRecoveryPoint = true
			}
		}
	}

	if d.spsp == nil {
		return 0, false, fmt.Errorf("SPS not received yet")
	}

	switch d.spsp.PicOrderCntType {
	case 2:
		return pts, false, nil

	case 1:
		return 0, false, fmt.Errorf("pic_order_cnt_type = 1 is not supported yet")
	}

	// Interlaced streams (frame_mbs_only_flag = 0).
	// They can carry frame pictures and field pictures.
	// Frame pictures carry a frame POC and are handled like progressive ones.
	// Field pictures are not parsed yet and keep the historical behavior (DTS = PTS).
	if !d.spsp.FrameMbsOnlyFlag && (idr != nil || nonIDR != nil) {
		slice := idr
		if slice == nil {
			slice = nonIDR
		}

		isField, err := parseFieldPicFlag(slice, d.spsp)
		if err != nil {
			return 0, false, err
		}

		if isField {
			if idr != nil {
				d.resetPOCState()
			}
			return pts, false, nil
		}
	}

	if !d.pocInitialized && idr == nil && (pictureBeforeSEIFound || !seiRecoveryPoint || nonIDR == nil) {
		return 0, false, fmt.Errorf("random access frame not received yet")
	}

	var ptsDTSDiff int

	switch {
	case idr != nil:
		var err error
		_, d.expectedPOC, err = parseFrameNumAndPOC(idr, d.spsp, true)
		if err != nil {
			return 0, false, err
		}

		d.nextFrameNum = 1 // frame_num of an IDR is 0
		d.ignorePOC = false

		if d.pocIncrement == 2 {
			if (d.expectedPOC % 2) != 0 {
				d.pocIncrement = 1
			}

			d.auCount = 1
			d.prevPrevPOC = 0
			d.prevPOC = d.expectedPOC
		}

		ptsDTSDiff = 0

	case nonIDR != nil:
		if seiRecoveryPoint && !pictureBeforeSEIFound {
			// Like CRA in H265: initialize state from first frame after recovery point
			var frameNum uint32
			var err error
			frameNum, d.expectedPOC, err = parseFrameNumAndPOC(nonIDR, d.spsp, false)
			if err != nil {
				return 0, false, err
			}

			d.nextFrameNum = frameNumAfter(nonIDR, frameNum, d.spsp)
			d.ignorePOC = false

			if d.pocIncrement == 2 {
				if (d.expectedPOC % 2) != 0 {
					d.pocIncrement = 1
				}

				d.auCount = 1
				d.prevPrevPOC = 0
				d.prevPOC = d.expectedPOC
			}

			ptsDTSDiff = 0
		} else {
			frameNum, poc, err := parseFrameNumAndPOC(nonIDR, d.spsp, false)
			if err != nil {
				return 0, false, err
			}

			// a frame_num different from the expected one means that frames were lost, that frame_num was skipped or
			// reset on purpose (gaps_in_frame_num_value_allowed_flag, memory_management_control_operation 5),
			// or that there were field pictures in between, whose frame_num and POC are not tracked.
			if d.ignorePOC || frameNum != d.nextFrameNum {
				// an odd POC reveals the increment regardless of lost frames.
				if d.auCount < 5 && d.pocIncrement == 2 && (poc%2) != 0 {
					d.pocIncrement = 1
				}
				return d.dtsWithoutPOC(pts)
			}

			d.nextFrameNum = frameNumAfter(nonIDR, frameNum, d.spsp)

			if d.auCount < 5 && d.pocIncrement == 2 {
				if (poc % 2) != 0 {
					d.pocIncrement = 1
					d.expectedPOC /= 2

					if d.reorderedFrames != 0 {
						increase := d.reorderedFrames
						if (d.reorderedFrames + increase) > maxReorderedFrames {
							return d.dtsWithoutPOC(pts)
						}

						d.reorderedFrames += increase
						d.pause += increase
					}
				} else if d.auCount >= 2 && (poc%4) == 0 && poc == (d.prevPOC+4) && d.prevPOC == (d.prevPrevPOC+4) {
					d.pocIncrement = 4
					d.expectedPOC *= 2
				}

				d.auCount++
				d.prevPrevPOC = d.prevPOC
				d.prevPOC = poc
			}

			d.expectedPOC += uint32(d.pocIncrement)
			d.expectedPOC &= ((1 << (d.spsp.Log2MaxPicOrderCntLsbMinus4 + 4)) - 1)

			ptsDTSDiff = int(pictureOrderCountDiff(poc, d.expectedPOC, d.spsp)) / d.pocIncrement
		}

	default:
		return 0, false, fmt.Errorf("access unit doesn't contain an IDR or non-IDR NALU")
	}

	d.pocInitialized = true
	ptsDTSDiff += d.reorderedFrames

	switch {
	case ptsDTSDiff > (2*d.reorderedFrames + 1):
		increase := ptsDTSDiff - (2*d.reorderedFrames + 1)
		if (d.reorderedFrames + increase) > maxReorderedFrames {
			return d.dtsWithoutPOC(pts)
		}

		d.reorderedFrames += increase
		d.pause += increase
		ptsDTSDiff += increase

	case ptsDTSDiff < 0:
		increase := -ptsDTSDiff
		if (d.reorderedFrames + increase) > maxReorderedFrames {
			return d.dtsWithoutPOC(pts)
		}

		d.reorderedFrames += increase
		d.pause += increase
		ptsDTSDiff += increase
	}

	if d.pause > 0 {
		d.pause--
		if !d.prevDTSFilled {
			return pts, true, nil
		}
		return d.prevDTS + 90, true, nil
	}

	if !d.prevDTSFilled {
		return pts, true, nil
	}

	return d.prevDTS + (pts-d.prevDTS)/(int64(ptsDTSDiff)+1), false, nil
}

// Extract extracts the DTS of an access unit.
// AU is assumed to contain byte slices each with at least 1 byte.
func (d *DTSExtractor) Extract(au [][]byte, pts int64) (int64, error) {
	dts, skipChecks, err := d.extractInner(au, pts)
	if err != nil {
		return 0, err
	}

	if !skipChecks && dts > pts {
		return 0, fmt.Errorf("DTS is greater than PTS")
	}

	if d.prevDTSFilled && dts < d.prevDTS {
		return 0, fmt.Errorf("DTS is not monotonically increasing, was %v, now is %v",
			d.prevDTS, dts)
	}

	d.prevDTSFilled = true
	d.prevDTS = dts

	return dts, err
}
