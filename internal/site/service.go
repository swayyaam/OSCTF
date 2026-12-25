// Package site is the site-settings domain service: the branding and sign-up policy an admin
// changes at runtime. Settings an admin has never changed resolve to the deployment's defaults.
package site

import (
	"context"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/swayyaam/OSCTF/internal/apperr"
	"github.com/swayyaam/OSCTF/internal/db/gen"
)

const (
	maxName      = 60
	maxLogoBytes = 128 << 10
	maxHome      = 20000
	maxFooter    = 500
	maxTeamSize  = 100
)

var accentRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// logoPrefixes are the accepted logo encodings. The logo is a data URI because the
// Content-Security-Policy allows images only from this origin and data:. It is rendered in an
// <img>, where an SVG cannot run script.
var logoPrefixes = []string{
	"data:image/png;base64,", "data:image/jpeg;base64,", "data:image/webp;base64,", "data:image/svg+xml;base64,",
}

// Defaults are the environment-configured values used until an admin overrides them.
type Defaults struct {
	RegistrationOpen bool
	TeamMaxSize      int
}

// Settings are the effective site settings.
type Settings struct {
	Name             string
	Logo             string
	AccentColor      string
	DefaultTheme     string
	HomeContent      string
	FooterText       string
	RegistrationOpen bool
	TeamMaxSize      int
}

// UpdateInput is a partial update; nil fields are unchanged.
type UpdateInput struct {
	Name             *string
	Logo             *string
	AccentColor      *string
	DefaultTheme     *string
	HomeContent      *string
	FooterText       *string
	RegistrationOpen *bool
	TeamMaxSize      *int
}

// Service implements site-settings operations.
type Service struct {
	q   *gen.Queries
	def Defaults
}

// New builds the service.
func New(q *gen.Queries, def Defaults) *Service { return &Service{q: q, def: def} }

// Get returns the effective settings.
func (s *Service) Get(ctx context.Context) (Settings, error) {
	row, err := s.q.GetSiteSettings(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("site: get settings: %w", err)
	}
	return s.resolve(row), nil
}

// RegistrationOpen reports whether sign-up is currently allowed.
func (s *Service) RegistrationOpen(ctx context.Context) (bool, error) {
	set, err := s.Get(ctx)
	return set.RegistrationOpen, err
}

// TeamMaxSize returns the current team-size cap.
func (s *Service) TeamMaxSize(ctx context.Context) (int, error) {
	set, err := s.Get(ctx)
	return set.TeamMaxSize, err
}

// Update validates and applies a partial update.
func (s *Service) Update(ctx context.Context, in UpdateInput) (Settings, error) {
	if in.Name != nil {
		trimmed := strings.TrimSpace(*in.Name)
		in.Name = &trimmed
	}
	if err := validate(in); err != nil {
		return Settings{}, err
	}
	params := gen.UpdateSiteSettingsParams{
		Name: in.Name, Logo: in.Logo, AccentColor: in.AccentColor, DefaultTheme: in.DefaultTheme,
		HomeContent: in.HomeContent, FooterText: in.FooterText, RegistrationOpen: in.RegistrationOpen,
	}
	if in.TeamMaxSize != nil {
		n := int32(*in.TeamMaxSize) //nolint:gosec // G115: validated to 1..maxTeamSize above.
		params.TeamMaxSize = &n
	}
	row, err := s.q.UpdateSiteSettings(ctx, params)
	if err != nil {
		return Settings{}, fmt.Errorf("site: update settings: %w", err)
	}
	return s.resolve(row), nil
}

func (s *Service) resolve(row gen.SiteSetting) Settings {
	out := Settings{
		Name: row.Name, Logo: row.Logo, AccentColor: row.AccentColor, DefaultTheme: row.DefaultTheme,
		HomeContent: row.HomeContent, FooterText: row.FooterText,
		RegistrationOpen: s.def.RegistrationOpen, TeamMaxSize: s.def.TeamMaxSize,
	}
	if row.RegistrationOpen != nil {
		out.RegistrationOpen = *row.RegistrationOpen
	}
	if row.TeamMaxSize != nil {
		out.TeamMaxSize = int(*row.TeamMaxSize)
	}
	return out
}

func validate(in UpdateInput) error {
	v := apperr.NewValidation()
	tooLong := func(field string, s *string, limit int) {
		if s != nil && utf8.RuneCountInString(*s) > limit {
			v.Add(field, fmt.Sprintf("must be at most %d characters", limit))
		}
	}
	tooLong("name", in.Name, maxName)
	tooLong("home_content", in.HomeContent, maxHome)
	tooLong("footer_text", in.FooterText, maxFooter)
	if in.AccentColor != nil && *in.AccentColor != "" && !accentRe.MatchString(*in.AccentColor) {
		v.Add("accent_color", "must be a hex color like #6366f1")
	}
	if in.DefaultTheme != nil {
		switch *in.DefaultTheme {
		case "system", "light", "dark":
		default:
			v.Add("default_theme", "must be system, light, or dark")
		}
	}
	if in.TeamMaxSize != nil && (*in.TeamMaxSize < 1 || *in.TeamMaxSize > maxTeamSize) {
		v.Add("team_max_size", fmt.Sprintf("must be between 1 and %d", maxTeamSize))
	}
	if in.Logo != nil && *in.Logo != "" {
		if msg := checkLogo(*in.Logo); msg != "" {
			v.Add("logo", msg)
		}
	}
	return v.OrNil()
}

func checkLogo(logo string) string {
	for _, p := range logoPrefixes {
		data, ok := strings.CutPrefix(logo, p)
		if !ok {
			continue
		}
		if base64.StdEncoding.DecodedLen(len(data)) > maxLogoBytes+2 { // +2: base64 padding
			return "must be at most 128 KB"
		}
		if raw, err := base64.StdEncoding.DecodeString(data); err != nil || len(raw) == 0 {
			return "is not a readable image"
		}
		return ""
	}
	return "must be a PNG, JPEG, WebP, or SVG image"
}
