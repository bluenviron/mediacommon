package jpeg //nolint:revive

import (
	"encoding/binary"
	"fmt"
)

// DefineRestartInterval is a DRI marker.
type DefineRestartInterval struct {
	Interval uint16
}

// Unmarshal decodes the marker.
func (m *DefineRestartInterval) Unmarshal(buf []byte) error {
	if len(buf) != 2 {
		return fmt.Errorf("unsupported DRI size of %d", len(buf))
	}

	m.Interval = binary.BigEndian.Uint16(buf)
	return nil
}
