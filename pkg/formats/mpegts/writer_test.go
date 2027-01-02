//nolint:dupl
package mpegts_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/asticode/go-astits"
	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts/codecs"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts/substructs"
)

func TestWriter(t *testing.T) {
	for _, ca := range casesReadWriter {
		t.Run(ca.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := mpegts.NewWriter(&buf, []*mpegts.Track{ca.track})

			for _, sample := range ca.samples {
				var err error

				switch ca.track.Codec.(type) {
				case *codecs.H265:
					err = w.WriteH265(ca.track, sample.pts, sample.dts, sample.data)

				case *codecs.H264:
					err = w.WriteH264(ca.track, sample.pts, sample.dts, sample.data)

				case *codecs.MPEG4Video:
					err = w.WriteMPEG4Video(ca.track, sample.pts, sample.data[0])

				case *codecs.MPEG1Video:
					err = w.WriteMPEG1Video(ca.track, sample.pts, sample.data[0])

				case *codecs.Opus:
					err = w.WriteOpus(ca.track, sample.pts, sample.data)

				case *codecs.MPEG4Audio:
					err = w.WriteMPEG4Audio(ca.track, sample.pts, sample.data)

				case *codecs.MPEG4AudioLATM:
					err = w.WriteMPEG4AudioLATM(ca.track, sample.pts, sample.data)

				case *codecs.MPEG1Audio:
					err = w.WriteMPEG1Audio(ca.track, sample.pts, sample.data)

				case *codecs.AC3:
					err = w.WriteAC3(ca.track, sample.pts, sample.data[0])

				case *codecs.EAC3:
					err = w.WriteEAC3(ca.track, sample.pts, sample.data[0])

				case *codecs.KLV:
					err = w.WriteKLV(ca.track, sample.pts, sample.data[0])

				case *codecs.DVBSubtitle:
					err = w.WriteDVBSubtitle(ca.track, sample.pts, sample.data[0])

				default:
					panic("unexpected")
				}

				require.NoError(t, err)
			}

			dem := astits.NewDemuxer(
				context.Background(),
				&buf,
				astits.DemuxerOptPacketSize(188))

			var pkts []*astits.Packet
			for {
				pkt, err := dem.NextPacket()
				if errors.Is(err, astits.ErrNoMorePackets) {
					break
				}
				require.NoError(t, err)
				pkts = append(pkts, pkt)
			}

			require.Equal(t, ca.packets, pkts)
		})
	}
}

func TestWriterKLVAsync(t *testing.T) {
	var buf bytes.Buffer
	w := &mpegts.Writer{
		W: &buf,
		Tracks: []*mpegts.Track{
			{
				Codec: &codecs.H264{},
			},
			{
				Codec: &codecs.KLV{
					Synchronous: false,
				},
			},
		},
	}
	err := w.Initialize()
	require.NoError(t, err)

	err = w.WriteH264(w.Tracks[0], 90000, 90000, [][]byte{{1, 2, 3, 4}})
	require.NoError(t, err)

	err = w.WriteKLV(w.Tracks[1], 90000, []byte{5, 6, 7, 8})
	require.NoError(t, err)

	dem := astits.NewDemuxer(
		context.Background(),
		&buf,
		astits.DemuxerOptPacketSize(188))

	var pkts []*astits.Packet
	for {
		var pkt *astits.Packet
		pkt, err = dem.NextPacket()
		if errors.Is(err, astits.ErrNoMorePackets) {
			break
		}
		require.NoError(t, err)
		pkts = append(pkts, pkt)
	}

	expected := []*astits.Packet{
		{
			Header: astits.PacketHeader{
				HasPayload:                true,
				PayloadUnitStartIndicator: true,
			},
			Payload: append(
				[]byte{
					0x00, 0x00, 0xb0, 0x0d, 0x00, 0x00, 0xc1, 0x00,
					0x00, 0x00, 0x01, 0xf0, 0x00, 0x71, 0x10, 0xd8,
					0x78,
				},
				bytes.Repeat([]byte{0xff}, 167)...,
			),
		},
		{
			Header: astits.PacketHeader{
				HasPayload:                true,
				PayloadUnitStartIndicator: true,
				PID:                       4096,
			},
			Payload: append(
				[]byte{
					0x00, 0x02, 0xb0, 0x1d, 0x00, 0x01, 0xc1, 0x00,
					0x00, 0xe1, 0x00, 0xf0, 0x00, 0x1b, 0xe1, 0x00,
					0xf0, 0x00, 0x06, 0xe1, 0x01, 0xf0, 0x06, 0x05,
					0x04, 0x4b, 0x4c, 0x56, 0x41, 0x06, 0x71, 0x49,
					0xd4,
				},
				bytes.Repeat([]byte{0xff}, 151)...,
			),
		},
		{
			Header: astits.PacketHeader{
				HasPayload:                true,
				PayloadUnitStartIndicator: true,
				PID:                       256,
				HasAdaptationField:        true,
			},
			AdaptationField: &astits.PacketAdaptationField{
				PCR: &astits.ClockReference{
					Base: 81000,
				},
				Length:         155,
				StuffingLength: 148,
				HasPCR:         true,
			},
			Payload: []byte{
				0x00, 0x00, 0x01, 0xe0, 0x00, 0x00, 0x80, 0x80,
				0x05, 0x21, 0x00, 0x05, 0xbf, 0x21, 0x00, 0x00,
				0x00, 0x01, 0x09, 0xf0, 0x00, 0x00, 0x00, 0x01,
				0x01, 0x02, 0x03, 0x04,
			},
		},
		{
			Header: astits.PacketHeader{
				HasAdaptationField:        true,
				HasPayload:                true,
				PayloadUnitStartIndicator: true,
				PID:                       257,
			},
			AdaptationField: &astits.PacketAdaptationField{
				Length:                170,
				StuffingLength:        169,
				RandomAccessIndicator: true,
			},
			Payload: []byte{
				0x00, 0x00, 0x01, 0xbd, 0x00, 0x07, 0x80, 0x00,
				0x00, 0x05, 0x06, 0x07, 0x08,
			},
		},
	}

	require.Equal(t, expected, pkts)
}

func TestWriterReaderLongKLVSync(t *testing.T) {
	var buf bytes.Buffer
	w := &mpegts.Writer{
		W: &buf,
		Tracks: []*mpegts.Track{
			{
				Codec: &codecs.KLV{
					Synchronous: true,
				},
			},
		},
	}
	err := w.Initialize()
	require.NoError(t, err)

	err = w.WriteKLV(w.Tracks[0], 90000, bytes.Repeat([]byte{1, 2, 3, 4}, 200000/4))
	require.NoError(t, err)

	r := &mpegts.Reader{
		R: bytes.NewReader(buf.Bytes()),
	}
	err = r.Initialize()
	require.NoError(t, err)

	require.Equal(t, []*mpegts.Track{{
		PID: 256,
		Codec: &codecs.KLV{
			Synchronous: true,
		},
	}}, r.Tracks())

	ok := false

	r.OnDataKLV(r.Tracks()[0], func(_ int64, data []byte) error {
		require.Equal(t, bytes.Repeat([]byte{1, 2, 3, 4}, 200000/4), data)
		ok = true
		return nil
	})

	for {
		err = r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
	}

	require.True(t, ok)
}

func TestWriterAutomaticPID(t *testing.T) {
	track := &mpegts.Track{
		Codec: &codecs.H265{},
	}

	var buf bytes.Buffer
	mpegts.NewWriter(&buf, []*mpegts.Track{track})
	require.NotEqual(t, 0, track.PID)
}

func TestWriterError(t *testing.T) {
	var buf bytes.Buffer
	w := &mpegts.Writer{
		W: &buf,
		Tracks: []*mpegts.Track{
			{
				PID:   11,
				Codec: &codecs.H265{},
			},
			{
				PID:   11,
				Codec: &codecs.H265{},
			},
		},
	}
	err := w.Initialize()
	require.Error(t, err)
}

func TestWriterInvalidCodecParameters(t *testing.T) {
	for _, ca := range []struct {
		name  string
		codec codecs.Codec
		err   string
	}{
		{
			"missing Opus descriptor",
			&codecs.Opus{},
			"missing Opus audio descriptor",
		},
		{
			"reserved Opus configuration",
			&codecs.Opus{Desc: &substructs.OpusAudioDescriptor{ChannelConfigCode: 0x09}},
			"unsupported Opus channel configuration code",
		},
		{
			"Opus channel count overflow",
			&codecs.Opus{Desc: &substructs.OpusAudioDescriptor{ChannelConfigCode: 0x81, ExplicitChannelCount: 256}},
			"invalid Opus explicit channel count",
		},
		{
			"Opus mapping family overflow",
			&codecs.Opus{Desc: &substructs.OpusAudioDescriptor{
				ChannelConfigCode: 0x81, ExplicitChannelCount: 2, MappingFamily: 256,
			}},
			"invalid Opus mapping family",
		},
		{
			"invalid Opus stream count",
			&codecs.Opus{Desc: &substructs.OpusAudioDescriptor{
				ChannelConfigCode: 0x81, ExplicitChannelCount: 2, MappingFamily: 255, StreamCount: 3,
			}},
			"invalid Opus stream count",
		},
		{
			"invalid Opus coupling",
			&codecs.Opus{Desc: &substructs.OpusAudioDescriptor{
				ChannelConfigCode: 0x81, ExplicitChannelCount: 2, MappingFamily: 255, StreamCount: 1, CoupledStreamCount: 2,
			}},
			"invalid Opus coupled stream count",
		},
		{
			"missing Opus mapping",
			&codecs.Opus{Desc: &substructs.OpusAudioDescriptor{
				ChannelConfigCode: 0x81, ExplicitChannelCount: 2, MappingFamily: 255, StreamCount: 2,
			}},
			"invalid Opus channel mapping length",
		},
		{
			"Opus descriptor length overflow",
			&codecs.Opus{Desc: &substructs.OpusAudioDescriptor{
				ChannelConfigCode: 0x81, ExplicitChannelCount: 255, MappingFamily: 255, StreamCount: 255,
				ChannelMapping2: make([]uint16, 255),
			}},
			"Opus audio descriptor exceeds 254 bytes",
		},
		{
			"invalid SMPTE 302M bit depth",
			&codecs.SMPTE302M{BitDepth: 32, ChannelCount: 2},
			"invalid SMPTE 302M bit depth",
		},
		{
			"invalid SMPTE 302M channel count",
			&codecs.SMPTE302M{BitDepth: 16, ChannelCount: 3},
			"invalid SMPTE 302M channel count",
		},
		{
			"AC-3 channel count below minimum",
			&codecs.AC3{ChannelCount: 0},
			"invalid AC-3 channel count: 0",
		},
		{
			"AC-3 channel count above maximum",
			&codecs.AC3{ChannelCount: 7},
			"invalid AC-3 channel count: 7",
		},
		{
			"E-AC-3 channel count below minimum",
			&codecs.EAC3{ChannelCount: 0},
			"invalid E-AC-3 channel count: 0",
		},
		{
			"E-AC-3 channel count above maximum",
			&codecs.EAC3{ChannelCount: 7},
			"invalid E-AC-3 channel count: 7",
		},
		{
			"missing DVB subtitle items",
			&codecs.DVBSubtitle{},
			"invalid DVB subtitle item count: 0",
		},
		{
			"too many DVB subtitle items",
			&codecs.DVBSubtitle{Items: make([]*astits.DescriptorSubtitlingItem, 32)},
			"invalid DVB subtitle item count: 32",
		},
		{
			"nil DVB subtitle item",
			&codecs.DVBSubtitle{Items: []*astits.DescriptorSubtitlingItem{nil}},
			"nil DVB subtitle item at index 0",
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			w := &mpegts.Writer{W: io.Discard, Tracks: []*mpegts.Track{{Codec: ca.codec}}}
			require.ErrorContains(t, w.Initialize(), ca.err)
		})
	}
}

func TestWriterCodecParameterLimits(t *testing.T) {
	items := make([]*astits.DescriptorSubtitlingItem, 31)
	for i := range items {
		items[i] = &astits.DescriptorSubtitlingItem{Language: []byte("eng"), Type: 0x10}
	}

	for _, ca := range []struct {
		name  string
		codec codecs.Codec
	}{
		{
			"maximum size Opus descriptor",
			&codecs.Opus{
				Desc: &substructs.OpusAudioDescriptor{
					ChannelConfigCode:    0x81,
					ExplicitChannelCount: 249,
					MappingFamily:        255,
					StreamCount:          249,
					ChannelMapping2:      make([]uint16, 249),
				},
			},
		},
		{
			"maximum DVB subtitle items",
			&codecs.DVBSubtitle{Items: items},
		},
		{
			"minimum AC-3 channel count",
			&codecs.AC3{ChannelCount: 1},
		},
		{
			"maximum AC-3 channel count",
			&codecs.AC3{ChannelCount: 6},
		},
		{
			"minimum E-AC-3 channel count",
			&codecs.EAC3{ChannelCount: 1},
		},
		{
			"maximum E-AC-3 channel count",
			&codecs.EAC3{ChannelCount: 6},
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			// The Opus and DVB subtitle descriptors fit their length fields even though
			// the muxer's separate single-packet PMT limit prevents writing them as-is.
			w := &mpegts.Writer{W: io.Discard, Tracks: []*mpegts.Track{{Codec: ca.codec}}}
			require.NoError(t, w.Initialize())
		})
	}
}

func TestWriterOpusDescriptor(t *testing.T) {
	for _, ca := range []struct {
		name      string
		codec     *codecs.Opus
		wantCount uint8
	}{
		{"descriptor only", &codecs.Opus{Desc: &substructs.OpusAudioDescriptor{ChannelConfigCode: 1}}, 1},
		{"legacy count only", &codecs.Opus{ChannelCount: 2}, 2}, //nolint:staticcheck
		{
			"legacy count overrides descriptor",
			&codecs.Opus{
				Desc:         &substructs.OpusAudioDescriptor{ChannelConfigCode: 1},
				ChannelCount: 2, //nolint:staticcheck
			},
			2,
		},
	} {
		t.Run(ca.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := &mpegts.Writer{W: &buf, Tracks: []*mpegts.Track{{Codec: ca.codec}}}
			require.NoError(t, w.Initialize())
			_, err := w.WriteTables()
			require.NoError(t, err)

			r := &mpegts.Reader{R: &buf}
			require.NoError(t, r.Initialize())
			require.Len(t, r.Tracks(), 1)
			got := r.Tracks()[0].Codec.(*codecs.Opus)
			require.Equal(t, &substructs.OpusAudioDescriptor{ChannelConfigCode: ca.wantCount}, got.Desc)
		})
	}
}

func TestWriterWriteTables(t *testing.T) {
	t.Run("single video track", func(t *testing.T) {
		var buf bytes.Buffer
		w := &mpegts.Writer{
			W: &buf,
			Tracks: []*mpegts.Track{
				{
					Codec: &codecs.H264{},
				},
			},
		}
		err := w.Initialize()
		require.NoError(t, err)

		// Call WriteTables before any media data
		n, err := w.WriteTables()
		require.NoError(t, err)
		require.Equal(t, 2*188, n) // PAT + PMT = 2 packets

		// Verify the output can be demuxed
		dem := astits.NewDemuxer(
			context.Background(),
			&buf,
			astits.DemuxerOptPacketSize(188))

		var pkts []*astits.Packet
		for {
			var pkt *astits.Packet
			pkt, err = dem.NextPacket()
			if errors.Is(err, astits.ErrNoMorePackets) {
				break
			}
			require.NoError(t, err)
			pkts = append(pkts, pkt)
		}

		require.Len(t, pkts, 2)

		// First packet should be PAT (PID 0)
		require.Equal(t, uint16(0), pkts[0].Header.PID)
		require.True(t, pkts[0].Header.PayloadUnitStartIndicator)

		// Second packet should be PMT (PID 4096)
		require.Equal(t, uint16(4096), pkts[1].Header.PID)
		require.True(t, pkts[1].Header.PayloadUnitStartIndicator)
	})

	t.Run("multiple tracks", func(t *testing.T) {
		var buf bytes.Buffer
		w := &mpegts.Writer{
			W: &buf,
			Tracks: []*mpegts.Track{
				{
					Codec: &codecs.H264{},
				},
				{
					Codec: &codecs.MPEG4Audio{},
				},
			},
		}
		err := w.Initialize()
		require.NoError(t, err)

		n, err := w.WriteTables()
		require.NoError(t, err)
		require.Equal(t, 2*188, n) // Still 2 packets (PAT + PMT with both tracks)

		// Verify output is valid
		dem := astits.NewDemuxer(
			context.Background(),
			&buf,
			astits.DemuxerOptPacketSize(188))

		var pkts []*astits.Packet
		for {
			var pkt *astits.Packet
			pkt, err = dem.NextPacket()
			if errors.Is(err, astits.ErrNoMorePackets) {
				break
			}
			require.NoError(t, err)
			pkts = append(pkts, pkt)
		}

		require.Len(t, pkts, 2)
		require.Equal(t, uint16(0), pkts[0].Header.PID)    // PAT
		require.Equal(t, uint16(4096), pkts[1].Header.PID) // PMT
	})

	t.Run("called before and after media", func(t *testing.T) {
		var buf bytes.Buffer
		w := &mpegts.Writer{
			W: &buf,
			Tracks: []*mpegts.Track{
				{
					Codec: &codecs.H264{},
				},
			},
		}
		err := w.Initialize()
		require.NoError(t, err)

		// WriteTables before media
		n1, err := w.WriteTables()
		require.NoError(t, err)
		require.Equal(t, 2*188, n1)

		// Write some media data
		err = w.WriteH264(w.Tracks[0], 90000, 90000, [][]byte{{1, 2, 3, 4}})
		require.NoError(t, err)

		// WriteTables after media (should still work)
		n2, err := w.WriteTables()
		require.NoError(t, err)
		require.Equal(t, 2*188, n2)
	})
}

func TestWriterReaderSMPTE302M(t *testing.T) {
	track := &mpegts.Track{PID: 257, Codec: &codecs.SMPTE302M{BitDepth: 24, ChannelCount: 4}}

	var buf bytes.Buffer
	w := &mpegts.Writer{W: &buf, Tracks: []*mpegts.Track{track}}
	err := w.Initialize()
	require.NoError(t, err)

	samples := make([]byte, 480*4*3)
	for i := range samples {
		samples[i] = byte(i * 7)
	}

	for i := range 5 {
		err = w.WriteSMPTE302M(track, 90000+int64(i)*900, samples)
		require.NoError(t, err)
	}

	r := &mpegts.Reader{R: &buf}
	err = r.Initialize()
	require.NoError(t, err)
	require.Equal(t, track.Codec, r.Tracks()[0].Codec)
	require.Equal(t, false, r.Tracks()[0].Codec.IsVideo())

	n := 0
	r.OnDataSMPTE302M(r.Tracks()[0], func(pts int64, dec []byte) error {
		require.Equal(t, 90000+int64(n)*900, pts)
		require.Equal(t, samples, dec)
		n++
		return nil
	})

	for n < 4 {
		err = r.Read()
		require.NoError(t, err)
	}
}
