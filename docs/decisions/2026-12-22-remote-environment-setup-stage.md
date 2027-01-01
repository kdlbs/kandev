# ADR-2026-12-22-remote-environment-setup-stage: Separate environment setup from executor bootstrap

**Status:** accepted
**Date:** 2026-12-22
**Area:** backend
**Amended by:** [Start the agent when an environment script fails](2026-12-30-continue-after-environment-script-failure.md) (proposed)

## Context

An agent will produce setup scripts for remote executor profiles. The obvious
target is the profile's `prepare_script`. That script also carries executor
bootstrap: cloning, Git identity, branch checkout and agentctl start. Each
executor runs it at a different point. Sprites controller recovery depends on it
matching the default, plugin profiles reject it, and it runs before secondary
repositories exist. Repository setup scripts are not a substitute because local
worktrees also run them.

An agent-written script runs with profile credentials in every later task, so
the authority to save it needs a clear owner.

## Decision

Keep environment setup as its own versioned record for an executor profile, with
one shared script and one script per repository.

The lifecycle manager runs it once for a new environment, through agentctl, after
all repositories are materialized and before the agent starts. Executors do not
implement their own version. `prepare_script` remains executor bootstrap.

An agent can only propose. A dedicated MCP capability on the ordinary task
surface grants the proposal tool. The backend derives the capability and the
target profile from a persisted setup run. Only an authorized user can approve,
approval binds to a content digest, and a clean environment must pass before the
record becomes active.

## Consequences

- One implementation covers Sprites, SSH, Docker, Kubernetes and plugin
  executors, with every repository present.
- Executor bootstrap defaults can keep changing without merging agent edits.
- Setup shares the existing preparation time limit. Slow setups need a higher
  configured limit until snapshots exist.
- Later snapshot or image support caches the result of this record. It does not
  become a second source of truth.
- Profiles have two script areas. The UI must explain the difference.

## Alternatives Considered

- **Write to `prepare_script`.** Rejected because it mixes bootstrap with user
  tooling, breaks default-script upgrades and Sprites recovery, and excludes
  plugin profiles.
- **Write to repository setup scripts.** Rejected because they also run on local
  worktrees and cannot hold shared toolchains.
- **A new MCP surface for setup tasks.** Rejected because the agent needs the
  ordinary task tools plus one more. A capability expresses that directly.
- **Give the agent the profile configuration tools.** Rejected because they can
  change credentials and policy, and they save without review.
- **Snapshot the setup agent's sandbox.** Rejected because it contains uploaded
  credentials and unreviewed state, and most executors cannot do it.
