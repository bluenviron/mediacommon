package mp4

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	amp4 "github.com/abema/go-mp4"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/ac3"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/av1"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/eac3"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/flac"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h265"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mp4/codecs"
)

// ErrReadEnded is returned when reading codec boxes has ended.
var ErrReadEnded = fmt.Errorf("OK")

func mpegVideoObjectType(config []byte) uint8 {
	if len(config) >= 12 && bytes.HasPrefix(config, []byte{0, 0, 1, 0xB3}) {
		for i := 4; i+4 < len(config); i++ {
			if bytes.HasPrefix(config[i:], []byte{0, 0, 1, 0xB5}) && config[i+4]>>4 == 1 {
				return ObjectTypeIndicationVisualISO1318part2Main
			}
		}
		return ObjectTypeIndicationVisualISO11172part2
	}

	// Keep the legacy MPEG-2 object type if Config does not contain a complete base sequence header.
	return ObjectTypeIndicationVisualISO1318part2Main
}

func boolToUint8(v bool) uint8 {
	if v {
		return 1
	}
	return 0
}

func validVP9Level(level uint8) bool {
	// https://www.webmproject.org/vp9/mp4/
	switch level {
	case 0, 10, 11, 20, 21, 30, 31, 40, 41, 50, 51, 52, 60, 61, 62:
		return true
	default:
		return false
	}
}

func av1FindSequenceHeader(buf []byte) ([]byte, error) {
	var tu av1.Bitstream
	err := tu.Unmarshal(buf)
	if err != nil {
		return nil, err
	}

	for _, obu := range tu {
		typ := av1.OBUType((obu[0] >> 3) & 0b1111)
		if typ == av1.OBUTypeSequenceHeader {
			return obu, nil
		}
	}

	return nil, fmt.Errorf("AV1 sequence header not found")
}

func h264FindParams(avcc *amp4.AVCDecoderConfiguration) ([]byte, []byte, error) {
	if len(avcc.SequenceParameterSets) > 1 || len(avcc.PictureParameterSets) > 1 {
		return nil, nil, fmt.Errorf("multiple H264 parameters are not supported")
	}

	if len(avcc.SequenceParameterSets) == 0 || len(avcc.SequenceParameterSets[0].NALUnit) == 0 ||
		len(avcc.PictureParameterSets) == 0 || len(avcc.PictureParameterSets[0].NALUnit) == 0 {
		return nil, nil, fmt.Errorf("H264 parameters not provided")
	}

	sps := avcc.SequenceParameterSets[0].NALUnit
	var spsp h264.SPS
	err := spsp.Unmarshal(sps)
	if err != nil {
		return nil, nil, fmt.Errorf("unable to parse H264 SPS: %w", err)
	}

	return sps, avcc.PictureParameterSets[0].NALUnit, nil
}

func h265FindParams(hvcc *amp4.HvcC) ([]byte, []byte, []byte, error) {
	var vps []byte
	var sps []byte
	var pps []byte

	for _, arr := range hvcc.NaluArrays {
		switch h265.NALUType(arr.NaluType) {
		case h265.NALUType_VPS_NUT, h265.NALUType_SPS_NUT, h265.NALUType_PPS_NUT:
			if len(arr.Nalus) != 1 {
				return nil, nil, nil, fmt.Errorf("multiple H265 parameters are not supported")
			}

			if len(arr.Nalus[0].NALUnit) == 0 {
				return nil, nil, nil, fmt.Errorf("H265 parameter not provided")
			}

			switch h265.NALUType(arr.NaluType) {
			case h265.NALUType_VPS_NUT:
				if vps != nil {
					return nil, nil, nil, fmt.Errorf("multiple H265 VPS are not supported")
				}
				vps = arr.Nalus[0].NALUnit

			case h265.NALUType_SPS_NUT:
				if sps != nil {
					return nil, nil, nil, fmt.Errorf("multiple H265 SPS are not supported")
				}
				sps = arr.Nalus[0].NALUnit

				// a valid SPS is required to marshal the codec back
				var spsp h265.SPS
				err := spsp.Unmarshal(sps)
				if err != nil {
					return nil, nil, nil, fmt.Errorf("unable to parse H265 SPS: %w", err)
				}

			case h265.NALUType_PPS_NUT:
				if pps != nil {
					return nil, nil, nil, fmt.Errorf("multiple H265 PPS are not supported")
				}
				pps = arr.Nalus[0].NALUnit
			}
		}
	}

	if vps == nil || sps == nil || pps == nil {
		return nil, nil, nil, fmt.Errorf("H265 parameters not provided")
	}

	return vps, sps, pps, nil
}

func esdsFindDecoderConf(descriptors []amp4.Descriptor) *amp4.DecoderConfigDescriptor {
	for _, desc := range descriptors {
		if desc.Tag == amp4.DecoderConfigDescrTag {
			return desc.DecoderConfigDescriptor
		}
	}
	return nil
}

func esdsFindDecoderSpecificInfo(descriptors []amp4.Descriptor) []byte {
	for _, desc := range descriptors {
		if desc.Tag == amp4.DecSpecificInfoTag {
			return desc.Data
		}
	}
	return nil
}

func boundedExpand(h *amp4.ReadHandle) ([]any, error) {
	if len(h.Path) >= 20 {
		return nil, fmt.Errorf("maximum MP4 box depth exceeded")
	}

	return h.Expand()
}

type readState int

const (
	initial readState = iota
	waitingAv1C
	waitingVpcC
	waitingHvcC
	waitingAvcC
	waitingVideoEsds
	waitingAudioEsds
	waitingDOps
	waitingDac3
	waitingDec3
	waitingPcmC
	waitingDfLa
	waitingAdditional
)

// CodecBoxesReader reads codec-related boxes.
type CodecBoxesReader struct {
	Codec codecs.Codec

	state        readState
	width        int
	height       int
	sampleRate   int
	channelCount int
}

// ReadCodecBoxes reads codec-related boxes.
func (r *CodecBoxesReader) Read(h *amp4.ReadHandle) (any, error) {
	if len(h.Path) < 7 {
		if r.state != waitingAdditional {
			return nil, fmt.Errorf("codec information not found")
		}

		return nil, ErrReadEnded
	}

	switch h.BoxInfo.Type.String() {
	// codecs not supported yet
	case "c608":
		if r.state != initial {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		r.state = waitingAdditional

	case "avc1":
		if r.state != initial {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		r.state = waitingAvcC
		return boundedExpand(h)

	case "avcC":
		if r.state != waitingAvcC {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		avcc := box.(*amp4.AVCDecoderConfiguration)

		sps, pps, err := h264FindParams(avcc)
		if err != nil {
			return nil, err
		}

		r.Codec = &codecs.H264{
			SPS: sps,
			PPS: pps,
		}

		r.state = waitingAdditional

	case "vp09":
		if r.state != initial {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		vp09 := box.(*amp4.VisualSampleEntry)

		if vp09.Width == 0 || vp09.Height == 0 {
			return nil, fmt.Errorf("VP9 parameters not provided")
		}

		r.width = int(vp09.Width)
		r.height = int(vp09.Height)
		r.state = waitingVpcC
		return boundedExpand(h)

	case "vpcC":
		if r.state != waitingVpcC {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		vpcc := box.(*amp4.VpcC)

		if vpcc.Profile > 3 {
			return nil, fmt.Errorf("invalid VP9 profile: %d", vpcc.Profile)
		}

		if !validVP9Level(vpcc.Level) {
			return nil, fmt.Errorf("invalid VP9 level: %d", vpcc.Level)
		}

		switch vpcc.BitDepth {
		case 8, 10, 12:
		default:
			return nil, fmt.Errorf("invalid VP9 bit depth: %d", vpcc.BitDepth)
		}

		if vpcc.ChromaSubsampling > 3 {
			return nil, fmt.Errorf("invalid VP9 chroma subsampling: %d", vpcc.ChromaSubsampling)
		}

		r.Codec = &codecs.VP9{
			Width:             r.width,
			Height:            r.height,
			Profile:           vpcc.Profile,
			Level:             vpcc.Level,
			BitDepth:          vpcc.BitDepth,
			ChromaSubsampling: vpcc.ChromaSubsampling,
			ColorRange:        vpcc.VideoFullRangeFlag != 0,
		}

		r.state = waitingAdditional

	case "hvc1", "hev1":
		if r.state != initial {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		r.state = waitingHvcC
		return boundedExpand(h)

	case "hvcC":
		if r.state != waitingHvcC {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		hvcc := box.(*amp4.HvcC)

		vps, sps, pps, err := h265FindParams(hvcc)
		if err != nil {
			return nil, err
		}

		r.Codec = &codecs.H265{
			VPS: vps,
			SPS: sps,
			PPS: pps,
		}

		r.state = waitingAdditional

	case "mp4a":
		if r.state != initial {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		mp4a := box.(*amp4.AudioSampleEntry)

		if mp4a.SampleRate%65536 != 0 {
			return nil, fmt.Errorf("invalid SampleRate: %g", float64(mp4a.SampleRate)/65536)
		}

		if mp4a.ChannelCount == 0 {
			return nil, fmt.Errorf("invalid ChannelCount: %d", mp4a.ChannelCount)
		}

		r.sampleRate = int(mp4a.SampleRate / 65536)
		r.channelCount = int(mp4a.ChannelCount)

		r.state = waitingAudioEsds
		return boundedExpand(h)

	case "av01":
		if r.state != initial {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		r.state = waitingAv1C
		return boundedExpand(h)

	case "av1C":
		if r.state != waitingAv1C {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		av1c := box.(*amp4.Av1C)

		sequenceHeader, err := av1FindSequenceHeader(av1c.ConfigOBUs)
		if err != nil {
			return nil, err
		}

		var parsed av1.SequenceHeader
		err = parsed.Unmarshal(sequenceHeader)
		if err != nil {
			return nil, err
		}

		r.Codec = &codecs.AV1{
			SequenceHeader: sequenceHeader,
		}

		r.state = waitingAdditional

	case "Opus":
		if r.state != initial {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		opus := box.(*amp4.AudioSampleEntry)

		if opus.SampleRate%65536 != 0 {
			return nil, fmt.Errorf("invalid Opus sample rate: %g", float64(opus.SampleRate)/65536)
		}

		r.state = waitingDOps
		return boundedExpand(h)

	case "dOps":
		if r.state != waitingDOps {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		dops := box.(*amp4.DOps)

		if dops.OutputChannelCount == 0 {
			return nil, fmt.Errorf("invalid Opus output channel count: 0")
		}

		switch dops.ChannelMappingFamily {
		case 0:

		case 1, 255:
			if dops.StreamCount == 0 {
				return nil, fmt.Errorf("invalid Opus stream count: 0")
			}

			if dops.CoupledCount > dops.StreamCount {
				return nil, fmt.Errorf("invalid Opus coupled count: %d", dops.CoupledCount)
			}

		default:
			return nil, fmt.Errorf("unsupported Opus channel mapping family: %d", dops.ChannelMappingFamily)
		}

		r.Codec = &codecs.Opus{
			ChannelCount:         int(dops.OutputChannelCount),
			ChannelMappingFamily: dops.ChannelMappingFamily,
			StreamCount:          dops.StreamCount,
			CoupledCount:         dops.CoupledCount,
			ChannelMapping:       dops.ChannelMapping,
		}

		r.state = waitingAdditional

	case "fLaC":
		if r.state != initial {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		entry := box.(*amp4.AudioSampleEntry)

		if entry.SampleRate%65536 != 0 {
			return nil, fmt.Errorf("invalid FLAC sample rate: %g", float64(entry.SampleRate)/65536)
		}

		r.state = waitingDfLa
		return boundedExpand(h)

	case "dfLa":
		if r.state != waitingDfLa {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		dfla := box.(*amp4.DfLa)

		const streamInfoSize = 34
		if len(dfla.Blocks) < 4+streamInfoSize {
			return nil, fmt.Errorf("FLAC dfLa box is too short")
		}

		if binary.BigEndian.Uint32(dfla.Blocks)&0x7fffffff != streamInfoSize {
			return nil, fmt.Errorf("FLAC dfLa box must start with a %d-byte STREAMINFO block", streamInfoSize)
		}

		var streamInfo flac.StreamInfo
		err = streamInfo.Unmarshal(dfla.Blocks[4 : 4+streamInfoSize])
		if err != nil {
			return nil, err
		}

		r.Codec = &codecs.FLAC{
			StreamInfo: &streamInfo,
		}

		r.state = waitingAdditional

	case "mp4v":
		if r.state != initial {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		mp4v := box.(*amp4.VisualSampleEntry)

		r.width = int(mp4v.Width)
		r.height = int(mp4v.Height)
		r.state = waitingVideoEsds
		return boundedExpand(h)

	case "esds":
		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		esds := box.(*amp4.Esds)

		conf := esdsFindDecoderConf(esds.Descriptors)
		if conf == nil {
			return nil, fmt.Errorf("unable to find decoder config")
		}

		switch r.state {
		case waitingVideoEsds:
			switch conf.ObjectTypeIndication {
			case ObjectTypeIndicationVisualISO14496part2:
				spec := esdsFindDecoderSpecificInfo(esds.Descriptors)
				if len(spec) == 0 {
					return nil, fmt.Errorf("unable to find decoder specific info")
				}

				r.Codec = &codecs.MPEG4Video{
					Config: spec,
				}

				r.state = waitingAdditional

			case ObjectTypeIndicationVisualISO11172part2, ObjectTypeIndicationVisualISO1318part2Main:
				spec := esdsFindDecoderSpecificInfo(esds.Descriptors)
				if len(spec) == 0 {
					return nil, fmt.Errorf("unable to find decoder specific info")
				}

				r.Codec = &codecs.MPEG1Video{
					Config: spec,
				}

				r.state = waitingAdditional

			case ObjectTypeIndicationVisualISO10918part1:
				if r.width == 0 || r.height == 0 {
					return nil, fmt.Errorf("M-JPEG parameters not provided")
				}

				r.Codec = &codecs.MJPEG{
					Width:  r.width,
					Height: r.height,
				}

				r.state = waitingAdditional

			default:
				return nil, fmt.Errorf("unsupported object type indication: 0x%.2x", conf.ObjectTypeIndication)
			}

		case waitingAudioEsds:
			switch conf.ObjectTypeIndication {
			case ObjectTypeIndicationAudioISO14496part3:
				spec := esdsFindDecoderSpecificInfo(esds.Descriptors)
				if len(spec) == 0 {
					return nil, fmt.Errorf("unable to find decoder specific info")
				}

				var c mpeg4audio.AudioSpecificConfig
				err = c.Unmarshal(spec)
				if err != nil {
					return nil, fmt.Errorf("invalid MPEG-4 Audio configuration: %w", err)
				}

				if c.ChannelConfig == 0 {
					return nil, fmt.Errorf("AAC channel configuration 0 is not supported (yet)")
				}

				r.Codec = &codecs.MPEG4Audio{
					Config: c,
				}

				r.state = waitingAdditional

			case ObjectTypeIndicationAudioISO11172part3:
				if r.sampleRate == 0 {
					return nil, fmt.Errorf("invalid MP4A sample rate: 0")
				}

				r.Codec = &codecs.MPEG1Audio{
					SampleRate:   r.sampleRate,
					ChannelCount: r.channelCount,
				}

				r.state = waitingAdditional

			default:
				return nil, fmt.Errorf("unsupported object type indication: 0x%.2x", conf.ObjectTypeIndication)
			}

		default:
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

	case "ac-3":
		if r.state != initial {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		r.state = waitingDac3
		return boundedExpand(h)

	case "dac3":
		if r.state != waitingDac3 {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		dac3 := box.(*amp4.Dac3)

		if dac3.Fscod > 2 {
			return nil, fmt.Errorf("invalid AC-3 fscod: %d", dac3.Fscod)
		}

		if dac3.Bsid > 8 {
			return nil, fmt.Errorf("invalid AC-3 bit stream identification: %d", dac3.Bsid)
		}

		if dac3.BitRateCode > 18 {
			return nil, fmt.Errorf("invalid AC-3 bit rate code: %d", dac3.BitRateCode)
		}

		lfeOn := dac3.LfeOn != 0

		r.Codec = &codecs.AC3{
			Fscod:        dac3.Fscod,
			Bsid:         dac3.Bsid,
			Bsmod:        dac3.Bsmod,
			Acmod:        dac3.Acmod,
			LfeOn:        lfeOn,
			BitRateCode:  dac3.BitRateCode,
			SampleRate:   ac3.SampleRate(dac3.Fscod),          //nolint:staticcheck
			ChannelCount: ac3.ChannelCount(dac3.Acmod, lfeOn), //nolint:staticcheck
		}

		r.state = waitingAdditional

	case "ec-3":
		if r.state != initial {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		r.state = waitingDec3
		return boundedExpand(h)

	case "dec3":
		if r.state != waitingDec3 {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		dec3 := box.(*amp4.Dec3)

		if dec3.NumIndSub != 0 {
			return nil, fmt.Errorf("multi-substream E-AC-3 content is not supported")
		}

		sub := dec3.IndSubs[0]
		if sub.Fscod > 2 {
			return nil, fmt.Errorf("invalid E-AC-3 fscod: %d", sub.Fscod)
		}

		if sub.Bsid != 16 {
			return nil, fmt.Errorf("unsupported bsid: %d", sub.Bsid)
		}

		if sub.NumDepSub > 8 {
			return nil, fmt.Errorf("invalid E-AC-3 dependent substream count: %d", sub.NumDepSub)
		}

		lfeOn := sub.LfeOn != 0
		channelCount, err := eac3.ChannelCount(sub.Acmod, lfeOn, sub.ChanLoc)
		if err != nil {
			return nil, err
		}

		r.Codec = &codecs.EAC3{
			Fscod:        sub.Fscod,
			DataRate:     dec3.DataRate,
			Asvc:         sub.Asvc != 0,
			Bsmod:        sub.Bsmod,
			Acmod:        sub.Acmod,
			LfeOn:        lfeOn,
			NumDepSub:    sub.NumDepSub,
			ChanLoc:      sub.ChanLoc,
			SampleRate:   eac3.SampleRate(sub.Fscod, 0), //nolint:staticcheck
			ChannelCount: channelCount,                  //nolint:staticcheck
		}

		r.state = waitingAdditional

	case "ipcm":
		if r.state != initial {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		ipcm := box.(*amp4.AudioSampleEntry)

		if ipcm.SampleRate%65536 != 0 || ipcm.SampleRate == 0 {
			return nil, fmt.Errorf("invalid LPCM sample rate: %g", float64(ipcm.SampleRate)/65536)
		}

		if ipcm.ChannelCount == 0 {
			return nil, fmt.Errorf("invalid LPCM channel count: 0")
		}

		r.sampleRate = int(ipcm.SampleRate / 65536)
		r.channelCount = int(ipcm.ChannelCount)

		r.state = waitingPcmC
		return boundedExpand(h)

	case "pcmC":
		if r.state != waitingPcmC {
			return nil, fmt.Errorf("unexpected box '%v'", h.BoxInfo.Type)
		}

		box, _, err := h.ReadPayload()
		if err != nil {
			return nil, err
		}
		pcmc := box.(*amp4.PcmC)

		switch pcmc.PCMSampleSize {
		case 8, 16, 24, 32:
		default:
			return nil, fmt.Errorf("unsupported LPCM bit depth: %d", pcmc.PCMSampleSize)
		}

		r.Codec = &codecs.LPCM{
			LittleEndian: (pcmc.FormatFlags & 0x01) != 0,
			BitDepth:     int(pcmc.PCMSampleSize),
			SampleRate:   r.sampleRate,
			ChannelCount: r.channelCount,
		}

		r.state = waitingAdditional
	}

	return nil, nil
}

// WriteCodecBoxes writes codec-related boxes.
func WriteCodecBoxes(w *Writer, codec codecs.Codec, trackID int, info *CodecInfo, avgBitrate, maxBitrate uint32) error {
	/*
		|av01| (AV1)
		|    |av1C|
		|vp09| (VP9)
		|    |vpcC|
		|hvc1| (H265)
		|    |hvcC|
		|avc1| (H264)
		|    |avcC|
		|mp4v| (MPEG-4/2/1 video, MJPEG)
		|    |esds|
		|Opus| (Opus)
		|    |dOps|
		|fLaC| (FLAC)
		|    |dfLa|
		|mp4a| (MPEG-4/1 audio)
		|    |esds|
		|ac-3| (AC-3)
		|    |dac3|
		|ec-3| (E-AC-3)
		|    |dec3|
		|ipcm| (LPCM)
		|    |pcmC|
	*/

	switch codec := codec.(type) {
	case *codecs.AV1:
		_, err := w.WriteBoxStart(&amp4.VisualSampleEntry{ // <av01>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeAv01(),
				},
				DataReferenceIndex: 1,
			},
			Width:           uint16(info.Width),
			Height:          uint16(info.Height),
			Horizresolution: 4718592,
			Vertresolution:  4718592,
			FrameCount:      1,
			Depth:           24,
			PreDefined3:     -1,
		})
		if err != nil {
			return err
		}

		var enc []byte
		enc, err = av1.Bitstream([][]byte{codec.SequenceHeader}).Marshal()
		if err != nil {
			return err
		}

		_, err = w.WriteBox(&amp4.Av1C{ // <av1C/>
			Marker:               1,
			Version:              1,
			SeqProfile:           info.AV1SequenceHeader.SeqProfile,
			SeqLevelIdx0:         info.AV1SequenceHeader.SeqLevelIdx[0],
			SeqTier0:             boolToUint8(info.AV1SequenceHeader.SeqTier[0]),
			HighBitdepth:         boolToUint8(info.AV1SequenceHeader.ColorConfig.HighBitDepth),
			TwelveBit:            boolToUint8(info.AV1SequenceHeader.ColorConfig.TwelveBit),
			Monochrome:           boolToUint8(info.AV1SequenceHeader.ColorConfig.MonoChrome),
			ChromaSubsamplingX:   boolToUint8(info.AV1SequenceHeader.ColorConfig.SubsamplingX),
			ChromaSubsamplingY:   boolToUint8(info.AV1SequenceHeader.ColorConfig.SubsamplingY),
			ChromaSamplePosition: uint8(info.AV1SequenceHeader.ColorConfig.ChromaSamplePosition),
			ConfigOBUs:           enc,
		})
		if err != nil {
			return err
		}

	case *codecs.VP9:
		if codec.Profile > 3 {
			return fmt.Errorf("invalid VP9 profile: %d", codec.Profile)
		}

		level := codec.Level
		if !validVP9Level(level) {
			return fmt.Errorf("invalid VP9 level: %d", level)
		}

		// TODO: remove in next major version
		if level == 0 {
			level = 10
		}

		switch codec.BitDepth {
		case 8, 10, 12:
		default:
			return fmt.Errorf("invalid VP9 bit depth: %d", codec.BitDepth)
		}

		if codec.ChromaSubsampling > 3 {
			return fmt.Errorf("invalid VP9 chroma subsampling: %d", codec.ChromaSubsampling)
		}

		_, err := w.WriteBoxStart(&amp4.VisualSampleEntry{ // <vp09>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeVp09(),
				},
				DataReferenceIndex: 1,
			},
			Width:           uint16(info.Width),
			Height:          uint16(info.Height),
			Horizresolution: 4718592,
			Vertresolution:  4718592,
			FrameCount:      1,
			Depth:           24,
			PreDefined3:     -1,
		})
		if err != nil {
			return err
		}

		_, err = w.WriteBox(&amp4.VpcC{ // <vpcC/>
			FullBox: amp4.FullBox{
				Version: 1,
			},
			Profile:            codec.Profile,
			Level:              level,
			BitDepth:           codec.BitDepth,
			ChromaSubsampling:  codec.ChromaSubsampling,
			VideoFullRangeFlag: boolToUint8(codec.ColorRange),
		})
		if err != nil {
			return err
		}

	case *codecs.H265:
		_, err := w.WriteBoxStart(&amp4.VisualSampleEntry{ // <hvc1>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeHvc1(),
				},
				DataReferenceIndex: 1,
			},
			Width:           uint16(info.Width),
			Height:          uint16(info.Height),
			Horizresolution: 4718592,
			Vertresolution:  4718592,
			FrameCount:      1,
			Depth:           24,
			PreDefined3:     -1,
		})
		if err != nil {
			return err
		}

		// general_constraint_indicator_flags are the 48 bits that follow
		// general_profile_compatibility_flag in profile_tier_level().
		// In the SPS RBSP, they are bytes 8-13 (2 bytes of NALU header, 1 byte of
		// sps_video_parameter_set_id / sps_max_sub_layers_minus1 / sps_temporal_id_nesting_flag,
		// 1 byte of general_profile_space / general_tier_flag / general_profile_idc,
		// 4 bytes of general_profile_compatibility_flag).
		// Length has already been checked by SPS.Unmarshal().
		var constraintIndicator [6]uint8
		copy(constraintIndicator[:], h264.EmulationPreventionRemove(codec.SPS)[8:14])

		_, err = w.WriteBox(&amp4.HvcC{ // <hvcC/>
			ConfigurationVersion:        1,
			GeneralProfileSpace:         info.H265SPS.ProfileTierLevel.GeneralProfileSpace,
			GeneralTierFlag:             info.H265SPS.ProfileTierLevel.GeneralTierFlag != 0,
			GeneralProfileIdc:           info.H265SPS.ProfileTierLevel.GeneralProfileIdc,
			GeneralProfileCompatibility: info.H265SPS.ProfileTierLevel.GeneralProfileCompatibilityFlag,
			GeneralConstraintIndicator:  constraintIndicator,
			GeneralLevelIdc:             info.H265SPS.ProfileTierLevel.GeneralLevelIdc,
			Reserved1:                   0b1111,
			// MinSpatialSegmentationIdc
			Reserved2: 0b111111,
			// ParallelismType
			Reserved3:            0b111111,
			ChromaFormatIdc:      uint8(info.H265SPS.ChromaFormatIdc),
			Reserved4:            0b11111,
			BitDepthLumaMinus8:   uint8(info.H265SPS.BitDepthLumaMinus8),
			Reserved5:            0b11111,
			BitDepthChromaMinus8: uint8(info.H265SPS.BitDepthChromaMinus8),
			// AvgFrameRate
			// ConstantFrameRate
			NumTemporalLayers:  (info.H265SPS.MaxSubLayersMinus1 + 1),
			TemporalIdNested:   boolToUint8(info.H265SPS.TemporalIDNestingFlag),
			LengthSizeMinusOne: 3,
			NumOfNaluArrays:    3,
			NaluArrays: []amp4.HEVCNaluArray{
				{
					NaluType: byte(h265.NALUType_VPS_NUT),
					NumNalus: 1,
					Nalus: []amp4.HEVCNalu{{
						Length:  uint16(len(codec.VPS)),
						NALUnit: codec.VPS,
					}},
				},
				{
					NaluType: byte(h265.NALUType_SPS_NUT),
					NumNalus: 1,
					Nalus: []amp4.HEVCNalu{{
						Length:  uint16(len(codec.SPS)),
						NALUnit: codec.SPS,
					}},
				},
				{
					NaluType: byte(h265.NALUType_PPS_NUT),
					NumNalus: 1,
					Nalus: []amp4.HEVCNalu{{
						Length:  uint16(len(codec.PPS)),
						NALUnit: codec.PPS,
					}},
				},
			},
		})
		if err != nil {
			return err
		}

	case *codecs.H264:
		_, err := w.WriteBoxStart(&amp4.VisualSampleEntry{ // <avc1>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeAvc1(),
				},
				DataReferenceIndex: 1,
			},
			Width:           uint16(info.Width),
			Height:          uint16(info.Height),
			Horizresolution: 4718592,
			Vertresolution:  4718592,
			FrameCount:      1,
			Depth:           24,
			PreDefined3:     -1,
		})
		if err != nil {
			return err
		}

		_, err = w.WriteBox(&amp4.AVCDecoderConfiguration{ // <avcc/>
			AnyTypeBox: amp4.AnyTypeBox{
				Type: amp4.BoxTypeAvcC(),
			},
			ConfigurationVersion:       1,
			Profile:                    info.H264SPS.ProfileIdc,
			ProfileCompatibility:       codec.SPS[2],
			Level:                      info.H264SPS.LevelIdc,
			Reserved:                   0b111111,
			LengthSizeMinusOne:         3,
			Reserved2:                  0b111,
			NumOfSequenceParameterSets: 1,
			SequenceParameterSets: []amp4.AVCParameterSet{
				{
					Length:  uint16(len(codec.SPS)),
					NALUnit: codec.SPS,
				},
			},
			NumOfPictureParameterSets: 1,
			PictureParameterSets: []amp4.AVCParameterSet{
				{
					Length:  uint16(len(codec.PPS)),
					NALUnit: codec.PPS,
				},
			},
		})
		if err != nil {
			return err
		}

	case *codecs.MPEG4Video: //nolint:dupl
		_, err := w.WriteBoxStart(&amp4.VisualSampleEntry{ // <mp4v>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeMp4v(),
				},
				DataReferenceIndex: 1,
			},
			Width:           uint16(info.Width),
			Height:          uint16(info.Height),
			Horizresolution: 4718592,
			Vertresolution:  4718592,
			FrameCount:      1,
			Depth:           24,
			PreDefined3:     -1,
		})
		if err != nil {
			return err
		}

		_, err = w.WriteBox(&amp4.Esds{ // <esds/>
			Descriptors: []amp4.Descriptor{
				{
					Tag:  amp4.ESDescrTag,
					Size: 32 + uint32(len(codec.Config)),
					ESDescriptor: &amp4.ESDescriptor{
						ESID: uint16(trackID),
					},
				},
				{
					Tag:  amp4.DecoderConfigDescrTag,
					Size: 18 + uint32(len(codec.Config)),
					DecoderConfigDescriptor: &amp4.DecoderConfigDescriptor{
						ObjectTypeIndication: ObjectTypeIndicationVisualISO14496part2,
						StreamType:           StreamTypeVisualStream,
						Reserved:             true,
						MaxBitrate:           maxBitrate,
						AvgBitrate:           avgBitrate,
					},
				},
				{
					Tag:  amp4.DecSpecificInfoTag,
					Size: uint32(len(codec.Config)),
					Data: codec.Config,
				},
				{
					Tag:  amp4.SLConfigDescrTag,
					Size: 1,
					Data: []byte{0x02},
				},
			},
		})
		if err != nil {
			return err
		}

	case *codecs.MPEG1Video: //nolint:dupl
		_, err := w.WriteBoxStart(&amp4.VisualSampleEntry{ // <mp4v>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeMp4v(),
				},
				DataReferenceIndex: 1,
			},
			Width:           uint16(info.Width),
			Height:          uint16(info.Height),
			Horizresolution: 4718592,
			Vertresolution:  4718592,
			FrameCount:      1,
			Depth:           24,
			PreDefined3:     -1,
		})
		if err != nil {
			return err
		}

		_, err = w.WriteBox(&amp4.Esds{ // <esds/>
			Descriptors: []amp4.Descriptor{
				{
					Tag:  amp4.ESDescrTag,
					Size: 32 + uint32(len(codec.Config)),
					ESDescriptor: &amp4.ESDescriptor{
						ESID: uint16(trackID),
					},
				},
				{
					Tag:  amp4.DecoderConfigDescrTag,
					Size: 18 + uint32(len(codec.Config)),
					DecoderConfigDescriptor: &amp4.DecoderConfigDescriptor{
						ObjectTypeIndication: mpegVideoObjectType(codec.Config),
						StreamType:           StreamTypeVisualStream,
						Reserved:             true,
						MaxBitrate:           maxBitrate,
						AvgBitrate:           avgBitrate,
					},
				},
				{
					Tag:  amp4.DecSpecificInfoTag,
					Size: uint32(len(codec.Config)),
					Data: codec.Config,
				},
				{
					Tag:  amp4.SLConfigDescrTag,
					Size: 1,
					Data: []byte{0x02},
				},
			},
		})
		if err != nil {
			return err
		}

	case *codecs.MJPEG: //nolint:dupl
		_, err := w.WriteBoxStart(&amp4.VisualSampleEntry{ // <mp4v>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeMp4v(),
				},
				DataReferenceIndex: 1,
			},
			Width:           uint16(info.Width),
			Height:          uint16(info.Height),
			Horizresolution: 4718592,
			Vertresolution:  4718592,
			FrameCount:      1,
			Depth:           24,
			PreDefined3:     -1,
		})
		if err != nil {
			return err
		}

		_, err = w.WriteBox(&amp4.Esds{ // <esds/>
			Descriptors: []amp4.Descriptor{
				{
					Tag:  amp4.ESDescrTag,
					Size: 27,
					ESDescriptor: &amp4.ESDescriptor{
						ESID: uint16(trackID),
					},
				},
				{
					Tag:  amp4.DecoderConfigDescrTag,
					Size: 13,
					DecoderConfigDescriptor: &amp4.DecoderConfigDescriptor{
						ObjectTypeIndication: ObjectTypeIndicationVisualISO10918part1,
						StreamType:           StreamTypeVisualStream,
						Reserved:             true,
						MaxBitrate:           maxBitrate,
						AvgBitrate:           avgBitrate,
					},
				},
				{
					Tag:  amp4.SLConfigDescrTag,
					Size: 1,
					Data: []byte{0x02},
				},
			},
		})
		if err != nil {
			return err
		}

	case *codecs.Opus:
		if codec.ChannelCount < 1 || codec.ChannelCount > 255 {
			return fmt.Errorf("invalid Opus output channel count: %d", codec.ChannelCount)
		}

		var channelCount uint16

		switch codec.ChannelMappingFamily {
		case 0:
			channelCount = uint16(codec.ChannelCount)

		case 1, 255:
			if codec.StreamCount == 0 {
				return fmt.Errorf("invalid Opus stream count: 0")
			}

			if codec.CoupledCount > codec.StreamCount {
				return fmt.Errorf("invalid Opus coupled count: %d", codec.CoupledCount)
			}

			channelCount = uint16(codec.StreamCount) + uint16(codec.CoupledCount)

			if len(codec.ChannelMapping) != codec.ChannelCount {
				return fmt.Errorf("invalid Opus channel mapping length: %d", len(codec.ChannelMapping))
			}

		default:
			return fmt.Errorf("unsupported Opus channel mapping family: %d", codec.ChannelMappingFamily)
		}

		dops := &amp4.DOps{ // <dOps/>
			OutputChannelCount:   uint8(codec.ChannelCount),
			PreSkip:              312,
			InputSampleRate:      48000,
			ChannelMappingFamily: codec.ChannelMappingFamily,
			StreamCount:          codec.StreamCount,
			CoupledCount:         codec.CoupledCount,
			ChannelMapping:       codec.ChannelMapping,
		}

		_, err := w.WriteBoxStart(&amp4.AudioSampleEntry{ // <Opus>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeOpus(),
				},
				DataReferenceIndex: 1,
			},
			ChannelCount: channelCount,
			SampleSize:   16,
			SampleRate:   48000 * 65536,
		})
		if err != nil {
			return err
		}

		_, err = w.WriteBox(dops)
		if err != nil {
			return err
		}

	case *codecs.FLAC:
		if codec.StreamInfo == nil {
			return fmt.Errorf("StreamInfo not provided")
		}

		_, err := w.WriteBoxStart(&amp4.AudioSampleEntry{ // <fLaC>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeFLaC(),
				},
				DataReferenceIndex: 1,
			},
			ChannelCount: uint16(codec.StreamInfo.ChannelCount),
			SampleSize:   uint16(codec.StreamInfo.BitDepth),
			SampleRate:   codec.StreamInfo.SampleRate * 65536,
		})
		if err != nil {
			return err
		}

		enc, err := codec.StreamInfo.Marshal()
		if err != nil {
			return err
		}

		// build METADATA_BLOCK_HEADER: is_last=1, block_type=0 (STREAMINFO), length=len(StreamInfo)
		blocks := make([]byte, 4, 4+len(enc))
		binary.BigEndian.PutUint32(blocks, 0x80000000|uint32(len(enc))&0xFFFFFF)
		blocks = append(blocks, enc...)

		_, err = w.WriteBox(&amp4.DfLa{ // <dfLa/>
			Blocks: blocks,
		})
		if err != nil {
			return err
		}

	case *codecs.MPEG4Audio:
		enc, err := codec.Config.Marshal()
		if err != nil {
			return err
		}

		var channelCount uint16
		if codec.Config.ChannelCount != 0 { //nolint:staticcheck
			channelCount = uint16(codec.Config.ChannelCount) //nolint:staticcheck
		} else {
			switch {
			case codec.Config.ChannelConfig >= 1 && codec.Config.ChannelConfig <= 6:
				channelCount = uint16(codec.Config.ChannelConfig)

			case codec.Config.ChannelConfig == 7:
				channelCount = 8
			}
		}

		if channelCount == 0 {
			return fmt.Errorf("MPEG-4 audio channelConfig = 0 is not supported (yet)")
		}

		_, err = w.WriteBoxStart(&amp4.AudioSampleEntry{ // <mp4a>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeMp4a(),
				},
				DataReferenceIndex: 1,
			},
			ChannelCount: channelCount,
			SampleSize:   16,
			SampleRate:   uint32(codec.Config.SampleRate * 65536),
		})
		if err != nil {
			return err
		}

		_, err = w.WriteBox(&amp4.Esds{ // <esds/>
			Descriptors: []amp4.Descriptor{
				{
					Tag:  amp4.ESDescrTag,
					Size: 32 + uint32(len(enc)),
					ESDescriptor: &amp4.ESDescriptor{
						ESID: uint16(trackID),
					},
				},
				{
					Tag:  amp4.DecoderConfigDescrTag,
					Size: 18 + uint32(len(enc)),
					DecoderConfigDescriptor: &amp4.DecoderConfigDescriptor{
						ObjectTypeIndication: ObjectTypeIndicationAudioISO14496part3,
						StreamType:           StreamTypeAudioStream,
						Reserved:             true,
						MaxBitrate:           maxBitrate,
						AvgBitrate:           avgBitrate,
					},
				},
				{
					Tag:  amp4.DecSpecificInfoTag,
					Size: uint32(len(enc)),
					Data: enc,
				},
				{
					Tag:  amp4.SLConfigDescrTag,
					Size: 1,
					Data: []byte{0x02},
				},
			},
		})
		if err != nil {
			return err
		}

	case *codecs.MPEG1Audio:
		if codec.SampleRate < 1 || codec.SampleRate > math.MaxUint16 {
			return fmt.Errorf("invalid MPEG-1/2 Audio sample rate: %d", codec.SampleRate)
		}

		if codec.ChannelCount < 1 || codec.ChannelCount > math.MaxUint16 {
			return fmt.Errorf("invalid MPEG-1/2 Audio channel count: %d", codec.ChannelCount)
		}

		_, err := w.WriteBoxStart(&amp4.AudioSampleEntry{ // <mp4a>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeMp4a(),
				},
				DataReferenceIndex: 1,
			},
			ChannelCount: uint16(codec.ChannelCount),
			SampleSize:   16,
			SampleRate:   uint32(codec.SampleRate) << 16,
		})
		if err != nil {
			return err
		}

		_, err = w.WriteBox(&amp4.Esds{ // <esds/>
			Descriptors: []amp4.Descriptor{
				{
					Tag:  amp4.ESDescrTag,
					Size: 27,
					ESDescriptor: &amp4.ESDescriptor{
						ESID: uint16(trackID),
					},
				},
				{
					Tag:  amp4.DecoderConfigDescrTag,
					Size: 13,
					DecoderConfigDescriptor: &amp4.DecoderConfigDescriptor{
						ObjectTypeIndication: ObjectTypeIndicationAudioISO11172part3,
						StreamType:           StreamTypeAudioStream,
						Reserved:             true,
						MaxBitrate:           maxBitrate,
						AvgBitrate:           avgBitrate,
					},
				},
				{
					Tag:  amp4.SLConfigDescrTag,
					Size: 1,
					Data: []byte{0x02},
				},
			},
		})
		if err != nil {
			return err
		}

	case *codecs.AC3:
		if codec.ChannelCount != 0 && codec.SampleRate != 0 { //nolint:staticcheck
			params, err := ac3.ParamsFromChannelCountAndSampleRate(codec.ChannelCount, codec.SampleRate) //nolint:staticcheck
			if err != nil {
				return err
			}

			codec.Fscod = params.Fscod
			codec.Acmod = params.Acmod
			codec.LfeOn = params.LfeOn
		}

		if codec.Fscod > 2 {
			return fmt.Errorf("invalid AC-3 fscod: %d", codec.Fscod)
		}

		if codec.Bsid > 8 {
			return fmt.Errorf("invalid AC-3 bit stream identification: %d", codec.Bsid)
		}

		if codec.Bsmod > 7 {
			return fmt.Errorf("invalid AC-3 bit stream mode: %d", codec.Bsmod)
		}

		if codec.Acmod > 7 {
			return fmt.Errorf("invalid AC-3 audio coding mode: %d", codec.Acmod)
		}

		if codec.BitRateCode > 18 {
			return fmt.Errorf("invalid AC-3 bit rate code: %d", codec.BitRateCode)
		}

		_, err := w.WriteBoxStart(&amp4.AudioSampleEntry{ // <ac-3>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeAC3(),
				},
				DataReferenceIndex: 1,
			},
			ChannelCount: uint16(ac3.ChannelCount(codec.Acmod, codec.LfeOn)),
			SampleSize:   16,
			SampleRate:   uint32(ac3.SampleRate(codec.Fscod)) << 16,
		})
		if err != nil {
			return err
		}

		_, err = w.WriteBox(&amp4.Dac3{ // <dac3/>
			Fscod:       codec.Fscod,
			Bsid:        codec.Bsid,
			Bsmod:       codec.Bsmod,
			Acmod:       codec.Acmod,
			LfeOn:       boolToUint8(codec.LfeOn),
			BitRateCode: codec.BitRateCode,
		})
		if err != nil {
			return err
		}

	case *codecs.EAC3:
		if codec.SampleRate != 0 && codec.ChannelCount != 0 { //nolint:staticcheck
			params, err := eac3.ParamsFromChannelCountAndSampleRate(codec.ChannelCount, codec.SampleRate) //nolint:staticcheck
			if err != nil {
				return err
			}

			codec.Fscod = params.Fscod
			codec.Acmod = params.Acmod
			codec.LfeOn = params.LfeOn
			codec.NumDepSub = params.NumDepSub
			codec.ChanLoc = params.ChanLoc
		}

		if codec.Fscod > 2 {
			return fmt.Errorf("invalid E-AC-3 fscod: %d", codec.Fscod)
		}

		if codec.DataRate > 8191 {
			return fmt.Errorf("invalid E-AC-3 data rate: %d", codec.DataRate)
		}

		if codec.Bsmod > 7 {
			return fmt.Errorf("invalid E-AC-3 bit stream mode: %d", codec.Bsmod)
		}

		if codec.Acmod > 7 {
			return fmt.Errorf("invalid E-AC-3 audio coding mode: %d", codec.Acmod)
		}

		if codec.NumDepSub > 8 {
			return fmt.Errorf("invalid E-AC-3 dependent substream count: %d", codec.NumDepSub)
		}

		if codec.ChanLoc > 511 || (codec.NumDepSub == 0 && codec.ChanLoc != 0) {
			return fmt.Errorf("invalid E-AC-3 channel location: %d", codec.ChanLoc)
		}

		channelCount, err := eac3.ChannelCount(codec.Acmod, codec.LfeOn, codec.ChanLoc)
		if err != nil {
			return err
		}

		_, err = w.WriteBoxStart(&amp4.AudioSampleEntry{ // <ec-3>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeEC3(),
				},
				DataReferenceIndex: 1,
			},
			ChannelCount: uint16(channelCount),
			SampleSize:   16,
			SampleRate:   uint32(eac3.SampleRate(codec.Fscod, 0)) << 16,
		})
		if err != nil {
			return err
		}

		_, err = w.WriteBox(&amp4.Dec3{
			DataRate:  codec.DataRate,
			NumIndSub: 0,
			IndSubs: []amp4.Dec3IndSub{{
				Fscod:     codec.Fscod,
				Bsid:      16,
				Asvc:      boolToUint8(codec.Asvc),
				Bsmod:     codec.Bsmod,
				Acmod:     codec.Acmod,
				LfeOn:     boolToUint8(codec.LfeOn),
				NumDepSub: codec.NumDepSub,
				ChanLoc:   codec.ChanLoc,
			}},
		})
		if err != nil {
			return err
		}

	case *codecs.LPCM:
		if codec.SampleRate < 1 || codec.SampleRate > math.MaxUint16 {
			return fmt.Errorf("invalid LPCM sample rate: %d", codec.SampleRate)
		}

		if codec.ChannelCount < 1 || codec.ChannelCount > math.MaxUint16 {
			return fmt.Errorf("invalid LPCM channel count: %d", codec.ChannelCount)
		}

		switch codec.BitDepth {
		case 8, 16, 24, 32:
		default:
			return fmt.Errorf("unsupported LPCM bit depth: %d", codec.BitDepth)
		}

		_, err := w.WriteBoxStart(&amp4.AudioSampleEntry{ // <ipcm>
			SampleEntry: amp4.SampleEntry{
				AnyTypeBox: amp4.AnyTypeBox{
					Type: amp4.BoxTypeIpcm(),
				},
				DataReferenceIndex: 1,
			},
			ChannelCount: uint16(codec.ChannelCount),
			SampleSize:   uint16(codec.BitDepth), // FFmpeg leaves this to 16 instead of using real bit depth
			SampleRate:   uint32(codec.SampleRate) << 16,
		})
		if err != nil {
			return err
		}

		_, err = w.WriteBox(&amp4.PcmC{ // <pcmC/>
			FormatFlags: func() uint8 {
				if codec.LittleEndian {
					return 1
				}
				return 0
			}(),
			PCMSampleSize: uint8(codec.BitDepth),
		})
		if err != nil {
			return err
		}

	default:
		return fmt.Errorf("unsupported codec: %T", codec)
	}

	return nil
}
