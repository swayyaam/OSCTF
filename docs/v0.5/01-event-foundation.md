# Step 1: tie everything to an event

> Status: **proposed, not built.** Part of [several events per install](README.md).

## Goal

Every challenge, team, submission and scoreboard belongs to exactly one event, and nothing from
one event can appear in another. An install with one event looks and behaves as it does today.

Admins cannot create a second event yet; that is step 2. Tests create one directly, so the
separation is proven before anyone can depend on it.

**Not in this step:** new pages or API addresses, creating/copying/archiving events, the organizer
role, and per-event settings. Team size and sign-up stay site-wide for now.

## Decisions

| Decision | Reason |
|---|---|
| A team belongs to one event. A person can be on one team *per event*. | People change teams between events. |
| A challenge belongs to one event. Reuse means copying. | Editing this year's challenge must not change last year's results. |
| Accounts, bans and hidden users are site-wide. | One sign-up for the whole site. |
| One event is the **main event**. Every existing API address means "the main event". | Existing scripts, the `osctf` CLI and the dashboard keep working. |
| The database itself rejects cross-event rows. | A forgotten check in Go must fail loudly, not leak. |

## Database: migration `0011_event_scope.sql`

**`events`** gains:
- `slug`, unique, used in step 2's addresses. Filled from the event name, or `event` if the name has no usable characters.
- `is_main boolean`, with a partial unique index so at most one event is main. The oldest event becomes main, which is the one `GetEvent` returns today.

**`event_id`** (required) is added to `challenges`, `teams`, `team_members`, `submissions` and
`instances`, and filled with the main event. If there is data but no event row, the migration
creates one first.

| Today | After |
|---|---|
| Challenge slug unique across the site | Unique per event |
| Team name unique across the site | Unique per event |
| One team per user (`uq_team_members_user`) | One team per user per event |
| Invite code, instance port and instance flag unique across the site | Unchanged |

`challenges` and `teams` each get `UNIQUE (id, event_id)`, which the other tables reference:

- `submissions (challenge_id, event_id)` and `(team_id, event_id)`
- `instances (challenge_id, event_id)` and `(team_id, event_id)`; the team part is skipped for shared instances, where `team_id` is null
- `team_members (team_id, event_id)`

A submission or instance that pairs one event's team with another event's challenge therefore
cannot be stored. Existing delete behaviour is kept.

**Rolling back:** the down migration stops with an error if more than one event exists, because
merging them would lose data. The upgrade notes will say to back up first.

## Service rules

1. **The event is always passed explicitly.** Queries on event-owned data take an `event_id`. Handlers resolve the event once per request and pass it down; services do not look up the main event themselves.
2. **`events.Get(ctx)` is replaced** by `Main(ctx)` and `ByID(ctx, id)`, so the compiler finds every caller.
3. **Participants get 404 for another event's data**, identical to something that does not exist. This covers team pages, challenges, attachments, submissions, instances and invite codes.
4. **Site admins can still open any record by its ID.** Admin lists and stats show the main event; the user count stays site-wide.

### Places that need more than a filter

| Where | Problem with two events | Change |
|---|---|---|
| `Scheduler.CleanupEnded` | When one event ends it destroys **every** team's instances, including those of an event still running | Only touch the ended event's instances |
| `Scheduler.Start` | Checks "the" event is running, not the challenge's event | Use the challenge's event; 404 if the team is from another |
| `runTickers` | Remembers one phase and one "cleanup done" flag | Track both per event |
| Scoreboard cache | One pair of Redis keys, one solve counter, one lock | `scoreboard:{event_id}:current` and `:frozen`; counter and lock per event |
| Handlers' last-known freeze state | One remembered value | One per event, still hiding solves if unknown |
| Live updates (WebSocket) | Every board goes to every viewer | Each connection belongs to one event and receives only its frames; the existing address uses the main event. No new frame types. |
| Admin user list | Joins to teams, so a user with two teams appears twice | Join on the main event's team only |
| Example challenges | Added when there are no challenges at all | Added to the main event when it has none |
| `challenge.solved` plugin event | Does not say which event | Add `event_id`; an addition, so existing plugins keep working |

### Freeze problems to handle in this step

- **Upgrading during a freeze.** The new cache key would be empty, so the first visitor would trigger a new "frozen" board containing solves made *after* the freeze. On start-up, the old frozen board is moved to the main event's key, without overwriting an existing one, before requests are served.
- **An existing gap.** `scoreboard.Service.frozen` returns "not frozen" when the event cannot be read. From reading the code, a database outage during a freeze can therefore show the live board to participants, over both the API and live updates, which breaks the "freeze fails closed" rule in `AGENTS.md`. It will return an error instead: participants get an error and no live update is sent. This starts with a failing test and can ship on its own.

## Tests

Existing tests keep their meaning; setup code gains an event ID.

1. **Separation (new).** Two events, both running, with the same challenge slug, the same team name and one user on a team in each. For every participant address: nothing from event B is visible, B's flag is wrong in A, B's invite code is unknown, and solves in B do not change A's board or reach A's live viewers.
2. **Database (new).** Directly inserting a cross-event submission, instance or team member fails.
3. **Query guard (new).** Every query that touches an event-owned table must mention `event_id` or be on a short list with a reason (lookups by ID, site-wide instance sweeps). It fails if it finds no queries, so it cannot pass by checking nothing.
4. **Upgrade (new).** Fill a database at version 0010, upgrade, and check that the scoreboard, teams and solves are identical, including during a freeze. Rolling back works with one event and is refused with two.
5. **Lifecycle (new).** Ending event A leaves event B's instances running.
6. **Soak.** Runs with a second event active and checks both boards.
7. The flag-containment and policy tests still pass with no new exceptions.

## Build order

Each part builds, passes its tests and can be reviewed alone.

1. Fix the existing freeze gap.
2. Migration, main event, and event IDs on challenges, teams and submissions, with the database and query-guard tests.
3. Scoreboard cache, freeze and live updates per event, including the upgrade during a freeze.
4. Instances, cleanup and background jobs per event.
5. Full separation, upgrade and soak tests, then docs.

## Done when

- `make ci-local` passes, including the tests above. This needs Docker running.
- An existing install upgrades with the same scoreboard, teams and solves.
- With one event, nothing in the dashboard, API responses or CLI has changed.

## Known limits

- All events share the site's instance ports (`OSCTF_PORT_RANGE_START`–`END`, 2,768 by default) and the server's memory. Per-event limits can come later.
- With many events, the 15-second background check does a little work for each one. Ended events that are already cleaned up are skipped.
