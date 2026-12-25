package mpegts

import "encoding/binary"

const (
	patTableID = 0x00
	pmtTableID = 0x02

	sectionHeaderSize = 3
	crcSize           = 4
)

func computeMPEGCRC32(buf []byte) uint32 {
	crc := uint32(0xffffffff)
	for _, b := range buf {
		crc ^= uint32(b) << 24
		for range 8 {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04c11db7
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func sectionLengthAt(buf []byte) int {
	return sectionHeaderSize + int(binary.BigEndian.Uint16(buf[1:])&0x0FFF)
}

func isValidSectionAt(buf []byte) bool {
	if len(buf) < sectionHeaderSize {
		return false
	}
	length := sectionLengthAt(buf)
	if length < sectionHeaderSize+crcSize || length > len(buf) {
		return false
	}
	return computeMPEGCRC32(buf[:length]) == 0
}

func firstSection(payload []byte, tableID byte) ([]byte, bool) {
	if len(payload) < 1 {
		return nil, false
	}

	start := 1 + int(payload[0])
	if len(payload) < start+sectionHeaderSize || payload[start] != tableID {
		return nil, false
	}

	end := start + sectionLengthAt(payload[start:])
	if end > len(payload) || !isValidSectionAt(payload[start:end]) {
		return nil, false
	}

	return payload[start:end], true
}

func findJunkStart(payload []byte, pos int) int {
	for pos < len(payload) && payload[pos] != 0xff && isValidSectionAt(payload[pos:]) {
		pos += sectionLengthAt(payload[pos:])
	}
	return pos
}

// some muxers append non-stuffing bytes after the last section of a PAT or PMT packet.
// astits would interpret them as a further section, fail to parse it and never emit the table.
// psiSanitizer overwrites these bytes with stuffing, leaving valid further sections untouched.
type psiSanitizer struct {
	pmtPIDs map[uint16]struct{}
}

func (s *psiSanitizer) initialize() {
	s.pmtPIDs = make(map[uint16]struct{})
}

func (s *psiSanitizer) sanitize(pkt []byte) {
	const hasAdaptationField = 0x20
	const hasPayload = 0x10
	const payloadUnitStart = 0x40

	if pkt[1]&payloadUnitStart == 0 || pkt[3]&hasPayload == 0 {
		return
	}

	payloadPos := 4
	if pkt[3]&hasAdaptationField != 0 {
		payloadPos += 1 + int(pkt[4])
		if payloadPos >= len(pkt) {
			return
		}
	}
	payload := pkt[payloadPos:]

	pid := binary.BigEndian.Uint16(pkt[1:]) & 0x1FFF

	if pid == 0 {
		s.learnPMTPIDs(payload)
	} else if _, ok := s.pmtPIDs[pid]; !ok {
		return
	}

	section, ok := firstSection(payload, patTableID)
	if !ok {
		section, ok = firstSection(payload, pmtTableID)
		if !ok {
			return
		}
	}

	junkStart := findJunkStart(payload, 1+int(payload[0])+len(section))
	for i := junkStart; i < len(payload); i++ {
		payload[i] = 0xff
	}
}

func (s *psiSanitizer) learnPMTPIDs(payload []byte) {
	section, ok := firstSection(payload, patTableID)
	if !ok || len(section) < 12 {
		return
	}

	programs := section[8 : len(section)-4]
	for len(programs) >= 4 {
		if programs[0] != 0 || programs[1] != 0 {
			s.pmtPIDs[binary.BigEndian.Uint16(programs[2:])&0x1FFF] = struct{}{}
		}
		programs = programs[4:]
	}
}
