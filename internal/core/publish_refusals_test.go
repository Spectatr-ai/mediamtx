package core

import (
	"errors"
	"fmt"
	"testing"

	"github.com/bluenviron/gortsplib/v5/pkg/description"
	"github.com/stretchr/testify/require"

	"github.com/bluenviron/mediamtx/internal/auth"
	"github.com/bluenviron/mediamtx/internal/conf"
	"github.com/bluenviron/mediamtx/internal/defs"
	"github.com/bluenviron/mediamtx/internal/test"
)

func TestPathManagerPublishRefusals(t *testing.T) {
	pm := &pathManager{
		authManager: test.NilAuthManager,
		pathConfs:   map[string]*conf.Path{"live/on": {Name: "live/on", Source: "publisher"}},
		parent:      test.NilLogger,
	}
	pm.initialize()
	defer pm.close()

	publish := func(name string) error {
		_, err := pm.AddPublisher(defs.PathAddPublisherReq{
			Author:        &dummyPublisher{},
			Desc:          &description.Session{Medias: []*description.Media{test.MediaH264}},
			AccessRequest: defs.PathAccessRequest{Name: name, Publish: true},
		})
		return err
	}

	require.NoError(t, publish("live/on"))
	_, err := pm.APIPublishRefusalsGet("live/on")
	require.ErrorIs(t, err, conf.ErrPathNotFound)

	require.Error(t, publish("live/on"))
	refusal, err := pm.APIPublishRefusalsGet("live/on")
	require.NoError(t, err)
	require.Equal(t, defs.APIPublishRefusalCodeAlreadyPublishing, refusal.Code)
	require.Equal(t, "someone is already publishing to path 'live/on'", refusal.Error)

	_, err = pm.FindPathConf(defs.PathFindPathConfReq{
		Author:        &dummyPublisher{},
		AccessRequest: defs.PathAccessRequest{Name: "live/off", Publish: true},
	})
	require.Error(t, err)
	refusal, err = pm.APIPublishRefusalsGet("live/off")
	require.NoError(t, err)
	require.Equal(t, defs.APIPublishRefusalCodeNotConfigured, refusal.Code)

	_, err = pm.FindPathConf(defs.PathFindPathConfReq{
		Author:        &dummyPublisher{},
		AccessRequest: defs.PathAccessRequest{Name: "live/read"},
	})
	require.Error(t, err)
	_, err = pm.APIPublishRefusalsGet("live/read")
	require.ErrorIs(t, err, conf.ErrPathNotFound)
}

func TestPathManagerAcceptedPublisherClearsRefusal(t *testing.T) {
	pm := &pathManager{
		authManager: test.NilAuthManager,
		pathConfs:   map[string]*conf.Path{"live/on": {Name: "live/on", Source: "publisher"}},
		parent:      test.NilLogger,
	}
	pm.initialize()
	defer pm.close()

	pm.refusals.add("live/on", errors.New("refused"))
	pm.refusals.add("live/other", errors.New("refused"))

	_, err := pm.AddPublisher(defs.PathAddPublisherReq{
		Author:        &dummyPublisher{},
		Desc:          &description.Session{Medias: []*description.Media{test.MediaH264}},
		AccessRequest: defs.PathAccessRequest{Name: "live/on", Publish: true},
	})
	require.NoError(t, err)

	_, err = pm.APIPublishRefusalsGet("live/on")
	require.ErrorIs(t, err, conf.ErrPathNotFound)
	_, err = pm.APIPublishRefusalsGet("live/other")
	require.NoError(t, err)
}

func TestPublishRefusals(t *testing.T) {
	var p publishRefusals

	p.add("auth", &auth.Error{AskCredentials: true})
	_, ok := p.get("auth")
	require.False(t, ok)

	p.add("auth", &auth.Error{Wrapped: errors.New("server replied: wrong password 'secret'")})
	refusal, ok := p.get("auth")
	require.True(t, ok)
	require.Equal(t, defs.APIPublishRefusalCodeAuthenticationFailed, refusal.Code)
	require.Equal(t, "authentication failed", refusal.Error)

	for i := range maxPublishRefusals + 5 {
		p.add(fmt.Sprintf("path%d", i), errors.New("configuration does not match"))
	}
	require.Len(t, p.byPath, maxPublishRefusals)
	_, ok = p.get("path0")
	require.False(t, ok)
	refusal, ok = p.get(fmt.Sprintf("path%d", maxPublishRefusals+4))
	require.True(t, ok)
	require.Equal(t, defs.APIPublishRefusalCodeRejected, refusal.Code)
}
