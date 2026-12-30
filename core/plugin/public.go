package core

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	"github.com/dwi-mahardika05/go-pawcore/core/acl"
	model "github.com/dwi-mahardika05/go-pawcore/model/plugin"
	user "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// publicRest limits an anonymous path to plain segments: no dots, escapes or backslashes, so it
// can never climb out of the plugin's /public/ folder.
var publicRest = regexp.MustCompile(`^[a-zA-Z0-9_-]+(/[a-zA-Z0-9_-]+)*/?$`)

// SetPublic turns the anonymous routes of a plugin on or off.
func (s *Service) SetPublic(ctx context.Context, p user.Principal, name string, on bool) (model.Plugin, error) {
	if err := acl.Require(ctx, p, permPluginManage); err != nil {
		return model.Plugin{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	pl, err := s.store.PluginByName(ctx, name)
	if err != nil {
		return model.Plugin{}, err
	}
	if on && len(pl.Manifest.PublicRoutes) == 0 {
		return model.Plugin{}, constants.ErrNotFound
	}
	if err := s.store.SetPublic(ctx, name, on); err != nil {
		return model.Plugin{}, err
	}
	pl.PublicEnabled = on
	pl.Running = s.rt.Running(name)
	return pl, nil
}

// ForwardPublic serves an anonymous GET. It only ever reaches the plugin's /public/ routes, and the
// plugin receives no identity. Anything not allowed looks like it does not exist.
func (s *Service) ForwardPublic(w http.ResponseWriter, r *http.Request, name, rest, clientIP, requestID string) error {
	// POST must be JSON, so another site cannot send it with a plain HTML form.
	post := r.Method == http.MethodPost && strings.HasPrefix(r.Header.Get("Content-Type"), "application/json")
	if (r.Method != http.MethodGet && !post) || !publicRest.MatchString(rest) {
		return constants.ErrNotFound
	}
	pl, err := s.store.PluginByName(r.Context(), name)
	if err != nil {
		return err
	}
	if !pl.Enabled || !pl.PublicEnabled || len(pl.Manifest.PublicRoutes) == 0 {
		return constants.ErrNotFound
	}
	if post {
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	}
	return s.rt.Forward(w, r, name, "public/"+strings.TrimSuffix(rest, "/"), Identity{ClientIP: clientIP, RequestID: requestID})
}
