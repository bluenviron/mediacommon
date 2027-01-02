// Package bufferedreadseeker provides a buffered io.ReadSeeker.
package bufferedreadseeker

import (
	"errors"
	"io"
)

const bufSize = 64 * 1024

// ReadSeeker buffers reads and reuses buffered data when seeking within it.
// Call Initialize before using it.
type ReadSeeker struct {
	R io.ReadSeeker

	buf    [bufSize]byte
	bufPos int64 // position of buf[0]
	bufLen int   // valid bytes in buf
	bufErr error
	pos    int64
}

// Initialize starts the ReadSeeker at the current position of R.
func (b *ReadSeeker) Initialize() error {
	pos, err := b.R.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}

	b.bufLen = 0
	b.bufErr = nil
	b.pos = pos
	return nil
}

// Read implements io.Reader.
func (b *ReadSeeker) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	offset := b.pos - b.bufPos
	if offset < 0 || offset >= int64(b.bufLen) {
		_, err := b.R.Seek(b.pos, io.SeekStart)
		if err != nil {
			return 0, err
		}

		b.bufLen, b.bufErr = b.R.Read(b.buf[:])
		b.bufPos = b.pos
		offset = 0
	}

	n := copy(p, b.buf[offset:b.bufLen])
	b.pos += int64(n)
	if offset+int64(n) == int64(b.bufLen) {
		err := b.bufErr
		b.bufErr = nil
		return n, err
	}
	return n, nil
}

// Seek implements io.Seeker.
func (b *ReadSeeker) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:

	case io.SeekCurrent:
		offset += b.pos

	case io.SeekEnd:
		end, err := b.R.Seek(0, io.SeekEnd)
		if err != nil {
			return 0, err
		}
		offset += end

	default:
		return 0, errors.New("invalid whence")
	}

	if offset < 0 {
		return 0, errors.New("negative position")
	}

	b.pos = offset
	return offset, nil
}
