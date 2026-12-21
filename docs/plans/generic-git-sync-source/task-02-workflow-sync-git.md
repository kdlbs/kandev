---
id: "02-workflow-sync-git"
specification_version: 1
title: "Workflow Sync git source"
status: done
wave: 2
depends_on: ["01-reposync-gitsync-core"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-001
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-003
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-004
acceptance_criteria:
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.1
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.2
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.3
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.4
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.6
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.4
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.3
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.4
system_design:
  - ../../specs/integrations/system-design/generic-git-sync-source.md
---

# Task 02: Workflow Sync git source

## Summary

Teach Workflow Sync the `git` provider: additive `repo_url` config and
column, write-only credential secret, wiring of the task-01 reader, and
failure classification with the existing suspension/resume semantics. Apply,
reconcile, blockers, and status paths are reused unchanged.

## In scope

- `internal/workflowsync`: `Config.RepoURL` + `SetConfigRequest.RepoURL`
  through `reposync.Target.Normalize`; idempotent `repo_url` column
  migration; fingerprint includes `repo_url`; `Provide` takes the
  `reposync.GitSourceProvider`; fetch dispatch through `reposync.Reader`.
- Credential lifecycle: `git_username`/`git_token` accepted on
  `POST /api/v1/workflow-sync/config`, stored in the encrypted secrets store
  (workspace scope, `workflowsync:<workspace_id>:git_credential`); empty pair
  removes it; `DELETE /config` deletes it; `GET /config` returns `repo_url`
  and `git_credential_configured` only.
- Failure mapping: auth/access failure suspends polling with an actionable
  reason (resume on save, Sync now, credential change); SSH unknown-host-key
  and key-denied failures classify as auth failures with host/key guidance
  (AC-004.3); missing repository/branch/directory suspends with a reason;
  network/TLS transient backoff; cache errors self-heal via task 01.
- The HTTPS credential is applied to HTTPS sources only and never to an SSH
  fetch (AC-004.4).
- `internal/backendapp`: wire the gitsync provider into
  `initWorkflowSyncServiceRequired` (always available; non-fatal convention
  unchanged).

## Out of scope

- Prompt Sync (task 03). UI (task 04). E2E (task 05). Any change to the
  github/gitlab paths' behavior.

## Acceptance

- A workspace with no GitHub/GitLab connection saves `provider=git` with a
  valid `repo_url`, runs **Sync now** against a fixture source, and creates
  synced workflows; invalid URLs (SSH, plain HTTP, userinfo, mixed
  coordinates) return 400.
- The token is write-only: never present in GET responses, logs, or stored
  errors; replacing or clearing it takes effect on the next fetch; removing
  the config releases synced workflows and deletes secret and cache.
- An auth failure suspends automatic polling with a reason; saving the
  config, Sync now, or a credential change resumes it; a failed fetch never
  partial-applies or discards previously synced workflows.
- An SSH fetch failing with an unknown host key or denied key suspends
  polling with a message naming the host and the missing key/agent; the
  configured HTTPS credential is never applied to the SSH fetch.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/workflowsync/models.go","apps/backend/internal/workflowsync/store.go","apps/backend/internal/workflowsync/handlers.go","apps/backend/internal/workflowsync/service.go","apps/backend/internal/backendapp/services.go","apps/backend/internal/secrets/service.go","apps/backend/internal/secrets/user_visible_store.go"],"scenarios":[{"id":"workflow-git-config-save","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.1"],"owner":"02-workflow-sync-git","setup":"workspace without GitHub/GitLab connections; fixture git repo with workflow export files","action":"POST /config provider=git repo_url=... (valid, then ssh/http/userinfo/mixed variants)","expected":"valid config persisted with repo_url; invalid variants 400 via ErrInvalidConfig; no provider connection required","check":"go test ./internal/workflowsync","surfaces":[]},{"id":"workflow-git-sync-run","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.2","AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.3"],"owner":"02-workflow-sync-git","setup":"saved git config; fixture repo","action":"force sync; then move the directory/branch upstream and sync again","expected":"first sync creates synced workflows; later sync reconciles updates/deletions; missing repo/branch/directory fails before apply with a message naming URL/branch/directory; warnings and blockers unchanged","check":"go test -race ./internal/workflowsync","surfaces":[]},{"id":"workflow-git-auth-suspend-resume","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.4","AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.3","AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.4"],"owner":"02-workflow-sync-git","setup":"git config whose fetch fails with an auth error (fake provider returning classified auth failure), plus an SSH-form config whose fetch fails with an unknown-host-key or key-denied error while an HTTPS credential is configured","action":"run poller ticks; then save config / change credential / Sync now; inspect the SSH failure message and whether the HTTPS credential was used","expected":"polling suspended with actionable reason and circuit state recorded; save, credential change, or Sync now resumes; SSH failure names the host and missing key/agent and never applies the HTTPS credential; transient failures back off instead","check":"go test -race ./internal/workflowsync","surfaces":[]},{"id":"workflow-git-credential-lifecycle","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1","AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.4"],"owner":"02-workflow-sync-git","setup":"saved git config with git_username/git_token","action":"GET /config; replace credential; clear credential; DELETE /config","expected":"GET returns repo_url + git_credential_configured only, never the token; replacement/clearing affects the next fetch; deletion releases synced workflows and removes secret + cache directory","check":"go test -race ./internal/workflowsync","surfaces":[]},{"id":"workflow-git-lifecycle-restart","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.4","AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.6"],"owner":"02-workflow-sync-git","setup":"persisted git config + populated cache; service restarted","action":"rebuild the service over the same store/data dir; tick the poller; also switch provider git->github and back","expected":"config, cache, and synced workflows survive restart and polling resumes; provider switch replaces the source and reconciles from scratch; existing github rows keep behavior","check":"go test -race ./internal/workflowsync","surfaces":[]}]}
```

## Lifecycle evidence

- Pause and resume (applicable): auth-failure suspension keeps the config
  durable and resumes on save/Sync now/credential change —
  `workflow-git-auth-suspend-resume`, AC-001.4.
- Restart and recovery (applicable): config + cache + synced workflows
  recover after service restart — `workflow-git-lifecycle-restart`,
  AC-001.4/001.6.
- Duplicate and stale delivery (applicable): the per-config mutex serializes
  config mutation against an in-flight fetch; a retired config cannot apply —
  covered by the existing service mutex tests extended with the git fetch
  path (`workflow-git-sync-run` + existing suite), AC-001.3.
- Ownership changes (applicable): provider switch replaces the source and
  cache is keyed by URL — `workflow-git-lifecycle-restart`, AC-001.6.
- Concurrent or merged work (applicable): Workflow Sync (workspace) and
  Prompt Sync (install-wide) may run concurrently; caches are per URL and
  services hold their own locks — cross-service concurrency is proven in
  task 05's integrated journey; here the per-config mutex is unchanged.
- Entry paths (applicable): save, Sync now, and the poller all fetch through
  the same `reposync.Reader` dispatch — asserted in
  `workflow-git-config-save`/`workflow-git-sync-run`, AC-001.2.

## Verification

```bash
cd apps/backend && go test -race -trimpath ./internal/workflowsync/... -count=1
bash scripts/lint-go-changed $(git status --porcelain -- apps/backend | sed -n 's/^...//p' | grep '\.go$')
```

The lint command runs from the repo root.

## Files likely touched

- `apps/backend/internal/workflowsync/models.go`, `store.go`, `handlers.go`,
  `service.go`, `provider.go` + new/existing tests
- `apps/backend/internal/backendapp/services.go`
- `apps/backend/internal/secrets/` (key/scope confirmation only)

## Dependencies

- `01-reposync-gitsync-core` (target normalization + reader dispatch).

## Risks

- Secrets store ID validation may reject the new key family; confirm
  `validateCreate`/scope rules early and adjust the key, not the store
  contract.
- The 1 MiB cap and too-large error must flow through the existing
  `IsFileTooLarge` warning path; a wrong mapping would turn a warning into a
  run failure.

## Parallelism

sequential

## Inputs

- Task 01 outputs; `internal/workflowsync` current service/store/handler
  patterns; `internal/gitlab` suspension semantics as the reference for
  auth-failure classification.

## Results

- Implemented the `git` provider in `internal/workflowsync`: `ProviderGit`,
  `Config.RepoURL` + `GitCredentialConfigured`, `SetConfigRequest.RepoURL` +
  write-only `GitUsername`/`GitToken`, fingerprint including `repo_url`,
  and normalization through `reposync.Target`. Added the idempotent
  `repo_url` column migration (`addRepoURLColumn`, swallows duplicate-column
  errors) plus select/scan/upsert plumbing.
- Credential lifecycle (`service_git.go`): `workflowsync:<workspace_id>:git_credential`
  registered in `secrets.IsWorkspaceIntegrationID` (3-part key, excluded from
  user-visible APIs); save stores the JSON `{username, token}` pair and fails
  the save on a store error; an empty pair, a provider switch, or a config
  delete removes it best-effort; `GET /config` reports
  `git_credential_configured` only. Config deletion also removes the fetch
  cache through the `GitCacheRemover` seam.
- Sync path: `NewService`/`Provide` take the `reposync.GitSourceProvider`;
  `reader()` dispatches git sources; git configs never bind or commit the
  GitHub host; `credentialFingerprintProvider` returns nil for git (the
  credential changes only through SetConfig, which resets the circuit);
  `backoff.go` passes `Source` so git suspension reasons name the URL,
  branch, and directory. `ErrGitSourceFileTooLarge` classifies transient
  (backoff, no suspension), matching the GitHub sentinel's behavior.
- Found and fixed during GREEN: `removeGitCredential` dereferenced the nil
  credential store on config delete (panic for minimal builds and the
  backend test wrapper); added a nil guard plus the regression test
  `TestDeleteConfigForWorkspace_GitWithoutCredentialStore`, verified to panic
  without the guard.
- Backendapp wiring: `initWorkflowSyncServiceRequired` takes the config and
  secret store and builds the shared `gitsync.Client` (cache root
  `<ResolvedDataDir>/git-sync`, MkdirAll first), a ctx-aware credential
  lookup (Reveal + JSON parse; missing/malformed reads as no credential),
  `SetGitCredentialStore(secretadapter.New(...))`, and
  `SetGitCacheRemover(client)`. `initWorkflowSyncService` keeps its signature
  (the wiring test stays valid) and passes nil seams; a nil cfg or secret
  store skips git wiring.
- Verification: `go test -race -trimpath` ok for `./internal/workflowsync/...`,
  `./internal/reposync/...`, `./internal/gitsync/...`, `./internal/secrets/...`,
  `./internal/promptsync/...`, and `./internal/backendapp/` (248s);
  `go run ./cmd/sqlguard ./internal` ok; `go test -race
  ./internal/persistence/storeconformance -count=1` ok with no manifest
  change (the v0.93.0 upgrade fixture gains `repo_url` through the idempotent
  migration); `bash scripts/lint-go-changed` over the 28 changed files:
  0 issues (one De Morgan finding in `reposync/failure.go` fixed during the
  run); `go build -trimpath ./...` ok.
- Real-repository verification (commit `b013a04e10`):
  `service_git_real_test.go` serves a local repository over smart HTTP with
  TLS and runs the real `gitsync.Client` and `workflowsync.Service` end to
  end; the opt-in `service_git_live_test.go` and
  `service_git_live_resync_test.go` (skipped without `KANDEV_GIT_SYNC_LIVE_*`
  env vars) sync a real private GitHub repository over HTTPS with a
  credential and prove a re-sync refreshes the cache instead of serving a
  stale clone. A disposable instance built from this branch configured the
  git source through the HTTP API (`provider=git`, write-only credential)
  and rendered the synced workflow in the settings UI. The status card's
  source label still shows the GitHub shape until the task-04 UI lands.
