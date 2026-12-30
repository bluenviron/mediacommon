package mpegts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/asticode/go-astits"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/ac3"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/eac3"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h265"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg1audio"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts/codecs"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts/substructs"
	"github.com/bluenviron/mediacommon/v2/pkg/rewindablereader"
)

const (
	// the reader needs to rewind until all track parameters have been found.
	// Some audio track parameters come from audio packets.
	// Big video frames might delay audio packets, therefore we need a sufficiently large buffer.
	maxRewindedBytes = 10 * 1024 * 1024

	maxH264AnnexBBufferSize = h264.MaxAccessUnitSize + 4*h264.MaxNALUsPerAccessUnit
)

// ReaderOnDecodeErrorFunc is the prototype of the callback passed to OnDecodeError.
type ReaderOnDecodeErrorFunc func(err error)

// ReaderOnDataH264Func is the prototype of the callback passed to OnDataH264.
type ReaderOnDataH264Func func(pts int64, dts int64, au [][]byte) error

// ReaderOnDataH265Func is the prototype of the callback passed to OnDataH265.
type ReaderOnDataH265Func func(pts int64, dts int64, au [][]byte) error

// ReaderOnDataMPEGxVideoFunc is the prototype of the callback passed to OnDataMPEGxVideo.
//
// Deprecated: use ReaderOnDataMPEG4VideoFunc or ReaderOnDataMPEG1VideoFunc instead.
type ReaderOnDataMPEGxVideoFunc func(pts int64, frame []byte) error

// ReaderOnDataMPEG4VideoFunc is the prototype of the callback passed to OnDataMPEG4Video.
type ReaderOnDataMPEG4VideoFunc func(pts int64, frame []byte) error

// ReaderOnDataMPEG1VideoFunc is the prototype of the callback passed to OnDataMPEG1Video.
type ReaderOnDataMPEG1VideoFunc func(pts int64, frame []byte) error

// ReaderOnDataOpusFunc is the prototype of the callback passed to OnDataOpus.
type ReaderOnDataOpusFunc func(pts int64, packets [][]byte) error

// ReaderOnDataMPEG4AudioFunc is the prototype of the callback passed to OnDataMPEG4Audio.
type ReaderOnDataMPEG4AudioFunc func(pts int64, aus [][]byte) error

// ReaderOnDataMPEG4AudioLATMFunc is the prototype of the callback passed to OnDataMPEG4AudioLATM.
type ReaderOnDataMPEG4AudioLATMFunc func(pts int64, els [][]byte) error

// ReaderOnDataMPEG1AudioFunc is the prototype of the callback passed to OnDataMPEG1Audio.
type ReaderOnDataMPEG1AudioFunc func(pts int64, frames [][]byte) error

// ReaderOnDataAC3Func is the prototype of the callback passed to OnDataAC3.
//
// Deprecated: replaced by ReaderOnDataAC3Func2.
type ReaderOnDataAC3Func func(pts int64, frame []byte) error

// ReaderOnDataAC3Func2 is the prototype of the callback passed to OnDataAC32.
type ReaderOnDataAC3Func2 func(pts int64, frames [][]byte) error

// ReaderOnDataEAC3Func is the prototype of the callback passed to OnDataEAC3.
//
// Deprecated: replaced by ReaderOnDataEAC3Func2.
type ReaderOnDataEAC3Func func(pts int64, frame []byte) error

// ReaderOnDataEAC3Func2 is the prototype of the callback passed to OnDataEAC32.
// Each frame is an access unit: an independent substream followed by its dependent substreams.
type ReaderOnDataEAC3Func2 func(pts int64, frames [][]byte) error

// ReaderOnDataSMPTE302MFunc is the prototype of the callback passed to OnDataSMPTE302M.
type ReaderOnDataSMPTE302MFunc func(pts int64, samples []byte) error

// ReaderOnDataKLVFunc is the prototype of the callback passed to OnDataKLV.
type ReaderOnDataKLVFunc func(pts int64, data []byte) error

// ReaderOnDataDVBSubtitleFunc is the prototype of the callback passed to OnDataDVBSubtitle.
type ReaderOnDataDVBSubtitleFunc func(pts int64, data []byte) error

func countLATMElementsWithoutConfig(els [][]byte) int {
	for i, el := range els {
		useSameStreamMux := el[0]&0x80 != 0
		if !useSameStreamMux {
			return i
		}
	}
	return len(els)
}

func findPMT(dem *robustDemuxer) (*astits.PMTData, error) {
	for {
		data, err := dem.nextData()
		if err != nil {
			return nil, err
		}

		if data.PMT != nil {
			return data.PMT, nil
		}
	}
}

func readMetadataAUWrapper(in []byte) ([]byte, error) {
	expectedSeqNum := 0

	var au substructs.MetadataAUCell
	n, err := au.Unmarshal(in)
	if err != nil {
		return nil, err
	}

	if int(au.SequenceNumber) != expectedSeqNum {
		return nil, fmt.Errorf("unexpected sequence number: %d, expected %d", au.SequenceNumber, expectedSeqNum)
	}
	expectedSeqNum++

	switch au.CellFragmentIndication {
	case 0b11:
		if n != len(in) {
			return nil, fmt.Errorf("unread bytes detected")
		}
		return au.AUCellData, nil

	case 0b10:

	default:
		return nil, fmt.Errorf("unexpected cell_fragment_indication %v", au.CellFragmentIndication)
	}

	out := au.AUCellData

	for {
		var n2 int
		n2, err = au.Unmarshal(in[n:])
		if err != nil {
			return nil, err
		}
		n += n2

		if int(au.SequenceNumber) != expectedSeqNum {
			return nil, fmt.Errorf("unexpected sequence number: %d, expected %d", au.SequenceNumber, expectedSeqNum)
		}
		expectedSeqNum++

		out = append(out, au.AUCellData...)

		switch au.CellFragmentIndication {
		case 0b01:
			if n != len(in) {
				return nil, fmt.Errorf("unread bytes detected")
			}
			return out, nil

		case 0b00:

		default:
			return nil, fmt.Errorf("unexpected cell_fragment_indication %v", au.CellFragmentIndication)
		}
	}
}

func splitAC3Frames(data []byte) ([][]byte, error) {
	var frames [][]byte

	for len(data) != 0 {
		var syncInfo ac3.SyncInfo
		err := syncInfo.Unmarshal(data)
		if err != nil {
			return nil, err
		}

		size := syncInfo.FrameSize()
		if len(data) < size {
			return nil, fmt.Errorf("buffer is too short")
		}

		frames = append(frames, data[:size])
		data = data[size:]
	}

	return frames, nil
}

func splitEAC3Frames(data []byte) ([][]byte, error) {
	var frames [][]byte
	start := 0
	pos := 0

	for pos < len(data) {
		var syncInfo eac3.SyncInfo
		err := syncInfo.Unmarshal(data[pos:])
		if err != nil {
			return nil, err
		}

		size := syncInfo.FrameSize()
		if len(data)-pos < size {
			return nil, fmt.Errorf("buffer is too short")
		}

		startsAccessUnit := syncInfo.Strmtyp != 1 && syncInfo.Substreamid == 0
		if startsAccessUnit && pos != start {
			frames = append(frames, data[start:pos])
			start = pos
		}

		pos += size
	}

	return append(frames, data[start:]), nil
}

func h264LeadingStartCodeLen(buf []byte) int {
	switch {
	case len(buf) >= 4 && buf[0] == 0x00 && buf[1] == 0x00 && buf[2] == 0x00 && buf[3] == 0x01:
		return 4
	case len(buf) >= 3 && buf[0] == 0x00 && buf[1] == 0x00 && buf[2] == 0x01:
		return 3
	default:
		return 0
	}
}

func findFirstH264StartCode(buf []byte) int {
	i := bytes.Index(buf, []byte{0x00, 0x00, 0x01})
	if i == -1 {
		return -1
	}
	if i > 0 && buf[i-1] == 0x00 {
		return i - 1
	}
	return i
}

// splitNextH264AU concatenates pending and data and splits at the first Annex-B start code
// whose payload begins in data (including start codes whose zero bytes straddle the PES boundary).
func splitNextH264AU(pending, data []byte) ([]byte, []byte, bool) {
	initLen := h264LeadingStartCodeLen(pending)
	searchFrom := max(initLen, len(pending)-3)

	combined := make([]byte, len(pending)+len(data))
	copy(combined, pending)
	copy(combined[len(pending):], data)

	rel := bytes.Index(combined[searchFrom:], []byte{0x00, 0x00, 0x01})
	if rel == -1 {
		return combined, nil, false
	}

	scStart := searchFrom + rel
	if scStart > initLen && combined[scStart-1] == 0x00 {
		if len(pending) == initLen || scStart-1 > initLen {
			scStart--
		}
	}

	return combined[:scStart:scStart], combined[scStart:], true
}

// Reader is a MPEG-TS reader.
type Reader struct {
	R io.Reader

	tracks        []*Track
	tracksByPID   map[uint16]*Track
	preDem        *preDemuxer
	dem           *robustDemuxer
	onDecodeError ReaderOnDecodeErrorFunc
	onData        map[uint16]func(int64, int64, []byte) error
	onEOF         map[uint16]func() error
}

// Initialize initializes a Reader.
func (r *Reader) Initialize() error {
	rr := &rewindablereader.Reader{R: r.R, MaxSize: maxRewindedBytes}

	r.initializeDemuxer(rr)

	pmt, err := findPMT(r.dem)
	if err != nil {
		return err
	}

	tracks := make([]*Track, len(pmt.ElementaryStreams))

	for i, es := range pmt.ElementaryStreams {
		var track Track
		err = track.unmarshal(r.dem, es)
		if err != nil {
			return err
		}

		tracks[i] = &track
	}

	r.tracks = tracks
	r.tracksByPID = make(map[uint16]*Track, len(tracks))
	r.onData = make(map[uint16]func(int64, int64, []byte) error, len(tracks))
	r.onEOF = make(map[uint16]func() error, len(tracks))

	for _, track := range tracks {
		r.tracksByPID[track.PID] = track
		r.onData[track.PID] = func(int64, int64, []byte) error { return nil }
	}

	// rewind demuxer
	rr.Rewind()
	r.initializeDemuxer(rr)

	r.onDecodeError = func(_ error) {}

	return nil
}

func (r *Reader) initializeDemuxer(rr io.Reader) {
	r.preDem = &preDemuxer{R: rr}
	r.preDem.initialize()

	errorWrapper := &errorWrapper{R: r.preDem}

	ptsInterceptor := &ptsInterceptor{R: errorWrapper}

	astitsDem := astits.NewDemuxer(
		context.Background(),
		ptsInterceptor,
		astits.DemuxerOptPacketSize(packetSize),
	)

	r.dem = &robustDemuxer{ptsInterceptor: ptsInterceptor, astitsDem: astitsDem}
	r.dem.initialize()
}

// NewReader allocates a Reader.
//
// Deprecated: replaced by Reader.Initialize.
func NewReader(br io.Reader) (*Reader, error) {
	r := &Reader{
		R: br,
	}
	err := r.Initialize()
	return r, err
}

// Tracks returns detected tracks.
func (r *Reader) Tracks() []*Track {
	return r.tracks
}

// OnDecodeError sets a callback that is called when a non-fatal decode error occurs.
func (r *Reader) OnDecodeError(cb ReaderOnDecodeErrorFunc) {
	r.onDecodeError = cb
	r.preDem.OnDecodeError = cb
	r.dem.OnDecodeError = cb
}

// OnDataH265 sets a callback that is called when data from an H265 track is received.
func (r *Reader) OnDataH265(track *Track, cb ReaderOnDataH265Func) {
	r.onData[track.PID] = func(pts int64, dts int64, data []byte) error {
		var au h264.AnnexB
		err := au.Unmarshal(data)
		if err != nil {
			r.onDecodeError(err)
			return nil
		}

		if au[0][0] == byte(h265.NALUType_AUD_NUT<<1) {
			au = au[1:]

			if len(au) == 0 {
				r.onDecodeError(fmt.Errorf("empty access unit"))
				return nil
			}
		}

		return cb(pts, dts, au)
	}
}

// OnDataH264 sets a callback that is called when data from an H264 track is received.
func (r *Reader) OnDataH264(track *Track, cb ReaderOnDataH264Func) {
	var pending []byte
	var pendingPTS int64
	var pendingDTS int64
	hasPending := false

	emit := func(pts int64, dts int64, raw []byte) error {
		var au h264.AnnexB
		err := au.Unmarshal(raw)
		if err != nil {
			r.onDecodeError(err)
			return nil
		}

		if au[0][0] == byte(h264.NALUTypeAccessUnitDelimiter) {
			au = au[1:]

			if len(au) == 0 {
				r.onDecodeError(fmt.Errorf("empty access unit"))
				return nil
			}
		}

		return cb(pts, dts, au)
	}

	r.onData[track.PID] = func(pts int64, dts int64, data []byte) error {
		if !hasPending {
			scStart := findFirstH264StartCode(data)
			if scStart == -1 {
				r.onDecodeError(h264.ErrAnnexBNoInitialDelimiter)
				return nil
			}

			trimmed := data[scStart:]
			if len(trimmed) > maxH264AnnexBBufferSize {
				r.onDecodeError(fmt.Errorf(
					"access unit size (%d) is too big, maximum is %d",
					len(trimmed), h264.MaxAccessUnitSize))
				return nil
			}

			pending = slices.Clone(trimmed)
			pendingPTS = pts
			pendingDTS = dts
			hasPending = true
			return nil
		}

		if len(data) == 0 {
			r.onDecodeError(h264.ErrAnnexBNoInitialDelimiter)
			return nil
		}

		auBytes, next, found := splitNextH264AU(pending, data)
		if !found {
			if len(auBytes) > maxH264AnnexBBufferSize {
				pending = nil
				hasPending = false
				r.onDecodeError(fmt.Errorf(
					"access unit size (%d) is too big, maximum is %d",
					len(auBytes), h264.MaxAccessUnitSize))
				return nil
			}

			pending = auBytes
			return nil
		}

		prevPTS := pendingPTS
		prevDTS := pendingDTS

		if len(next) > maxH264AnnexBBufferSize {
			pending = nil
			hasPending = false
			err := emit(prevPTS, prevDTS, auBytes)
			if err != nil {
				return err
			}
			r.onDecodeError(fmt.Errorf(
				"access unit size (%d) is too big, maximum is %d",
				len(next), h264.MaxAccessUnitSize))
			return nil
		}

		pending = next
		pendingPTS = pts
		pendingDTS = dts

		return emit(prevPTS, prevDTS, auBytes)
	}

	r.onEOF[track.PID] = func() error {
		if !hasPending {
			return nil
		}

		raw := pending
		pts := pendingPTS
		dts := pendingDTS
		pending = nil
		hasPending = false

		return emit(pts, dts, raw)
	}
}

// OnDataMPEGxVideo sets a callback that is called when data from an MPEG-1/2/4 Video track is received.
//
// Deprecated: use OnDataMPEG4Video or OnDataMPEG1Video instead.
func (r *Reader) OnDataMPEGxVideo(track *Track, cb ReaderOnDataMPEGxVideoFunc) {
	r.onData[track.PID] = func(pts int64, _ int64, data []byte) error {
		if len(data) == 0 {
			r.onDecodeError(fmt.Errorf("empty frame"))
			return nil
		}

		return cb(pts, data)
	}
}

// OnDataMPEG4Video sets a callback that is called when data from an MPEG-4 Video track is received.
func (r *Reader) OnDataMPEG4Video(track *Track, cb ReaderOnDataMPEG4VideoFunc) {
	r.onData[track.PID] = func(pts int64, _ int64, data []byte) error {
		if len(data) == 0 {
			r.onDecodeError(fmt.Errorf("empty frame"))
			return nil
		}

		return cb(pts, data)
	}
}

// OnDataMPEG1Video sets a callback that is called when data from an MPEG-1/2 Video track is received.
func (r *Reader) OnDataMPEG1Video(track *Track, cb ReaderOnDataMPEG1VideoFunc) {
	r.onData[track.PID] = func(pts int64, _ int64, data []byte) error {
		if len(data) == 0 {
			r.onDecodeError(fmt.Errorf("empty frame"))
			return nil
		}

		return cb(pts, data)
	}
}

// OnDataOpus sets a callback that is called when data from an Opus track is received.
func (r *Reader) OnDataOpus(track *Track, cb ReaderOnDataOpusFunc) {
	r.onData[track.PID] = func(pts int64, dts int64, data []byte) error {
		if pts != dts {
			r.onDecodeError(fmt.Errorf("PTS is not equal to DTS"))
			return nil
		}

		pos := 0
		var packets [][]byte

		for {
			var au substructs.OpusAccessUnit
			n, err := au.Unmarshal(data[pos:])
			if err != nil {
				r.onDecodeError(err)
				return nil
			}
			pos += n

			packets = append(packets, au.Packet)

			if len(data[pos:]) == 0 {
				break
			}
		}

		return cb(pts, packets)
	}
}

// OnDataMPEG4Audio sets a callback that is called when data from an MPEG-4 Audio track is received.
func (r *Reader) OnDataMPEG4Audio(track *Track, cb ReaderOnDataMPEG4AudioFunc) {
	// start of a frame that ends in one of the next PES packets, and its PTS.
	var partial []byte
	var partialPTS int64

	r.onData[track.PID] = func(pts int64, dts int64, data []byte) error {
		if pts != dts {
			r.onDecodeError(fmt.Errorf("PTS is not equal to DTS"))
			return nil
		}

		// the PTS of a PES packet is the one of the first frame that starts in it
		// (ISO 13818-1, 2.4.3.7), so a frame that started before keeps its own PTS.
		resumed := len(partial) != 0
		if resumed {
			joined := make([]byte, len(partial)+len(data))
			n := copy(joined, partial)
			copy(joined[n:], data)
			data = joined
		}

		n := adtsWholeFramesLen(data)
		if n == 0 {
			if !resumed {
				partialPTS = pts
			}
			partial = data
			return nil
		}

		var pkts mpeg4audio.ADTSPackets
		err := pkts.Unmarshal(data[:n])
		if err != nil {
			partial = nil
			r.onDecodeError(fmt.Errorf("invalid ADTS: %w", err))
			return nil
		}

		aus := make([][]byte, len(pkts))
		for i, pkt := range pkts {
			aus[i] = pkt.AU
		}

		// whole frames that started in this PES packet
		started := len(pkts)
		groupPTS := pts
		if resumed {
			started--
			groupPTS = partialPTS
		}

		partial = data[n:]
		partialPTS = pts + int64(started)*mpeg4audio.SamplesPerAccessUnit*90000/int64(pkts[0].SampleRate)

		return cb(groupPTS, aus)
	}
}

// OnDataMPEG4AudioLATM sets a callback that is called when data from an MPEG-4 Audio LATM track is received.
// Elements that precede the first StreamMuxConfig are discarded.
func (r *Reader) OnDataMPEG4AudioLATM(track *Track, cb ReaderOnDataMPEG4AudioLATMFunc) {
	conf := track.Codec.(*codecs.MPEG4AudioLATM).StreamMuxConfig
	sampleRate := int64(conf.Programs[0].Layers[0].AudioSpecificConfig.SampleRate)
	confReceived := false

	r.onData[track.PID] = func(pts int64, dts int64, data []byte) error {
		if pts != dts {
			r.onDecodeError(fmt.Errorf("PTS is not equal to DTS"))
			return nil
		}

		var s mpeg4audio.AudioSyncStream
		err := s.Unmarshal(data)
		if err != nil {
			r.onDecodeError(err)
			return nil
		}

		els := s.AudioMuxElements

		if !confReceived {
			discarded := countLATMElementsWithoutConfig(els)
			if discarded == len(els) {
				return nil
			}

			confReceived = true
			els = els[discarded:]
			if discarded > 0 {
				pts += int64(discarded) * mpeg4audio.SamplesPerAccessUnit * 90000 / sampleRate
			}
		}

		return cb(pts, els)
	}
}

// OnDataSMPTE302M sets a callback that is called when data from a SMPTE 302M track is received.
// Samples are interleaved and big endian. Samples with a bit depth of 20 are stored in 24 bits, left-aligned.
func (r *Reader) OnDataSMPTE302M(track *Track, cb ReaderOnDataSMPTE302MFunc) {
	codec := track.Codec.(*codecs.SMPTE302M)

	r.onData[track.PID] = func(pts int64, dts int64, data []byte) error {
		if pts != dts {
			r.onDecodeError(fmt.Errorf("PTS is not equal to DTS"))
			return nil
		}

		var pkt substructs.SMPTE302MPacket
		err := pkt.Unmarshal(data)
		if err != nil {
			r.onDecodeError(err)
			return nil
		}

		if pkt.BitDepth != codec.BitDepth || pkt.ChannelCount != codec.ChannelCount {
			r.onDecodeError(fmt.Errorf("dynamic SMPTE 302M parameters are not supported"))
			return nil
		}

		return cb(pts, pkt.Samples)
	}
}

// OnDataMPEG1Audio sets a callback that is called when data from an MPEG-1 Audio track is received.
func (r *Reader) OnDataMPEG1Audio(track *Track, cb ReaderOnDataMPEG1AudioFunc) {
	r.onData[track.PID] = func(pts int64, dts int64, data []byte) error {
		if pts != dts {
			r.onDecodeError(fmt.Errorf("PTS is not equal to DTS"))
			return nil
		}

		var frames [][]byte

		for {
			var h mpeg1audio.FrameHeader
			err := h.Unmarshal(data)
			if err != nil {
				r.onDecodeError(err)
				return nil
			}

			fl := h.FrameLen()
			if len(data) < fl {
				r.onDecodeError(fmt.Errorf("buffer is too short"))
				return nil
			}

			var frame []byte
			frame, data = data[:fl], data[fl:]

			frames = append(frames, frame)

			if len(data) == 0 {
				break
			}
		}

		return cb(pts, frames)
	}
}

// OnDataAC3 sets a callback that is called when data from an AC-3 track is received.
// The callback receives the whole PES payload, that might contain multiple frames.
//
// Deprecated: replaced by OnDataAC32.
func (r *Reader) OnDataAC3(track *Track, cb ReaderOnDataAC3Func) {
	r.onData[track.PID] = func(pts int64, dts int64, data []byte) error {
		if pts != dts {
			r.onDecodeError(fmt.Errorf("PTS is not equal to DTS"))
			return nil
		}

		if len(data) == 0 {
			r.onDecodeError(fmt.Errorf("empty frame"))
			return nil
		}

		return cb(pts, data)
	}
}

// OnDataAC32 sets a callback that is called when data from an AC-3 track is received.
// A PES packet can contain multiple frames; the PTS refers to the first one.
func (r *Reader) OnDataAC32(track *Track, cb ReaderOnDataAC3Func2) {
	r.onData[track.PID] = func(pts int64, dts int64, data []byte) error {
		if pts != dts {
			r.onDecodeError(fmt.Errorf("PTS is not equal to DTS"))
			return nil
		}

		if len(data) == 0 {
			r.onDecodeError(fmt.Errorf("empty frame"))
			return nil
		}

		frames, err := splitAC3Frames(data)
		if err != nil {
			r.onDecodeError(err)
			return nil
		}

		return cb(pts, frames)
	}
}

// OnDataEAC3 sets a callback that is called when data from an E-AC-3 track is received.
// E-AC3 supports multiple substreams (independent + dependent) concatenated together.
// We validate only the first substream's sync header and pass the full data to the callback.
//
// Deprecated: replaced by OnDataEAC32.
func (r *Reader) OnDataEAC3(track *Track, cb ReaderOnDataEAC3Func) {
	r.onData[track.PID] = func(pts int64, dts int64, data []byte) error {
		if pts != dts {
			r.onDecodeError(fmt.Errorf("PTS is not equal to DTS"))
			return nil
		}

		if len(data) == 0 {
			r.onDecodeError(fmt.Errorf("empty frame"))
			return nil
		}

		return cb(pts, data)
	}
}

// OnDataEAC32 sets a callback that is called when data from an E-AC-3 track is received.
// A PES packet can contain multiple frames; the PTS refers to the first one.
// Each frame is an independent substream followed by its dependent substreams.
func (r *Reader) OnDataEAC32(track *Track, cb ReaderOnDataEAC3Func2) {
	r.onData[track.PID] = func(pts int64, dts int64, data []byte) error {
		if pts != dts {
			r.onDecodeError(fmt.Errorf("PTS is not equal to DTS"))
			return nil
		}

		if len(data) == 0 {
			r.onDecodeError(fmt.Errorf("empty frame"))
			return nil
		}

		frames, err := splitEAC3Frames(data)
		if err != nil {
			r.onDecodeError(err)
			return nil
		}

		return cb(pts, frames)
	}
}

// OnDataKLV sets a callback that is called when data from a KLV track is received.
func (r *Reader) OnDataKLV(track *Track, cb ReaderOnDataKLVFunc) {
	codec := track.Codec.(*codecs.KLV)

	if codec.Synchronous {
		r.onData[track.PID] = func(pts int64, _ int64, data []byte) error {
			out, err := readMetadataAUWrapper(data)
			if err != nil {
				r.onDecodeError(err)
				return nil
			}

			return cb(pts, out)
		}
	} else {
		r.onData[track.PID] = func(pts int64, _ int64, data []byte) error {
			if len(data) == 0 {
				r.onDecodeError(fmt.Errorf("empty KLV payload"))
				return nil
			}

			return cb(pts, data)
		}
	}
}

// OnDataDVBSubtitle sets a callback that is called when data from a DVB subtitle track is received.
func (r *Reader) OnDataDVBSubtitle(track *Track, cb ReaderOnDataDVBSubtitleFunc) {
	r.onData[track.PID] = func(pts int64, _ int64, data []byte) error {
		if len(data) == 0 {
			r.onDecodeError(fmt.Errorf("empty payload"))
			return nil
		}

		return cb(pts, data)
	}
}

// Read reads data.
func (r *Reader) Read() error {
	data, err := r.dem.nextData()
	if err != nil {
		if errors.Is(err, io.EOF) {
			for _, tr := range r.tracks {
				if fn, ok := r.onEOF[tr.PID]; ok {
					err2 := fn()
					if err2 != nil {
						return err2
					}
				}
			}
		}
		return err
	}

	if data.PES == nil {
		return nil
	}

	track, ok := r.tracksByPID[data.PID]
	if !ok {
		r.onDecodeError(fmt.Errorf("received data from undeclared track with PID %d", data.PID))
		return nil
	}

	var pts int64
	var dts int64

	if klvCodec, ok2 := track.Codec.(*codecs.KLV); ok2 && !klvCodec.Synchronous {
		if data.lastPTS == nil {
			return nil
		}

		pts = *data.lastPTS
	} else {
		if data.PES.Header.OptionalHeader == nil ||
			data.PES.Header.OptionalHeader.PTSDTSIndicator == astits.PTSDTSIndicatorNoPTSOrDTS ||
			data.PES.Header.OptionalHeader.PTSDTSIndicator == astits.PTSDTSIndicatorIsForbidden {
			r.onDecodeError(fmt.Errorf("PTS is missing"))
			return nil
		}

		pts = data.PES.Header.OptionalHeader.PTS.Base

		if data.PES.Header.OptionalHeader.PTSDTSIndicator == astits.PTSDTSIndicatorBothPresent {
			dts = data.PES.Header.OptionalHeader.DTS.Base
		} else {
			dts = pts
		}
	}

	return r.onData[data.PID](pts, dts, data.PES.Data)
}
