package mpeg4audio

import (
	"fmt"

	"github.com/bluenviron/mediacommon/v2/pkg/bits"
)

// readConfigPCE returns the encoded PCE and consumes it.
// Alignment is relative to the beginning of AudioSpecificConfig.
func readConfigPCE(buf []byte, pos *int, configStart int) (string, error) {
	start := *pos
	remaining := len(buf)*8 - start
	if remaining < 8 {
		return "", nil
	}

	// Older encoders may omit the PCE and send it in each raw_data_block.
	// In that case, the remaining data is either padding or an SBR/PS extension.
	if remaining >= 11 {
		p := start
		sync, _ := bits.ReadBits(buf, &p, 11)
		if sync == 0x2b7 {
			return "", nil
		}
	}
	allZero := true
	for p := start; p < len(buf)*8; p++ {
		if buf[p/8]&(1<<uint(7-p%8)) != 0 {
			allZero = false
			break
		}
	}
	if allZero {
		return "", nil
	}

	p := start
	read := func(n int) (int, error) {
		if n == 0 {
			return 0, nil
		}
		v, err := bits.ReadBits(buf, &p, n)
		return int(v), err
	}
	fail := func(err error) (string, error) {
		return "", fmt.Errorf("invalid program config element: %w", err)
	}

	// element_instance_tag (4), object_type (2), sampling_frequency_index (4)
	_, err := read(10)
	if err != nil {
		return fail(err)
	}
	var elements int
	channels := 0
	for range 3 {
		n, err2 := read(4)
		if err2 != nil {
			return fail(err2)
		}
		elements += n
	}
	lfe, err := read(2)
	if err != nil {
		return fail(err)
	}
	assoc, err := read(3)
	if err != nil {
		return fail(err)
	}
	coupling, err := read(4)
	if err != nil {
		return fail(err)
	}

	for _, size := range []int{4, 4, 3} {
		present, err2 := read(1)
		if err2 != nil {
			return fail(err2)
		}
		if present != 0 {
			_, err2 = read(size)
			if err2 != nil {
				return fail(err2)
			}
		}
	}

	for i := 0; i < elements; i++ {
		element, err2 := read(5)
		if err2 != nil {
			return fail(err2)
		}
		channels += 1 + (element >> 4)
	}
	for _, size := range []int{lfe * 4, assoc * 4, coupling * 5} {
		if size > 64 {
			_, err = read(64)
			if err != nil {
				return fail(err)
			}
			size -= 64
		}
		_, err = read(size)
		if err != nil {
			return fail(err)
		}
	}
	channels += lfe
	if channels == 0 {
		return fail(fmt.Errorf("no channels"))
	}

	if padding := (8 - (p-configStart)%8) % 8; padding != 0 {
		_, err = read(padding)
		if err != nil {
			return fail(err)
		}
	}
	commentLen, err := read(8)
	if err != nil {
		return fail(err)
	}
	err = bits.HasSpace(buf, p, commentLen*8)
	if err != nil {
		return fail(err)
	}
	p += commentLen * 8

	data := make([]byte, (p-start+7)/8)
	from := start
	to := 0
	for from < p {
		n := min(8, p-from)
		bits.WriteBitsUnsafe(data, &to, bits.ReadBitsUnsafe(buf, &from, n), n)
	}
	*pos = p
	return string(data), nil
}
