# Host OSCTF anywhere

| Where | What works | Guide |
|---|---|---|
| **Your own Linux server** (recommended) | Everything, including per-team challenge containers | [Install guide](install.md) |
| An application host with managed datastores | Everything except challenge containers, unless you connect a Docker server | This page |

OSCTF is one container image, built from the `Dockerfile` at the repository root. It serves the API
and the web app on one port and keeps its state in three services you point it at.

## What the host must provide

- A container that stays running. Serverless hosts that stop between requests will not work: the
  server holds WebSocket connections and runs background jobs.
- HTTPS in front of the container, with WebSocket support.
- PostgreSQL, Redis, and an S3-compatible bucket. Managed or self-run both work.

## Configure

| Variable | Value |
|---|---|
| `OSCTF_BASE_URL` | The public address, e.g. `https://ctf.example.com` |
| `OSCTF_DATABASE_URL` | Your Postgres URL, usually with `sslmode=require` |
| `OSCTF_REDIS_URL` | Your Redis URL (`rediss://` for TLS) |
| `OSCTF_S3_ENDPOINT` | The storage endpoint, e.g. `https://s3.example.com`, without the bucket name |
| `OSCTF_S3_ACCESS_KEY`, `OSCTF_S3_SECRET_KEY`, `OSCTF_S3_BUCKET` | Storage credentials and bucket |
| `OSCTF_ADMIN_EMAIL`, `OSCTF_ADMIN_PASSWORD` | The first admin account |
| `OSCTF_RUNTIME` | `none`, unless the host gives you a Docker daemon |
| `OSCTF_TRUST_PROXY` | `true`, if the host's proxy overwrites `X-Forwarded-For` |
| `OSCTF_SEED_EXAMPLES` | `false` for a real event; some examples need containers |

The server listens on `PORT` if the host sets it, otherwise on 8080. Database migrations run at
startup. Use `/healthz` as the liveness check and `/readyz` as the readiness check. Block `/metrics`
from the public internet.

## Container challenges

With `OSCTF_RUNTIME=none`, challenges that need their own container cannot be started; a player who
tries gets a clear error. Standard challenges, attachments, teams, scoring, and the scoreboard all
work.

To run container challenges, use `OSCTF_RUNTIME=docker` with a Linux Docker daemon, either mounted
as in [the single-machine guide](install.md) or reached through `OSCTF_DOCKER_HOST`. Access to that
daemon is root-equivalent on its machine, so dedicate the machine to it and never expose the daemon
unauthenticated. If it is a different machine, set `OSCTF_PUBLIC_HOST` to that machine's address,
because players connect to challenge ports directly.

Before switching a deployment from `docker` to `none`, destroy its running instances. OSCTF cannot
remove them afterwards.

## Current limits

Run one copy of the server. Live scoreboard updates are sent only to players connected to the copy
that handled the solve, and background jobs have not been designed to run in several copies.
