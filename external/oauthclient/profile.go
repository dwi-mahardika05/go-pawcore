package oauthclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	core "github.com/dwi-mahardika05/go-pawcore/core/user"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

func fetchProfile(ctx context.Context, p model.OAuthProvider, c *http.Client) (core.OAuthProfile, error) {
	switch p.Code {
	case "google":
		var v struct {
			Sub           string `json:"sub"`
			Email         string `json:"email"`
			EmailVerified bool   `json:"email_verified"`
			Name          string `json:"name"`
		}
		if err := getJSON(ctx, c, p.UserInfoURL, &v); err != nil {
			return core.OAuthProfile{}, err
		}
		return core.OAuthProfile{ID: v.Sub, Email: v.Email, Name: v.Name, EmailVerified: v.EmailVerified}, nil

	case "github":
		var u struct {
			ID    int64  `json:"id"`
			Login string `json:"login"`
			Name  string `json:"name"`
		}
		if err := getJSON(ctx, c, p.UserInfoURL, &u); err != nil {
			return core.OAuthProfile{}, err
		}
		// The public profile email may be hidden, so read the verified primary one explicitly.
		var emails []struct {
			Email    string `json:"email"`
			Primary  bool   `json:"primary"`
			Verified bool   `json:"verified"`
		}
		if err := getJSON(ctx, c, strings.TrimRight(p.UserInfoURL, "/")+"/emails", &emails); err != nil {
			return core.OAuthProfile{}, err
		}
		prof := core.OAuthProfile{ID: fmt.Sprint(u.ID), Name: u.Name}
		if prof.Name == "" {
			prof.Name = u.Login
		}
		for _, e := range emails {
			if e.Primary && e.Verified {
				prof.Email, prof.EmailVerified = e.Email, true
				break
			}
		}
		return prof, nil
	}
	return core.OAuthProfile{}, fmt.Errorf("unsupported oauth provider %q", p.Code)
}

func getJSON(ctx context.Context, c *http.Client, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", url, res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}
