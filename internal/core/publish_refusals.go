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
	authErr, isAuthErr := errors.AsType[*auth.Error](err)
	if isAuthErr && authErr.AskCredentials {
		return
	}

	code, message := defs.APIPublishRefusalCodeRejected, err.Error()
	if isAuthErr {
		// the original message may contain secrets, like the reply of the authentication server.
		code, message = defs.APIPublishRefusalCodeAuthenticationFailed, "authentication failed"
	} else if _, ok := errors.AsType[*conf.PathNotConfiguredError](err); ok {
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
	p.byPath[name] = defs.APIPublishRefusal{Path: name, Time: time.Now(), Code: code, Error: message}
}

func (p *publishRefusals) remove(name string) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	delete(p.byPath, name)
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
