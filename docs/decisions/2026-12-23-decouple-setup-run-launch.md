# ADR-2026-12-23-decouple-setup-run-launch: Decouple setup task launch from the HTTP response

**Status:** accepted
**Date:** 2026-12-23
**Area:** backend

## Context

Starting an agent-assisted setup can provision a remote environment for several
minutes. The setup run is already persisted before `LaunchSession`, but the HTTP
request waits for that call. The default server write timeout is 30 seconds, and
proxies can close the request independently of Kandev's server timeout. The
user can then see a failed request while a persisted run still blocks retry.

## Decision

Persist a setup run in `starting` state and return HTTP 201 once the run row
exists. A worker owned by the environment-setup service launches the task and
updates the persisted run to `active` or `failed`; clients follow its updates.
The service cancels and joins its launch workers during graceful shutdown.
Startup settles a run with no recorded session as failed and cleans its exact
task before accepting new setup work.

## Consequences

- HTTP and proxy timeouts no longer control remote setup launch lifetime.
- Starting, active, failed, finished and cancelled runs are distinct persisted
  states, and launch errors survive reload.
- Proposal authorization is available to a session in the exact ephemeral setup
  task while the run is starting and does not yet have a recorded session ID.
  After the ID is recorded, the exact session match is required; cancellation
  and launch failure remove proposal authority.
- Service shutdown and startup recovery must settle every launch owner before
  new setup work is admitted.
- This remains a process-owned worker, not a durable job queue. A process crash
  leaves a run for startup reconciliation rather than an implicit relaunch.

## Alternatives Considered

- **Extend the HTTP write timeout:** rejected because reverse proxies and clients
  can still end the request before remote provisioning finishes.
- **Add a durable job queue:** rejected because the setup run already owns the
  lifecycle record and startup recovery can settle interrupted launches without
  adding a second queue or delivery state.
