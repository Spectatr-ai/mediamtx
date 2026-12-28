package core

import (
	"errors"
	"sync"
	"time"

	"github.com/bluenviron/mediamtx/internal/auth"
	"github.com/bluenviron/mediamtx/internal/conf"
	"github.com/bluenviron/mediamtx/internal/defs"
)

// anyone can publish to any name, so the number of names must be bounded.
const maxPublishRefusals = 1000

// publishRefusals holds the last refused publisher of each path, whether the path exists or not.
type publishRefusals struct {
	mutex  sync.Mutex
	byPath map[string]defs.APIPublishRefusal
}

func (p *publishRefusals) add(name string, err error) {
	// credentials are requested by returning an error to publishers that did not provide them.
	if _, ok := errors.AsType[*auth.Error](err); ok {
		return
	}

	code := defs.APIPublishRefusalCodeRejected
	if _, ok := errors.AsType[*conf.PathNotConfiguredError](err); ok {
		code = defs.APIPublishRefusalCodeNotConfigured
	} else if _, ok = errors.AsType[*defs.PathAlreadyPublishingError](err); ok {
		code = defs.APIPublishRefusalCodeAlreadyPublishing
	}

	p.mutex.Lock()
	defer p.mutex.Unlock()

	if p.byPath == nil {
		p.byPath = make(map[string]defs.APIPublishRefusal)
	}
	if _, ok := p.byPath[name]; !ok && len(p.byPath) >= maxPublishRefusals {
		p.removeOldest()
	}
	p.byPath[name] = defs.APIPublishRefusal{Path: name, Time: time.Now(), Code: code, Error: err.Error()}
}

func (p *publishRefusals) get(name string) (*defs.APIPublishRefusal, bool) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	refusal, ok := p.byPath[name]
	return &refusal, ok
}

func (p *publishRefusals) removeOldest() {
	var oldest *defs.APIPublishRefusal
	for _, refusal := range p.byPath {
		if oldest == nil || refusal.Time.Before(oldest.Time) {
			oldest = &refusal
		}
	}
	delete(p.byPath, oldest.Path)
}
