//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/swayyaam/OSCTF/internal/testsupport"
)

// TestSiteSettingsIntegration drives the settings an admin edits through the real routes and
// asserts they take effect without a restart: sign-up closes, and the team cap applies to joins.
func TestSiteSettingsIntegration(t *testing.T) {
	pool, _ := testsupport.Postgres(t)
	srv := matrixServer(t, pool, testsupport.Redis(t))
	const P = "/api/v1"
	admin := makeAdmin(t, srv, pool, "admin", "admin@x.test")
	captain := teamUp(t, srv, "cap", "cap@x.test", "Alpha")
	member := registerUser(t, srv, "mate", "mate@x.test")

	read := func() map[string]any {
		t.Helper()
		rec := do(t, srv, &cookieJar{}, http.MethodGet, P+"/site", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /site = %d: %s", rec.Code, rec.Body)
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	patch := func(jar *cookieJar, body string, want int) {
		t.Helper()
		if rec := do(t, srv, jar, http.MethodPatch, P+"/admin/site", body); rec.Code != want {
			t.Fatalf("PATCH %s = %d, want %d: %s", body, rec.Code, want, rec.Body)
		}
	}

	if got := read(); got["registration_open"] != true || got["team_max_size"] != float64(4) || got["default_theme"] != "system" {
		t.Fatalf("fresh install must report the deployment defaults, got %v", got)
	}

	patch(captain, `{"name":"Nope"}`, http.StatusForbidden)
	patch(admin, `{"accent_color":"red"}`, http.StatusUnprocessableEntity)
	patch(admin, `{"name":"Acme CTF","accent_color":"#ff8800"}`, http.StatusOK)
	patch(admin, `{"registration_open":false,"team_max_size":1}`, http.StatusOK)

	got := read()
	if got["name"] != "Acme CTF" || got["accent_color"] != "#ff8800" {
		t.Errorf("a partial update must leave other fields alone, got %v", got)
	}
	rec := do(t, srv, &cookieJar{}, http.MethodPost, P+"/auth/register",
		`{"username":"late","email":"late@x.test","password":"supersecret1"}`)
	if rec.Code != http.StatusForbidden {
		t.Errorf("register while closed = %d, want 403: %s", rec.Code, rec.Body)
	}

	var code string
	if err := pool.QueryRow(context.Background(), `SELECT invite_code FROM teams WHERE name = 'Alpha'`).Scan(&code); err != nil {
		t.Fatalf("reading invite code: %v", err)
	}
	join := `{"invite_code":"` + code + `"}`
	if rec := do(t, srv, member, http.MethodPost, P+"/teams/join", join); rec.Code != http.StatusConflict {
		t.Errorf("join a full team = %d, want 409: %s", rec.Code, rec.Body)
	}
	patch(admin, `{"team_max_size":2}`, http.StatusOK)
	if rec := do(t, srv, member, http.MethodPost, P+"/teams/join", join); rec.Code != http.StatusOK {
		t.Errorf("join after raising the cap = %d, want 200: %s", rec.Code, rec.Body)
	}
}
