# Changelog

All notable changes to OSCTF are recorded here. Versions before v1.0 make no API
stability promises (see [`docs/project-desc.md`](docs/project-desc.md)).

## Unreleased

### Added

- **Site settings.** Admins can change the site name, logo, accent color, default theme, home page
  content, footer, sign-up, and maximum team size under **Admin → Site**, without a restart
  (`GET /site`, `PATCH /admin/site`). Until changed, sign-up and team size still follow
  `OSCTF_REGISTRATION_OPEN` and `OSCTF_TEAM_MAX_SIZE`.
- **OSCTF can be hosted without Docker.** `OSCTF_RUNTIME=none` runs the whole platform except
  container challenges, whose start requests are refused with a clear 503. The default is still
  `docker`. See [`docs/guides/hosting.md`](docs/guides/hosting.md).
- The server listens on `PORT` when the host assigns one and `OSCTF_HTTP_ADDR` is unset.
- `OSCTF_S3_ENDPOINT` accepts an `http(s)://` URL; its scheme decides whether TLS is used.

### Fixed

- The admin Plugins page crashed when no plugins were installed.
- A page that crashes now shows a plain error page with the menu still in place, instead of a
  developer stack trace.

## v0.3.0 — Plugin-first, and a stable API

The version that makes **plugin-first** real. Until now every extensible interface had exactly
one implementation compiled into the core. v0.3 adds an out-of-process **plugin loader**: a third
party registers *additional* implementations — an OIDC login, a scoring curve, a Discord
notifier, a new challenge type — as standalone executables the core discovers, launches,
supervises, and calls over a versioned gRPC ABI. A plugin author edits nothing in core and opens
no PR against it.

**A no-plugin deployment behaves exactly as v0.2 did.** Plugins are strictly additive, the
migrations are additive, and `/api/v0` keeps answering.

### Added — API v1 and API tokens

- **`/api/v1` is the canonical, semver-governed surface.** `/api/v0` remains as a deprecated
  alias serving the identical handlers — there is no second handler set that could drift — and
  carries `Deprecation`/`Sunset` headers (`OSCTF_V0_SUNSET`, default 2027-02-01).
- **Scoped API tokens** for clients that are not a browser. Created and revoked through the API
  and the profile page; the plaintext is shown once and only its hash is stored. Scope is
  intersected with the owner's role, so an `admin` scope on a non-admin account grants nothing,
  and revocation takes effect on the next request.
- Every operation the dashboard performs is reachable with a token and **no session cookie** —
  driven end to end and asserted request-by-request by
  `handlers.TestFullLifecycleOverBearerWithoutCookies`.

### Added — the plugin system

- **The loader**: discovery from a plugins directory, strict manifest parsing, an eight-state
  supervisor with restart backoff and quarantine, a two-level in-flight budget, and a
  cancel-then-kill drain. Boot is asynchronous — the core serves whether or not plugins come up.
- **A versioned ABI (1.1)** over HashiCorp go-plugin. A major mismatch is refused at the
  handshake; minor is forward-compatible. An `Info` cross-check at ready quarantines a
  mispackaged manifest/binary pair at load rather than surfacing it mid-event.
- **Four plugin types wired into real requests**: challenge-type (verdict computed *before* the
  transaction, with deleted or swapped challenges failing closed inside the row lock), scoring
  (locked at solve and recorded per solve, so the scoreboard stays recomputable with every plugin
  down), notification (a non-blocking event bus with bounded queues where every drop is counted),
  and auth.
- **Per-challenge `type_config`**: author-time validation with per-field errors, normalized
  storage, and the stored config passed to the plugin at submit.
- **`POST /admin/plugins/{name}/reload`** hot-reloads one plugin. A failed reload is not
  destructive: the old instance is retained and keeps serving.

### Added — external login (auth plugins)

- **`GET /auth/{provider}/login` and `/callback`**, provider-agnostic. The **core** owns the CSRF
  state: it mints it, hands it to the provider, and refuses to start a login whose authorize URL
  does not carry it verbatim. The state is single-use and bound to an `HttpOnly` cookie, so a
  captured callback can neither be replayed nor replayed into someone else's browser.
- **The auth return-path contract is enforced, not documented.** An auth plugin asserts an
  identity; the core decides what it may mean. Provisioning always creates the **lowest role**; a
  login attaches to an existing account only through a binding the core minted or an email the
  provider says it **verified**; claims carrying `role`/`admin`/`user_id` are **rejected**, not
  ignored; and a malformed claim fails closed. `OSCTF_AUTH_PROVISION` selects `invite-only`
  (default), `open`, or `off`.
- **`GET /auth/providers`** lists the available login methods, so a client only offers a button
  for a provider whose plugin is actually loaded.
- The **`password` capability is surfaced loudly at load**: such a plugin receives the plaintext
  credential a user typed, which users reuse elsewhere. Trusting one is a decision on the level
  of trusting the core binary.

### Added — the author kit and reference plugins

- **`plugin/sdk`** (author surface), **`plugin/abi`** (the shared ABI), and
  **`plugin/sdk/contract`** — `VerifyScoring`, `VerifyNotification`, `VerifyChallengeType`,
  `VerifyAuth` — which boot a built plugin through the real loader and assert the contract.
- **Five reference plugins** under `plugins/`, each its own module: a template, `first-blood`
  (scoring), `webhook` (notification), `regex-flag` (challenge type), and `oidc` (auth).
- The **exit gate** — build a plugin from a clean checkout, against the published SDK, with no
  `replace` and no core source on disk — passes for all five.

### Added — dashboard

An admin **Plugins** page (state, quarantine reason, reload), an **API tokens** section in the
profile, and **provider login buttons** rendered from the live provider list.

### Security & hardening (v0.3 line)

Outcomes of an architecture-review pass. The two Redis-outage bug fixes it also produced are
backported to **v0.2.4** (below) because they affect released versions.

- **Container challenges are refused when per-team network isolation is unenforced** — on Docker
  Desktop or an unverified daemon, a container instance no longer starts (one team could otherwise
  reach another team's instance). Fail-closed by default, overridable only by an explicit,
  loudly-logged `OSCTF_ALLOW_UNISOLATED_INSTANCES` for local trials; unknown/unverified isolation
  also fails closed. Closes the silent cross-team-reachability gap on a supported path
  (#2). Pinned by `runtime.TestIsolationGate`.
- **A writable plugins directory is detected and warned at boot** — a compromised core dropping a
  plugin binary for the next boot to launch is now an observed condition, not only a documented
  risk. The recommended posture is a read-only mount. Pinned by `plugin.TestPluginsDirWritable`.
- **Auth return-path validation recorded as a hard precondition of milestone M3** — the ABI trust
  docs describe a "a plugin cannot mint an admin or set roles" defense that is not yet implemented;
  it is safe only while the registrar's auth arm returns `nil` (no auth plugin can load), so it must
  ship before or with auth-plugin registration, never after.
- **`THREAT_MODEL.md` and `INVARIANTS.md` added** — an adversary-by-adversary threat model and a
  readable invariant summary, each entry naming the test that enforces it; linked from `SECURITY.md`.
- **The commit→async durability gap is now tested by actually killing the process** at the seam
  (build-tagged out of the production binary), proving the repair worker recovers the exact state a
  real crash produces — not only a state a test constructs.

### Changed (observability)

- **WebSocket broadcast drops are now counted.** When the hub's ingress channel is full it
  drops a broadcast frame — a scoreboard snapshot (benign; the next snapshot supersedes it) or,
  rarer, a phase-transition frame. **These drops existed before v0.3 and were never counted**,
  so any deployment that has run an event has had invisible broadcast drops. They are now
  visible as `osctf_ws_broadcasts_dropped_total{kind}` (`scoreboard` / `phase`). No behaviour
  change — only the previously-silent drop is now observable, in keeping with the plugin event
  bus's "a drop is never silent" contract (new `osctf_plugin_events_dropped_total{name,event,reason}`).

### Docs (roadmap)

- **AI-security challenges — design landed, not a feature.** A design for a challenge family whose
  target is a live LLM agent (prompt injection, indirect injection, tool abuse, guardrail bypass,
  system-prompt extraction), attacked over multiple turns, as a `ChallengeType` plugin. It is written
  to reconcile against the existing invariants rather than around them: deterministic vs graded scoring
  (a graded value **cannot** be recomputed, so the deterministic tier is preferred as a technical
  consequence, not a style choice); async grading as a post-commit path that ships with a repair worker
  or not at all (INVARIANTS #11); a host-owned session transcript (a plugin holds no hidden session
  state); a two-meter attempt model; host-cappable **turns** vs uncappable **token spend** (an accepted
  risk with a real bill); and inert tools in place of a sandbox the platform does not provide. New:
  [`docs/ai-challenges.md`](docs/ai-challenges.md); a planned adversary in
  [`THREAT_MODEL.md`](THREAT_MODEL.md) §7; the ABI extension it requires (additive, capability-gated,
  ABI-minor) in [`docs/v0.3/02-plugin-abi.md`](docs/v0.3/02-plugin-abi.md). **No code — a design, not
  shipped functionality.**

### Upgrade notes

- **No action required for a deployment running no plugins.** Migrations 0009 and earlier in this
  line are additive; existing rows are untouched. `/api/v0` keeps answering, so the shipped
  dashboard and any existing client keep working.
- **New configuration** is documented in `.env.example` — the plugin loader's budgets and
  timings, the API-token TTLs and rate budget, `OSCTF_AUTH_PROVISION`, and `OSCTF_V0_SUNSET`.
  Every one has a working default.
- **If you enable plugins**, mount `OSCTF_PLUGINS_DIR` **read-only** to the platform process. A
  writable plugins directory lets a compromised core drop a binary for the next boot to launch as
  the platform; the loader now detects and warns about this at startup.
- **Point `OSCTF_PLUGINS_DIR` at a deployment directory, not at this repository's `plugins/`.**
  That directory holds the reference plugins' *source*; their executables are build outputs, so
  the loader would discover five plugins and quarantine every one.
- **Plan the `/api/v0` removal.** It is a deprecated alias and its `Sunset` header advertises a
  date. New clients should target `/api/v1`.
- **Installing an auth plugin is a trust decision on the level of replacing the core binary.**
  The return-path checks bound the blast radius — a hostile provider still cannot grant admin,
  take over an account without a binding the core minted, or write roles — but an auth plugin
  sits inside the authentication trust boundary, and one with the `password` capability receives
  the plaintext credentials your users type.

## v0.2.4 — Redis-unavailability hardening

Two production bugs, **live in v0.2.3 and every earlier release**, that surface only when Redis
becomes unavailable during an event. Both backport cleanly from the v0.3 line (they touch code
unchanged since v0.2.3). **No database-schema or OpenAPI change**; the fixes are behavioural. Worth
applying before your next event if you run one on Redis.

### Fixed (security)

- **The API-token rate limiter failed OPEN when Redis was unavailable.** A Redis blip silently
  removed the per-token throttle entirely — the credential built for automation losing its limit
  exactly when the platform is already under stress — while the login/register/submit limiters
  failed closed as a bare `500`. Now **all four (login, register, submit, token) fail closed with
  `503` + `Retry-After`** (a `503` tells a client to come back; a `500` tells it its request was
  wrong, and automation behaves differently on each), and the limiter-unavailable condition is
  logged and counted distinctly (`osctf_ratelimiter_unavailable_total`) so an operator can tell
  "Redis is down" from "you're being throttled". Pinned by
  `handlers.TestLimitFailsClosedWhenLimiterUnavailable`.

### Fixed (availability)

- **The scoreboard went dark (`500`) when Redis was unavailable.** A cache-read failure returned an
  error instead of falling back to the authoritative data in Postgres. A live scoreboard read now
  **degrades to a bounded, counted Postgres recompute** (`osctf_scoreboard_degraded_served_total`) —
  a slightly slower board instead of no board — while a **frozen** read stays fail-closed, because a
  frozen snapshot lives only in Redis and has no Postgres authority to fall back to (the two paths
  behave differently under the same outage, on purpose). Pinned by
  `scoreboard.TestScoreboardRedisOutageDegradesButFreezeFailsClosedIntegration`.

## v0.2.3 — Scoreboard consistency by construction

A patch release closing an intermittent scoreboard-versus-log divergence
(#6) by making the served-equals-log
invariant structural rather than timing-dependent, plus two supporting reliability fixes
found while triaging it and the CI-tooling fixes accumulated since `v0.2.2`. **No operator
action on upgrade;** one new read-only query, no OpenAPI or database-schema change.

### Fixed

- **The served scoreboard could intermittently disagree with the solve log**
  (#6; a rare `rest=0 fromscratch=500`
  miss the soak reproduced at ~1 in 8 two-minute runs). The root cause was a **durability
  gap**, not a race: the board's consistency rested on a single best-effort per-solve
  recompute, and nothing guaranteed it followed the committed solve — no outbox, no retry,
  and no periodic recompute in production — so a missed, slow, or preempted recompute left
  the board stale until an unrelated tick. Fixed by **read-repair**: a served snapshot
  records the valid-solve count it was computed from, and a read that finds the log has
  moved past it recomputes before returning (bounded inline; a metric counts the rare
  fallback and every stale detection). The served-equals-log invariant now holds *by
  construction* rather than by how fast a recompute happens to run. A slow reconciling tick
  remains only as a backstop for the nobody-is-reading case (WS clients get broadcasts, not
  reads). Proven by a negative control (`-break-readrepair`): with read-repair removed the
  mismatch reappears at ~the pre-fix rate; with it on the invariant cannot fail by
  construction. No OpenAPI or database-schema change (one new read-only query). New metrics:
  `osctf_scoreboard_stale_reads_total` and `osctf_scoreboard_stale_served_total`.

### Changed (scoreboard reliability)

Two supporting improvements found while triaging #6, each independently justified:

- **Scoreboard recompute no longer holds the mutex across its DB reads and the Redis
  write.** `Recompute` held `s.mu` across two DB reads plus the Redis write, so under
  concurrent solving recomputes serialized on the lock and queued behind each other — the
  third "lock held across I/O" bug in this codebase (see `AGENTS.md`), a real latency bug
  that grows with load. `compute()` now runs outside the lock; the lock guards only the
  write, keyed on the valid-solve-row **count** — the same data-derived "newer" the
  read-repair uses — so a slow older recompute is dropped rather than clobbering a newer
  board. Admin actions that legitimately shrink the board (hiding or deleting a challenge)
  use a force path that re-runs a guarded recompute so a concurrent solve isn't lost.
- **The submit- and admin-triggered recompute no longer runs on the request context.**
  `Submit` commits its transaction before the handler calls recompute, so a client
  disconnecting mid-request would cancel the recompute and abandon the board update for an
  already-committed solve. It now runs on a detached, bounded context that carries
  request-scoped values but not the caller's cancellation.

### CI

- **The Go module/build cache never worked.** `setup-go` looked for `go.sum` at the repo
  root, but ours is `api/go.sum`, so every job on every run re-downloaded every dependency
  and recompiled the `setup-tools` toolchain (buf, golangci-lint, protoc-gen-*) cold. It is
  now keyed on `api/go.sum` with the Go version read from `api/go.mod`; the shared cache
  also warms the tool builds. All GitHub Actions were bumped off the deprecated Node 20
  runtime (`v4`/`v5` → `v7`).
- **The CI-pipeline no-op fixes landed after the `v0.2.2` tag** (commit `f2622e7`): the
  soak step now asserts its own `--- PASS: TestSoak`, the dashboard `typecheck` is no
  longer a zero-file no-op, and `vitest` fails on zero tests. The `v0.2.2` tag therefore
  points at a commit whose CI config still contains those no-ops — do not check out
  `v0.2.2` and trust its pipeline to have exercised what it claims; use `main` or `v0.2.3`.

## v0.2.2 — Concurrency hardening

A patch release fixing a set of concurrency and data-corruption bugs, found by two
new test tiers built this cycle — an in-process soak harness and a randomized
property-test suite — plus that test infrastructure itself. **No manual action on
upgrade:** a startup consistency check automatically repairs any team already left
with a non-member captain, and every other fix applies on deploy. No OpenAPI or
database-schema change.

### Security

- **Login blocked for a shared-NAT venue.** The login endpoint was rate-limited at
  a hard-coded 10 attempts per 5 minutes per client IP, so a classroom/venue behind
  one NAT could only get ~10 people logged in per 5 minutes — a venue that could now
  register (issue #1) still couldn't all log in at event start. The per-IP login
  limit is now generous by default and configurable (`OSCTF_LOGIN_IP_BURST=500` per
  `OSCTF_LOGIN_IP_WINDOW=600s`, 0 disables); the per-account limit (5/5min) is
  unchanged and remains the credential-stuffing guard. *Impact:* availability —
  legitimate players unable to sign in (GitHub issue #4, the login sibling of #1).
  *Operator action:* none for the default; tune `OSCTF_LOGIN_IP_*` for a
  public-internet deployment. Surfaced by the Phase 7 soak.

### Fixed (reliability)

- **Post-freeze solves could leak into the frozen scoreboard.** `MaybeSnapshotFreeze`
  checked the frozen-snapshot key outside its mutex and wrote it with a plain `SET`,
  so at the instant a freeze began two first-accesses — the public scoreboard read
  path and the background loop — could both compute and write the board, the later
  overwriting the frozen snapshot with one that included solves landing *after* the
  freeze, undermining the freeze the scoring rules promise. It now re-checks under the
  lock and writes with `SETNX`, capturing the frozen board exactly once at freeze
  onset (the guard is Redis-side, so it holds across replicas, not just in-process).
  *Reachable via the public scoreboard endpoint.* Surfaced by the Phase 5
  read-check-write audit.
- **Max team size bypassable under concurrent joins.** `Join` counted members and
  then inserted in two separate statements with nothing serializing them, so several
  users submitting the same invite code at once each read a stale under-limit count
  and all joined — a team could exceed its configured maximum. Join now locks the
  team row (`FOR UPDATE`) and does the capacity check and insert in one transaction,
  the same anchor `submissions.Submit` uses. *Impact:* fairness — oversized teams.
  *Reachable via the HTTP join endpoint.* Surfaced by the Phase 5 property tests.
- **Team stranded with a non-member captain under concurrent leaves.** `Leave` read
  the team (and its `captain_id`) outside its transaction, so two members leaving at
  once each decided captaincy from a stale value: the second leave, still seeing the
  pre-transfer captain, removed the member the first leave had just promoted without
  re-transferring, leaving the team with a `captain_id` pointing to someone no longer
  on it — no member could then perform captain-only actions. Leave now locks and
  re-reads the team inside the transaction. Because pre-fix builds may already have
  written this corruption, a startup consistency check reassigns captaincy to the
  earliest-joining member of any stranded team, so an affected deployment self-heals
  on the next boot with no manual database edit. *Impact:* availability — a team with
  no functional captain. *Reachable via the HTTP leave endpoint.* Surfaced by the
  Phase 5 property tests.
- **Event-end teardown was not phase-gated.** `CleanupEnded` destroys every per-team
  instance; it relied entirely on its caller to invoke it only in the `ended` phase,
  so a mis-timed call (a ticker bug, a future caller) would wipe every live instance
  mid-competition without objecting. It now checks the phase itself and is a no-op
  before the event ends — a sweep this destructive must not depend on the caller
  getting the timing right. Surfaced by the Phase 7 soak (whose loop was calling it
  every tick).
- **Host-port leak via `lost` instances.** When a running per-team instance's
  container vanished (crash, OOM-kill, daemon restart, manual `docker rm`),
  reconcile marked the row `lost` but did not free its `host_port`, and the
  stale-row reaper only swept `pending`/`error` — so an abandoned lost instance
  held its port for the rest of the event, shrinking the challenge port range
  until it could exhaust. The reaper now reclaims `lost` rows too (a team that
  restarts the challenge reuses its row first; the reaper's re-verify skips a row
  that went back to running). Surfaced by the Phase 7 soak investigation.

## v0.2.1 — Security and reliability hardening

A patch release: security fixes, reliability fixes, and a large test-coverage
expansion. A v0.2.0 event upgrades in place. The only OpenAPI change is the additive,
backward-compatible `unadopted` / `unadopted_networks` fields noted below.

### Security

Each item names the vulnerable behaviour, the impact, and whether operator action is
required on upgrade.

- **Frozen scoreboard leaked through `getTeam` / `getUser`.** Both public routes
  returned live solves (with `solved_at`) and derived points during a freeze, so the
  standings a freeze hides could be reconstructed by polling; the same visibility check
  also failed **open** on a transient Events read error and was unguarded when Events
  was unwired. Fixed to hide post-freeze solves from non-members, fail closed on a
  missing dependency, and serve the last known freeze state on a transient error.
  *Impact:* pre-disclosure of a frozen scoreboard. *Operator action:* none.
- **Unauthenticated WebSocket denial of service.** The public scoreboard socket had no
  connection cap, per-client cap, or handshake rate limit, so one client could open
  connections until the process died. Added admission control (global + per-user/IP
  caps + handshake rate, the global cap clamped to `RLIMIT_NOFILE`). *Impact:* DoS on a
  single-server deployment. *Operator action:* none for defaults; for a large public
  scoreboard raise the process ulimit and `OSCTF_WS_MAX_CONNS`, and behind a reverse
  proxy set `OSCTF_TRUST_PROXY=true`.
- **Instance extend after the event ended.** `Extend` had no phase gate, so a
  participant could push a live instance's TTL past the event during the cleanup
  window and outlive the event. Extend is now rejected outside the running phase.
  *Impact:* instances holding ports/resources past close. *Operator action:* none.
- **Session revocation evadable via index drift.** The `sess:user:{id}` reverse index
  could expire while an actively-used session slid its own TTL forward, so bulk
  revocation (ban/force-logout) could miss a live session. The index is now re-extended
  whenever a session refreshes. *Impact:* a banned user retaining a working session.
  *Operator action:* none (drift self-heals on next request).
- **Per-team bridge reclaimed after upgrade.** A team bridge carrying no resolvable
  `osctf.team_id` (any bridge created under v0.2.0) took the network-GC branch and was
  deleted, including mid-deploy. Such bridges are now flagged unadopted, never
  garbage-collected, and surfaced in the admin fleet view. *Impact:* a live team's
  network torn out from under a running instance after upgrade. *Operator action:*
  after upgrade, review unadopted networks in the fleet view and remove stale bridges
  by hand.
- **Per-instance flags exposed through the admin submissions view.** `submissions.provided`
  stored the raw submitted flag, so a per-team instance flag that was submitted (a
  team's own correct solve, or another team's via sharing) was echoed verbatim in the
  admin submissions view. The write path now redacts real per-instance flags, and
  migration `0004` backfills existing rows. *Impact:* per-team instance flags disclosed
  to admin-panel viewers. *Operator action:* **REQUIRED awareness** — migration 0004
  runs automatically on boot, but **any deployment that ran v0.2 has real per-instance
  flags sitting in `submissions.provided`**, and any such data exported before upgrade
  should be treated as exposed. Backfill is best-effort: a shared flag whose instance
  was already destroyed cannot be matched by value; correct solves are always caught, so
  a team's own flag is never left exposed.
- **Registration blocked for venues on a shared NAT.** Anonymous sign-up was hard-capped
  at 5 per hour per client IP, so a venue registering a hundred-plus players from one NAT
  in the first couple of minutes failed by an order of magnitude. Registration is
  unauthenticated (nothing to key on but the IP), so the limit is now generous by default
  (`OSCTF_REGISTER_IP_BURST=500` per `OSCTF_REGISTER_IP_WINDOW=600s`) and configurable;
  set the burst to 0 to disable, or `OSCTF_REGISTRATION_OPEN=false` to close registration
  for an invite-only event. *Impact:* availability -- legitimate players unable to sign up
  (GitHub issue #1). *Operator action:* none for the default; tune `OSCTF_REGISTER_IP_*`
  for a public-internet deployment.
- **A sign-in burst could OOM the host (argon2id).** argon2id is memory-hard (measured
  ~64 MiB per hash); once the register-IP limit above permits a hundred-plus sign-ins from
  one NAT, unbounded concurrent hashing could allocate **~6.5 GB at once** and OOM a stack
  sized to the recommended 2 vCPU / 4 GB — turning the issue-#1 fix's clear failure (event
  dead on arrival) into a harder-to-diagnose one (OOM under load). A semaphore now bounds
  concurrent argon2id derivations across registration hashing, login verification, and the
  unknown-email timing burn; the default cap is derived from the host memory limit (¼ RAM ÷
  64 MiB, clamped 2–64 — e.g. 16 on a 4 GB box, bounding peak hashing memory to ~1 GiB).
  Requests past the cap queue for up to `OSCTF_PASSWORD_HASH_MAX_WAIT` (5s), then are shed
  with **503 + Retry-After** rather than allocating. *Impact:* availability -- OOM at event
  start under a registration/login burst (GitHub issue #3). *Operator action:* none for the
  default; set `OSCTF_PASSWORD_HASH_CONCURRENCY` explicitly on hosts with an unusual
  RAM-to-core ratio.

**Minimum security backport set (for a v0.2 deployment).** The freeze, WebSocket, extend,
session, registration-limit, hashing-gate, and per-instance-flag fixes apply cleanly on
their own. The
network-GC fix and
the reconcile clock-skew fix ship inside the reconcile-rewrite commit
(`fix(runtime): reconcile against the DB clock…`) and cannot be separated from it, so
backporting either requires that commit (and its fleet-view companion).

### Fixed (reliability)

- **Reconcile no longer no-ops under clock skew.** Grace is evaluated against the
  database clock (`clock_timestamp()`, read in the same pass) instead of the app host's
  clock; a row ahead of the clock is treated as an anomaly (skipped, counted, logged),
  not ignored. A row still recording its container id is never removed regardless of
  age, and a team's bridge is not GC'd while that team has a pending or fresh row.
- **Instance operations no longer serialize behind one slow deploy**, and **leaked host
  ports are reclaimed.** Per-team locks replace the single scheduler mutex; a stale-row
  reaper removes pending/error rows (and their reserved ports) older than
  `OSCTF_INSTANCE_REAP_AFTER`.
- **Background workers are joined on shutdown** with per-pass timeouts, so an in-flight
  teardown is not cut off.
- **WS and REST cannot serve divergent scoreboards.** The hub broadcasts the same
  `apigen.Scoreboard` wire type the REST endpoint returns. WS frames are delivered in
  order (hello before any snapshot; phase never reordered against its snapshot) and
  scoreboard snapshots coalesce per client, bounding a slow client to one pending
  snapshot.

### Added

- **`instances.flag` unique index** (`0003`) so two live instances can never share a
  per-instance flag.
- **Admin fleet view surfaces unresolvable Docker resources.** `AdminInstanceList` gains
  optional `unadopted` and `unadopted_networks` arrays. **Additive, optional,
  backward-compatible OpenAPI change.** New metrics: `osctf_unadopted_containers`,
  `osctf_unadopted_networks`, `osctf_reconcile_actions`, `osctf_reconcile_grace_skipped`,
  `osctf_reconcile_future_rows_total`, `osctf_ws_rejections_total`,
  `osctf_ws_readpump_panics_total`.

### Tests

- Fixed the CI selector and lint build-tags so the integration/dockerint tiers actually
  run (a set of tagged tests, and one file missing its tag, had never executed).
- A 1260-cell authorization matrix (every route × 7 identities × 4 phases, exact status
  per cell), enumeration-safety probes (hidden ≡ nonexistent in status/body/timing), a
  reusable flag-containment scanner (REST/WS/logs/metrics/audit), scoreboard and ws
  white-box unit tests, and reconcile fault injection over a fake runtime.
- Hashing-gate concurrency proof: a 12-way registration thundering-herd is bounded to the
  gate size (peak concurrency ≤ k, memory ≤ k × 64 MiB) while all requests still succeed,
  plus deterministic shed-when-full (503 + Retry-After) and context-cancel coverage.

### Upgrade notes

- **Historical per-instance flag redaction.** Migration `0004` redacts real per-instance
  flags left in `submissions.provided` by v0.2 on boot (see Security above). Best-effort;
  treat any already-exported `submissions.provided` data as exposed.
- **WebSocket file descriptors.** The global WS cap is clamped to a reserved fraction of
  `RLIMIT_NOFILE`. For a large public scoreboard, raise the process ulimit and
  `OSCTF_WS_MAX_CONNS`. See `docs/v0.1/10-deployment.md`.
- Per-team bridges created before this release carry no `osctf.team_id` label; after
  upgrade they are never garbage-collected and appear under `unadopted_networks` in the
  admin fleet view for manual removal once idle. New bridges carry the label and GC
  normally.

### A note on this release's history

This release was assembled from a large branch as grouped, individually-referenceable
commits rather than one squash, so `git log` names each fix. The commits are
self-consistent and readable in isolation, but were **not** each built or tested in
isolation — only the release HEAD is green across every tier. Do not `git bisect`
expecting every intermediate commit to compile.

## v0.2.0 — Dynamic per-team instances

The feature that sets OSCTF apart from CTFd-class tools: **per-team isolated
challenge instances with an in-process scheduler.** Mark a `container` challenge
`per_team` and each team clicks **Start** to get its own container — its own host
port, its own unique flag, network-isolated from other teams — while the scheduler
handles the whole lifecycle. A v0.1 event (all `shared`/`static`) upgrades in place
and behaves identically.

### Added

- **Per-team instancing** — `challenges.instancing = shared | per_team`. A
  per-team challenge is started on demand per team; the participant challenge view
  gains a Start / Stop / Extend panel with connection info and a live TTL countdown.
- **Scheduler** — an in-process, tick-driven component that spawns instances on
  demand, enforces a per-team concurrent quota, expires them on a TTL, lets teams
  extend up to a maximum lifetime, and tears down all per-team instances at event
  end. Shared instances are left for post-event practice.
- **Per-instance dynamic flags** — `challenges.flag_mode = static | per_instance`.
  A per-instance challenge mints a unique `osctf{…}` flag per team instance,
  injects it as `FLAG`, and validates submissions against the submitting team's own
  instance. A team can never solve with another team's flag.
- **Flag-sharing signal** — submitting a flag that matches a *different* team's
  per-instance flag records a `flag.shared` audit entry and a metric. Detection
  only; never revealed to the submitter and never logged with the flag value.
- **Runtime hardening** (the v0.1-deferred pass) — every deployed container now
  runs read-only-rootfs with `/tmp` (and declared `writable_paths`) as tmpfs, on a
  **per-team Docker network**, with egress off (`--internal`) when the challenge
  opts out. `no-new-privileges`, cap-drop ALL, and resource limits as before.
- **Admin instances page** — a fleet view of every instance (shared + per-team)
  with owner, state, port, network, age, expiry, and health, plus destroy-by-id.
- **Example challenges** — `per-team-web` and `per-team-pwn` (per_team +
  per_instance) and `hardening-demo` (a read-only-rootfs showcase).
- **Config** — `OSCTF_INSTANCE_TTL` / `_EXTEND` / `_MAX_TTL`,
  `OSCTF_TEAM_INSTANCE_QUOTA`, `OSCTF_FLAG_PREFIX`; the challenge host-port range
  widened to `30000–32767`.

### Changed

- Migration `0002_dynamic_instances` is additive and non-destructive: new nullable
  columns, owner-aware partial unique indexes replacing the one-instance-per-
  challenge constraint, and a wider host-port range. Existing rows are unchanged.
- The API stays `/api/v0`. New endpoints (`POST/DELETE /challenges/{slug}/instance`,
  `/instance/extend`, `GET /admin/instances`, `DELETE /admin/instances/{id}`) are
  additive; `getChallenge` gains `instancing`, `flag_mode`, and the caller's
  instance; challenge authoring gains the new fields (rejected for non-container).

### Security

- Per-instance flags are secrets from birth: never serialized in any API response
  (participant or admin), never logged, and never placed in audit metadata or
  metric labels — enforced by leak-scan tests.
- Per-team network isolation (internal networks) is verified with a real
  cross-bridge connection probe in the runtime integration tests.

## v0.1.0 — MVP

The first release: **one person can host a real CTF for ~100 participants on a
single server.** `git clone && docker compose up` yields authentication, teams, a
challenge board with seeded examples, flag submission with scoring, a live
scoreboard, and an admin panel — no cloud account, no license key.

### Added

- **Accounts & sessions** — email/password registration and login (argon2id,
  Redis-backed revocable sessions), logout, self-serve password change. Login
  timing uniformity, sliding-window rate limits, and a CSRF origin check.
- **Teams** — create (captain), join by invite code, leave (captaincy transfers),
  rename, invite-code regeneration; one team per user; configurable max size.
- **Event** — a single event window (start/end + optional scoreboard freeze),
  enforced server-side, with pre/running/ended phases.
- **Challenges** — admin CRUD for `standard` and `container` kinds; markdown
  descriptions, categories, difficulties, visibility, optional max attempts;
  attachments in object storage (MinIO). Participant board and detail with
  visibility + phase gating; the flag is structurally absent from participant
  responses.
- **Scoring** — `static` and `dynamic` (solve-count decay) engines as pure
  functions behind a `ScoringEngine` interface.
- **Submissions** — rate-limited, fully logged (every attempt, with IP),
  constant-time flag comparison, first-correct-per-team, atomic double-solve
  prevention.
- **Scoreboard** — computed from ground truth, Redis-cached, with optional
  freeze; live over a throttled WebSocket with a polling fallback.
- **Shared challenge instances** — one Docker container per `container`
  challenge via the `ChallengeRuntime` interface (`DockerRuntime`): resource
  limits, `no-new-privileges`, dropped capabilities, flag injection, health,
  logs, reconcile; deploy/restart/destroy from the admin panel.
- **Admin panel** — dashboard stats, event settings, challenge editor (incl. the
  instance panel and attachments), user/team management (ban/hide/role/reset),
  and a filterable submission log with auto-refresh.
- **Web dashboard** — React 19 + TypeScript SPA (dark/light themes), embedded in
  the Go binary and served same-origin.
- **Operations** — `/healthz`, `/readyz`, Prometheus `/metrics`, structured JSON
  logs with request IDs, an audit log of admin actions, and a one-command
  compose deployment that migrates and seeds on first boot.
- **Examples** — 8 seeded challenges across 6 categories (`make examples` builds
  the 4 container images), doubling as the `challenge.yaml` reference.
- **Docs** — install, challenge-authoring, and event-running guides;
  `AGENTS.md`; the full v0.1 build spec under `docs/v0.1/`.

### Security notes

- The platform mounts the host Docker socket to run challenge containers — this
  is **root-equivalent on the host**. Run events on a dedicated VM. Shared Docker
  isolation is unsuitable for kernel-level or destructive pwn challenges (per-team
  instances and stronger isolation land in v0.2).
- Dependency audit at release: `golang.org/x/text` and `docker/docker` bumped to
  patched versions. Remaining advisories are not exploitable in this deployment:
  the `docker/docker` CVEs with no upstream fix sit behind the already-dominant
  socket-mount risk; the React Router advisory affects RSC/framework mode, which
  this client-side SPA does not use; the `js-yaml` advisory is in build-time
  tooling only. Build the production image with a current Go toolchain to pick up
  `crypto/tls` fixes.

### Known limitations (deferred to later versions)

- Per-team/per-user instances and a scheduler (v0.2).
- Clearing a nullable challenge field via `PATCH` (send a value or leave it out).
- Manual scoreboard point adjustments (documented workaround in the event guide).
- Registration is rate-limited to 5/hour per IP; events behind a shared NAT
  should set `OSCTF_TRUST_PROXY` or pre-register.

### License

Released under the [Apache License 2.0](LICENSE).
