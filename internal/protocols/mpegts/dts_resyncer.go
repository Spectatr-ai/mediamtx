package mpegts

import (
	"github.com/bluenviron/mediamtx/internal/logger"
)

type dtsExtractor interface {
	Extract(au [][]byte, pts int64) (int64, error)
}

// dtsResyncer computes the DTS of access units.
// Frames lost by the publisher look like reordered frames to the extractor, which then fails.
// When this happens, access units are skipped until the next random access one.
type dtsResyncer struct {
	newExtractor   func() dtsExtractor
	isRandomAccess func(au [][]byte) bool
	parent         logger.Writer

	extractor dtsExtractor
	started   bool
}

// extract returns false when the access unit has to be skipped.
func (d *dtsResyncer) extract(au [][]byte, pts int64) (int64, bool, error) {
	isFirst := d.extractor == nil

	if isFirst {
		if !d.isRandomAccess(au) {
			return 0, false, nil
		}
		d.extractor = d.newExtractor()
	}

	dts, err := d.extractor.Extract(au, pts)
	if err == nil {
		d.started = true
		return dts, true, nil
	}

	// the stream itself is unsupported, resyncing would fail forever.
	if !d.started {
		return 0, false, err
	}

	d.extractor = nil

	if isFirst {
		return 0, false, nil
	}

	d.parent.Log(logger.Warn, "unable to compute DTS, skipping frames until next keyframe: %v", err)

	// the access unit that failed may be a random access one.
	return d.extract(au, pts)
}
