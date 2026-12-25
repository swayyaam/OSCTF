# AGENTS.md — OSCTF

> First-class onboarding for coding agents and humans. Update this file in the same
> change as anything that invalidates it (setup, tasks, gotchas).

## What this is

OSCTF is a customizable service for cybersecurity competitions and training that anyone can
host, ideally on their own server
(see [`docs/guides/hosting.md`](docs/guides/hosting.md)). The
latest release is v0.3.0; [`docs/README.md`](docs/README.md) lists each version, its status and its
build spec. The next large change is several events per install
([`docs/v0.5/`](docs/v0.5/README.md)). The vision is
[`docs/project-desc.md`](docs/project-desc.md).

## Setup (clean clone → running dev environment)

Prereqs: Go 1.25+, Node 22+, Docker, Make.

```bash
make setup            # install pinned Go tools (oapi-codegen, sqlc, goose, vacuum,
                      #   golangci-lint) + `npm ci` in dashboard/
cp .env.example .env  # edit OSCTF_ADMIN_EMAIL / OSCTF_ADMIN_PASSWORD
make dev              # start Postgres, Redis, MinIO (compose)
make dev-api          # run the API on :8080  (source ../.env is automatic)
make dev-web          # in another shell: Vite dev server on :5173
```

Expected URLs:

- API: <http://localhost:8080> (`curl http://localhost:8080/healthz` → `ok`)
- Web (dev): <http://localhost:5173> (proxies `/api` → :8080)
- MinIO console (dev): <http://localhost:9001>

> `make setup` builds sqlc from source, which fails on some macOS SDKs (a cgo
> `strchrnul` conflict in its Postgres parser). If it does, install the prebuilt binary:
> `curl -fsSL https://downloads.sqlc.dev/sqlc_1.28.0_darwin_arm64.tar.gz | tar xz -C "$(go env GOPATH)/bin"`.

## Architecture map

Modular monolith: one Go process (`platform serve`) with enforced package boundaries.
Details in [`docs/v0.1/01-architecture.md`](docs/v0.1/01-architecture.md).

| Directory | What |
|---|---|
| `cmd/platform` | Entrypoint; subcommands `serve|migrate|seed`. Composition root (`main.go`). |
| `cmd/osctf` | The `osctf` command-line tool, a client of the API. |
| `openapi` | `openapi.yaml` — the hand-authored API contract. Codegen input. |
| `internal/config` | Env → typed `Config`. stdlib + env parser only. |
| `internal/db` | pgx pool, embedded goose migrations, `WithTx`. |
| `internal/apigen` | Generated oapi-codegen server interface + types (checked in). |
| `internal/handlers` | Implements the generated interface; HTTP ↔ service. No business logic. |
| `internal/httpserver` | chi router, middleware, `/healthz` `/readyz` `/metrics`, SPA fallback. |
| `internal/httpx` `apperr` | problem+json rendering; the domain error vocabulary. |
| `internal/auth users teams events challenges submissions` | Domain services. |
| `internal/site` | Admin-editable site settings (branding, sign-up, team size); environment values are the defaults. |
| `internal/scoring` | Pure scoring engines (no I/O, no clock). |
| `internal/scoreboard` `ws` | Standings computation + cache; WebSocket hub. |
| `internal/runtime` `storage` | `ChallengeRuntime` (Docker, or none) and `ObjectStore` (MinIO). |
| `internal/scheduler` `flags` | Per-team instance lifecycle (spawn/expire/quota) and per-instance flag generation (v0.2; see [`docs/v0.2/`](docs/v0.2/README.md)). |
| `internal/webdist` | Embeds the built SPA (build tag `embed_spa`; dev fallback otherwise). |
| `dashboard/` | React 19 + TS SPA (Vite). |
| `examples/challenges/` | Seeded example challenges (`challenge.yaml`). |
| `deploy/` | Prometheus/Grafana/Caddy configs (compose profiles). |

## Common tasks

- **Add an endpoint:** edit `openapi/openapi.yaml` → `make generate` → implement the
  new method on the handler in `internal/handlers` → call a service → add an sqlc query
  in `internal/db/queries/*.sql` (then `make generate` again) → test.
- **Add a migration:** `make migrate-new name=<slug>`, write `-- +goose Up`/`Down`,
  then `make generate` (sqlc reads the schema) and restart the API (migrates on boot).
- **Add a frontend route:** add a page under `dashboard/src/pages`, register it in the
  router; fetch data through a hook in `dashboard/src/api/hooks`.
- **Run one Go test:** `go test ./internal/scoring -run TestDynamic -v`.
- **Debug a failing container instance:** admin UI instance panel (logs), or
  `docker ps --filter label=osctf.managed=true` and `docker logs <id>`.

## Conventions (abridged; full text in docs/v0.1/01 and /03)

- `handlers` never touch `db` directly — always via a service. Services never import HTTP.
- Only `main.go` and an impl's own tests may import a concrete core-interface implementation.
- `scoring` is pure: numbers in, numbers out. No I/O, no `time.Now()`.
- Every cross-package call takes `context.Context` first. Wrap errors with context.
- Never log flags, passwords, session tokens, or password hashes.
- Generated code (`apigen/`, `db/gen/`, `dashboard/src/api/schema.d.ts`) is committed;
  CI fails on drift. Regenerate with `make generate`.
- **"Green" means `make ci-local` passed — nothing less.** It runs, from ONE definition per
  job (the `ci-<job>` targets that CI itself invokes), every CI job that needs no
  docker-compose stack: generate-drift, api-lint (golangci-lint + `vacuum`, zero warnings),
  api-test, api-integration (integration + dockerint + soak + migrations), web (dashboard
  lint/typecheck/test/build), plus vet-tags and the tag-coverage guard. `make ci-local-full`
  adds the image/smoke/e2e tier. Do NOT reconstruct a subset from memory — every prior CI
  miss (name-filtered tests, a job that ran nothing, an uncompiled build tag, a skipped
  spec-guarding job) was a partial gate mistaken for the whole. `ci-sync-check` (run inside
  ci-local) derives the job list from `.github/workflows/ci.yml` and fails if a job is not
  runnable locally, so a new CI job can't be added without appearing in `make ci-local`.
  - Why this matters for spec edits specifically: `make generate` silently swallows spec bugs
    the Go gate can't see — a flow-scalar description with a comma (`{ ..., description: a, b }`)
    parses `b` as a bogus key (vacuum catches it), and a request-body field with `default:`
    is typed *required* by openapi-typescript (the dashboard `tsc` catches it). Both are in
    `ci-local`; a green Go gate alone is not a green CI.
- Conventional Commits; no `TODO`/`FIXME` comments (lint enforces).

## Testing contract

A handful of invariants carry the platform's security and correctness; each is pinned by a
named test. **These tests are never weakened, `t.Skip`'d, build-tagged off, or deleted to
make a build go green.** If one fails, either the code is wrong (fix the code) or the
invariant changed on purpose — in which case update the test and say why, here or in the
linked doc, in the same change.

A prose summary of these guarantees, for a first read before touching anything, is
[`INVARIANTS.md`](INVARIANTS.md) — it describes them; the table below (and the tests) *enforce*
them. Keep the enforcement here, not there.

| Invariant | Pinned by |
|---|---|
| Every route has an authorization-policy entry; the matrix holds across identity × phase | `handlers.TestPolicyTableCoversEveryRoute`, `TestPolicyMatrixIntegration`, `TestPolicyMatrixWebSocketIntegration` |
| Freeze fails closed — a failed events read never serves a live board | `handlers.TestFreezeFailsClosedWithoutEvents` + `scoreboard_freeze_integration_test.go` |
| A hidden/unreleased resource is indistinguishable from a nonexistent one (status, body, ~timing) | `handlers/enumeration_integration_test.go` |
| No flag reaches any participant surface (REST/WS/logs/metrics/audit) | `handlers/flag_containment_integration_test.go` |
| The Docker adopt/GC label keys are exactly as specified | `runtime.TestLabelContract` |
| Reconcile's decisions are correct and conservative (pure table) | `runtime.TestReconcileDecisions` (+ action-order, future-row) |
| WS frames arrive in order — hello before any board, phase never reordered past its snapshot | `handlers.TestWSFrameOrderingIntegration`, `ws/hub_test.go` |
| Lists serialize as `[]`/`{}` never `null` at every level; response shapes pinned; WS data ≡ REST data | `handlers.TestGoldenEmpty`/`TestGoldenFull`, `TestSerializationZeroRowListsIntegration`, `ws.TestWSFrameGolden`/`TestWSScoreboardMatchesREST` |
| The WS frame-type set is identical on both sides of the wire | `ws.TestFrameTypesContract` + `dashboard/src/ws/frame-types.contract.test.ts` |
| argon2id hashing is concurrency-bounded (no OOM) and sheds with 503 | `auth.TestHashGate*` |
| Package boundaries hold (no service↔service except foundational auth/events; Docker/MinIO/Redis confined) | `depguard` in `.golangci.yml` |
| No goroutine outlives the tests; no Docker container/bridge/volume residue survives reconcile | `goleak.VerifyTestMain` (ws, scheduler, handlers, runtime) + the dockerint `assertNoResidue` guard |

Rules that keep the surface from eroding:

- **A bug fix ships with a failing-test-first reproduction** — add the test, watch it fail, then fix.
- **A new route requires a policy-table entry**, or `TestPolicyTableCoversEveryRoute` fails CI.
- **A new participant-facing endpoint is added to the flag-containment scanner's probe list.**
- **A new WS frame** goes in `internal/ws/frames.go` (+ regenerate `frame_types.json` with
  `UPDATE_GOLDEN=1`) **and** the dashboard's `KNOWN_FRAME_TYPES`, or both contract tests fail.
- **A new list-returning endpoint** gets empty + full serialization goldens.
- **A new domain service does not import another** (depguard) — depend on foundational `auth`/`events`, or invert the dependency. `auth` and `events` are foundational *because* they are identity and event-phase authority; that list does not grow by analogy.
- **All Go CI jobs run `-shuffle=on`** — a failure there is inter-test state leakage, not a flake; fix the leakage, don't re-order or `-count=1` around it.
- **A CI step whose success is compatible with having done nothing is not a check — it is a no-op that reports green.** Name it and watch for it: this single failure mode is behind the five integration tests a `-run` filter once silently dropped *and* three of the four gaps the CI audit found, and it is **not specific to Go tests**. Any step passes vacuously when its selector matches nothing — `go test -run X` and `vitest --passWithNoTests` exit 0 on zero matches, a solution-style `tsc --noEmit` (`files: []` + `references`) type-checks *nothing* in non-build mode, and a lint or scan over an empty file set is clean. **Every new CI step must be checked against one question: could it pass while exercising nothing? If yes, make it assert it did something.** Select by tag/package, not name; fail on zero tests/files (no `--passWithNoTests`); assert the target actually ran (the soak step greps its own `--- PASS: TestSoak`); keep `typecheck` non-vacuous and covering test files (`tsconfig.test.json`) after they are excluded from the shippable build. And the artifact itself is proven only by the `image` + `smoke` jobs, which build in the **isolated** Docker context; the `web` job builds with the full repo checked out, so a green `web` does *not* prove the image builds — it once stayed green for a whole release cycle while the Docker build was broken. Because that cycle lived entirely in local, unpushed commits, CI never ran it: **cut a release only after `make smoke` (image build + compose smoke) passes locally**, not on a green `web` alone.
- **Compile every build tag before reporting green — an untagged or `-tags integration` run is not "the build."** This is the same no-op class as above: a local gate that never compiles the `//go:build dockerint` and `//go:build soak` files has a success compatible with those files being broken. A P1-auth wiring change (`Deps.Auth` → a registry) passed `go test` (unit) and `go test -tags integration` locally but turned CI red, because the one missed call site lived in `internal/soak/soak_test.go` (`//go:build soak`) — which neither local command compiled, and a scoped `golangci-lint` over three packages skipped too. The pre-report gate is **`make test`** (runs `make vet-tags` first) or `make vet-tags` directly; CI's `api-lint` (golangci-lint `build-tags: [integration, dockerint, soak]`) is the authoritative all-tags compile. Never report green off a partial-tag run. **`vet-tags` also guards its own tag list:** it greps every `//go:build` tag in the tree and fails if one is covered by neither `VET_TAGS` nor `TAG_ALLOWLIST` (e.g. `embed_spa`, excluded because it embeds the built SPA) — so a fifth build tag added later can't silently reintroduce the partial-compile gap. Same shape as the policy-table route-coverage gate: the check derives its expectation from the tree, not a hand-maintained list.
- Regenerate goldens deliberately (`UPDATE_GOLDEN=1`) and eyeball the diff — never to silence a failure you don't understand.

A meaningful negative result worth keeping: after the v0.2 → v0.2.1 rewrite of the
concurrency surface — per-team scheduler locks, the ordered WS client queue, the WS
admission gate, the stale-row reaper, and the graceful-shutdown background join — both
`-shuffle=on` (all tiers) and `goleak` (ws/scheduler/handlers/runtime) came back **clean**.
That is evidence the surface is sound, not an absence of testing. Keep both instruments in
place so the next change to that surface is held to the same bar.

Known coverage gaps (accepted and tracked — don't mistake green for covered):

- `FakeRuntime` models containers but **not networks** (see Gotchas): network decisions are
  covered by the pure Reconcile table + `dockerint`, not through the fake.
- **Reconcile's grace timing does not track the injected clock — by design, so the soak
  cannot reach it by accelerating time.** Grace is `clock_timestamp() - updated_at >=
  reconcileGrace`, and `updated_at` is written by Postgres `now()` (DB wall clock, from many
  paths incl. SQL defaults), so both operands are DB-wall time — the fix from 2b-2 that
  stopped app-vs-DB skew from making every row read "fresh." The consequence: the soak's
  120× injected clock cannot compress the ~150 s grace (real DB seconds don't accelerate), so
  the vanish→lost→reap path is unreachable within a 2 m run unless a row's `updated_at` is
  aged via SQL (`soak -age-lost-rows`, on by default; the same technique as the `2d`
  reconcile integration tests). Measured: aging on `reaped=16` vs off `reaped=10` at seed 1 —
  the ~6 delta *is* that path. The grace *arithmetic* is covered by the pure `Reconcile`
  table tests (future-dated row, boundary) and by `dockerint`; the soak covers everything
  *around* the mark-lost (reconcile executing it, the reaper reclaiming the port, invariants
  holding) but not the wall-time passage itself. Do not "fix" this by wiring the fake's grace
  to the injected clock — that reintroduces the 2b-2 skew and diverges the fake from the real
  runtime, which reads the identical `ReconcileClock` query.
- **Docker Desktop does not enforce the isolation `dockerint` probes** — the probe reports
  "not enforced" and `VerifyIsolation=false` there (GitHub issue #2, targeted v0.3/v0.4);
  real enforcement is validated only against a Linux daemon.
- The scheduler **executor's partial-failure policy is continue-on-error** — a failed step
  does not roll back earlier ones; there is no all-or-nothing test because that is not the contract.
- Four list endpoints (`admin/instances`, `teams/mine`, `teams/{id}`, `challenges/{slug}`)
  are outside the integration zero-row layer; their shape and `[]`-not-null are pinned by the
  unit serialization goldens, not end-to-end.
- The integration tier needs `DOCKER_HOST` pointed at the daemon on Docker Desktop
  (`unix://$HOME/.docker/run/docker.sock`) — testcontainers can't autodetect it there.
- **`cmd/platform` is deliberately NOT goleak-wired.** `TestWaitBoundedTimesOutOnWedgedWorker`
  leaves a goroutine wedged on purpose to exercise the shutdown-timeout path, so
  `goleak.VerifyTestMain` there would always fail. Do not "fix" the missing TestMain — the
  fix is a false one that ends in weakening that test to make it pass. The real background
  join (`bgWG` + `waitBounded`) is validated by that test's design and by the goleak-clean
  `handlers`/`scheduler` integration flows that drive the same workers.

## Recurring bug pattern: a lock held across I/O

**A mutex whose critical section contains I/O is a latency bug that only appears under
load, and this codebase has shipped three of them — every one found late, by the soak,
never by a unit test.** The tell: a lock held across a DB query, a Redis call, an
HTTP/gRPC call, an argon2/bcrypt hash, or a container op.

- **Scheduler mutex held across a ~120s container deploy** — every other team's schedule
  op serialized behind one slow `docker run`.
- **Unbounded argon2** — password hashing with no concurrency bound; a login burst
  saturated every core and stalled unrelated requests.
- **Scoreboard `s.mu` held across two DB reads + a Redis write** — under concurrent solves
  recomputes serialized on the mutex and queued behind each other, so the served board's
  worst-case lag grew with load. Fixed by computing outside the lock (guarded write on a
  data-derived count). NB: this was a genuine latency bug found while triaging an
  intermittent soak `scoreboard-mismatch`, but it was **not** that flake's cause — the
  flake is a separate durability gap (best-effort per-solve recompute, no guaranteed
  repair), issue #6. A reminder that "found a lock-across-I/O while chasing X" does not
  mean the lock was X.

Why they hide: functional tests run uncontended, so the critical section is fast and the
bug is invisible. Under contention every holder serializes behind the *slowest* I/O in
the section, so throughput collapses and latency grows with load while the suite stays
green. Only a load test (the soak) or production surfaces it.

The fix shape: hold the lock **only around the in-memory state transition**; do the I/O
outside it. If that lets concurrent producers finish out of order, reconcile with a
**data-derived** compare-and-set — order writes by something monotonic in the data
itself (the scoreboard guards on the valid-solve-row count), never by wall-clock or an
entry-sequence, which don't order the underlying reads. When reviewing, flag any
`Lock()` whose matching `Unlock()` is on the far side of a call that touches the network,
disk, or a CPU-bound hash.

## Gotchas

- **Regenerate after editing `openapi.yaml` or the SQL schema**, or the build breaks
  (`make generate`). The generated code is the contract handlers compile against. The
  OpenAPI is authored as 3.0.3 (oapi-codegen can't parse 3.1); lint it with the pinned
  ruleset (`vacuum lint -r openapi/vacuum-ruleset.yaml -d openapi/openapi.yaml`).
- The dev build serves an SPA placeholder — that's expected. The real SPA is embedded
  only in `-tags embed_spa` builds (the Docker image); in dev use `make dev-web`.
- `make dev-api` requires the dev datastores (`make dev`) first, and overrides the
  datastore URLs to localhost with Postgres on **55432** (not 5432, to dodge a
  natively-installed Postgres). It also sets `OSCTF_CORS_DEV_ORIGIN=http://localhost:5173`
  — without it, browser mutations from the Vite dev origin get a 403 origin-check failure.
- Integration tests need Docker (testcontainers) and skip under `-short`. The
  container-runtime tests are build-tagged: `go test -tags dockerint ./internal/runtime/...`.
  On Docker Desktop, testcontainers can't autodetect the socket — export
  `DOCKER_HOST=unix://$HOME/.docker/run/docker.sock` first.
- **Known coverage gap — `FakeRuntime` models containers but NOT networks.** Reconcile's
  network decisions (team-network GC, `team_id` protection, the v0.2 missing-label
  flag) are therefore covered by the pure `Reconcile` table tests
  (`internal/runtime/reconcile_test.go`) plus the real-daemon `dockerint` tests, but not
  through the fake the way container decisions are. This is deliberate: per-team bridges
  are a Docker-only concept, so a fake network model would exercise trivial fake code,
  not the real `NetworkRemove`/inspect path — that path is what `dockerint` covers. To
  strengthen network coverage, add `dockerint` tests (real bridges), not fake modelling.
- **Do not make the platform require Docker to boot or serve.** `OSCTF_RUNTIME=none` runs it on hosts
  with no daemon; deploys are then refused in `runtime.Manager` before any row is allocated
  (`runtime.TestNoneRuntimeRefusesDeploysBeforeTouchingState`). `docker` is the default.
- **Playwright e2e runs with `workers: 1`** — the flows mutate one shared global event
  (window/freeze) and must not run concurrently.
- Registration is rate-limited per IP (`OSCTF_REGISTER_IP_BURST`, default **500** per
  `OSCTF_REGISTER_IP_WINDOW`=600s — raised from the original 5/hour, GitHub issue #1). A
  deliberate flood or a stale counter can still trip it; `docker compose exec redis
  redis-cli FLUSHALL` clears the counters locally.
- If `make setup` fails building sqlc (a macOS cgo `strchrnul` conflict), install the
  prebuilt binary — see Setup above.
- The platform mounts the Docker socket in production — **root-equivalent on the host**.
  Run events on a dedicated VM. Example container images are built on the host by
  `make examples` and found via the if-not-present pull policy at deploy time.
