package runtime

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/swayyaam/OSCTF/internal/apperr"
)

// TestNoneRuntimeRefusesDeploysBeforeTouchingState pins that a deployment without a container
// runtime refuses both deploy paths up front. The Manager has a nil *gen.Queries, so reaching the
// database at all (which is where a host_port row would be reserved and leaked) panics the test.
func TestNoneRuntimeRefusesDeploysBeforeTouchingState(t *testing.T) {
	m := NewManager(NewNoneRuntime(), nil, "h", 30000, 30001)
	ctx := context.Background()

	_, sharedErr := m.Deploy(ctx, uuid.New())
	_, teamErr := m.DeployForTeam(ctx, DeployReq{ChallengeID: uuid.New(), TeamID: uuid.New()})

	for path, err := range map[string]error{"shared": sharedErr, "per-team": teamErr} {
		var unavailable *apperr.Unavailable
		if !errors.As(err, &unavailable) {
			t.Fatalf("%s deploy: got %v, want *apperr.Unavailable (503)", path, err)
		}
		if !strings.Contains(unavailable.Detail, "OSCTF_RUNTIME") {
			t.Errorf("%s deploy: detail %q must name the setting that enables containers", path, unavailable.Detail)
		}
	}
}

// TestNoneRuntimeNeverClaimsSuccess: an instance row left over from a previous docker-backed
// configuration still has a real container somewhere. Reporting a successful destroy would delete
// the row and orphan it, so every operation on an existing instance must be runtime-unavailable.
func TestNoneRuntimeNeverClaimsSuccess(t *testing.T) {
	rt, ctx, id := NewNoneRuntime(), context.Background(), uuid.New()
	_, deployErr := rt.Deploy(ctx, InstanceSpec{})
	_, statusErr := rt.Status(ctx, id)
	_, logsErr := rt.Logs(ctx, id, 10)
	for op, err := range map[string]error{
		"deploy": deployErr, "status": statusErr, "logs": logsErr,
		"stop": rt.Stop(ctx, id), "destroy": rt.Destroy(ctx, id),
	} {
		if !IsUnavailable(err) {
			t.Errorf("%s: got %v, want a runtime-unavailable error", op, err)
		}
	}
	if err := rt.Reconcile(ctx); err != nil {
		t.Errorf("reconcile must be a clean no-op, got %v", err)
	}
}
