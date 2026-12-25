package config

import (
	"testing"
	"time"
)

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("OSCTF_BASE_URL", "http://localhost:8080")
	t.Setenv("OSCTF_DATABASE_URL", "postgres://osctf:osctf@localhost:5432/osctf?sslmode=disable")
	t.Setenv("OSCTF_REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("OSCTF_S3_ENDPOINT", "localhost:9000")
	t.Setenv("OSCTF_S3_ACCESS_KEY", "k")
	t.Setenv("OSCTF_S3_SECRET_KEY", "s")
}

func TestLoadDefaults(t *testing.T) {
	setRequired(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, want :8080", cfg.HTTPAddr)
	}
	if cfg.SessionTTL != 168*time.Hour {
		t.Errorf("SessionTTL = %v, want 168h", cfg.SessionTTL)
	}
	if cfg.TeamMaxSize != 4 {
		t.Errorf("TeamMaxSize = %d, want 4", cfg.TeamMaxSize)
	}
	// Registration limit must default generous enough for a venue on one NAT (issue #1);
	// TestRegisterRateLimitAllowsVenueBurst asserts 100 succeed under this default.
	if cfg.RegisterIPBurst != 500 {
		t.Errorf("RegisterIPBurst = %d, want 500", cfg.RegisterIPBurst)
	}
	if cfg.RegisterIPWindow != 10*time.Minute {
		t.Errorf("RegisterIPWindow = %v, want 10m", cfg.RegisterIPWindow)
	}
	if cfg.LoginIPBurst != 500 {
		t.Errorf("LoginIPBurst = %d, want 500", cfg.LoginIPBurst)
	}
	if cfg.LoginIPWindow != 10*time.Minute {
		t.Errorf("LoginIPWindow = %v, want 10m", cfg.LoginIPWindow)
	}
	if cfg.PasswordHashConcurrency != 0 {
		t.Errorf("PasswordHashConcurrency = %d, want 0 (derive from host memory)", cfg.PasswordHashConcurrency)
	}
	if cfg.PasswordHashMaxWait != 5*time.Second {
		t.Errorf("PasswordHashMaxWait = %v, want 5s", cfg.PasswordHashMaxWait)
	}
	if cfg.PublicHost != "localhost" {
		t.Errorf("PublicHost = %q, want localhost (derived)", cfg.PublicHost)
	}
	if cfg.IsHTTPS() {
		t.Error("IsHTTPS() = true for http base URL")
	}
	if got := cfg.BaseOrigin(); got != "http://localhost:8080" {
		t.Errorf("BaseOrigin() = %q", got)
	}
}

func TestLoadMissingRequiredReportsAll(t *testing.T) {
	// Nothing set: parse must fail (do not want a silent zero-value config).
	t.Setenv("OSCTF_BASE_URL", "")
	t.Setenv("OSCTF_DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("Load() succeeded with no required vars set")
	}
}

func TestLoadRejectsBadPortRange(t *testing.T) {
	setRequired(t)
	t.Setenv("OSCTF_PORT_RANGE_START", "40000")
	t.Setenv("OSCTF_PORT_RANGE_END", "30000")
	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted start > end port range")
	}
}

func TestLoadInstanceDefaults(t *testing.T) {
	setRequired(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.InstanceTTL != time.Hour {
		t.Errorf("InstanceTTL = %v, want 1h", cfg.InstanceTTL)
	}
	if cfg.InstanceExtend != 30*time.Minute {
		t.Errorf("InstanceExtend = %v, want 30m", cfg.InstanceExtend)
	}
	if cfg.InstanceMaxTTL != 4*time.Hour {
		t.Errorf("InstanceMaxTTL = %v, want 4h", cfg.InstanceMaxTTL)
	}
	if cfg.TeamInstanceQuota != 3 {
		t.Errorf("TeamInstanceQuota = %d, want 3", cfg.TeamInstanceQuota)
	}
	if cfg.InstanceReapAfter != 15*time.Minute {
		t.Errorf("InstanceReapAfter = %v, want 15m", cfg.InstanceReapAfter)
	}
	if cfg.FlagPrefix != "osctf" {
		t.Errorf("FlagPrefix = %q, want osctf", cfg.FlagPrefix)
	}
	if cfg.PortRangeEnd != 32767 {
		t.Errorf("PortRangeEnd = %d, want 32767", cfg.PortRangeEnd)
	}
}

func TestLoadRejectsMaxTTLBelowTTL(t *testing.T) {
	setRequired(t)
	t.Setenv("OSCTF_INSTANCE_TTL", "7200s")
	t.Setenv("OSCTF_INSTANCE_MAX_TTL", "3600s")
	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted max TTL below TTL")
	}
}

func TestLoadRejectsZeroQuota(t *testing.T) {
	setRequired(t)
	t.Setenv("OSCTF_TEAM_INSTANCE_QUOTA", "0")
	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted zero instance quota")
	}
}

func TestIsHTTPS(t *testing.T) {
	setRequired(t)
	t.Setenv("OSCTF_BASE_URL", "https://ctf.example.com")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.IsHTTPS() {
		t.Error("IsHTTPS() = false for https base URL")
	}
	if cfg.PublicHost != "ctf.example.com" {
		t.Errorf("PublicHost = %q", cfg.PublicHost)
	}
}

func TestAPIV0SunsetDefaultAndPassed(t *testing.T) {
	setRequired(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	// The default must be a concrete date the project can plausibly honour (>= v0.4, the
	// earliest removal). Pinned so an accidental change to the default is a visible diff.
	want := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	if !cfg.APIV0Sunset.Equal(want) {
		t.Errorf("APIV0Sunset default = %v, want %v", cfg.APIV0Sunset, want)
	}

	// V0SunsetPassed drives the startup warning: false before the date, true after.
	if cfg.V0SunsetPassed(want.Add(-time.Hour)) {
		t.Error("V0SunsetPassed(before sunset) = true, want false")
	}
	if !cfg.V0SunsetPassed(want.Add(time.Hour)) {
		t.Error("V0SunsetPassed(after sunset) = false, want true")
	}

	// An operator override is honoured (RFC 3339).
	t.Setenv("OSCTF_V0_SUNSET", "2030-06-01T00:00:00Z")
	cfg2, err := Load()
	if err != nil {
		t.Fatalf("Load with override: %v", err)
	}
	if got := cfg2.APIV0Sunset; !got.Equal(time.Date(2030, 6, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("APIV0Sunset override = %v, want 2030-06-01", got)
	}
}

// TestLoadListenAddr: most application hosts assign the port through PORT. An explicit
// OSCTF_HTTP_ADDR still wins, so existing deployments keep their address.
func TestLoadListenAddr(t *testing.T) {
	for _, tc := range []struct{ name, port, addr, want string }{
		{"neither set", "", "", ":8080"},
		{"host-assigned PORT", "3000", "", ":3000"},
		{"explicit address wins", "3000", "127.0.0.1:9999", "127.0.0.1:9999"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("PORT", tc.port)
			t.Setenv("OSCTF_HTTP_ADDR", tc.addr)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.HTTPAddr != tc.want {
				t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, tc.want)
			}
		})
	}
	for _, bad := range []string{"70000", "-1", "http"} {
		setRequired(t)
		t.Setenv("PORT", bad)
		t.Setenv("OSCTF_HTTP_ADDR", "")
		if _, err := Load(); err == nil {
			t.Errorf("Load() accepted PORT=%q", bad)
		}
	}
}

// TestLoadS3EndpointURL: managed stores hand out an https:// URL, while the S3 client wants a
// bare host. The scheme decides TLS, so an https endpoint can never be dialled in plaintext.
func TestLoadS3EndpointURL(t *testing.T) {
	for _, tc := range []struct {
		endpoint, useSSL, wantHost string
		wantSSL                    bool
	}{
		{"minio:9000", "false", "minio:9000", false},
		{"s3.example.com", "true", "s3.example.com", true},
		{"https://s3.example.com", "false", "s3.example.com", true},
		{"https://s3.example.com/", "false", "s3.example.com", true},
		{"http://minio:9000", "true", "minio:9000", false},
	} {
		setRequired(t)
		t.Setenv("OSCTF_S3_ENDPOINT", tc.endpoint)
		t.Setenv("OSCTF_S3_USE_SSL", tc.useSSL)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load(%q): %v", tc.endpoint, err)
		}
		if cfg.S3Endpoint != tc.wantHost || cfg.S3UseSSL != tc.wantSSL {
			t.Errorf("%q: got (%q, ssl=%v), want (%q, ssl=%v)", tc.endpoint, cfg.S3Endpoint, cfg.S3UseSSL, tc.wantHost, tc.wantSSL)
		}
	}
	for _, bad := range []string{"https://s3.example.com/my-bucket", "ftp://s3.example.com", "https://"} {
		setRequired(t)
		t.Setenv("OSCTF_S3_ENDPOINT", bad)
		if _, err := Load(); err == nil {
			t.Errorf("Load() accepted OSCTF_S3_ENDPOINT=%q", bad)
		}
	}
}

func TestLoadRuntime(t *testing.T) {
	for env, want := range map[string]string{"": RuntimeDocker, "docker": RuntimeDocker, "none": RuntimeNone} {
		setRequired(t)
		t.Setenv("OSCTF_RUNTIME", env)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load(%q): %v", env, err)
		}
		if cfg.Runtime != want {
			t.Errorf("OSCTF_RUNTIME=%q: got %q, want %q", env, cfg.Runtime, want)
		}
	}
	setRequired(t)
	t.Setenv("OSCTF_RUNTIME", "kubernetes")
	if _, err := Load(); err == nil {
		t.Error("Load() accepted an unknown OSCTF_RUNTIME")
	}
}
