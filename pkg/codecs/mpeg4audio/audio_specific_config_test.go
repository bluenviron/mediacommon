package mpeg4audio_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
)

var audioSpecificConfigCases = []struct {
	name string
	enc  []byte
	dec  mpeg4audio.AudioSpecificConfig
}{
	{
		"aac-lc 16khz mono",
		[]byte{0x14, 0x08},
		mpeg4audio.AudioSpecificConfig{
			Type:          mpeg4audio.ObjectTypeAACLC,
			SampleRate:    16000,
			ChannelConfig: 1,
			ChannelCount:  1,
		},
	},
	{
		"aac-lc 44.1khz mono",
		[]byte{0x12, 0x08},
		mpeg4audio.AudioSpecificConfig{
			Type:          mpeg4audio.ObjectTypeAACLC,
			SampleRate:    44100,
			ChannelConfig: 1,
			ChannelCount:  1,
		},
	},
	{
		"aac-lc 44.1khz 5.1",
		[]byte{0x12, 0x30},
		mpeg4audio.AudioSpecificConfig{
			Type:          mpeg4audio.ObjectTypeAACLC,
			SampleRate:    44100,
			ChannelConfig: 6,
			ChannelCount:  6,
		},
	},
	{
		"aac-lc 48khz stereo",
		[]byte{17, 144},
		mpeg4audio.AudioSpecificConfig{
			Type:          mpeg4audio.ObjectTypeAACLC,
			SampleRate:    48000,
			ChannelConfig: 2,
			ChannelCount:  2,
		},
	},
	{
		"aac-lc 53khz stereo",
		[]byte{0x17, 0x80, 0x67, 0x84, 0x10},
		mpeg4audio.AudioSpecificConfig{
			Type:          mpeg4audio.ObjectTypeAACLC,
			SampleRate:    53000,
			ChannelConfig: 2,
			ChannelCount:  2,
		},
	},
	{
		"aac-lc 96khz stereo delay",
		[]byte{0x10, 0x12, 0x0c, 0x08},
		mpeg4audio.AudioSpecificConfig{
			Type:               mpeg4audio.ObjectTypeAACLC,
			SampleRate:         96000,
			ChannelConfig:      2,
			ChannelCount:       2,
			DependsOnCoreCoder: true,
			CoreCoderDelay:     385,
		},
	},
	{
		"aac-lc 44.1khz 8 chans",
		[]byte{0x12, 0x38},
		mpeg4audio.AudioSpecificConfig{
			Type:          mpeg4audio.ObjectTypeAACLC,
			SampleRate:    44100,
			ChannelConfig: 7,
			ChannelCount:  8,
		},
	},
	{
		"aac-lc 48khz channel_config=0",
		// Object type (5 bits): 2 (AAC-LC), Sample rate idx (4 bits): 3 (48kHz),
		// Channel config (4 bits): 0, GASpecificConfig: 000
		// 00010 0011 0000 000 = 0x11 0x80
		[]byte{0x11, 0x80},
		mpeg4audio.AudioSpecificConfig{
			Type:          mpeg4audio.ObjectTypeAACLC,
			SampleRate:    48000,
			ChannelConfig: 0,
		},
	},
	{
		"aac-main 44.1khz stereo",
		[]byte{0x0a, 0x10},
		mpeg4audio.AudioSpecificConfig{
			Type:          mpeg4audio.ObjectTypeAACMain,
			SampleRate:    44100,
			ChannelConfig: 2,
			ChannelCount:  2,
		},
	},
	{
		"sbr (he-aac v1) 44.1khz mono",
		[]byte{0x2b, 0x8a, 0x08, 0x00},
		mpeg4audio.AudioSpecificConfig{
			Type:                mpeg4audio.ObjectTypeAACLC,
			SampleRate:          22050,
			ChannelConfig:       1,
			ChannelCount:        1,
			ExtensionSampleRate: 44100,
			ExtensionType:       mpeg4audio.ObjectTypeSBR,
		},
	},
	{
		"sbr (he-aac v1) 44.1khz stereo",
		[]byte{0x2b, 0x92, 0x08, 0x00}, // the data from fdk_aac
		mpeg4audio.AudioSpecificConfig{
			Type:                mpeg4audio.ObjectTypeAACLC,
			SampleRate:          22050,
			ChannelConfig:       2,
			ChannelCount:        2,
			ExtensionSampleRate: 44100,
			ExtensionType:       mpeg4audio.ObjectTypeSBR,
		},
	},
	{
		"sbr (he-aac v1) 96khz stereo",
		[]byte{0x29, 0x90, 0x08, 0x00},
		mpeg4audio.AudioSpecificConfig{
			Type:                mpeg4audio.ObjectTypeAACLC,
			SampleRate:          48000,
			ChannelConfig:       2,
			ChannelCount:        2,
			ExtensionSampleRate: 96000,
			ExtensionType:       mpeg4audio.ObjectTypeSBR,
		},
	},
	{
		"ps (he-aac v2) 48khz stereo",
		[]byte{0xeb, 0x09, 0x88, 0x00}, // the data from fdk_aac
		mpeg4audio.AudioSpecificConfig{
			Type:                mpeg4audio.ObjectTypeAACLC,
			SampleRate:          24000,
			ChannelConfig:       1,
			ChannelCount:        1,
			ExtensionSampleRate: 48000,
			ExtensionType:       mpeg4audio.ObjectTypePS,
		},
	},
}

func TestAudioSpecificConfigUnmarshal(t *testing.T) {
	for _, ca := range audioSpecificConfigCases {
		t.Run(ca.name, func(t *testing.T) {
			var dec mpeg4audio.AudioSpecificConfig
			err := dec.Unmarshal(ca.enc)
			require.NoError(t, err)
			require.Equal(t, ca.dec, dec)
		})
	}
}

func TestAudioSpecificConfigUnmarshalZeroSampleRate(t *testing.T) {
	var dec mpeg4audio.AudioSpecificConfig
	require.EqualError(t, dec.Unmarshal([]byte{0x17, 0x80, 0x00, 0x00, 0x10}), "invalid sample rate: 0")
}

func TestAudioSpecificConfigUnmarshalZeroExtensionSampleRate(t *testing.T) {
	for _, ca := range []struct {
		name string
		enc  []byte
	}{
		{"sbr", []byte{0x2b, 0x0f, 0x80, 0x00, 0x00, 0x08, 0x00}},
		{"ps", []byte{0xeb, 0x0f, 0x80, 0x00, 0x00, 0x08, 0x00}},
	} {
		t.Run(ca.name, func(t *testing.T) {
			var dec mpeg4audio.AudioSpecificConfig
			require.EqualError(t, dec.Unmarshal(ca.enc), "invalid extension sample rate: 0")
		})
	}
}

func TestAudioSpecificConfigUnmarshalAdditional(t *testing.T) {
	for _, ca := range []struct {
		name string
		enc  []byte
		dec  mpeg4audio.AudioSpecificConfig
	}{
		{
			"additional bytes",
			[]byte{0x11, 0x90, 0x08, 0x10},
			mpeg4audio.AudioSpecificConfig{
				Type:          mpeg4audio.ObjectTypeAACLC,
				SampleRate:    48000,
				ChannelConfig: 2,
				ChannelCount:  2,
			},
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			var dec mpeg4audio.AudioSpecificConfig
			err := dec.Unmarshal(ca.enc)
			require.NoError(t, err)
			require.Equal(t, ca.dec, dec)
		})
	}
}

func TestAudioSpecificConfigMarshal(t *testing.T) {
	for _, ca := range audioSpecificConfigCases {
		t.Run(ca.name, func(t *testing.T) {
			enc, err := ca.dec.Marshal()
			require.NoError(t, err)
			require.Equal(t, ca.enc, enc)
		})
	}
}

func TestAudioSpecificConfigMarshalLegacyChannelCount(t *testing.T) {
	enc, err := mpeg4audio.AudioSpecificConfig{
		Type:         mpeg4audio.ObjectTypeAACLC,
		SampleRate:   48000,
		ChannelCount: 8,
	}.Marshal()
	require.NoError(t, err)
	require.Equal(t, []byte{0x11, 0xb8}, enc)
}

func TestAudioSpecificConfigMarshalChannelConfigPrecedence(t *testing.T) {
	enc, err := mpeg4audio.AudioSpecificConfig{
		Type:          mpeg4audio.ObjectTypeAACLC,
		SampleRate:    48000,
		ChannelConfig: 2,
		ChannelCount:  1,
	}.Marshal()
	require.NoError(t, err)
	require.Equal(t, []byte{0x11, 0x90}, enc)
}

func TestAudioSpecificConfigMarshalADTSTypes(t *testing.T) {
	for _, typ := range []mpeg4audio.ObjectType{3, 4} {
		conf := mpeg4audio.AudioSpecificConfig{Type: typ, SampleRate: 48000, ChannelConfig: 2}
		enc, err := conf.Marshal()
		require.NoError(t, err)
		require.Equal(t, []byte{byte(typ)<<3 | 1, 0x90}, enc)

		err = conf.Unmarshal(enc)
		require.EqualError(t, err, fmt.Sprintf("unsupported object type: %d", typ))
	}
}

func TestAudioSpecificConfigMarshalErrors(t *testing.T) {
	for _, ca := range []struct {
		name    string
		config  mpeg4audio.AudioSpecificConfig
		wantErr string
	}{
		{
			"object type overflow",
			mpeg4audio.AudioSpecificConfig{Type: 34, SampleRate: 48000},
			"unsupported object type: 34",
		},
		{
			"aac-main with extension",
			mpeg4audio.AudioSpecificConfig{
				Type: mpeg4audio.ObjectTypeAACMain, SampleRate: 24000,
				ExtensionType: mpeg4audio.ObjectTypeSBR, ExtensionSampleRate: 48000,
			},
			"unsupported object type: 1",
		},
		{
			"zero sample rate",
			mpeg4audio.AudioSpecificConfig{Type: mpeg4audio.ObjectTypeAACLC},
			"invalid sample rate: 0",
		},
		{
			"sample rate overflow",
			mpeg4audio.AudioSpecificConfig{Type: mpeg4audio.ObjectTypeAACLC, SampleRate: 1 << 24},
			"invalid sample rate: 16777216",
		},
		{
			"reserved channel configuration",
			mpeg4audio.AudioSpecificConfig{Type: mpeg4audio.ObjectTypeAACLC, SampleRate: 48000, ChannelConfig: 8},
			"unsupported channel configuration (8)",
		},
		{
			"invalid legacy channel count",
			mpeg4audio.AudioSpecificConfig{Type: mpeg4audio.ObjectTypeAACLC, SampleRate: 48000, ChannelCount: 9},
			"invalid channel count (9)",
		},
		{
			"unsupported extension",
			mpeg4audio.AudioSpecificConfig{
				Type: mpeg4audio.ObjectTypeAACLC, SampleRate: 48000, ExtensionType: mpeg4audio.ObjectTypeAACLC,
			},
			"unsupported extension object type: 2",
		},
		{
			"zero extension sample rate",
			mpeg4audio.AudioSpecificConfig{
				Type: mpeg4audio.ObjectTypeAACLC, SampleRate: 48000, ExtensionType: mpeg4audio.ObjectTypeSBR,
			},
			"invalid extension sample rate: 0",
		},
		{
			"extension sample rate overflow",
			mpeg4audio.AudioSpecificConfig{
				Type: mpeg4audio.ObjectTypeAACLC, SampleRate: 48000,
				ExtensionType: mpeg4audio.ObjectTypePS, ExtensionSampleRate: 1 << 24,
			},
			"invalid extension sample rate: 16777216",
		},
		{
			"core coder delay overflow",
			mpeg4audio.AudioSpecificConfig{
				Type: mpeg4audio.ObjectTypeAACLC, SampleRate: 48000, DependsOnCoreCoder: true, CoreCoderDelay: 1 << 14,
			},
			"invalid core coder delay: 16384",
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			enc, err := ca.config.Marshal()
			require.EqualError(t, err, ca.wantErr)
			require.Nil(t, enc)
		})
	}
}

func FuzzAudioSpecificConfigUnmarshal(f *testing.F) {
	for _, ca := range audioSpecificConfigCases {
		f.Add(ca.enc)
	}

	f.Fuzz(func(t *testing.T, b []byte) {
		var conf mpeg4audio.AudioSpecificConfig
		err := conf.Unmarshal(b)
		if err != nil {
			return
		}

		_, err = conf.Marshal()
		require.NoError(t, err)
	})
}
