package codecs

// MJPEG is the M-JPEG codec.
type MJPEG struct {
	// >= 1 and <= 65535.
	Width int

	// >= 1 and <= 65535.
	Height int
}

// IsVideo implements Codec.
func (*MJPEG) IsVideo() bool {
	return true
}

func (*MJPEG) isCodec() {}
