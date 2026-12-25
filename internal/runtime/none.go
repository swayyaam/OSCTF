package runtime

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/swayyaam/OSCTF/internal/apperr"
)

// NoneRuntime is the ChallengeRuntime for a deployment that runs no challenge containers, which is
// what lets the platform run on hosts that offer no Docker daemon. Everything else (standard
// challenges, scoring, scoreboard, auth) is unaffected.
//
// Operations on an existing instance report runtime-unavailable rather than success: a row left
// over from a docker-backed configuration still has a real container, and claiming to have
// destroyed it would delete the row and orphan that container.
type NoneRuntime struct{}

var errNoRuntime = errors.New("no container runtime is configured (OSCTF_RUNTIME=none)")

// NewNoneRuntime returns the no-container runtime.
func NewNoneRuntime() NoneRuntime { return NoneRuntime{} }

// Name implements ChallengeRuntime.
func (NoneRuntime) Name() string { return "none" }

// Deploy implements ChallengeRuntime. The Manager refuses first; this is the backstop.
func (NoneRuntime) Deploy(context.Context, InstanceSpec) (Instance, error) {
	return Instance{}, Unavailable(errNoRuntime)
}

// Stop implements ChallengeRuntime.
func (NoneRuntime) Stop(context.Context, uuid.UUID) error { return Unavailable(errNoRuntime) }

// Destroy implements ChallengeRuntime.
func (NoneRuntime) Destroy(context.Context, uuid.UUID) error { return Unavailable(errNoRuntime) }

// Status implements ChallengeRuntime.
func (NoneRuntime) Status(context.Context, uuid.UUID) (Instance, error) {
	return Instance{}, Unavailable(errNoRuntime)
}

// Logs implements ChallengeRuntime.
func (NoneRuntime) Logs(context.Context, uuid.UUID, int) (string, error) {
	return "", Unavailable(errNoRuntime)
}

// Reconcile implements ChallengeRuntime. There is nothing to observe, so nothing to align.
func (NoneRuntime) Reconcile(context.Context) error { return nil }

// runtimeGate refuses a deploy when no container runtime is configured. It runs before any row is
// allocated, so a refused deploy never reserves a host port.
func (m *Manager) runtimeGate() error {
	if _, none := m.rt.(NoneRuntime); none {
		return &apperr.Unavailable{Detail: "container challenges are not enabled on this deployment " +
			"(OSCTF_RUNTIME=none); set OSCTF_RUNTIME=docker and provide a Docker daemon to run them"}
	}
	return nil
}
