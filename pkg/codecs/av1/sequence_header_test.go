package av1_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/av1"
)

var casesSequenceHeader = []struct {
	name   string
	byts   []byte
	sh     av1.SequenceHeader
	width  int
	height int
	fps    float64
}{
	{
		"chrome webrtc",
		[]byte{
			8, 0, 0, 0, 66, 167, 191, 228, 96, 13, 0, 64,
		},
		av1.SequenceHeader{
			OperatingPointIdc:              []uint16{0},
			SeqLevelIdx:                    []uint8{8},
			SeqTier:                        []bool{false},
			DecoderModelPresentForThisOp:   []bool{false},
			InitialDisplayPresentForThisOp: []bool{false},
			InitialDisplayDelayMinus1:      []uint8{0},
			MaxFrameWidthMinus1:            1919,
			MaxFrameHeightMinus1:           803,
			SeqChooseScreenContentTools:    true,
			SeqForceScreenContentTools:     2,
			SeqChooseIntegerMv:             true,
			SeqForceIntegerMv:              2,
			EnableCdef:                     true,
			ColorConfig: av1.SequenceHeader_ColorConfig{
				BitDepth:                8,
				ColorPrimaries:          2,
				TransferCharacteristics: 2,
				MatrixCoefficients:      2,
				SubsamplingX:            true,
				SubsamplingY:            true,
			},
		},
		1920,
		804,
		0,
	},
	{
		"chrome webrtc with separate UV delta Q",
		[]byte{8, 0, 0, 0, 66, 167, 191, 228, 96, 13, 0x01, 0x40},
		av1.SequenceHeader{
			OperatingPointIdc:              []uint16{0},
			SeqLevelIdx:                    []uint8{8},
			SeqTier:                        []bool{false},
			DecoderModelPresentForThisOp:   []bool{false},
			InitialDisplayPresentForThisOp: []bool{false},
			InitialDisplayDelayMinus1:      []uint8{0},
			MaxFrameWidthMinus1:            1919,
			MaxFrameHeightMinus1:           803,
			SeqChooseScreenContentTools:    true,
			SeqForceScreenContentTools:     2,
			SeqChooseIntegerMv:             true,
			SeqForceIntegerMv:              2,
			EnableCdef:                     true,
			ColorConfig: av1.SequenceHeader_ColorConfig{
				BitDepth:                8,
				ColorPrimaries:          2,
				TransferCharacteristics: 2,
				MatrixCoefficients:      2,
				SubsamplingX:            true,
				SubsamplingY:            true,
				SeparateUVDeltaQ:        true,
			},
		},
		1920,
		804,
		0,
	},
	{
		"chrome webrtc with film grain",
		[]byte{8, 0, 0, 0, 66, 167, 191, 228, 96, 13, 0x00, 0xc0},
		av1.SequenceHeader{
			OperatingPointIdc:              []uint16{0},
			SeqLevelIdx:                    []uint8{8},
			SeqTier:                        []bool{false},
			DecoderModelPresentForThisOp:   []bool{false},
			InitialDisplayPresentForThisOp: []bool{false},
			InitialDisplayDelayMinus1:      []uint8{0},
			MaxFrameWidthMinus1:            1919,
			MaxFrameHeightMinus1:           803,
			SeqChooseScreenContentTools:    true,
			SeqForceScreenContentTools:     2,
			SeqChooseIntegerMv:             true,
			SeqForceIntegerMv:              2,
			EnableCdef:                     true,
			ColorConfig: av1.SequenceHeader_ColorConfig{
				BitDepth:                8,
				ColorPrimaries:          2,
				TransferCharacteristics: 2,
				MatrixCoefficients:      2,
				SubsamplingX:            true,
				SubsamplingY:            true,
			},
			FilmGrainParamsPresent: true,
		},
		1920,
		804,
		0,
	},
	{
		"chrome webrtc monochrome with film grain",
		[]byte{8, 0, 0, 0, 66, 167, 191, 228, 96, 13, 0x26},
		av1.SequenceHeader{
			OperatingPointIdc:              []uint16{0},
			SeqLevelIdx:                    []uint8{8},
			SeqTier:                        []bool{false},
			DecoderModelPresentForThisOp:   []bool{false},
			InitialDisplayPresentForThisOp: []bool{false},
			InitialDisplayDelayMinus1:      []uint8{0},
			MaxFrameWidthMinus1:            1919,
			MaxFrameHeightMinus1:           803,
			SeqChooseScreenContentTools:    true,
			SeqForceScreenContentTools:     2,
			SeqChooseIntegerMv:             true,
			SeqForceIntegerMv:              2,
			EnableCdef:                     true,
			ColorConfig: av1.SequenceHeader_ColorConfig{
				BitDepth:                8,
				MonoChrome:              true,
				ColorPrimaries:          2,
				TransferCharacteristics: 2,
				MatrixCoefficients:      2,
				SubsamplingX:            true,
				SubsamplingY:            true,
			},
			FilmGrainParamsPresent: true,
		},
		1920,
		804,
		0,
	},
	{
		"av1 sample",
		[]byte{
			10, 11, 0, 0, 0, 66, 167, 191, 230, 46, 223, 200, 66,
		},
		av1.SequenceHeader{
			OperatingPointIdc:              []uint16{0},
			SeqLevelIdx:                    []uint8{8},
			SeqTier:                        []bool{false},
			DecoderModelPresentForThisOp:   []bool{false},
			InitialDisplayPresentForThisOp: []bool{false},
			InitialDisplayDelayMinus1:      []uint8{0},
			MaxFrameWidthMinus1:            1919,
			MaxFrameHeightMinus1:           817,
			Use128x128Superblock:           true,
			EnableFilterIntra:              true,
			EnableIntraEdgeFilter:          true,
			EnableMaskedCompound:           true,
			EnableWarpedMotion:             true,
			EnableOrderHint:                true,
			EnableJntComp:                  true,
			EnableRefFrameMvs:              true,
			SeqChooseScreenContentTools:    true,
			SeqForceScreenContentTools:     2,
			SeqChooseIntegerMv:             true,
			OrderHintBitsMinus1:            6,
			SeqForceIntegerMv:              2,
			EnableCdef:                     true,
			ColorConfig: av1.SequenceHeader_ColorConfig{
				BitDepth:                8,
				ColorPrimaries:          2,
				TransferCharacteristics: 2,
				MatrixCoefficients:      2,
				ColorRange:              true,
				SubsamplingX:            true,
				SubsamplingY:            true,
			},
		},
		1920,
		818,
		0,
	},
	{
		"libsvtav1",
		[]byte{
			0x8, 0x0, 0x0, 0x0, 0x42, 0xab, 0xbf, 0xc3, 0x71, 0xab, 0xe6, 0x1,
		},
		av1.SequenceHeader{
			OperatingPointIdc:              []uint16{0},
			SeqLevelIdx:                    []uint8{8},
			SeqTier:                        []bool{false},
			DecoderModelPresentForThisOp:   []bool{false},
			InitialDisplayPresentForThisOp: []bool{false},
			InitialDisplayDelayMinus1:      []uint8{0},
			MaxFrameWidthMinus1:            1919,
			MaxFrameHeightMinus1:           1079,
			EnableIntraEdgeFilter:          true,
			EnableInterintraCompound:       true,
			EnableWarpedMotion:             true,
			EnableOrderHint:                true,
			EnableRefFrameMvs:              true,
			SeqChooseScreenContentTools:    true,
			SeqForceScreenContentTools:     2,
			SeqChooseIntegerMv:             true,
			SeqForceIntegerMv:              2,
			OrderHintBitsMinus1:            6,
			EnableCdef:                     true,
			EnableRestoration:              true,
			ColorConfig: av1.SequenceHeader_ColorConfig{
				BitDepth:                8,
				ColorPrimaries:          2,
				TransferCharacteristics: 2,
				MatrixCoefficients:      2,
				SubsamplingX:            true,
				SubsamplingY:            true,
			},
		},
		1920,
		1080,
		0,
	},
	{
		"amd hardware av1",
		[]byte{
			0x08, 0x04, 0x00, 0x00, 0x00, 0x04, 0x00, 0x00,
			0x00, 0xf3, 0x00, 0x00, 0x0e, 0x55, 0x77, 0xf8,
			0x73, 0xd0, 0x02, 0x7d, 0x10, 0x10, 0x10, 0x10,
			0x40,
		},
		av1.SequenceHeader{
			TimingInfo: &av1.SequenceHeader_TimingInfo{
				NumUnitsInDisplayTick: 1,
				TimeScale:             60,
				EqualPictureInterval:  true,
			},
			OperatingPointIdc:              []uint16{0},
			SeqLevelIdx:                    []uint8{0x0e},
			SeqTier:                        []bool{false},
			DecoderModelPresentForThisOp:   []bool{false},
			InitialDisplayPresentForThisOp: []bool{false},
			InitialDisplayDelayMinus1:      []uint8{0},
			MaxFrameWidthMinus1:            1919,
			MaxFrameHeightMinus1:           1081,
			FrameIDNumbersPresentFlag:      true,
			DeltaFrameIDLengthMinus2:       13,
			EnableOrderHint:                true,
			SeqChooseScreenContentTools:    true,
			SeqForceScreenContentTools:     av1.SequenceHeader_SeqForceScreenContentTools(2),
			SeqChooseIntegerMv:             true,
			SeqForceIntegerMv:              2,
			OrderHintBitsMinus1:            7,
			EnableCdef:                     true,
			ColorConfig: av1.SequenceHeader_ColorConfig{
				BitDepth:                    8,
				ColorDescriptionPresentFlag: true,
				ColorPrimaries:              1,
				TransferCharacteristics:     av1.SequenceHeader_TransferCharacteristics(1),
				MatrixCoefficients:          av1.SequenceHeader_MatrixCoefficients(1),
				SubsamplingX:                true,
				SubsamplingY:                true,
			},
		},
		1920,
		1082,
		60,
	},
	{
		"libaom initial display delay",
		[]byte{
			0x0a, 0x14, 0x04, 0x00, 0x00, 0x00, 0x04, 0x00,
			0x00, 0x00, 0x7b, 0x40, 0x00, 0x05, 0xbd, 0x4c,
			0xff, 0xb3, 0xcc, 0xaf, 0x90, 0x04,
		},
		av1.SequenceHeader{
			TimingInfo: &av1.SequenceHeader_TimingInfo{
				NumUnitsInDisplayTick: 1,
				TimeScale:             30,
				EqualPictureInterval:  true,
			},
			InitialDisplayDelayPresentFlag: true,
			OperatingPointIdc:              []uint16{0},
			SeqLevelIdx:                    []uint8{5},
			SeqTier:                        []bool{false},
			DecoderModelPresentForThisOp:   []bool{false},
			InitialDisplayPresentForThisOp: []bool{true},
			InitialDisplayDelayMinus1:      []uint8{7},
			MaxFrameWidthMinus1:            1279,
			MaxFrameHeightMinus1:           719,
			EnableFilterIntra:              true,
			EnableIntraEdgeFilter:          true,
			EnableWarpedMotion:             true,
			EnableOrderHint:                true,
			EnableRefFrameMvs:              true,
			SeqChooseScreenContentTools:    true,
			SeqForceScreenContentTools:     2,
			SeqChooseIntegerMv:             true,
			SeqForceIntegerMv:              2,
			OrderHintBitsMinus1:            6,
			EnableCdef:                     true,
			ColorConfig: av1.SequenceHeader_ColorConfig{
				BitDepth:                8,
				ColorPrimaries:          2,
				TransferCharacteristics: 2,
				MatrixCoefficients:      2,
				SubsamplingX:            true,
				SubsamplingY:            true,
			},
		},
		1280,
		720,
		30,
	},
}

func TestSequenceHeaderUnmarshal(t *testing.T) {
	for _, ca := range casesSequenceHeader {
		t.Run(ca.name, func(t *testing.T) {
			var sh av1.SequenceHeader
			err := sh.Unmarshal(ca.byts)
			require.NoError(t, err)
			require.Equal(t, ca.sh, sh)
			require.Equal(t, ca.width, sh.Width())
			require.Equal(t, ca.height, sh.Height())
			require.Equal(t, ca.fps, sh.FPS())
		})
	}
}

func TestSequenceHeaderFPS(t *testing.T) {
	for _, ca := range []struct {
		name   string
		timing av1.SequenceHeader_TimingInfo
		fps    float64
	}{
		{
			name: "fractional frame rate",
			timing: av1.SequenceHeader_TimingInfo{
				NumUnitsInDisplayTick:    1001,
				TimeScale:                60000,
				EqualPictureInterval:     true,
				NumTicksPerPictureMinus1: 1,
			},
			fps: 30000.0 / 1001,
		},
		{
			name: "unspecified picture interval",
			timing: av1.SequenceHeader_TimingInfo{
				NumUnitsInDisplayTick: 1001,
				TimeScale:             60000,
			},
		},
		{
			name: "zero display tick",
			timing: av1.SequenceHeader_TimingInfo{
				TimeScale:            60000,
				EqualPictureInterval: true,
			},
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			sh := av1.SequenceHeader{TimingInfo: &ca.timing}
			require.Equal(t, ca.fps, sh.FPS())
		})
	}
}

func FuzzSequenceHeaderUnmarshal(f *testing.F) {
	for _, ca := range casesSequenceHeader {
		f.Add(ca.byts)
	}

	f.Fuzz(func(_ *testing.T, b []byte) {
		var sh av1.SequenceHeader
		err := sh.Unmarshal(b)
		if err != nil {
			return
		}

		sh.Width()
		sh.Height()
		sh.FPS()
	})
}
