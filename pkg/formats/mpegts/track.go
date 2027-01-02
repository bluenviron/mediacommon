package mpegts

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/asticode/go-astits"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/ac3"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/eac3"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts/codecs"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts/substructs"
)

const (
	opusIdentifier = 'O'<<24 | 'p'<<16 | 'u'<<8 | 's'
	bssdIdentifier = 'B'<<24 | 'S'<<16 | 'S'<<8 | 'D'
	klvaIdentifier = 'K'<<24 | 'L'<<16 | 'V'<<8 | 'A'
)

// MISB ST 1402, Table 4
const (
	metadataApplicationFormatGeneral            = 0x0100
	metadataApplicationFormatGeographicMetadata = 0x0101
	metadataApplicationFormatAnnotationMetadata = 0x0102
	metadataApplicationFormatStillImageOnDemand = 0x0103
)

// adtsWholeFramesLen returns the length of the part of buf that is made of whole ADTS frames.
// What follows is the start of a frame that ends in one of the next PES packets.
// If buf is not a valid ADTS stream, its entire length is returned,
// in order to let ADTSPackets.Unmarshal report the error.
func adtsWholeFramesLen(buf []byte) int {
	pos := 0

	for pos < len(buf) {
		if buf[pos] != 0xff || ((len(buf)-pos) >= 2 && (buf[pos+1]>>4) != 0x0f) {
			return len(buf)
		}

		// the frame length is not available yet
		if (len(buf) - pos) < 6 {
			break
		}

		frameLen := int(uint16(buf[pos+3]&0x03)<<11 | binary.BigEndian.Uint16(buf[pos+4:])>>5)
		if frameLen < 7 {
			return len(buf)
		}

		if (len(buf) - pos) < frameLen {
			break
		}

		pos += frameLen
	}

	return pos
}

func findMPEG4AudioConfig(dem *robustDemuxer, pid uint16) (*mpeg4audio.AudioSpecificConfig, error) {
	var buf []byte

	for {
		data, err := dem.nextData()
		if err != nil {
			return nil, err
		}

		if data.PES == nil || data.PID != pid {
			continue
		}

		// a frame can span PES packets
		buf = append(buf, data.PES.Data...)
		n := adtsWholeFramesLen(buf)
		if n == 0 {
			continue
		}

		var adtsPkts mpeg4audio.ADTSPackets
		err = adtsPkts.Unmarshal(buf[:n])
		if err != nil {
			return nil, fmt.Errorf("unable to decode ADTS: %w", err)
		}

		pkt := adtsPkts[0]
		return &mpeg4audio.AudioSpecificConfig{
			Type:          pkt.Type,
			SampleRate:    pkt.SampleRate,
			ChannelConfig: pkt.ChannelConfig,
			ChannelCount:  pkt.ChannelCount, //nolint:staticcheck
		}, nil
	}
}

// the configuration is not sent with every element and the stream might have been joined between two of them,
// therefore elements without a configuration are skipped.
func findMPEG4AudioLATMConfig(dem *robustDemuxer, pid uint16) (*mpeg4audio.StreamMuxConfig, error) {
	for {
		data, err := dem.nextData()
		if err != nil {
			return nil, err
		}

		if data.PES == nil || data.PID != pid {
			continue
		}

		var stream mpeg4audio.AudioSyncStream
		err = stream.Unmarshal(data.PES.Data)
		if err != nil {
			return nil, fmt.Errorf("unable to decode LATM: %w", err)
		}

		for _, element := range stream.AudioMuxElements {
			var ame mpeg4audio.AudioMuxElement
			ame.MuxConfigPresent = true
			err = ame.Unmarshal(element)
			if err != nil {
				if err.Error() == "no StreamMuxConfig available" {
					continue
				}
				return nil, fmt.Errorf("unable to decode LATM: %w", err)
			}

			if !ame.UseSameStreamMux {
				return ame.StreamMuxConfig, nil
			}
		}
	}
}

func findSMPTE302MCodec(dem *robustDemuxer, pid uint16) (*codecs.SMPTE302M, error) {
	for {
		data, err := dem.nextData()
		if err != nil {
			return nil, err
		}

		if data.PES == nil || data.PID != pid {
			continue
		}

		var pkt substructs.SMPTE302MPacket
		err = pkt.Unmarshal(data.PES.Data)
		if err != nil {
			return nil, fmt.Errorf("unable to decode SMPTE 302M: %w", err)
		}

		return &codecs.SMPTE302M{
			BitDepth:     pkt.BitDepth,
			ChannelCount: pkt.ChannelCount,
		}, nil
	}
}

func findAC3Parameters(dem *robustDemuxer, pid uint16) (int, int, error) {
	for {
		data, err := dem.nextData()
		if err != nil {
			return 0, 0, err
		}

		if data.PES == nil || data.PID != pid {
			continue
		}

		var syncInfo ac3.SyncInfo
		err = syncInfo.Unmarshal(data.PES.Data)
		if err != nil {
			return 0, 0, fmt.Errorf("invalid AC-3 frame: %w", err)
		}

		var bsi ac3.BSI
		err = bsi.Unmarshal(data.PES.Data[5:])
		if err != nil {
			return 0, 0, fmt.Errorf("invalid AC-3 frame: %w", err)
		}

		sampleRate := ac3.SampleRate(syncInfo.Fscod)
		channelCount := ac3.ChannelCount(bsi.Acmod, bsi.LfeOn)

		return sampleRate, channelCount, nil
	}
}

func findEAC3Parameters(dem *robustDemuxer, pid uint16) (int, int, error) {
	for {
		data, err := dem.nextData()
		if err != nil {
			return 0, 0, err
		}

		if data.PES == nil || data.PID != pid {
			continue
		}

		var syncInfo eac3.SyncInfo
		err = syncInfo.Unmarshal(data.PES.Data)
		if err != nil {
			return 0, 0, fmt.Errorf("invalid E-AC-3 frame: %w", err)
		}

		sampleRate := eac3.SampleRate(syncInfo.Fscod, syncInfo.Fscod2)
		channelCount, _ := eac3.ChannelCount(syncInfo.Acmod, syncInfo.Lfeon, 0) // at most 6 without dependent channels

		return sampleRate, channelCount, nil
	}
}

func findRegistrationIdentifier(descriptors []*astits.Descriptor) (uint32, bool) {
	ret := uint32(0)

	for _, sd := range descriptors {
		if sd.Registration != nil {
			// in case of multiple registrations, do not return anything
			if ret != 0 {
				return 0, false
			}
			ret = sd.Registration.FormatIdentifier
		}
	}

	if ret == 0 {
		return 0, false
	}

	return ret, true
}

func findKLVMetadataDescriptor(descriptors []*astits.Descriptor) *substructs.MetadataDescriptor {
	var ret *substructs.MetadataDescriptor
	for _, sd := range descriptors {
		if sd.Unknown != nil {
			if sd.Unknown.Tag == substructs.DescriptorTagMetadata {
				var dm substructs.MetadataDescriptor
				err := dm.Unmarshal(sd.Unknown.Content)
				if err != nil {
					continue
				}

				if dm.MetadataFormatIdentifier == klvaIdentifier {
					// in case of multiple metadata, do not return anything
					if ret != nil {
						return nil
					}
					ret = &dm
				}
			}
		}
	}
	return ret
}

func findDVBSubtitlingDescriptor(descriptors []*astits.Descriptor) []*astits.DescriptorSubtitlingItem {
	for _, sd := range descriptors {
		// Each item is eight bytes. astits can read past the descriptor to complete a partial item.
		if sd.Tag == astits.DescriptorTagSubtitling && sd.Subtitling != nil && sd.Length%8 == 0 {
			return sd.Subtitling.Items
		}
	}
	return nil
}

func findOpusAudioDescriptor(descriptors []*astits.Descriptor) (*substructs.OpusAudioDescriptor, error) {
	for _, sd := range descriptors {
		if sd.Extension != nil && sd.Extension.Tag == 0x80 && sd.Extension.Unknown != nil {
			var oad substructs.OpusAudioDescriptor
			err := oad.Unmarshal(*sd.Extension.Unknown)
			if err != nil {
				return nil, err
			}

			return &oad, nil
		}
	}
	return nil, fmt.Errorf("opus audio descriptor not found")
}

func findCodec(dem *robustDemuxer, es *astits.PMTElementaryStream) (codecs.Codec, error) {
	switch es.StreamType {
	// video

	case astits.StreamTypeH265Video:
		return &codecs.H265{}, nil

	case astits.StreamTypeH264Video:
		return &codecs.H264{}, nil

	case astits.StreamTypeMPEG4Video:
		return &codecs.MPEG4Video{}, nil

	case astits.StreamTypeMPEG2Video, astits.StreamTypeMPEG1Video:
		return &codecs.MPEG1Video{}, nil

		// audio

	case astits.StreamTypeAACAudio:
		conf, err := findMPEG4AudioConfig(dem, es.ElementaryPID)
		if err != nil {
			return nil, err
		}

		return &codecs.MPEG4Audio{
			Config: *conf,
		}, nil

	case astits.StreamTypeAACLATMAudio:
		conf, err := findMPEG4AudioLATMConfig(dem, es.ElementaryPID)
		if err != nil {
			return nil, err
		}

		return &codecs.MPEG4AudioLATM{
			StreamMuxConfig: *conf,
		}, nil

	case astits.StreamTypeMPEG1Audio:
		return &codecs.MPEG1Audio{}, nil

	case astits.StreamTypeAC3Audio:
		sampleRate, channelCount, err := findAC3Parameters(dem, es.ElementaryPID)
		if err != nil {
			return nil, err
		}

		return &codecs.AC3{
			SampleRate:   sampleRate,
			ChannelCount: channelCount,
		}, nil

	case astits.StreamTypeEAC3Audio:
		sampleRate, channelCount, err := findEAC3Parameters(dem, es.ElementaryPID)
		if err != nil {
			return nil, err
		}

		return &codecs.EAC3{
			SampleRate:   sampleRate,
			ChannelCount: channelCount,
		}, nil

		// other

	case astits.StreamTypePrivateData:
		if id, ok := findRegistrationIdentifier(es.ElementaryStreamDescriptors); ok {
			switch id {
			case opusIdentifier:
				desc, err := findOpusAudioDescriptor(es.ElementaryStreamDescriptors)
				if err != nil {
					return nil, fmt.Errorf("invalid Opus audio descriptor: %w", err)
				}

				return &codecs.Opus{
					Desc:         desc,
					ChannelCount: desc.ChannelCount(), //nolint:staticcheck
				}, nil

			case bssdIdentifier:
				return findSMPTE302MCodec(dem, es.ElementaryPID)

			case klvaIdentifier:
				return &codecs.KLV{
					Synchronous: false,
				}, nil
			}
		} else if items := findDVBSubtitlingDescriptor(es.ElementaryStreamDescriptors); items != nil {
			return &codecs.DVBSubtitle{
				Items: items,
			}, nil
		}

	case astits.StreamTypeMetadata:
		desc := findKLVMetadataDescriptor(es.ElementaryStreamDescriptors)
		if desc != nil {
			return &codecs.KLV{
				Synchronous: true,
			}, nil
		}
	}

	return &codecs.Unsupported{}, nil
}

// ac3ComponentType builds the DVB component_type byte for AC-3.
// Per ETSI EN 300 468, the AC3 descriptor uses a similar format to E-AC-3.
func ac3ComponentType(channels int, fullService bool) uint8 {
	var ct uint8

	// Set full_service_flag (bit 0)
	if fullService {
		ct |= 0x01
	}

	// Encode channel configuration in bits 3-1
	switch {
	case channels <= 2:
		ct |= (0x02 << 1) // 2ch stereo
	case channels <= 4:
		ct |= (0x05 << 1) // multichannel stereo
	default:
		ct |= (0x06 << 1) // multichannel surround (5.1, etc.)
	}

	return ct
}

// componentTypeFromConfig builds the DVB component_type byte.
// Per ETSI EN 300 468, table D.1:
// Bits 7-4: service_type_flag (0=complete main, 1=music/effects, etc.)
// Bits 3-1: number_of_channels mapping
// Bit 0: full_service_flag
//
// For E-AC-3, the component_type encodes channel configuration:
//
//	0x00-0x3F: Full service, complete main
//	Bits 2-0 encode channel config: 0=mono/stereo, 1=mono, 2=stereo, 3=2ch, etc.
func eac3ComponentType(channels int, fullService bool) uint8 {
	// Start with full service, complete main audio (bits 7-4 = 0000)
	var ct uint8

	// Set full_service_flag (bit 0)
	if fullService {
		ct |= 0x01
	}

	// Encode channel configuration in bits 3-1 (number_of_channels)
	// Per EN 300 468: 0=1-2ch, 1=mono, 2=2ch stereo, 3=2ch surround,
	//                 4=multichannel mono, 5=multichannel stereo, 6=multichannel surround
	switch {
	case channels <= 2:
		ct |= (0x02 << 1) // 2ch stereo
	case channels <= 4:
		ct |= (0x05 << 1) // multichannel stereo
	default:
		ct |= (0x06 << 1) // multichannel surround (5.1, 7.1, etc.)
	}

	return ct
}

// Track is a MPEG-TS track.
type Track struct {
	// PID.
	PID uint16

	// ISO 639 language code.
	Language string

	// Codec.
	Codec codecs.Codec

	isLeading         bool // Writer-only
	mp3Checked        bool // Writer-only
	smpte302mBlockPos int  // Writer-only
}

func (t *Track) unmarshal(dem *robustDemuxer, es *astits.PMTElementaryStream) error {
	t.PID = es.ElementaryPID

	for _, d := range es.ElementaryStreamDescriptors {
		if d.Tag == astits.DescriptorTagISO639LanguageAndAudioType &&
			d.ISO639LanguageAndAudioType != nil &&
			len(d.ISO639LanguageAndAudioType.Language) >= 3 {
			t.Language = string(d.ISO639LanguageAndAudioType.Language[:3])
			break
		}
	}

	codec, err := findCodec(dem, es)
	if err != nil {
		return err
	}
	t.Codec = codec

	return nil
}

func (t Track) marshal() (*astits.PMTElementaryStream, error) {
	var es *astits.PMTElementaryStream

	switch c := t.Codec.(type) {
	// video

	case *codecs.H265:
		es = &astits.PMTElementaryStream{
			ElementaryPID: t.PID,
			StreamType:    astits.StreamTypeH265Video,
		}

	case *codecs.H264:
		es = &astits.PMTElementaryStream{
			ElementaryPID: t.PID,
			StreamType:    astits.StreamTypeH264Video,
		}

	case *codecs.MPEG4Video:
		es = &astits.PMTElementaryStream{
			ElementaryPID: t.PID,
			StreamType:    astits.StreamTypeMPEG4Video,
		}

	case *codecs.MPEG1Video:
		es = &astits.PMTElementaryStream{
			ElementaryPID: t.PID,
			// we use MPEG-2 to signal that video can be either MPEG-1 or MPEG-2
			StreamType: astits.StreamTypeMPEG2Video,
		}

	// audio

	case *codecs.Opus:
		var desc *substructs.OpusAudioDescriptor

		if c.ChannelCount != 0 { //nolint:staticcheck
			desc = &substructs.OpusAudioDescriptor{
				ChannelConfigCode: uint8(c.ChannelCount), //nolint:staticcheck
			}
		} else {
			desc = c.Desc

			if desc == nil {
				return nil, fmt.Errorf("missing Opus audio descriptor")
			}
		}

		enc, err := desc.Marshal()
		if err != nil {
			return nil, err
		}

		if len(enc) > math.MaxUint8-1 {
			return nil, fmt.Errorf("encoded Opus audio descriptor exceeds %d bytes", math.MaxUint8-1)
		}

		es = &astits.PMTElementaryStream{
			ElementaryPID: t.PID,
			StreamType:    astits.StreamTypePrivateData,
			ElementaryStreamDescriptors: []*astits.Descriptor{
				{
					// Length must be different than zero.
					// https://github.com/asticode/go-astits/blob/7c2bf6b71173d24632371faa01f28a9122db6382/descriptor.go#L2146-L2148
					Length: 1,
					Tag:    astits.DescriptorTagRegistration,
					Registration: &astits.DescriptorRegistration{
						FormatIdentifier: opusIdentifier,
					},
				},
				{
					// Length must be different than zero.
					// https://github.com/asticode/go-astits/blob/7c2bf6b71173d24632371faa01f28a9122db6382/descriptor.go#L2146-L2148
					Length: 1,
					Tag:    astits.DescriptorTagExtension,
					Extension: &astits.DescriptorExtension{
						// opus_audio_descriptor per ETSI TS Opus v0.1.3-draft, Section 5.3.
						// descriptor_tag_extension = 0x80; Unknown holds the bytes that
						// follow it, starting with channel_config_code.
						Tag:     0x80,
						Unknown: &enc,
					},
				},
			},
		}

	case *codecs.SMPTE302M:
		if c.BitDepth != 16 && c.BitDepth != 20 && c.BitDepth != 24 {
			return nil, fmt.Errorf("invalid SMPTE 302M bit depth: %d", c.BitDepth)
		}

		if c.ChannelCount != 2 && c.ChannelCount != 4 && c.ChannelCount != 6 && c.ChannelCount != 8 {
			return nil, fmt.Errorf("invalid SMPTE 302M channel count: %d", c.ChannelCount)
		}

		es = &astits.PMTElementaryStream{
			ElementaryPID: t.PID,
			StreamType:    astits.StreamTypePrivateData,
			ElementaryStreamDescriptors: []*astits.Descriptor{
				{
					// Length must be different than zero.
					// https://github.com/asticode/go-astits/blob/7c2bf6b71173d24632371faa01f28a9122db6382/descriptor.go#L2146-L2148
					Length: 1,
					Tag:    astits.DescriptorTagRegistration,
					Registration: &astits.DescriptorRegistration{
						FormatIdentifier: bssdIdentifier,
					},
				},
			},
		}

	case *codecs.AC3:
		if c.ChannelCount < 1 || c.ChannelCount > 6 {
			return nil, fmt.Errorf("invalid AC-3 channel count: %d", c.ChannelCount)
		}

		es = &astits.PMTElementaryStream{
			ElementaryPID: t.PID,
			StreamType:    astits.StreamTypeAC3Audio,
			ElementaryStreamDescriptors: []*astits.Descriptor{
				{
					// Length must be different than zero for astits writer
					// 1 byte flags + 1 byte component_type + 1 byte BSID = 3 bytes
					Length: 3,
					Tag:    astits.DescriptorTagAC3,
					AC3: &astits.DescriptorAC3{
						HasComponentType: true,
						ComponentType:    ac3ComponentType(c.ChannelCount, true),
						HasBSID:          true,
						BSID:             8,
					},
				},
			},
		}

	case *codecs.EAC3:
		if c.ChannelCount < 1 || c.ChannelCount > 6 {
			return nil, fmt.Errorf("invalid E-AC-3 channel count: %d", c.ChannelCount)
		}

		es = &astits.PMTElementaryStream{
			ElementaryPID: t.PID,
			StreamType:    astits.StreamTypeEAC3Audio,
			ElementaryStreamDescriptors: []*astits.Descriptor{
				{
					// Length must be different than zero for astits writer
					// 1 byte flags + 1 byte component_type + 1 byte BSID = 3 bytes
					Length: 3,
					Tag:    astits.DescriptorTagEnhancedAC3,
					EnhancedAC3: &astits.DescriptorEnhancedAC3{
						HasComponentType: true,
						ComponentType:    eac3ComponentType(c.ChannelCount, true),
						HasBSID:          true,
						BSID:             16,
					},
				},
			},
		}

	case *codecs.MPEG4Audio:
		es = &astits.PMTElementaryStream{
			ElementaryPID: t.PID,
			StreamType:    astits.StreamTypeAACAudio,
		}

	case *codecs.MPEG4AudioLATM:
		es = &astits.PMTElementaryStream{
			ElementaryPID: t.PID,
			StreamType:    astits.StreamTypeAACLATMAudio,
		}

	case *codecs.MPEG1Audio:
		es = &astits.PMTElementaryStream{
			ElementaryPID: t.PID,
			StreamType:    astits.StreamTypeMPEG1Audio,
		}

		// other

	case *codecs.KLV:
		if c.Synchronous {
			metadataDesc, err := substructs.MetadataDescriptor{
				MetadataApplicationFormat: metadataApplicationFormatGeneral,
				MetadataFormat:            0xFF,
				MetadataFormatIdentifier:  klvaIdentifier,
				MetadataServiceID:         0x00,
				DecoderConfigFlags:        0,
				DSMCCFlag:                 false,
			}.Marshal()
			if err != nil {
				return nil, err
			}

			metadataSTDDesc, err := substructs.MetadataSTDDescriptor{
				MetadataInputLeakRate:  0,
				MetadataBufferSize:     0,
				MetadataOutputLeakRate: 0,
			}.Marshal()
			if err != nil {
				return nil, err
			}

			es = &astits.PMTElementaryStream{
				ElementaryPID: t.PID,
				StreamType:    astits.StreamTypeMetadata,
				ElementaryStreamDescriptors: []*astits.Descriptor{
					{
						// Length must be different than zero.
						// https://github.com/asticode/go-astits/blob/7c2bf6b71173d24632371faa01f28a9122db6382/descriptor.go#L2146-L2148
						Length: 1,
						Tag:    substructs.DescriptorTagMetadata,
						Unknown: &astits.DescriptorUnknown{
							Content: metadataDesc,
						},
					},
					{
						// Length must be different than zero.
						// https://github.com/asticode/go-astits/blob/7c2bf6b71173d24632371faa01f28a9122db6382/descriptor.go#L2146-L2148
						Length: 1,
						Tag:    substructs.DescriptorTagMetadataSTD,
						Unknown: &astits.DescriptorUnknown{
							Content: metadataSTDDesc,
						},
					},
				},
			}
		} else {
			es = &astits.PMTElementaryStream{
				ElementaryPID: t.PID,
				StreamType:    astits.StreamTypePrivateData,
				ElementaryStreamDescriptors: []*astits.Descriptor{
					{
						// Length must be different than zero.
						// https://github.com/asticode/go-astits/blob/7c2bf6b71173d24632371faa01f28a9122db6382/descriptor.go#L2146-L2148
						Length: 1,
						Tag:    astits.DescriptorTagRegistration,
						Registration: &astits.DescriptorRegistration{
							FormatIdentifier: klvaIdentifier,
						},
					},
				},
			}
		}

	case *codecs.DVBSubtitle:
		if len(c.Items) < 1 || len(c.Items) > 31 {
			return nil, fmt.Errorf("invalid DVB subtitle item count: %d", len(c.Items))
		}

		for i, item := range c.Items {
			if item == nil {
				return nil, fmt.Errorf("nil DVB subtitle item at index %d", i)
			}
		}

		es = &astits.PMTElementaryStream{
			ElementaryPID: t.PID,
			StreamType:    astits.StreamTypePrivateData,
			ElementaryStreamDescriptors: []*astits.Descriptor{
				{
					// Length must be different than zero.
					// https://github.com/asticode/go-astits/blob/7c2bf6b71173d24632371faa01f28a9122db6382/descriptor.go#L2146-L2148
					Length: 1,
					Tag:    astits.DescriptorTagSubtitling,
					Subtitling: &astits.DescriptorSubtitling{
						Items: c.Items,
					},
				},
			},
		}

	default:
		panic("unsupported codec")
	}

	if t.Language != "" {
		es.ElementaryStreamDescriptors = append(es.ElementaryStreamDescriptors, &astits.Descriptor{
			// 3 bytes language + 1 byte audio_type = 4 bytes
			Length: 4,
			Tag:    astits.DescriptorTagISO639LanguageAndAudioType,
			ISO639LanguageAndAudioType: &astits.DescriptorISO639LanguageAndAudioType{
				Language: []byte(t.Language),
				Type:     0,
			},
		})
	}

	return es, nil
}
