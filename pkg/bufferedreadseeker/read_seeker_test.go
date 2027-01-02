package bufferedreadseeker_test

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/bufferedreadseeker"
)

type readError struct {
	*bytes.Reader
}

func (r *readError) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == nil {
		err = io.ErrClosedPipe
	}
	return n, err
}

func TestReadSeeker(t *testing.T) {
	r := bytes.NewReader([]byte("abcdefgh"))
	_, err := r.Seek(2, io.SeekStart)
	require.NoError(t, err)

	br := &bufferedreadseeker.ReadSeeker{R: r}
	require.NoError(t, br.Initialize())

	p := make([]byte, 2)
	_, err = io.ReadFull(br, p)
	require.NoError(t, err)
	require.Equal(t, "cd", string(p))

	pos, err := br.Seek(-1, io.SeekCurrent)
	require.NoError(t, err)
	require.EqualValues(t, 3, pos)
	_, err = io.ReadFull(br, p)
	require.NoError(t, err)
	require.Equal(t, "de", string(p))

	pos, err = br.Seek(-2, io.SeekEnd)
	require.NoError(t, err)
	require.EqualValues(t, 6, pos)
	_, err = io.ReadFull(br, p)
	require.NoError(t, err)
	require.Equal(t, "gh", string(p))
	n, err := br.Read(p)
	require.ErrorIs(t, err, io.EOF)
	require.Zero(t, n)

	pos, err = br.Seek(0, io.SeekStart)
	require.NoError(t, err)
	require.Zero(t, pos)
	_, err = io.ReadFull(br, p)
	require.NoError(t, err)
	require.Equal(t, "ab", string(p))
}

func TestReadSeekerReadError(t *testing.T) {
	br := &bufferedreadseeker.ReadSeeker{R: &readError{bytes.NewReader([]byte("ab"))}}
	require.NoError(t, br.Initialize())

	var p [1]byte
	n, err := br.Read(p[:])
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, byte('a'), p[0])

	n, err = br.Read(p[:])
	require.ErrorIs(t, err, io.ErrClosedPipe)
	require.Equal(t, 1, n)
	require.Equal(t, byte('b'), p[0])
}
