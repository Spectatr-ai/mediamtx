package mpegts

import (
	"bufio"
	"bytes"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluenviron/gortsplib/v5/pkg/description"
	"github.com/bluenviron/gortsplib/v5/pkg/format"
	mcmpegts "github.com/bluenviron/mediacommon/v2/pkg/formats/mpegts"
	srt "github.com/datarhei/gosrt"
	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediamtx/internal/logger"
	"github.com/bluenviron/mediamtx/internal/stream"
	"github.com/bluenviron/mediamtx/internal/test"
	"github.com/bluenviron/mediamtx/internal/unit"
)

const (
	testGOP           = 60
	testFrameDuration = 3000
)

// x264, high profile, 320x180. 4 bits of frame_num and 6 bits of pic_order_cnt_lsb.
var (
	testSPS = []byte{
		0x67, 0x64, 0x00, 0x0d, 0xac, 0xd9, 0x41, 0x41, 0x9f, 0x9f, 0x01, 0x10,
		0x00, 0x00, 0x03, 0x00, 0x10, 0x00, 0x00, 0x03, 0x03, 0xc0, 0xf1, 0x42, 0x99, 0x60,
	}
	testPPS = []byte{0x68, 0xef, 0x8f, 0xcb}
)

type discardConn struct {
	srt.Conn
}

func (discardConn) SetWriteDeadline(time.Time) error {
	return nil
}

// slice returns the start of a slice with the given picture order count.
func slice(idr bool, poc int) []byte {
	bits := "1" + "00111" + "1" + "0000" // first_mb_in_slice, slice_type, pic_parameter_set_id, frame_num
	typ := byte(0x41)
	if idr {
		bits = "1" + "0001000" + "1" + "0000" + "1" // idr_pic_id
		typ = 0x65
	}
	for i := 5; i >= 0; i-- {
		bits += string(rune('0' + (poc>>i)&1))
	}
	for len(bits)%8 != 0 {
		bits += "1"
	}
	out := []byte{typ}
	for i := 0; i < len(bits); i += 8 {
		var b byte
		for _, c := range bits[i : i+8] {
			b = b<<1 | byte(c-'0')
		}
		out = append(out, b)
	}
	return append(out, 0xff, 0xff, 0xff, 0xff)
}

// accessUnit returns the n-th frame, in decoding order, of a stream with a B-frame after each P-frame.
func accessUnit(n int) *unit.Unit {
	pos := n % testGOP
	display := pos
	switch {
	case pos == 0 || pos == testGOP-1:
	case pos%2 == 1:
		display = pos + 1
	default:
		display = pos - 1
	}
	pts := int64(n-pos+display) * testFrameDuration
	if pos == 0 {
		return &unit.Unit{PTS: pts, Payload: unit.PayloadH264{testSPS, testPPS, slice(true, 0)}}
	}
	return &unit.Unit{PTS: pts, Payload: unit.PayloadH264{slice(false, (display*2)%64)}}
}

func TestFromStreamLostFrames(t *testing.T) {
	desc := &description.Session{Medias: []*description.Media{{
		Type:    description.MediaTypeVideo,
		Formats: []format.Format{&format.H264{PayloadTyp: 96, SPS: testSPS, PPS: testPPS, PacketizationMode: 1}},
	}}}

	strm := &stream.Stream{
		OrigDesc:          desc,
		WriteQueueSize:    512,
		RTPMaxPayloadSize: 1450,
		Parent:            test.NilLogger,
	}
	require.NoError(t, strm.Initialize())
	defer strm.Close()

	subStream := &stream.SubStream{Stream: strm}
	require.NoError(t, subStream.Initialize())

	var warnings atomic.Int64
	r := &stream.Reader{Parent: test.Logger(func(l logger.Level, _ string, _ ...any) {
		if l == logger.Warn {
			warnings.Add(1)
		}
	})}

	var buf bytes.Buffer
	bw := bufio.NewWriter(&buf)
	require.NoError(t, FromStream(desc, r, bw, discardConn{}, time.Second))
	strm.AddReader(r)

	const lostFrom, lostTo, frames = 70, 85, testGOP * 4
	for n := range frames {
		if n < lostFrom || n >= lostTo {
			subStream.WriteUnit(desc.Medias[0], desc.Medias[0].Formats[0], accessUnit(n))
		}
	}

	select {
	case err := <-r.Error():
		t.Fatalf("the reader was closed: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	strm.RemoveReader(r)

	mr := &mcmpegts.Reader{R: bytes.NewReader(buf.Bytes())}
	require.NoError(t, mr.Initialize())

	var got []int64
	lastDTS := int64(-1)
	mr.OnDataH264(mr.Tracks()[0], func(pts int64, dts int64, _ [][]byte) error {
		require.Greater(t, dts, lastDTS)
		lastDTS = dts
		got = append(got, pts/testFrameDuration)
		return nil
	})
	for mr.Read() == nil { //nolint:revive
	}

	// frames resume at the keyframe that follows the loss, with their own timestamps.
	require.Contains(t, got, int64(lostFrom-2))
	require.Contains(t, got, int64(testGOP*2))
	require.Contains(t, got, int64(frames-1))
	require.Equal(t, int64(1), warnings.Load())
}
