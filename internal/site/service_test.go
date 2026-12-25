package site

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/swayyaam/OSCTF/internal/apperr"
	"github.com/swayyaam/OSCTF/internal/db/gen"
)

func ptr[T any](v T) *T { return &v }

func TestValidate(t *testing.T) {
	png := func(n int) string {
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(make([]byte, n))
	}
	cases := []struct {
		name  string
		in    UpdateInput
		field string // "" = valid
	}{
		{"nothing set", UpdateInput{}, ""},
		{"blank resets to default", UpdateInput{Name: ptr(""), Logo: ptr(""), AccentColor: ptr("")}, ""},
		{"name counts characters not bytes", UpdateInput{Name: ptr(strings.Repeat("é", 60))}, ""},
		{"name too long", UpdateInput{Name: ptr(strings.Repeat("a", 61))}, "name"},
		{"good accent", UpdateInput{AccentColor: ptr("#12abEF")}, ""},
		{"accent cannot carry css", UpdateInput{AccentColor: ptr("red;background:url(x)")}, "accent_color"},
		{"bad theme", UpdateInput{DefaultTheme: ptr("neon")}, "default_theme"},
		{"team size zero", UpdateInput{TeamMaxSize: ptr(0)}, "team_max_size"},
		{"team size too big", UpdateInput{TeamMaxSize: ptr(101)}, "team_max_size"},
		{"logo at the limit", UpdateInput{Logo: ptr(png(maxLogoBytes))}, ""},
		{"logo too big", UpdateInput{Logo: ptr(png(maxLogoBytes + 3))}, "logo"},
		{"external logo", UpdateInput{Logo: ptr("https://example.com/logo.png")}, "logo"},
		{"non-image logo", UpdateInput{Logo: ptr("data:text/html;base64,PGI+")}, "logo"},
		{"corrupt logo", UpdateInput{Logo: ptr("data:image/png;base64,!!!")}, "logo"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validate(c.in)
			if c.field == "" {
				if err != nil {
					t.Fatalf("got %v, want valid", err)
				}
				return
			}
			var v *apperr.Validation
			if !errors.As(err, &v) || len(v.Fields[c.field]) == 0 {
				t.Fatalf("got %v, want a %q field error", err, c.field)
			}
		})
	}
}

// TestResolveFallsBackToEnvironment: until an admin changes them, sign-up and team size follow the
// deployment's configuration; an explicit false must not be mistaken for "unset".
func TestResolveFallsBackToEnvironment(t *testing.T) {
	s := New(nil, Defaults{RegistrationOpen: true, TeamMaxSize: 4})
	if got := s.resolve(gen.SiteSetting{}); !got.RegistrationOpen || got.TeamMaxSize != 4 {
		t.Errorf("unset: got open=%v size=%d, want the defaults", got.RegistrationOpen, got.TeamMaxSize)
	}
	got := s.resolve(gen.SiteSetting{RegistrationOpen: ptr(false), TeamMaxSize: ptr(int32(7))})
	if got.RegistrationOpen || got.TeamMaxSize != 7 {
		t.Errorf("overridden: got open=%v size=%d, want false and 7", got.RegistrationOpen, got.TeamMaxSize)
	}
}
