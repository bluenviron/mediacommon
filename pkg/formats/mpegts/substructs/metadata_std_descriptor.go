package substructs

import "fmt"

func bigEndianUint24(buf []byte) uint32 {
	_ = buf[2] // bounds check hint
	return uint32(buf[0])<<16 | uint32(buf[1])<<8 | uint32(buf[2])
}

func bigEndianPutUint24(buf []byte, v uint32) {
	_ = buf[2] // bounds check hint
	buf[0] = byte(v >> 16)
	buf[1] = byte(v >> 8)
	buf[2] = byte(v)
}

// ISO 13818-1, table 2-45
const (
	DescriptorTagMetadataSTD = 0x27
)

// MetadataSTDDescriptor is a metadata_std_descriptor.
// Specification: ISO 13818-1, table 2-88
type MetadataSTDDescriptor struct {
	MetadataInputLeakRate  uint32
	MetadataBufferSize     uint32
	MetadataOutputLeakRate uint32
}

// Unmarshal decodes a MetadataSTDDescriptor.
func (d *MetadataSTDDescriptor) Unmarshal(buf []byte) error {
	if len(buf) < 9 {
		return fmt.Errorf("buffer is too small")
	}

	n := 0

	d.MetadataInputLeakRate = bigEndianUint24(buf[n:]) & 0x3FFFFF
	n += 3

	d.MetadataBufferSize = bigEndianUint24(buf[n:]) & 0x3FFFFF
	n += 3

	d.MetadataOutputLeakRate = bigEndianUint24(buf[n:]) & 0x3FFFFF
	n += 3

	if len(buf[n:]) != 0 {
		return fmt.Errorf("unread bytes detected")
	}

	return nil
}

func (d MetadataSTDDescriptor) marshalSize() int {
	return 9
}

// Marshal encodes a MetadataSTDDescriptor.
func (d MetadataSTDDescriptor) Marshal() ([]byte, error) {
	buf := make([]byte, d.marshalSize())
	n := 0

	bigEndianPutUint24(buf[n:], d.MetadataInputLeakRate|0xC00000)
	n += 3

	bigEndianPutUint24(buf[n:], d.MetadataBufferSize|0xC00000)
	n += 3

	bigEndianPutUint24(buf[n:], d.MetadataOutputLeakRate|0xC00000)

	return buf, nil
}
