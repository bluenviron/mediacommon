package mpeg4audio

import (
	"fmt"

	"github.com/bluenviron/mediacommon/v2/pkg/bits"
)

// Config is an alias for AudioSpecificConfig.
//
// Deprecated: replaced by AudioSpecificConfig.
type Config = AudioSpecificConfig

// AudioSpecificConfig is an AudioSpecificConfig.
// Specification: ISO 14496-3, 1.6.2.1
type AudioSpecificConfig struct {
	Type ObjectType

	// >= 1 and <= 16777215.
	SampleRate int

	// 0: channel layout defined by a PCE either in GASpecificConfig or the start of raw_data_block.
	// 1-6: channel count is equal to channel configuration.
	// 7: channel count is 8.
	ChannelConfig uint8

	// Deprecated: replaced by ChannelConfig.
	ChannelCount int

	//
	// SBR / PS specific
	//

	ExtensionType ObjectType

	// when ExtensionType is SBR / PS, >= 1 and <= 16777215.
	ExtensionSampleRate int

	//
	// GASpecificConfig
	//

	FrameLengthFlag bool

	DependsOnCoreCoder bool

	CoreCoderDelay uint16

	// Encoded PCE, used to preserve the channel layout when ChannelConfig is 0.
	programConfig     string
	programConfigBits int
}

// Unmarshal decodes a AudioSpecificConfig.
func (c *AudioSpecificConfig) Unmarshal(buf []byte) error {
	pos := 0
	err := c.unmarshalBitsWithPCE(buf, &pos, true)
	if err != nil {
		return err
	}

	return nil
}

// UnmarshalFromPos decodes a AudioSpecificConfig.
//
// Deprecated: not meant to be public.
func (c *AudioSpecificConfig) UnmarshalFromPos(buf []byte, pos *int) error {
	return c.unmarshalBits(buf, pos)
}

// unmarshalBits decodes a AudioSpecificConfig.
func (c *AudioSpecificConfig) unmarshalBits(buf []byte, pos *int) error {
	return c.unmarshalBitsWithPCE(buf, pos, false)
}

func (c *AudioSpecificConfig) unmarshalBitsWithPCE(buf []byte, pos *int, parsePCE bool) error {
	configStart := *pos
	tmp, err := bits.ReadBits(buf, pos, 5)
	if err != nil {
		return err
	}
	c.Type = ObjectType(tmp)

	switch c.Type {
	case ObjectTypeAACLC, ObjectTypeSBR, ObjectTypePS:
	default:
		return fmt.Errorf("unsupported object type: %d", c.Type)
	}

	sampleRateIndex, err := bits.ReadBits(buf, pos, 4)
	if err != nil {
		return err
	}

	switch {
	case sampleRateIndex <= 12:
		c.SampleRate = sampleRates[sampleRateIndex]

	case sampleRateIndex == 0x0F:
		tmp, err = bits.ReadBits(buf, pos, 24)
		if err != nil {
			return err
		}
		if tmp == 0 {
			return fmt.Errorf("invalid sample rate: 0")
		}
		c.SampleRate = int(tmp)

	default:
		return fmt.Errorf("invalid sample rate index (%d)", sampleRateIndex)
	}

	tmp, err = bits.ReadBits(buf, pos, 4)
	if err != nil {
		return err
	}
	c.ChannelConfig = uint8(tmp)

	switch {
	case c.ChannelConfig >= 1 && c.ChannelConfig <= 6:
		c.ChannelCount = int(c.ChannelConfig)

	case c.ChannelConfig == 7:
		c.ChannelCount = 8

	case c.ChannelConfig == 0:
		// Channel configuration 0 means the channel layout is defined by a
		// Program Config Element (PCE), which may be present either:
		// 1. Within GASpecificConfig (in this AudioSpecificConfig), or
		// 2. At the start of raw_data_block in each access unit
		//
		// We preserve the original value (0) to allow re-encoding in original form.
		// Callers needing the actual channel count should use
		// ParsePCEFromRawDataBlock or CountChannelsFromRawDataBlock on the AU.
		c.ChannelCount = 0

	default:
		// Channel configs 8-15 are reserved.
		return fmt.Errorf("unsupported channel configuration (%d)", c.ChannelConfig)
	}

	if c.Type == ObjectTypeSBR || c.Type == ObjectTypePS {
		c.ExtensionType = c.Type

		var extensionSamplingFrequencyIndex uint64
		extensionSamplingFrequencyIndex, err = bits.ReadBits(buf, pos, 4)
		if err != nil {
			return err
		}

		switch {
		case extensionSamplingFrequencyIndex <= 12:
			c.ExtensionSampleRate = sampleRates[extensionSamplingFrequencyIndex]

		case extensionSamplingFrequencyIndex == 0x0F:
			tmp, err = bits.ReadBits(buf, pos, 24)
			if err != nil {
				return err
			}
			if tmp == 0 {
				return fmt.Errorf("invalid extension sample rate: 0")
			}
			c.ExtensionSampleRate = int(tmp)

		default:
			return fmt.Errorf("invalid extension sample rate index: %d", extensionSamplingFrequencyIndex)
		}

		tmp, err = bits.ReadBits(buf, pos, 5)
		if err != nil {
			return err
		}
		c.Type = ObjectType(tmp)

		if c.Type != ObjectTypeAACLC {
			return fmt.Errorf("unsupported object type: %d", c.Type)
		}
	}

	// GASpecificConfig

	c.FrameLengthFlag, err = bits.ReadFlag(buf, pos)
	if err != nil {
		return err
	}

	c.DependsOnCoreCoder, err = bits.ReadFlag(buf, pos)
	if err != nil {
		return err
	}

	if c.DependsOnCoreCoder {
		tmp, err = bits.ReadBits(buf, pos, 14)
		if err != nil {
			return err
		}
		c.CoreCoderDelay = uint16(tmp)
	}

	extensionFlag, err := bits.ReadFlag(buf, pos)
	if err != nil {
		return err
	}

	if extensionFlag {
		return fmt.Errorf("extensionFlag is unsupported")
	}

	c.programConfig = ""
	c.programConfigBits = 0
	if c.ChannelConfig == 0 {
		pceStart := *pos
		var pceErr error
		c.programConfig, pceErr = readConfigPCE(buf, pos, configStart)
		if pceErr != nil && parsePCE {
			return pceErr
		}
		// For embedded configs (LATM), retain compatibility with existing streams
		// that omit the PCE when channel configuration is 0.
		c.programConfigBits = *pos - pceStart
	}

	return nil
}

func (c AudioSpecificConfig) marshalSizeBits() int {
	n := 5 + 4 + 2 + 1

	_, ok := reverseSampleRates[c.SampleRate]
	if !ok {
		n += 28
	} else {
		n += 4
	}

	if c.ExtensionType == ObjectTypeSBR || c.ExtensionType == ObjectTypePS {
		_, ok = reverseSampleRates[c.ExtensionSampleRate]
		if !ok {
			n += 28
		} else {
			n += 4
		}
		n += 5
	}

	if c.DependsOnCoreCoder {
		n += 14
	}

	n += c.programConfigBits

	return n
}

func (c AudioSpecificConfig) marshalSize() int {
	n := c.marshalSizeBits()

	ret := n / 8
	if (n % 8) != 0 {
		ret++
	}

	return ret
}

// Marshal encodes a AudioSpecificConfig.
func (c AudioSpecificConfig) Marshal() ([]byte, error) {
	buf := make([]byte, c.marshalSize())
	pos := 0

	err := c.marshalToBits(buf, &pos)
	if err != nil {
		return nil, err
	}

	return buf, nil
}

func (c AudioSpecificConfig) marshalToBits(buf []byte, pos *int) error {
	if c.Type != ObjectTypeAACLC {
		return fmt.Errorf("unsupported object type: %d", c.Type)
	}

	if c.SampleRate < 1 || c.SampleRate >= 1<<24 {
		return fmt.Errorf("invalid sample rate: %d", c.SampleRate)
	}

	if c.ChannelConfig == 0 && c.ChannelCount != 0 {
		switch {
		case c.ChannelCount >= 1 && c.ChannelCount <= 6:
			c.ChannelConfig = uint8(c.ChannelCount)

		case c.ChannelCount == 8:
			c.ChannelConfig = 7

		default:
			return fmt.Errorf("invalid channel count (%d)", c.ChannelCount)
		}
	}

	if c.ChannelConfig > 7 {
		return fmt.Errorf("unsupported channel configuration (%d)", c.ChannelConfig)
	}

	hasExtension := c.ExtensionType != 0
	if hasExtension {
		if c.ExtensionType != ObjectTypeSBR && c.ExtensionType != ObjectTypePS {
			return fmt.Errorf("unsupported extension object type: %d", c.ExtensionType)
		}

		if c.ExtensionSampleRate < 1 || c.ExtensionSampleRate >= 1<<24 {
			return fmt.Errorf("invalid extension sample rate: %d", c.ExtensionSampleRate)
		}
	}

	if c.DependsOnCoreCoder && c.CoreCoderDelay >= 1<<14 {
		return fmt.Errorf("invalid core coder delay: %d", c.CoreCoderDelay)
	}

	if hasExtension {
		bits.WriteBitsUnsafe(buf, pos, uint64(c.ExtensionType), 5)
	} else {
		bits.WriteBitsUnsafe(buf, pos, uint64(c.Type), 5)
	}

	sampleRateIndex, ok := reverseSampleRates[c.SampleRate]
	if !ok {
		bits.WriteBitsUnsafe(buf, pos, uint64(15), 4)
		bits.WriteBitsUnsafe(buf, pos, uint64(c.SampleRate), 24)
	} else {
		bits.WriteBitsUnsafe(buf, pos, uint64(sampleRateIndex), 4)
	}

	bits.WriteBitsUnsafe(buf, pos, uint64(c.ChannelConfig), 4)

	if hasExtension {
		sampleRateIndex, ok = reverseSampleRates[c.ExtensionSampleRate]
		if !ok {
			bits.WriteBitsUnsafe(buf, pos, uint64(0x0F), 4)
			bits.WriteBitsUnsafe(buf, pos, uint64(c.ExtensionSampleRate), 24)
		} else {
			bits.WriteBitsUnsafe(buf, pos, uint64(sampleRateIndex), 4)
		}
		bits.WriteBitsUnsafe(buf, pos, uint64(c.Type), 5)
	}

	bits.WriteFlagUnsafe(buf, pos, c.FrameLengthFlag)
	bits.WriteFlagUnsafe(buf, pos, c.DependsOnCoreCoder)

	if c.DependsOnCoreCoder {
		bits.WriteBitsUnsafe(buf, pos, uint64(c.CoreCoderDelay), 14)
	}

	*pos++ // extensionFlag

	if c.programConfigBits > 0 {
		if c.ChannelConfig != 0 {
			return fmt.Errorf("program config element requires channel configuration 0")
		}
		data := []byte(c.programConfig)
		from := 0
		for from < c.programConfigBits {
			n := min(8, c.programConfigBits-from)
			bits.WriteBitsUnsafe(buf, pos, bits.ReadBitsUnsafe(data, &from, n), n)
		}
	}

	return nil
}
