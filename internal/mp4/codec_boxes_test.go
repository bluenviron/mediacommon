package mp4_test

import (
	"testing"

	amp4 "github.com/abema/go-mp4"
	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/internal/mp4"
)

func TestCodecBoxesReaderExpandDepth(t *testing.T) {
	expandCalls := 0
	h := &amp4.ReadHandle{
		BoxInfo: amp4.BoxInfo{Type: amp4.BoxTypeAvc1()},
		Path:    make(amp4.BoxPath, 19),
		Expand: func(...any) ([]any, error) {
			expandCalls++
			return []any{"child"}, nil
		},
	}

	r := &mp4.CodecBoxesReader{}
	values, err := r.Read(h)
	require.NoError(t, err)
	require.Equal(t, []any{"child"}, values)

	for _, depth := range []int{20, 21} {
		h.Path = make(amp4.BoxPath, depth)
		r = &mp4.CodecBoxesReader{}
		_, err = r.Read(h)
		require.ErrorContains(t, err, "maximum MP4 box depth exceeded")
	}

	require.Equal(t, 1, expandCalls)
}
