---
id: "03-prompt-sync-git"
specification_version: 1
title: "Prompt Sync git source"
status: done
wave: 2
depends_on: ["01-reposync-gitsync-core"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-002
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-003
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-004
acceptance_criteria:
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.1
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.2
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.4
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.2
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.4
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.3
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.4
system_design:
  - ../../specs/integrations/system-design/generic-git-sync-source.md
---

# Task 03: Prompt Sync git source

## Summary

Teach Prompt Sync the `git` provider: additive `repo_url` config and column,
write-only credential secret (global scope), wiring of the task-01 reader,
and failure classification with the existing suspension/resume semantics.
Reconciliation, conflicts, overrides, read-only ownership, and reference
warnings are reused unchanged; `ErrListingIncomplete` stays GitHub-only.

## In scope

- `internal/promptsync`: `Config.RepoURL` + `SetConfigRequest.RepoURL`
  through `reposync.Target.Normalize`; idempotent `repo_url` column on
  `prompt_sync_config`; fingerprint includes `repo_url`; `Provide` takes the
  `reposync.GitSourceProvider`.
- Credential lifecycle: `git_username`/`git_token` accepted on
  `POST /api/v1/prompt-sync/config`, stored in the encrypted secrets store
  (global scope, `promptsync:git_credential`); empty pair removes it;
  `DELETE /config` deletes it; `GET /config` returns `repo_url` and
  `git_credential_configured` only.
- The credential workspace stays required and authorized (`ErrCredentialWorkspaceMissing`
  semantics unchanged) but its provider connection is never consulted for
  `git` reads.
- Failure mapping: auth/access failure suspends polling with an actionable
  reason (resume on save, Sync now, credential change); SSH unknown-host-key
  and key-denied failures classify as auth failures with host/key guidance
  (AC-004.3); missing repository/branch/directory suspends with a reason;
  network/TLS transient backoff. The HTTPS credential is never applied to an
  SSH fetch (AC-004.4). GitHub quota handling is untouched (git sources have
  no quota semantics).
- `internal/backendapp`: wire the gitsync provider into the prompt sync
  service wiring (non-fatal convention unchanged).

## Out of scope

- Workflow Sync (task 02). UI (task 04). E2E (task 05). Any change to the
  github/gitlab paths' behavior or the GitHub contents-API truncation
  contract.

## Acceptance

- An installation with no GitHub/GitLab connection saves `provider=git` with
  a valid `repo_url` and a credential workspace, runs **Sync now** against a
  fixture source, and reconciles prompts; invalid URLs return 400; the
  workspace's provider connection is not called during a git fetch.
- The token is write-only: never present in GET responses, logs, or stored
  errors; replacing or clearing it takes effect on the next fetch; removing
  the config deletes the secret.
- A directory listing from a git source is never `ErrListingIncomplete`; the
  truncated-listing failure remains reachable only through the GitHub path.
- An auth failure suspends polling with a reason; save, Sync now, or a
  credential change resumes it; a failed sync never discards previously
  synced prompts or applies partial results.
- An SSH fetch failing with an unknown host key or denied key suspends
  polling with a message naming the host and the missing key/agent; the
  configured HTTPS credential is never applied to the SSH fetch.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/promptsync/models.go","apps/backend/internal/promptsync/store.go","apps/backend/internal/promptsync/service.go","apps/backend/internal/promptsync/handlers.go","apps/backend/internal/backendapp/services.go","apps/backend/internal/secrets/service.go","apps/backend/internal/secrets/user_visible_store.go"],"scenarios":[{"id":"prompt-git-config-save","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.1"],"owner":"03-prompt-sync-git","setup":"installation with a credential workspace but no GitHub/GitLab connections; fixture git repo with prompt .md files","action":"POST /config provider=git repo_url=... (valid, then ssh/http/userinfo variants); assert the provider connection is not called","expected":"valid config persisted with repo_url and workspace_id required; invalid variants 400 via ErrInvalidConfig; no provider REST call during save or fetch","check":"go test ./internal/promptsync","surfaces":[]},{"id":"prompt-git-sync-run","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.2","AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.2"],"owner":"03-prompt-sync-git","setup":"saved git config; fixture repo with .kandev/prompts directory; one anonymous and one credential-configured variant","action":"force sync anonymous and with a configured credential; add/update/delete prompt files upstream and sync again; a file over 1 MiB appears; one run against a host requiring auth with no credential configured","expected":"authenticated fetch uses the stored credential, anonymous fetch stays anonymous; auth-required host without a credential fails directing the user to add one; prompts reconcile (create/update/delete) with conflicts/overrides/read-only ownership unchanged; oversized file yields the existing too-large warning, not a run failure; listing never ErrListingIncomplete; missing directory fails before reconcile with a message naming URL/branch/directory","check":"go test -race ./internal/promptsync","surfaces":[]},{"id":"prompt-git-auth-suspend-resume","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.4","AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.3","AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.4"],"owner":"03-prompt-sync-git","setup":"git config whose fetch fails with a classified auth error (fake provider), plus an SSH-form config failing with an unknown-host-key or key-denied error while an HTTPS credential is configured","action":"run poller ticks; then save config / change credential / Sync now; inspect the SSH failure message and whether the HTTPS credential was used","expected":"polling suspended with actionable reason; save, credential change, or Sync now resumes; SSH failure names the host and missing key/agent and never applies the HTTPS credential; transient failures back off instead","check":"go test -race ./internal/promptsync","surfaces":[]},{"id":"prompt-git-credential-lifecycle","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1","AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.4"],"owner":"03-prompt-sync-git","setup":"saved git config with git_username/git_token","action":"GET /config; replace credential; clear credential; DELETE /config","expected":"GET returns repo_url + git_credential_configured only, never the token; replacement/clearing affects the next fetch; deletion releases synced prompts and removes the secret","check":"go test -race ./internal/promptsync","surfaces":[]},{"id":"prompt-git-lifecycle-restart","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.4"],"owner":"03-prompt-sync-git","setup":"persisted git config + populated cache; service restarted","action":"rebuild the prompt sync service over the same store/data dir; tick the poller; also switch provider git->github and back","expected":"config, cache, and synced prompts survive restart and polling resumes; provider switch replaces the source and reconciles from scratch; existing github rows keep behavior","check":"go test -race ./internal/promptsync","surfaces":[]}]}
```

## Lifecycle evidence

- Pause and resume (applicable): auth-failure suspension keeps the config
  durable and resumes on save/Sync now/credential change —
  `prompt-git-auth-suspend-resume`, AC-002.4.
- Restart and recovery (applicable): config + cache + synced prompts recover
  after service restart — `prompt-git-lifecycle-restart`, AC-002.4.
- Duplicate and stale delivery (applicable): config mutation is serialized
  against in-flight syncs by the existing service mutex; a replaced config
  cannot apply — covered by extending the existing service mutex tests with
  the git fetch path, AC-002.4.
- Ownership changes (applicable): provider switch replaces the source;
  caches are per URL — `prompt-git-lifecycle-restart`.
- Concurrent or merged work (applicable): Prompt Sync is install-wide while
  Workflow Sync is per workspace; both may fetch concurrently through
  per-URL caches — cross-service concurrency is proven in task 05's
  integrated journey.
- Entry paths (applicable): save, Sync now, and the poller fetch through the
  same `reposync.Reader` dispatch — asserted in
  `prompt-git-config-save`/`prompt-git-sync-run`, AC-002.2.

## Verification

```bash
cd apps/backend && go test -race -trimpath ./internal/promptsync/... -count=1
bash scripts/lint-go-changed $(git status --porcelain -- apps/backend | sed -n 's/^...//p' | grep '\.go$')
```

The lint command runs from the repo root.

## Files likely touched

- `apps/backend/internal/promptsync/models.go`, `store.go`, `service.go`,
  `handlers.go`, `provider.go` + new/existing tests
- `apps/backend/internal/backendapp/services.go`
- `apps/backend/internal/secrets/` (key/scope confirmation only)

## Dependencies

- `01-reposync-gitsync-core` (target normalization + reader dispatch).

## Risks

- The global-scope secret key may need a secrets-store allowance; confirm
  `validateCreate`/scope rules early and adjust the key, not the store
  contract.
- Prompt Sync has extra reconcile semantics (conflicts, overrides,
  read-only ownership); the git path must not bypass them — the fake
  provider scenarios assert reconcile outcomes, not just fetch success.

## Parallelism

sequential (shares `backendapp` wiring and the `reposync` contract with
task 02; run after 02 or rebase carefully)

## Inputs

- Task 01 outputs; task 02's secrets/wiring patterns;
  `internal/promptsync` current service/store/handler patterns;
  `internal/gitlab` suspension semantics as the reference.

## Results

- Implemented the `git` provider in `internal/promptsync`:
  `Config.RepoURL` + `GitCredentialConfigured` (computed on read, never
  stored), `SetConfigRequest.RepoURL` + write-only `GitUsername`/`GitToken`,
  and `Normalize` routing `RepoURL` through `reposync.Target` (reusing the
  task-01 validation: URL scheme rules, mixed-coordinate rejection,
  provider-switch clears `repo_url`). Added the idempotent `repo_url` column
  migration (`addRepoURLColumn`, duplicate-column tolerant) plus
  select/scan/upsert plumbing.
- Credential lifecycle (`service_git.go`): the JSON `{username, token}` pair
  is stored at `promptsync:<workspace_id>:git_credential` and registered in
  `secrets.IsWorkspaceIntegrationID` (service-owned, excluded from
  user-visible APIs); a credential-store failure fails the save with the
  configuration kept; an empty pair, a provider switch, or a config delete
  removes it best-effort; moving the install-wide config to another
  workspace deletes the previous workspace's orphan credential after the
  upsert. `GET /config` reports `repo_url` + `git_credential_configured`
  only. Config deletion removes the row first, then the secret and fetch
  cache best-effort through the `GitCacheRemover` seam.
- Deviation (key shape): the design listed the 2-part key
  `promptsync:git_credential`, but the `IsWorkspaceIntegrationID` guard
  requires ≥3 parts with a non-empty workspace segment, so a 2-part key
  would be user-visible and creatable through the secrets API (token leak).
  Per the work order risk note ("adjust the key, not the store contract")
  the implementation uses the 3-part workspace-scoped key. The credential
  workspace stays required and authorized (`ErrCredentialWorkspaceMissing`
  semantics unchanged) and its provider connection is never consulted for
  git reads.
- Deviation (client sharing): instead of building a second gitsync client,
  `newGitSyncClient` moved from `initWorkflowSyncServiceRequired` into
  `initThirdPartyProviders` so one `gitsync.Client` (one URL-keyed fetch
  cache under `<ResolvedDataDir>/git-sync`) serves both features. The shared
  credential lookup discriminates by `reposync.Source.CredentialIntegration`
  (`workflowsync`/`promptsync` constants set by each feature's `source()`;
  unset keeps the workflowsync default) via the `gitCredentialSecretID(src)`
  helper. Rejected alternative: trying both key namespaces in the lookup —
  the credential helper is not host-aware, so a promptsync fetch could
  reveal a workflowsync secret (cross-feature token leak).
- Sync path: `NewService`/`Provide` take the `reposync.GitSourceProvider`;
  `fetchWith` dispatches git sources; `fetchRun` and `Check` never bind the
  workspace GitHub host for git; `fingerprintProvider` returns no
  fingerprint for git (its credential changes only through saves, which
  reset the circuit); `completeListing` is GitHub-only so git listings are
  never `ErrListingIncomplete`; `failureDirective` passes `Source:
  cfg.source()` so git auth/SSH failures carry host/key guidance. The HTTPS
  credential is never applied to an SSH fetch (gitsync consults the lookup
  only for http(s) URLs).
- Deviation (fingerprint): the work order's "fingerprint includes
  `repo_url`" applies to Workflow Sync, which already does it (task-02);
  promptsync has no config-fingerprint mechanism to extend, and git sources
  intentionally produce no credential fingerprint.
- Tests: new `promptsync` git suites (models/store/service/handlers), a
  secrets classifier case, a workflowsync `CredentialIntegration`
  assertion, and a backendapp namespace-discriminator test. They cover all
  five work order scenarios: config save + normalization + provider-
  connection isolation; sync runs (anonymous vs credential-configured,
  reconcile, oversized-file warning, never-incomplete listing, missing
  coordinate message); auth suspend/resume via save, Sync now, and poller
  ticks + SSH host naming; credential lifecycle (GET surface, replace,
  clear, delete); restart rebuild + provider switch.
- Verification: `go test -race -trimpath ./internal/promptsync/...
  -count=1` ok; full `./internal/backendapp/` suite ok; `-race` ok for
  workflowsync/reposync/gitsync/secrets; sqlguard and storeconformance ok;
  `scripts/lint-go-changed` 0 issues; `gofmt` clean; `go build ./...` ok.
