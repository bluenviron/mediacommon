package jpeg //nolint:revive

import "encoding/binary"

// DefineHuffmanTable is a DHT marker.
type DefineHuffmanTable struct {
	Codes       []byte
	Symbols     []byte
	TableNumber int
	TableClass  int
}

// Marshal encodes the marker.
func (m DefineHuffmanTable) Marshal(buf []byte) []byte {
	buf = append(buf, []byte{0xFF, MarkerDefineHuffmanTable}...)
	s := 3 + len(m.Codes) + len(m.Symbols)
	buf = binary.BigEndian.AppendUint16(buf, uint16(s)) // length
	buf = append(buf, []byte{byte(m.TableClass<<4) | byte(m.TableNumber)}...)
	buf = append(buf, m.Codes...)
	buf = append(buf, m.Symbols...)
	return buf
}
