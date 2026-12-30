// Package locale manages languages, interface texts and machine translation.
package locale

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/core/acl"
	"github.com/dwi-mahardika05/go-pawcore/core/validate"
	"github.com/dwi-mahardika05/go-pawcore/external/translator"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

const (
	// Source is the language every text is translated from. It cannot be removed.
	Source     = "en"
	permManage = "setting:manage"
	batchSize  = 25
)

var codePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$`)

// Locale is one language.
type Locale struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	IsDefault bool   `json:"is_default"`
}

// Missing counts untranslated keys of one menu (the first segment of a key).
type Missing struct {
	Scope string `json:"scope"`
	Menu  string `json:"menu"`
	Count int    `json:"count"`
}

// Store is the persistence port.
type Store interface {
	Locales(ctx context.Context) ([]Locale, error)
	AddLocale(ctx context.Context, code, name string) error
	SetActive(ctx context.Context, code string, active bool) error
	DeleteLocale(ctx context.Context, code string) error
	Texts(ctx context.Context, scope, locale string) (map[string]string, error)
	// SaveText overwrites a text when manual is true, and only fills a gap otherwise.
	SaveText(ctx context.Context, scope, locale, key, value string, manual bool) error
	Config(ctx context.Context) (translator.Config, error)
	SaveConfig(ctx context.Context, c translator.Config) error
}

// Service holds the locale rules.
type Service struct{ store Store }

// NewService returns a Service.
func NewService(store Store) *Service { return &Service{store: store} }

func validScope(s string) error {
	if s != "admin" && s != "landing" {
		return validate.Invalid("scope must be admin or landing")
	}
	return nil
}

func (s *Service) find(ctx context.Context, code string) (Locale, error) {
	list, err := s.store.Locales(ctx)
	if err != nil {
		return Locale{}, err
	}
	for _, l := range list {
		if l.Code == code {
			return l, nil
		}
	}
	return Locale{}, validate.Invalid("unknown language")
}

// Locales lists every language.
func (s *Service) Locales(ctx context.Context, p model.Principal) ([]Locale, error) {
	if err := acl.Require(ctx, p, permManage); err != nil {
		return nil, err
	}
	return s.store.Locales(ctx)
}

// Add creates an inactive language.
func (s *Service) Add(ctx context.Context, p model.Principal, code, name string) error {
	if err := acl.Require(ctx, p, permManage); err != nil {
		return err
	}
	if !codePattern.MatchString(code) || strings.TrimSpace(name) == "" {
		return validate.Invalid("a valid language code and name are required")
	}
	return s.store.AddLocale(ctx, code, strings.TrimSpace(name))
}

// SetActive switches a language. Activating one with untranslated texts returns them
// and changes nothing, unless force is true.
func (s *Service) SetActive(ctx context.Context, p model.Principal, code string, active, force bool) ([]Missing, error) {
	if err := acl.Require(ctx, p, permManage); err != nil {
		return nil, err
	}
	l, err := s.find(ctx, code)
	if err != nil {
		return nil, err
	}
	if !active && (l.IsDefault || code == Source) {
		return nil, validate.Invalid("this language cannot be deactivated")
	}
	if active && !force && code != Source {
		missing, err := s.missing(ctx, code)
		if err != nil || len(missing) > 0 {
			return missing, err
		}
	}
	return nil, s.store.SetActive(ctx, code, active)
}

func (s *Service) missing(ctx context.Context, code string) ([]Missing, error) {
	out := []Missing{}
	for _, scope := range []string{"admin", "landing"} {
		source, err := s.store.Texts(ctx, scope, Source)
		if err != nil {
			return nil, err
		}
		have, err := s.store.Texts(ctx, scope, code)
		if err != nil {
			return nil, err
		}
		count := map[string]int{}
		for key := range source {
			if have[key] == "" {
				menu, _, _ := strings.Cut(key, ".")
				count[menu]++
			}
		}
		for menu, n := range count {
			out = append(out, Missing{Scope: scope, Menu: menu, Count: n})
		}
	}
	return out, nil
}

// Delete removes a language and its texts.
func (s *Service) Delete(ctx context.Context, p model.Principal, code string) error {
	if err := acl.Require(ctx, p, permManage); err != nil {
		return err
	}
	l, err := s.find(ctx, code)
	if err != nil {
		return err
	}
	if l.IsDefault || code == Source {
		return validate.Invalid("this language cannot be deleted")
	}
	return s.store.DeleteLocale(ctx, code)
}

// Texts returns the stored texts of one language.
func (s *Service) Texts(ctx context.Context, p model.Principal, scope, code string) (map[string]string, error) {
	if err := acl.Require(ctx, p, permManage); err != nil {
		return nil, err
	}
	if err := validScope(scope); err != nil {
		return nil, err
	}
	return s.store.Texts(ctx, scope, code)
}

// Save stores texts. With manual false only missing keys are added, which is how a
// frontend registers its built-in texts.
func (s *Service) Save(ctx context.Context, p model.Principal, scope, code string, values map[string]string, manual bool) error {
	if err := acl.Require(ctx, p, permManage); err != nil {
		return err
	}
	if err := validScope(scope); err != nil {
		return err
	}
	if _, err := s.find(ctx, code); err != nil {
		return err
	}
	for key, value := range values {
		if key == "" || len(key) > 200 || len(value) > 5000 {
			return validate.Invalid("key or text is too long or empty")
		}
		if err := s.store.SaveText(ctx, scope, code, key, value, manual); err != nil {
			return err
		}
	}
	return nil
}

// Translate fills up to batchSize missing texts from English and reports how many remain.
func (s *Service) Translate(ctx context.Context, p model.Principal, scope, menu, code string) (done, remaining int, err error) {
	if err = acl.Require(ctx, p, permManage); err != nil {
		return
	}
	if err = validScope(scope); err != nil {
		return
	}
	if _, err = s.find(ctx, code); err != nil || code == Source {
		return
	}
	cfg, err := s.store.Config(ctx)
	if err != nil {
		return
	}
	source, err := s.store.Texts(ctx, scope, Source)
	if err != nil {
		return
	}
	have, err := s.store.Texts(ctx, scope, code)
	if err != nil {
		return
	}
	for key, text := range source {
		first, _, _ := strings.Cut(key, ".")
		if have[key] != "" || text == "" || (menu != "" && menu != first) {
			continue
		}
		if done == batchSize {
			remaining++
			continue
		}
		value, terr := translator.Translate(ctx, cfg, text, Source, code)
		if terr != nil {
			return done, remaining, validate.Invalid("translation failed: " + terr.Error())
		}
		if err = s.store.SaveText(ctx, scope, code, key, value, false); err != nil {
			return
		}
		done++
	}
	return
}

// Config returns the translator settings without the API key.
func (s *Service) Config(ctx context.Context, p model.Principal) (translator.Config, bool, error) {
	if err := acl.Require(ctx, p, permManage); err != nil {
		return translator.Config{}, false, err
	}
	c, err := s.store.Config(ctx)
	hasKey := c.APIKey != ""
	c.APIKey = ""
	return c, hasKey, err
}

// SaveConfig stores the translator settings. An empty API key keeps the stored one,
// except when the URL changes: the old key must not be sent to a new address.
func (s *Service) SaveConfig(ctx context.Context, p model.Principal, c translator.Config) error {
	if err := acl.Require(ctx, p, permManage); err != nil {
		return err
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || c.Body == "" || c.ResponsePath == "" {
		return validate.Invalid("url, body and response path are required")
	}
	old, err := s.store.Config(ctx)
	if err != nil {
		return err
	}
	if c.APIKey == "" && c.URL == old.URL {
		c.APIKey = old.APIKey
	}
	return s.store.SaveConfig(ctx, c)
}

// Public returns the texts of an active language, with English filling the gaps.
func (s *Service) Public(ctx context.Context, scope, code string) (map[string]string, error) {
	if err := validScope(scope); err != nil {
		return nil, err
	}
	l, err := s.find(ctx, code)
	if err != nil || !l.Active {
		return nil, validate.Invalid("unknown language")
	}
	out, err := s.store.Texts(ctx, scope, Source)
	if err != nil {
		return nil, err
	}
	own, err := s.store.Texts(ctx, scope, code)
	for k, v := range own {
		out[k] = v
	}
	return out, err
}

// Active lists the languages visitors can choose.
func (s *Service) Active(ctx context.Context) ([]Locale, error) {
	list, err := s.store.Locales(ctx)
	out := []Locale{}
	for _, l := range list {
		if l.Active {
			out = append(out, l)
		}
	}
	return out, err
}
