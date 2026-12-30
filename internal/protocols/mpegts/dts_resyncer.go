package mpegts

import (
	"fmt"

	"github.com/bluenviron/mediamtx/internal/logger"
)

// Heavy loss can damage many GOPs in a row, an unsupported stream damages all of them.
// 30 GOPs are 30 to 60 seconds with the usual keyframe interval of 1 to 2 seconds.
const maxDTSErrors = 30

type dtsExtractor interface {
	Extract(au [][]byte, pts int64) (int64, error)
}

// dtsResyncer computes the DTS of access units.
// Frames lost by the publisher look like reordered frames to the extractor, which then fails.
// When this happens, access units are skipped until the next random access one.
// The error is returned after maxDTSErrors errors without a GOP free of them.
type dtsResyncer struct {
	newExtractor   func() dtsExtractor
	isRandomAccess func(au [][]byte) bool
	parent         logger.Writer

	extractor dtsExtractor
	started   bool
	errors    int
}

// extract returns false when the access unit has to be skipped.
func (d *dtsResyncer) extract(au [][]byte, pts int64) (int64, bool, error) {
	isRandomAccess := d.isRandomAccess(au)
	isFirst := d.extractor == nil

	switch {
	case isFirst && !isRandomAccess:
		return 0, false, nil
	case isFirst:
		d.extractor = d.newExtractor()
	case isRandomAccess:
		// the previous GOP had no errors.
		d.errors = 0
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
	d.errors++

	if d.errors >= maxDTSErrors {
		return 0, false, fmt.Errorf("unable to compute DTS %d times in a row: %w", d.errors, err)
	}

	d.parent.Log(logger.Warn, "unable to compute DTS, skipping frames until next keyframe: %v", err)

	if isFirst {
		return 0, false, nil
	}

	// the access unit that failed may be a random access one.
	return d.extract(au, pts)
}
