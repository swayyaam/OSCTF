// Command platform is the OSCTF server binary. Subcommands: serve | migrate | seed.
// This file is the composition root: the only place concrete implementations are
// wired to interfaces.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/swayyaam/OSCTF/internal/audit"
	"github.com/swayyaam/OSCTF/internal/auth"
	"github.com/swayyaam/OSCTF/internal/challenges"
	"github.com/swayyaam/OSCTF/internal/clock"
	"github.com/swayyaam/OSCTF/internal/config"
	"github.com/swayyaam/OSCTF/internal/db"
	"github.com/swayyaam/OSCTF/internal/db/gen"
	"github.com/swayyaam/OSCTF/internal/events"
	"github.com/swayyaam/OSCTF/internal/flags"
	"github.com/swayyaam/OSCTF/internal/handlers"
	"github.com/swayyaam/OSCTF/internal/httpserver"
	"github.com/swayyaam/OSCTF/internal/httpx"
	"github.com/swayyaam/OSCTF/internal/plugin"
	"github.com/swayyaam/OSCTF/internal/redisx"
	"github.com/swayyaam/OSCTF/internal/runtime"
	"github.com/swayyaam/OSCTF/internal/scheduler"
	"github.com/swayyaam/OSCTF/internal/scoreboard"
	"github.com/swayyaam/OSCTF/internal/seed"
	"github.com/swayyaam/OSCTF/internal/site"
	"github.com/swayyaam/OSCTF/internal/storage"
	"github.com/swayyaam/OSCTF/internal/submissions"
	"github.com/swayyaam/OSCTF/internal/teams"
	"github.com/swayyaam/OSCTF/internal/users"
	appversion "github.com/swayyaam/OSCTF/internal/version"
	"github.com/swayyaam/OSCTF/internal/ws"
)

// version is set via -ldflags at build time.
var version = "dev"

func main() {
	appversion.Version = version

	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}

	switch cmd {
	case "serve":
		run(cmdServe)
	case "migrate":
		run(cmdMigrate)
	case "seed":
		run(cmdSeed)
	case "version", "-v", "--version":
		fmt.Println("platform", version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Println(`platform — OSCTF server

Usage:
  platform serve     Run the HTTP server (migrates + seeds on first boot)
  platform migrate   Run database migrations and exit
  platform seed      Seed the admin, default event, and example challenges
  platform version   Print the build version`)
}

// run loads config, builds the logger, and invokes fn; it centralizes fatal exits.
func run(fn func(context.Context, *config.Config, *slog.Logger) error) {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
	log := newLogger(cfg)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err = fn(ctx, cfg, log)
	stop()
	if err != nil {
		log.Error("fatal", "error", err.Error())
		os.Exit(1)
	}
}

func newLogger(cfg *config.Config) *slog.Logger {
	var level slog.Level
	switch cfg.LogLevel {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler
	if cfg.LogFormat == "text" {
		h = slog.NewTextHandler(os.Stdout, opts)
	} else {
		h = slog.NewJSONHandler(os.Stdout, opts)
	}
	return slog.New(h)
}

func cmdMigrate(ctx context.Context, cfg *config.Config, log *slog.Logger) error {
	log.Info("running migrations")
	if err := db.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return err
	}
	log.Info("migrations complete")
	return nil
}

func cmdSeed(ctx context.Context, cfg *config.Config, log *slog.Logger) error {
	pool, err := db.Connect(ctx, cfg.DatabaseURL, log)
	if err != nil {
		return err
	}
	defer pool.Close()
	store, err := storage.NewS3Store(ctx, storage.Config{
		Endpoint: cfg.S3Endpoint, AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
		Bucket: cfg.S3Bucket, UseSSL: cfg.S3UseSSL,
	})
	if err != nil {
		return err
	}
	q := gen.New(pool)
	if err := seed.EnsureAdmin(ctx, q, cfg, log); err != nil {
		return err
	}
	if err := events.New(q, clock.System()).EnsureDefault(ctx); err != nil {
		return err
	}
	if cfg.SeedExamples {
		if err := seed.NewExampleSeeder(q, challenges.New(q, store), log).Seed(ctx, cfg.ExamplesDir); err != nil {
			return err
		}
	}
	log.Info("seed complete")
	return nil
}

func cmdServe(ctx context.Context, cfg *config.Config, log *slog.Logger) error {
	log.Info("starting platform", "version", version, "addr", cfg.HTTPAddr)

	pool, err := db.Connect(ctx, cfg.DatabaseURL, log)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return err
	}
	log.Info("database ready")

	rdb, err := redisx.Connect(ctx, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()
	log.Info("redis ready")

	store, err := storage.NewS3Store(ctx, storage.Config{
		Endpoint: cfg.S3Endpoint, AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
		Bucket: cfg.S3Bucket, UseSSL: cfg.S3UseSSL,
	})
	if err != nil {
		return err
	}
	log.Info("object storage ready", "bucket", cfg.S3Bucket)

	q := gen.New(pool)
	clk := clock.System()

	if err := seed.EnsureAdmin(ctx, q, cfg, log); err != nil {
		return err
	}
	eventsSvc := events.New(q, clk)
	if err := eventsSvc.EnsureDefault(ctx); err != nil {
		return err
	}

	ready := func(ctx context.Context) map[string]string {
		failing := map[string]string{}
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := pool.Ping(pingCtx); err != nil {
			failing["postgres"] = err.Error()
		}
		if err := rdb.Ping(pingCtx).Err(); err != nil {
			failing["redis"] = err.Error()
		}
		if err := store.Ready(pingCtx); err != nil {
			failing["minio"] = err.Error()
		}
		return failing
	}

	// Composition root: concrete implementations wired to interfaces here only.
	// Bound concurrent argon2id hashing before anything can hash (seeding included)
	// so a registration/login burst can't OOM the host (issue #3).
	hashConc := cfg.PasswordHashConcurrency
	if hashConc <= 0 {
		hashConc = auth.DefaultHashConcurrency()
	}
	auth.ConfigureHashGate(hashConc, cfg.PasswordHashMaxWait)
	log.Info("argon2id hashing gate configured",
		"concurrency", hashConc, "max_wait", cfg.PasswordHashMaxWait, "peak_mem_mb", hashConc*64)

	sessions := auth.NewSessionStore(rdb, cfg.SessionTTL)
	// Admin-editable settings; the environment supplies the values until an admin changes them.
	siteSvc := site.New(q, site.Defaults{RegistrationOpen: cfg.RegistrationOpen, TeamMaxSize: cfg.TeamMaxSize})
	usersSvc := users.New(q, sessions, cfg.RegistrationOpen).WithRegistrationPolicy(siteSvc.RegistrationOpen)
	teamsSvc := teams.New(pool, cfg.TeamMaxSize).WithMaxSize(siteSvc.TeamMaxSize)
	// Self-heal any team a pre-fix build left with a captain who is no longer a member
	// (a concurrent-leave race, since fixed). Runs before serving; a no-op on a healthy
	// database. A stranded team has no in-product recovery, so repair it loudly.
	if repaired, err := teamsSvc.RepairStrandedCaptains(ctx); err != nil {
		return err
	} else if len(repaired) > 0 {
		for _, r := range repaired {
			log.Warn("reassigned captaincy for a team whose captain was not a member (data repaired)",
				"team_id", r.TeamID, "new_captain", r.NewCaptain)
		}
		log.Warn("repaired stranded team captaincies on startup", "count", len(repaired))
	}
	challengesSvc := challenges.New(q, store)
	if cfg.SeedExamples {
		if err := seed.NewExampleSeeder(q, challengesSvc, log).Seed(ctx, cfg.ExamplesDir); err != nil {
			return err
		}
	}
	auditLog := audit.New(q, log)
	// One challenge-type registry shared by CRUD validation, plugin registration, and the
	// submission path — so all three agree on which types exist.
	challengeTypes := challenges.DefaultTypeRegistry()
	// Scoring plugins: the registrar registers each ready mode (marker + write-path caller), and the
	// pluginScorer values a plugin-scored solve post-commit. The scoreboard read path NEVER uses
	// either — it reads the recorded value — so a plugin being down cannot change a served board.
	scoringPluginReg := newScoringPlugins()
	scorer := pluginScorer{plugins: scoringPluginReg, fallback: cfg.PluginScoringFallback}
	// Domain-event bus (#10): the submission path publishes challenge.solved post-commit; ready
	// notification plugins subscribe. Best-effort and fail-open — a full/dead subscriber drops
	// (counted), never blocks the publisher.
	eventBus := events.NewBus()
	notificationPluginReg := newNotificationPlugins(eventBus)
	submissionsSvc := submissions.New(pool, eventsSvc, clk, auditLog).
		WithChallengeTypes(challengeTypeResolver{reg: challengeTypes}).
		WithScorer(scorer).
		WithBus(eventBus)
	scoreboardSvc := scoreboard.New(q, rdb, eventsSvc, clk)

	// bgWG joins the long-lived background workers so shutdown waits for any
	// in-flight pass (notably a DestroyInstance mid-Docker-call) to finish rather
	// than the process exiting out from under it. Each worker also runs its passes
	// under Background-derived timeouts (not the signal ctx), so the current pass
	// completes even as the loop is told to stop.
	var bgWG sync.WaitGroup

	hub := ws.NewHub(log)
	// WebSocket connections and in-flight plugin calls each hold an fd, so both draw from ONE fd
	// accountant: the DB/Docker/Redis/HTTP reserve is taken once, plugins (essential) claim their
	// budget first, WebSockets (elastic) absorb the remainder. A cap above the fd budget would
	// hit "accept: too many open files" — taking down HTTP, Postgres, and Docker together —
	// before admission control sheds. Derive the split, log it, and warn if WS was clamped.
	var rlim syscall.Rlimit
	var fdSoft uint64
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &rlim); err != nil {
		log.Warn("could not read RLIMIT_NOFILE; treating the fd budget as unbounded", "error", err.Error())
	} else {
		fdSoft = uint64(rlim.Cur)
	}
	rb := deriveResourceBudget(fdSoft, cfg)
	log.Info("fd budget apportioned across WebSockets and plugins", "split", rb.acct.String())
	if rb.wsMaxConns < cfg.WSMaxConns {
		log.Warn("OSCTF_WS_MAX_CONNS clamped to the file-descriptor headroom (after the plugin reserve) — raise the process ulimit (RLIMIT_NOFILE) for large events; see docs/v0.1/10-deployment.md.",
			"configured", cfg.WSMaxConns, "effective", rb.wsMaxConns, "rlimit_nofile_soft", rlim.Cur)
	}
	// rb.pluginGlobal is claimed here so the WS cap above already accounts for it; the plugin
	// loader consumes it (with OSCTF_PLUGIN_MAX_INFLIGHT) when discovery wires it (rest of P3-e).
	hub.SetLimits(ws.Limits{
		MaxConns:        rb.wsMaxConns,
		MaxConnsPerKey:  cfg.WSMaxConnsPerConn,
		HandshakeBurst:  cfg.WSHandshakeBurst,
		HandshakeWindow: cfg.WSHandshakeWindow,
	})

	// Auth is constructed BEFORE the plugin loader because the registrar publishes plugin-backed
	// providers into this registry as soon as a plugin becomes ready, which can be at any point
	// after Boot starts below.
	provider := auth.NewEmailPasswordProvider(q, func(ctx context.Context, id uuid.UUID, newHash string) {
		if err := usersSvc.RehashPassword(ctx, id, newHash); err != nil {
			log.Warn("password rehash failed", "user_id", id, "error", err.Error())
		}
	})
	authRegistry := auth.NewRegistry(provider)
	// An unrecognised policy is fatal rather than defaulted: it decides whether an external login
	// may create accounts, which is not a choice to make on the operator's behalf.
	provisionPolicy, err := auth.ParseProvisionPolicy(cfg.AuthProvision)
	if err != nil {
		return fmt.Errorf("OSCTF_AUTH_PROVISION: %w", err)
	}
	externalAuth := auth.NewExternalResolver(q, provisionPolicy, log)
	loginStates := auth.NewLoginStateStore(rdb, auth.LoginStateTTL)

	// Plugin loader: consumes the plugin share of the fd budget derived above. Boot (orphan
	// sweep → discover → launch) runs in a goroutine so a slow sweep or a plugin that never
	// handshakes cannot delay the HTTP server — the core comes up whether or not plugins do.
	// Boot uses a Background-derived context (NOT the signal ctx), so plugins keep serving until
	// Stop is called explicitly AFTER the HTTP drain (see shutdown) — never torn down out from
	// under a live request. Stopped/absent plugins are the v0.2 baseline.
	runtimeDir := cfg.RuntimeDir
	if runtimeDir == "" {
		runtimeDir = filepath.Join(os.TempDir(), "osctf-plugins")
	}
	pluginLoader := plugin.New(plugin.Config{
		Enabled:      cfg.PluginsEnabled,
		PluginsDir:   cfg.PluginsDir,
		RuntimeDir:   runtimeDir,
		PerPluginCap: cfg.PluginMaxInflight,
		GlobalCap:    rb.pluginGlobal,
		QueueWait:    cfg.PluginQueueWait,
		DrainTimeout: cfg.PluginDrainTimeout,
		StartTimeout: cfg.PluginStartTimeout,
		HealthStable: cfg.PluginHealthStable,
		MaxAttempts:  cfg.PluginRestartCap,
		Log:          log, // a plugin's sdk.Log output is streamed to a per-plugin sink built from this
		Registrar: pluginRegistrar{
			challengeTypes: challengeTypes,
			scoring:        scoringPluginReg,
			notifications:  notificationPluginReg,
			auth:           authRegistry,
			resolver:       externalAuth,
			log:            log,
		},
	})
	//nolint:gosec // G118: Background is intentional — plugins must OUTLIVE the signal ctx and be
	// stopped only after the HTTP drain (below), not torn down concurrently with in-flight requests.
	go pluginLoader.Boot(context.Background())
	// Key admission on the authenticated user where a session exists (so a shared NAT of
	// logged-in players is not squeezed through one IP budget), falling back to the
	// proxy-aware client IP for anonymous connections.
	hub.SetKeyResolver(func(r *http.Request) string {
		if id, ok := auth.IdentityFrom(r.Context()); ok {
			return "u:" + id.UserID.String()
		}
		return "ip:" + httpx.ClientIP(r, cfg.TrustProxy)
	})
	bgWG.Add(1)
	go func() { defer bgWG.Done(); hub.Run(ctx) }()
	scoreboardSvc.SetBroadcaster(func(s scoreboard.Snapshot) { hub.BroadcastScoreboard(handlers.ToScoreboard(s)) })

	challengeRT, err := newChallengeRuntime(cfg, q, log)
	if err != nil {
		return err
	}
	rtMgr := runtime.NewManager(challengeRT, q, cfg.PublicHost, cfg.PortRangeStart, cfg.PortRangeEnd)
	if cfg.Runtime == config.RuntimeNone {
		log.Info("container challenges are disabled (OSCTF_RUNTIME=none)")
		// Rows from an earlier docker-backed run cannot be torn down from here.
		if left, lerr := rtMgr.ListAll(ctx); lerr != nil {
			log.Warn("could not check for leftover challenge instances", "error", lerr.Error())
		} else if len(left) > 0 {
			log.Warn("challenge instances from a previous Docker configuration are still recorded and cannot be "+
				"managed with OSCTF_RUNTIME=none; switch back to docker and destroy them first", "count", len(left))
		}
	} else {
		startDockerChecks(ctx, cfg, rtMgr, log)
	}
	sched := scheduler.New(rtMgr, q, eventsSvc, flags.NewGenerator(cfg.FlagPrefix), auditLog, clk, log, scheduler.Config{
		TTL: cfg.InstanceTTL, Extend: cfg.InstanceExtend, MaxTTL: cfg.InstanceMaxTTL, Quota: cfg.TeamInstanceQuota,
		ReapAfter: cfg.InstanceReapAfter,
	})
	limiter := redisx.NewLimiter(rdb)
	tokenSvc := auth.NewTokenService(q)

	// Refuse to boot with no way to log in: email login disabled and no other provider
	// registered. Booting a login-less deployment is worse than failing loudly here.
	// Refuse to boot with no way to log in. Plugin providers register ASYNCHRONOUSLY (Boot runs
	// in a goroutine so the core serves whether or not plugins come up), so at this point none has
	// registered yet and HasUsableLogin alone would refuse every SSO-only deployment on a timing
	// artifact. Gate on what is configured ON DISK instead: nothing configured is a real
	// misconfiguration worth refusing; a plugin still launching is normal.
	//
	// A configured auth plugin that then fails to load leaves the deployment without a login. That
	// is loud, not silent — the failure is logged and the plugin shows as failed in the admin view.
	if !authRegistry.HasUsableLogin(cfg.AuthEmailLogin) {
		configured := 0
		if cfg.PluginsEnabled {
			configured = plugin.CountByType(cfg.PluginsDir, "auth", log)
		}
		if configured == 0 {
			return fmt.Errorf("no login method available: OSCTF_AUTH_EMAIL_LOGIN=false, and no auth plugin is installed in %s — enable email login or install an auth plugin", cfg.PluginsDir)
		}
		log.Warn("email/password login is disabled; this deployment depends entirely on its auth plugin(s). "+
			"If they fail to load, nobody can log in — keep a break-glass path (re-enable OSCTF_AUTH_EMAIL_LOGIN).",
			"auth_plugins_installed", configured)
	}

	h := handlers.New(handlers.Deps{
		Users:          usersSvc,
		Teams:          teamsSvc,
		Events:         eventsSvc,
		Site:           siteSvc,
		Challenges:     challengesSvc,
		Submissions:    submissionsSvc,
		Scoreboard:     scoreboardSvc,
		Runtime:        rtMgr,
		Scheduler:      sched,
		PluginSnapshot: pluginLoader.Snapshot, // admin plugin view (incl. quarantined-at-load)
		PluginReload:   pluginLoader.Reload,   // POST /admin/plugins/{name}/reload
		Recompute: func(rctx context.Context) {
			if err := scoreboardSvc.Recompute(rctx); err != nil {
				log.Warn("scoreboard recompute failed", "error", err.Error())
			}
		},
		RecomputeForce: func(rctx context.Context) {
			if err := scoreboardSvc.RecomputeForce(rctx); err != nil {
				log.Warn("scoreboard force-recompute failed", "error", err.Error())
			}
		},
		Auth:               authRegistry,
		ExternalAuth:       externalAuth,
		LoginStates:        loginStates,
		BaseURL:            cfg.BaseURL,
		EmailLoginDisabled: !cfg.AuthEmailLogin,
		Sessions:           sessions,
		Tokens:             tokenSvc,
		TokenDefaultTTL:    cfg.TokenDefaultTTL,
		TokenMaxTTL:        cfg.TokenMaxTTL,
		Limiter:            limiter,
		Audit:              auditLog,
		Log:                log,
		RegisterIPBurst:    cfg.RegisterIPBurst,
		RegisterIPWindow:   cfg.RegisterIPWindow,
		LoginIPBurst:       cfg.LoginIPBurst,
		LoginIPWindow:      cfg.LoginIPWindow,
		SecureCookies:      cfg.IsHTTPS(),
		TrustProxy:         cfg.TrustProxy,
		SessionTTL:         cfg.SessionTTL,
		MaxAttachmentMB:    cfg.MaxAttachmentMB,
	})

	if err := scoreboardSvc.Recompute(ctx); err != nil {
		log.Warn("initial scoreboard compute failed", "error", err.Error())
	}

	// /api/v0 is a deprecated alias advertising a Sunset date. If that date has already
	// passed while v0 is still mounted, warn loudly rather than serve silently past our own
	// advertised sunset — an advertised date nobody tracks is worse than no date.
	if cfg.V0SunsetPassed(time.Now()) {
		log.Warn("the advertised /api/v0 Sunset date has passed but the v0 alias is still mounted; schedule its removal or move the date",
			"sunset", cfg.APIV0Sunset.Format(time.RFC3339))
	}

	handler := httpserver.New(httpserver.Deps{
		Log:             log,
		Handlers:        h,
		Ready:           ready,
		Sessions:        sessions,
		BaseOrigin:      cfg.BaseOrigin(),
		CORSDevOrigin:   cfg.CORSDevOrigin,
		WSHandler:       hub.Handler(),
		TrustProxy:      cfg.TrustProxy,
		V0Sunset:        cfg.APIV0Sunset,
		Tokens:          tokenSvc,
		Limiter:         limiter,
		TokenRateBurst:  cfg.TokenRateBurst,
		TokenRateWindow: cfg.TokenRateWindow,
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	// #9 scoring repair worker: backfills MISSING/PENDING plugin-scoring records off the read path
	// and refreshes the missing/pending gauges. It observes the signal ctx like the other workers;
	// a pass that races the plugin drain simply falls back/defers (the plugin call errs), never
	// blocking shutdown.
	scoreRepairer := submissions.NewScoreRepairer(pool, scorer)
	bgWG.Add(4)
	go func() { defer bgWG.Done(); runTickers(ctx, log, eventsSvc, scoreboardSvc, hub, sched) }()
	go func() { defer bgWG.Done(); runReconcile(ctx, log, rtMgr) }()
	go func() { defer bgWG.Done(); sched.RunExpiry(ctx) }()
	go func() {
		defer bgWG.Done()
		scoreRepairer.Run(ctx, func(err error) { log.Warn("scoring repair pass failed", "error", err.Error()) })
	}()

	serveErr := make(chan error, 1)
	go func() {
		log.Info("http listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		log.Info("shutdown signal received, draining")
		// One shared 10s budget covers the HTTP drain AND the plugin drain, in that order: HTTP
		// first so no in-flight request is left calling a plugin whose registry entry is being
		// removed; then the plugins drain (cancel-then-kill) with whatever of the 10s remains.
		// It is NOT the sum of two independent timeouts. Background workers get a further bounded
		// wait below (so the whole shutdown is bounded at ~20s). A plugin that outlasts the budget
		// is left for the next boot sweep.
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		shutErr := srv.Shutdown(shutdownCtx)
		pluginLoader.Stop(shutdownCtx)
		if shutErr != nil {
			return fmt.Errorf("graceful shutdown: %w", shutErr)
		}
		// Wait for the background workers (ws hub, tickers, reconcile, expiry/reap) to
		// return. They observe ctx and stop after finishing any in-flight pass; because
		// those passes run under Background-derived timeouts, a DestroyInstance already
		// underway completes instead of being cut off mid-Docker-call. Bounded so a
		// wedged worker cannot hang shutdown indefinitely.
		if !waitBounded(&bgWG, 10*time.Second) {
			log.Warn("background workers did not drain within 10s; exiting anyway")
		}
		log.Info("shutdown complete")
		return nil
	}
}

// newChallengeRuntime picks where container challenges run.
func newChallengeRuntime(cfg *config.Config, q *gen.Queries, log *slog.Logger) (runtime.ChallengeRuntime, error) {
	if cfg.Runtime == config.RuntimeNone {
		return runtime.NewNoneRuntime(), nil
	}
	return runtime.NewDockerRuntime(q, log, cfg.DockerHost)
}

// startDockerChecks aligns tracked instances with the daemon, then arms the isolation gate and
// starts the self-check that feeds it.
func startDockerChecks(ctx context.Context, cfg *config.Config, rtMgr *runtime.Manager, log *slog.Logger) {
	if rerr := rtMgr.Reconcile(ctx); rerr != nil {
		log.Warn("initial runtime reconcile failed", "error", rerr.Error())
	} else {
		log.Info("runtime reconciled")
	}
	// Isolation gate (#2): container deploys fail closed until the boot self-check reports isolation
	// enforced, unless the operator overrides it. Configure the gate up front (logs loudly if the
	// override is set), then run the self-check async — it feeds the verdict to the gate. Native
	// Linux Docker isolates per-team instances; Docker Desktop's VM does not once a host port is
	// published (which every instance does).
	rtMgr.ConfigureIsolationGate(cfg.AllowUnisolatedInstances, log)
	go func() {
		isolated, ierr := rtMgr.VerifyIsolation(ctx)
		switch {
		case ierr != nil:
			// Leave the verdict UNKNOWN → container deploys stay fail-closed until this resolves or
			// the override is set. This is louder than before because it now gates deploys.
			log.Warn("network isolation self-check could not run; treating isolation as UNVERIFIED — "+
				"container challenges are refused until this resolves or OSCTF_ALLOW_UNISOLATED_INSTANCES "+
				"is set (docs/v0.2/03-runtime.md)", "error", ierr.Error())
		case !isolated:
			rtMgr.RecordIsolationVerdict(false)
			log.Warn("SECURITY: this Docker daemon does NOT enforce network isolation between " +
				"per-team challenge instances — one team can reach another team's container. Container " +
				"challenges are REFUSED unless OSCTF_ALLOW_UNISOLATED_INSTANCES is set. This is expected " +
				"on Docker Desktop; run per-team challenges on native Linux Docker (docs/v0.2/03-runtime.md).")
		default:
			rtMgr.RecordIsolationVerdict(true)
			log.Info("network isolation self-check passed: per-team instances are isolated")
		}
	}()
}

// waitBounded waits for wg, returning true if it finished within d and false on
// timeout. The spawned waiter goroutine outlives a timeout return but ends when wg
// eventually completes; it never leaks past process exit.
func waitBounded(wg *sync.WaitGroup, d time.Duration) bool {
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

// runTickers drives periodic background work: freeze snapshot capture and event
// phase-transition broadcasts. Interval 15s (docs/v0.1/01-architecture.md).
func runTickers(ctx context.Context, log *slog.Logger, ev *events.Service, sb *scoreboard.Service, hub *ws.Hub, sched *scheduler.Scheduler) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	lastPhase := ""
	endCleanupDone := false // latched true once the event-end sweep fully converges
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ctx.Err() != nil {
				return // shutting down: don't start a new pass
			}
			// Background-derived, not ctx-derived: an in-flight pass (esp. the
			// event-end CleanupEnded below, which destroys containers) finishes even
			// once shutdown is signalled; the loop stops via the ctx.Err check above.
			tctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			if err := sb.MaybeSnapshotFreeze(tctx); err != nil {
				log.Warn("freeze snapshot failed", "error", err.Error())
			}
			// Slow reconciling backstop: read-repair keeps served reads consistent, but
			// WS clients receive broadcasts, not reads, so a per-solve recompute missed
			// with no HTTP read to trigger a repair would leave them behind until now. A
			// no-op (no recompute, no broadcast) unless the cache is actually behind.
			if rerr := sb.ReconcileIfBehind(tctx); rerr != nil {
				log.Warn("periodic scoreboard reconcile failed", "error", rerr.Error())
			}
			if e, err := ev.Get(tctx); err == nil {
				phase := string(ev.Phase(e))
				if lastPhase != "" && phase != lastPhase {
					hub.BroadcastPhase(phase)
					if rerr := sb.Recompute(tctx); rerr != nil {
						log.Warn("recompute on phase change failed", "error", rerr.Error())
					}
				}
				lastPhase = phase

				// Event-end teardown runs every tick while ended until it converges,
				// not only on the transition edge: each CleanupEnded destroy waits
				// (bounded) for that team's lock, so an instance still mid-deploy is
				// torn down cleanly once the deploy finishes. If a pass leaves some team
				// still busy past its budget, the latch stays false and the next tick
				// retries until no per-team instances remain.
				if phase == string(events.PhaseEnded) {
					if !endCleanupDone {
						cctx, ccancel := context.WithTimeout(context.Background(), 5*time.Minute)
						remaining, cerr := sched.CleanupEnded(cctx)
						ccancel()
						switch {
						case cerr != nil:
							log.Warn("event-end instance cleanup failed", "error", cerr.Error())
						case remaining == 0:
							endCleanupDone = true
						default:
							log.Warn("event-end instance cleanup incomplete; retrying next tick", "remaining", remaining)
						}
					}
				} else {
					endCleanupDone = false // event no longer ended (e.g. re-opened): re-arm
				}
			}
			cancel()
		}
	}
}

// runReconcile periodically aligns tracked instances with actual container state
// (docs/v0.1/08-challenge-runtime.md). Interval 60s.
func runReconcile(ctx context.Context, log *slog.Logger, rt *runtime.Manager) {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ctx.Err() != nil {
				return // shutting down: don't start a new pass
			}
			// Background-derived so an in-flight reconcile (which may be removing a
			// container/network) is not cut off at shutdown; the loop stops above.
			rctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			if err := rt.Reconcile(rctx); err != nil {
				log.Warn("runtime reconcile failed", "error", err.Error())
			}
			cancel()
		}
	}
}
