package mpeg4audio_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
)

var casesADTS = []struct {
	name string
	byts []byte
	pkts mpeg4audio.ADTSPackets
}{
	{
		"single",
		[]byte{0xff, 0xf1, 0x4c, 0x80, 0x1, 0x3f, 0xfc, 0xaa, 0xbb},
		mpeg4audio.ADTSPackets{
			{
				Type:          mpeg4audio.ObjectTypeAACLC,
				SampleRate:    48000,
				ChannelConfig: 2,
				ChannelCount:  2,
				AU:            []byte{0xaa, 0xbb},
			},
		},
	},
	{
		"multiple",
		[]byte{
			0xff, 0xf1, 0x50, 0x40, 0x1, 0x3f, 0xfc, 0xaa,
			0xbb, 0xff, 0xf1, 0x4c, 0x80, 0x1, 0x3f, 0xfc,
			0xcc, 0xdd,
		},
		mpeg4audio.ADTSPackets{
			{
				Type:          mpeg4audio.ObjectTypeAACLC,
				SampleRate:    44100,
				ChannelConfig: 1,
				ChannelCount:  1,
				AU:            []byte{0xaa, 0xbb},
			},
			{
				Type:          mpeg4audio.ObjectTypeAACLC,
				SampleRate:    48000,
				ChannelConfig: 2,
				ChannelCount:  2,
				AU:            []byte{0xcc, 0xdd},
			},
		},
	},
	{
		"aac-ssr",
		[]byte{0xff, 0xf1, 0x8c, 0x80, 0x1, 0x3f, 0xfc, 0xaa, 0xbb},
		mpeg4audio.ADTSPackets{
			{
				Type:          3,
				SampleRate:    48000,
				ChannelConfig: 2,
				ChannelCount:  2,
				AU:            []byte{0xaa, 0xbb},
			},
		},
	},
	{
		// channel_config=0 with CPE (stereo pair) in AU
		// ADTS header with channel_config=0, frame_length=11
		// AU contains: CPE id_syn_ele (3 bits) = 001, element_instance_tag (4 bits) = 0000
		"channel_config_0_cpe",
		[]byte{
			0xff, 0xf1, 0x4c, 0x00, 0x01, 0x7f, 0xfc,
			0x20, 0x00, 0x00, 0x00, // AU: CPE element (stereo)
		},
		mpeg4audio.ADTSPackets{
			{
				Type:          mpeg4audio.ObjectTypeAACLC,
				SampleRate:    48000,
				ChannelConfig: 0,
				ChannelCount:  0, // Preserved as 0, use CountChannelsFromRawDataBlock to get 2
				AU:            []byte{0x20, 0x00, 0x00, 0x00},
			},
		},
	},
	{
		// channel_config=0 with SCE (mono) in AU
		// AU contains: SCE id_syn_ele (3 bits) = 000, element_instance_tag (4 bits) = 0000
		"channel_config_0_sce",
		[]byte{
			0xff, 0xf1, 0x4c, 0x00, 0x01, 0x7f, 0xfc,
			0x00, 0x00, 0x00, 0x00, // AU: SCE element (mono)
		},
		mpeg4audio.ADTSPackets{
			{
				Type:          mpeg4audio.ObjectTypeAACLC,
				SampleRate:    48000,
				ChannelConfig: 0,
				ChannelCount:  0, // Preserved as 0, use CountChannelsFromRawDataBlock to get 1
				AU:            []byte{0x00, 0x00, 0x00, 0x00},
			},
		},
	},
	{
		// channel_config=0 with LFE in AU
		// AU contains: LFE id_syn_ele (3 bits) = 011, element_instance_tag (4 bits) = 0000
		"channel_config_0_lfe",
		[]byte{
			0xff, 0xf1, 0x4c, 0x00, 0x01, 0x7f, 0xfc,
			0x60, 0x00, 0x00, 0x00, // AU: LFE element
		},
		mpeg4audio.ADTSPackets{
			{
				Type:          mpeg4audio.ObjectTypeAACLC,
				SampleRate:    48000,
				ChannelConfig: 0,
				ChannelCount:  0, // Preserved as 0, use CountChannelsFromRawDataBlock to get 1
				AU:            []byte{0x60, 0x00, 0x00, 0x00},
			},
		},
	},
	{
		// channel_config=0 with PCE (stereo) in AU
		// AU contains: PCE id_syn_ele (3 bits) = 101, then PCE data
		// PCE with 1 front CPE = 2 channels
		"channel_config_0_pce",
		[]byte{
			0xff, 0xf1, 0x4c, 0x00, 0x01, 0xbf, 0xfc,
			0xA0, 0xA0, 0x80, 0x00, 0x04, 0x00, // AU: PCE element (stereo)
		},
		mpeg4audio.ADTSPackets{
			{
				Type:         mpeg4audio.ObjectTypeAACLC,
				SampleRate:   48000,
				ChannelCount: 0, // Preserved as 0, use ParsePCEFromRawDataBlock to get 2
				AU:           []byte{0xA0, 0xA0, 0x80, 0x00, 0x04, 0x00},
			},
		},
	},
}

// streams with crc_check (protection_absent = 0).
// They can only be decoded, since Marshal() writes frames without CRC.
var casesADTSCRC = []struct {
	name string
	byts []byte
	pkts mpeg4audio.ADTSPackets
}{
	{
		"single",
		[]byte{
			0xff, 0xf0, 0x4c, 0x80, 0x01, 0x7f, 0xfc, // header, frame_length = 11
			0x12, 0x34, // crc_check
			0xaa, 0xbb, // AU
		},
		mpeg4audio.ADTSPackets{
			{
				Type:          mpeg4audio.ObjectTypeAACLC,
				SampleRate:    48000,
				ChannelConfig: 2,
				ChannelCount:  2,
				AU:            []byte{0xaa, 0xbb},
			},
		},
	},
	{
		"mixed",
		[]byte{
			0xff, 0xf0, 0x50, 0x40, 0x01, 0x7f, 0xfc, 0x12, 0x34, 0xaa, 0xbb, // with CRC
			0xff, 0xf1, 0x4c, 0x80, 0x01, 0x3f, 0xfc, 0xcc, 0xdd, // without CRC
			0xff, 0xf0, 0x4c, 0x80, 0x01, 0x7f, 0xfc, 0x56, 0x78, 0xee, 0xff, // with CRC
		},
		mpeg4audio.ADTSPackets{
			{
				Type:          mpeg4audio.ObjectTypeAACLC,
				SampleRate:    44100,
				ChannelConfig: 1,
				ChannelCount:  1,
				AU:            []byte{0xaa, 0xbb},
			},
			{
				Type:          mpeg4audio.ObjectTypeAACLC,
				SampleRate:    48000,
				ChannelConfig: 2,
				ChannelCount:  2,
				AU:            []byte{0xcc, 0xdd},
			},
			{
				Type:          mpeg4audio.ObjectTypeAACLC,
				SampleRate:    48000,
				ChannelConfig: 2,
				ChannelCount:  2,
				AU:            []byte{0xee, 0xff},
			},
		},
	},
}

func TestADTSUnmarshal(t *testing.T) {
	for _, ca := range casesADTS {
		t.Run(ca.name, func(t *testing.T) {
			var pkts mpeg4audio.ADTSPackets
			err := pkts.Unmarshal(ca.byts)
			require.NoError(t, err)
			require.Equal(t, ca.pkts, pkts)
		})
	}
}

func TestADTSUnmarshalCRC(t *testing.T) {
	for _, ca := range casesADTSCRC {
		t.Run(ca.name, func(t *testing.T) {
			var pkts mpeg4audio.ADTSPackets
			err := pkts.Unmarshal(ca.byts)
			require.NoError(t, err)
			require.Equal(t, ca.pkts, pkts)
		})
	}
}

func TestADTSUnmarshalErrors(t *testing.T) {
	for _, ca := range []struct {
		name string
		byts []byte
		err  string
	}{
		{
			"frame_length equal to header length",
			[]byte{0xff, 0xf1, 0x4c, 0x80, 0x00, 0xff, 0xfc, 0x00},
			"invalid FrameLen",
		},
		{
			"crc, frame_length equal to header length",
			[]byte{0xff, 0xf0, 0x4c, 0x80, 0x01, 0x3f, 0xfc, 0x12, 0x34},
			"invalid FrameLen",
		},
		{
			"crc, truncated crc_check",
			[]byte{0xff, 0xf0, 0x4c, 0x80, 0x01, 0x7f, 0xfc, 0x12},
			"invalid frame length",
		},
		{
			"crc, truncated AU",
			[]byte{0xff, 0xf0, 0x4c, 0x80, 0x01, 0x7f, 0xfc, 0x12, 0x34, 0xaa},
			"invalid frame length",
		},
		{
			"crc, truncated second frame",
			[]byte{
				0xff, 0xf0, 0x4c, 0x80, 0x01, 0x7f, 0xfc, 0x12, 0x34, 0xaa, 0xbb,
				0xff, 0xf0, 0x4c, 0x80, 0x01, 0x7f, 0xfc, 0x56, 0x78, 0xee,
			},
			"invalid frame length",
		},
		{
			"crc, multiple raw data blocks",
			[]byte{0xff, 0xf0, 0x4c, 0x80, 0x01, 0x7f, 0xfd, 0x12, 0x34, 0xaa, 0xbb},
			"frame count greater than 1 is not supported",
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			var pkts mpeg4audio.ADTSPackets
			err := pkts.Unmarshal(ca.byts)
			require.EqualError(t, err, ca.err)
		})
	}
}

func TestADTSMarshal(t *testing.T) {
	for _, ca := range casesADTS {
		t.Run(ca.name, func(t *testing.T) {
			byts, err := ca.pkts.Marshal()
			require.NoError(t, err)
			require.Equal(t, ca.byts, byts)
		})
	}
}

func FuzzADTSUnmarshal(f *testing.F) {
	for _, ca := range casesADTS {
		f.Add(ca.byts)
	}

	for _, ca := range casesADTSCRC {
		f.Add(ca.byts)
	}

	f.Fuzz(func(t *testing.T, b []byte) {
		var pkts mpeg4audio.ADTSPackets
		err := pkts.Unmarshal(b)
		if err != nil {
			return
		}

		require.NotEmpty(t, pkts)

		for _, pkt := range pkts {
			require.NotEmpty(t, pkt.AU)
		}

		_, err = pkts.Marshal()
		require.NoError(t, err)
	})
}
