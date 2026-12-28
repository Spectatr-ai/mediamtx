package mpegts

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediamtx/internal/test"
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
