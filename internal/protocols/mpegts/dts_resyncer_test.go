package mpegts

import (
	"errors"
	"testing"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediamtx/internal/logger"
	"github.com/bluenviron/mediamtx/internal/test"
	"github.com/bluenviron/mediamtx/internal/unit"
)

type fakeExtractor struct {
	fail *bool
}

func (e fakeExtractor) Extract(_ [][]byte, pts int64) (int64, error) {
	if *e.fail {
		return 0, errors.New("invalid")
	}
	return pts, nil
}

func newTestResyncer(fail *bool) *dtsResyncer {
	return &dtsResyncer{
		newExtractor:   func() dtsExtractor { return fakeExtractor{fail: fail} },
		isRandomAccess: func(au [][]byte) bool { return au[0][0] == 1 },
		parent:         test.NilLogger,
	}
}

func TestDTSResyncerUnsupportedStream(t *testing.T) {
	fail := true
	_, _, err := newTestResyncer(&fail).extract([][]byte{{1}}, 0)
	require.Error(t, err)
}

func TestDTSResyncerDamagedKeyframe(t *testing.T) {
	keyframe, frame := [][]byte{{1}}, [][]byte{{0}}
	fail := false
	d := newTestResyncer(&fail)

	_, ok, err := d.extract(keyframe, 0)
	require.NoError(t, err)
	require.True(t, ok)

	fail = true
	for _, au := range [][][]byte{frame, keyframe, frame} {
		_, ok, err = d.extract(au, 1)
		require.NoError(t, err)
		require.False(t, ok)
	}

	fail = false
	_, ok, _ = d.extract(frame, 2)
	require.False(t, ok)

	dts, ok, err := d.extract(keyframe, 3)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, int64(3), dts)
}

func TestDTSResyncerStreamBecomesUnsupported(t *testing.T) {
	keyframe, frame := [][]byte{{1}}, [][]byte{{0}}

	for _, ca := range []struct {
		name         string
		failKeyframe bool
	}{
		{"every keyframe fails", true},
		{"every gop fails after its keyframe", false},
	} {
		t.Run(ca.name, func(t *testing.T) {
			fail := false
			d := newTestResyncer(&fail)
			warnings := 0
			d.parent = test.Logger(func(logger.Level, string, ...any) { warnings++ })

			_, _, err := d.extract(keyframe, 0)
			require.NoError(t, err)

			gops := 0
			for ; err == nil && gops < 100; gops++ {
				fail = ca.failKeyframe
				_, _, err = d.extract(keyframe, 1)
				if err == nil {
					fail = true
					_, _, err = d.extract(frame, 1)
				}
			}
			require.ErrorContains(t, err, "invalid")
			require.Greater(t, gops, 20)
			require.InDelta(t, gops, warnings, 1)
		})
	}
}

func TestDTSResyncerCleanGOPResetsLimit(t *testing.T) {
	keyframe, frame := [][]byte{{1}}, [][]byte{{0}}
	fail := false
	d := newTestResyncer(&fail)

	for range 100 {
		for _, lost := range []bool{true, false} {
			fail = false
			_, ok, err := d.extract(keyframe, 1)
			require.NoError(t, err)
			require.True(t, ok)

			fail = lost
			_, _, err = d.extract(frame, 1)
			require.NoError(t, err)
		}
	}
}

func TestDTSResyncerLossInManyGOPs(t *testing.T) {
	d := &dtsResyncer{
		newExtractor: func() dtsExtractor {
			e := &h264.DTSExtractor{}
			e.Initialize()
			return e
		},
		isRandomAccess: h264.IsRandomAccess,
		parent:         test.NilLogger,
	}

	const lossyGOPs = 25
	skipped := 0
	for n := range testGOP * (lossyGOPs + 1) {
		if pos := n % testGOP; n/testGOP < lossyGOPs && pos >= 10 && pos < 25 {
			continue
		}
		u := accessUnit(n)
		_, ok, err := d.extract(u.Payload.(unit.PayloadH264), u.PTS)
		require.NoError(t, err)
		if !ok {
			skipped++
			require.Less(t, n/testGOP, lossyGOPs)
		}
	}
	require.GreaterOrEqual(t, skipped, lossyGOPs)
}
