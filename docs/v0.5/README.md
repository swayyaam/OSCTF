# v0.5 — Multi-Event (Scale, part 2)

> Status: **in design.** Step 1 is specified in [`01-event-foundation.md`](01-event-foundation.md); the other steps are not specified yet.

## Plan

| Step | What |
|---|---|
| 1. [Foundation](01-event-foundation.md) | Every challenge, team, submission and scoreboard belongs to one event. |
| 2. Events in the app | Event list, an address per event, creating, copying and archiving events. |
| 3. Organizer role | Someone who runs one event without control of the whole site. |
| 4. Customizations | Per-event pages, categories, divisions, hints, announcements and scoreboard visibility. |

Two changes from the original roadmap: this work no longer waits for the Kubernetes runtime (v0.4),
and it has events and organizers but no separate organizations or tenants. The sections below are
the original roadmap text, kept for reference.

## Theme

**One deployment, many events.** The second Phase 4 (Scale) release, building on the Kubernetes runtime from [`../v0.4/`](../v0.4/README.md).

## Scope (from roadmap)

- **Multiple concurrent events** on one deployment.
- **Org/tenant boundaries** separating who administers and participates in what.
- **Per-event isolation** of challenges, teams, and scoreboards.

## Exit criterion

Combined with v0.4: one deployment serves a 1,000+ participant event on Kubernetes while **a second, smaller event runs concurrently** — with no code differences from the single-server path.

## Builds on v0.1

The v0.1 schema and services were built single-event but **not single-event-only** — this is the deliberate seam to widen:

- [`../v0.1/04-database.md`](../v0.1/04-database.md) — the `events` table already supports many rows; v0.1 "enforces a single event row in the service layer (first row wins)" and notes "the schema supports many for later phases." Most core tables (challenges, teams, submissions) will need an `event_id` foreign key and the queries scoped by it — design this migration and its backfill carefully.
- [`../v0.1/05-api.md`](../v0.1/05-api.md) — the participant API assumes one implicit event (`GET /event`); multi-event needs event scoping in the path or context.
- [`../v0.1/06-auth.md`](../v0.1/06-auth.md) — two global roles (user/admin) become per-tenant/per-event roles.

## To make this build-ready

Write the numbered topic docs: the tenancy/event data model and migration, the scoping strategy for every query and endpoint, the revised authorization model, per-event scoreboard/cache keying, admin UX for managing multiple events, and a milestone plan with acceptance checks — same depth as `../v0.1/`.
