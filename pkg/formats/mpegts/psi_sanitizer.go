package mpegts

const (
	patTableID = 0x00
	pmtTableID = 0x02
)

// some muxers append non-stuffing bytes after the only section of a PAT or PMT packet.
// astits would interpret them as a further section, fail to parse it and never emit the table.
// psiSanitizer overwrites these bytes with stuffing.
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

	pid := (uint16(pkt[1])&0x1f)<<8 | uint16(pkt[2])

	if pid == 0 {
		s.learnPMTPIDs(payload)
	} else if _, ok := s.pmtPIDs[pid]; !ok {
		return
	}

	stuffAfterFirstSection(payload)
}

func (s *psiSanitizer) learnPMTPIDs(payload []byte) {
	section, ok := firstSection(payload, patTableID)
	if !ok || len(section) < 12 {
		return
	}

	programs := section[8 : len(section)-4]
	for len(programs) >= 4 {
		if programs[0] != 0 || programs[1] != 0 {
			s.pmtPIDs[(uint16(programs[2])&0x1f)<<8|uint16(programs[3])] = struct{}{}
		}
		programs = programs[4:]
	}
}

func firstSection(payload []byte, tableID byte) ([]byte, bool) {
	if len(payload) < 1 {
		return nil, false
	}

	start := 1 + int(payload[0])
	if len(payload) < start+3 || payload[start] != tableID {
		return nil, false
	}

	end := start + 3 + (int(payload[start+1]&0x0f)<<8 | int(payload[start+2]))
	if end > len(payload) {
		return nil, false
	}

	return payload[start:end], true
}

func stuffAfterFirstSection(payload []byte) {
	section, ok := firstSection(payload, patTableID)
	if !ok {
		section, ok = firstSection(payload, pmtTableID)
		if !ok {
			return
		}
	}

	end := 1 + int(payload[0]) + len(section)
	for i := end; i < len(payload); i++ {
		payload[i] = 0xff
	}
}
