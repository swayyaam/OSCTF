// Package handlers implements the generated strict-server interface. It maps
// HTTP requests to service calls and domain errors back to problem+json; it holds
// no business logic. Methods below are replaced milestone by milestone; anything
// still unimplemented returns ErrNotImplemented, rendered as a 501.
package handlers

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/swayyaam/OSCTF/internal/apigen"
	"github.com/swayyaam/OSCTF/internal/audit"
	"github.com/swayyaam/OSCTF/internal/auth"
	"github.com/swayyaam/OSCTF/internal/challenges"
	"github.com/swayyaam/OSCTF/internal/events"
	"github.com/swayyaam/OSCTF/internal/plugin"
	"github.com/swayyaam/OSCTF/internal/redisx"
	"github.com/swayyaam/OSCTF/internal/runtime"
	"github.com/swayyaam/OSCTF/internal/scheduler"
	"github.com/swayyaam/OSCTF/internal/scoreboard"
	"github.com/swayyaam/OSCTF/internal/site"
	"github.com/swayyaam/OSCTF/internal/submissions"
	"github.com/swayyaam/OSCTF/internal/teams"
	"github.com/swayyaam/OSCTF/internal/users"
)

// ErrNotImplemented marks an endpoint whose milestone has not landed yet.
// The HTTP error handler renders it as a 501 problem.
var ErrNotImplemented = errors.New("not implemented")

// Deps are the services and helpers the handlers dispatch to. Fields are added
// as milestones land; nil fields leave their endpoints on the 501 stub.
type Deps struct {
	Users       *users.Service
	Teams       *teams.Service
	Events      *events.Service
	Site        *site.Service
	Challenges  *challenges.Service
	Submissions *submissions.Service
	Scoreboard  *scoreboard.Service
	Runtime     *runtime.Manager
	Scheduler   *scheduler.Scheduler

	// PluginSnapshot returns the current status of every tracked plugin for the admin plugin view
	// (including plugins quarantined at load). Nil (no loader wired) yields an empty list.
	PluginSnapshot func() []plugin.PluginStatus
	// PluginReload hot-reloads one plugin by name. nil means the endpoint reports the capability
	// as absent (404) rather than pretending to reload nothing — a deployment with no loader
	// should not answer 204 to a reload.
	PluginReload func(ctx context.Context, name string) error
	Auth         *auth.Registry
	// ExternalAuth decides what an auth plugin's assertion is allowed to mean. nil disables the
	// redirect-login routes entirely (they 404), so a deployment without it cannot be talked
	// into a half-wired external login.
	ExternalAuth *auth.ExternalResolver
	// LoginStates holds in-flight external logins (core-minted, single-use CSRF state).
	LoginStates *auth.LoginStateStore
	// BaseURL is the configured public origin, used to build the provider callback URL. It is
	// never derived from the request Host.
	BaseURL  string
	Sessions *auth.SessionStore
	Limiter  *redisx.Limiter
	Audit    *audit.Logger
	// Tokens issues/lists/revokes API tokens (P2-b). Nil disables the token endpoints.
	Tokens *auth.TokenService
	// Token lifetime policy: a create without an explicit lifetime gets TokenDefaultTTL; a
	// requested lifetime above TokenMaxTTL is rejected. No never-expiring tokens via the API.
	TokenDefaultTTL time.Duration
	TokenMaxTTL     time.Duration

	// Recompute triggers a scoreboard recompute + broadcast; wired in M5/M6.
	// Nil is a no-op, so earlier milestones compile and run. This is the SOLVE-path
	// recompute — count-guarded, so a slow older compute can't clobber a newer board.
	Recompute func(context.Context)

	// RecomputeForce is the recompute for admin mutations that can legitimately SHRINK
	// the board (a hidden or deleted challenge drops its solves): it writes
	// unconditionally, bypassing the count guard that Recompute uses. Nil is a no-op.
	RecomputeForce func(context.Context)

	// Log is used for safety-net logging (e.g. serving cached freeze state when the
	// events read fails). Nil falls back to slog.Default().
	Log *slog.Logger

	// SecureCookies mirrors OSCTF_BASE_URL's scheme; TrustProxy gates
	// X-Forwarded-For handling; SessionTTL sizes the cookie Max-Age.
	SecureCookies bool
	TrustProxy    bool
	// EmailLoginDisabled gates POST /auth/login (the built-in email/password path). Stored
	// in the "disabled" sense so the zero value is the safe, common default (enabled) — a
	// Deps built without setting it keeps email login on. True only for an SSO-only
	// deployment; see config.AuthEmailLogin.
	EmailLoginDisabled bool
	SessionTTL         time.Duration
	MaxAttachmentMB    int

	// RegisterIPBurst / RegisterIPWindow bound anonymous sign-ups per client IP. The
	// default is generous because a venue registers many players from one NAT at once;
	// a zero burst disables the limit. See internal/config.
	RegisterIPBurst  int
	RegisterIPWindow time.Duration

	// LoginIPBurst / LoginIPWindow bound login attempts per client IP. Generous by
	// default so a shared-NAT venue is not throttled at event start (issue #4); the
	// per-account limit is the credential-stuffing guard. A zero burst disables it.
	LoginIPBurst  int
	LoginIPWindow time.Duration
}

// Server implements apigen.StrictServerInterface.
type Server struct {
	d Deps
	// lastFreeze caches the most recent successful freeze decision so a transient
	// events-read failure can hold the last known state instead of flipping the
	// visibility of every team's post-freeze solves at once (see guards.go).
	lastFreeze atomic.Pointer[freezeSnapshot]
}

// New builds the handler set.
func New(d Deps) *Server { return &Server{d: d} }

// logger returns the configured logger, or the process default when unset.
func (s *Server) logger() *slog.Logger {
	if s.d.Log != nil {
		return s.d.Log
	}
	return slog.Default()
}

var _ apigen.StrictServerInterface = (*Server)(nil)
