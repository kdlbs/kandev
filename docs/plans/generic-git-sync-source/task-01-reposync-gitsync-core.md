---
id: "01-reposync-gitsync-core"
specification_version: 1
title: "reposync git target and gitsync reader"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-001
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-003
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-004
acceptance_criteria:
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.1
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.2
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.3
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.1
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.2
system_design:
  - ../../specs/integrations/system-design/generic-git-sync-source.md
---

# Task 01: reposync git target and gitsync reader

## Summary

Extend the shared repository-source contract with `provider=git` and add the
`internal/gitsync` reader: a shallow, sparse, per-URL fetch cache that lists
and reads a configured directory over the git protocol (HTTPS or SSH), with
HTTPS credential injection, SSH host-identity fetch in a clean git
environment, and error scrubbing. Proven entirely against local git fixtures;
no service, store, HTTP, or UI changes here.

## In scope

- `internal/reposync`: `ProviderGit`, `Target.RepoURL`/`Source.RepoURL`,
  `normalizeGit` (credential-free HTTPS and SSH forms — `ssh://` and
  scp-style accepted; plain HTTP, `git://`, password-bearing URLs rejected;
  clears other providers' fields), `GitSourceProvider` interface,
  `Reader.List`/`Getter` dispatch, `IsFileTooLarge` extension, not-configured
  error for a nil provider.
- `internal/gitsync` (new package): cache directory under the data dir keyed
  by URL hash; initial shallow clone (`--depth 1 --no-checkout`) + cone
  sparse checkout; refresh via `fetch --depth 1` + hard reset;
  `--filter=blob:none` attempt with fallback; listing + file reads with the
  1 MiB cap; HTTPS credential helper fed from the child environment; SSH
  fetch keeps `SSH_AUTH_SOCK` + default `ssh` while stripping `GIT_SSH`,
  `GIT_SSH_COMMAND`, `SSH_ASKPASS`, `GIT_ASKPASS`, ambient `GIT_CONFIG*`
  (repoclone `cleanGitEnvironment` pattern); `GIT_TERMINAL_PROMPT=0`;
  gitcheckout-based stderr scrubbing; per-cache mutex; corrupted-cache
  re-clone; cache removal helper.
- Fixture tests using `git init`/`git commit` in `t.TempDir()` and `file://`
  clones (no network), plus a recording fake credential helper for the
  authenticated HTTPS path; SSH proven by normalization, clean-environment
  construction assertions, and injected fake auth errors (no live host).

## Out of scope

- workflowsync/promptsync config, stores, handlers, wiring (tasks 02/03).
- Secret storage for credentials (the reader receives the credential; who
  stores it is task 02/03).
- Any UI.

## Acceptance

- `reposync.Target.Normalize` accepts a valid credential-free HTTPS `repo_url`
  and SSH forms (`ssh://[user@]host[:port]/path`, `[user@]host:path`) for
  `provider=git`, and rejects plain HTTP, `git://`, password-bearing URLs,
  HTTPS userinfo, and mixed provider coordinates, wrapping the caller's
  invalid sentinel.
- `gitsync` lists and reads a fixture repository's configured directory at a
  branch, refreshes after an upstream commit, and fails classified errors for
  missing repository/branch/directory; a corrupted cache re-clones.
- An authenticated HTTPS fetch passes username/token to git through the
  helper environment only; token material never appears in URLs, argv,
  returned errors, or logs (scrubbed).
- An SSH fetch builds a clean git environment (`GIT_SSH`, `GIT_SSH_COMMAND`,
  `SSH_ASKPASS`, `GIT_ASKPASS`, ambient `GIT_CONFIG*` stripped;
  `SSH_AUTH_SOCK` kept; `GIT_TERMINAL_PROMPT=0`); no SSH key is read,
  stored, or required by this package.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/reposync/source.go","apps/backend/internal/reposync/source_test.go","apps/backend/internal/reposync/reader.go","apps/backend/internal/gitsync/client.go","apps/backend/internal/gitsync/client_test.go"],"scenarios":[{"id":"git-target-validation","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.1"],"owner":"01-reposync-gitsync-core","setup":"none","action":"Normalize git targets: valid HTTPS URL; valid ssh:// and scp-style URLs; http://, git://, password-bearing HTTPS/SSH URLs, github/gitlab coordinate mix","expected":"HTTPS and SSH forms accepted and normalized; plain HTTP, git://, password-bearing, and mixed-coordinate inputs wrapped in the caller sentinel; other providers' fields cleared","check":"go test ./internal/reposync","surfaces":[]},{"id":"git-ssh-clean-environment","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.1","AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.2"],"owner":"01-reposync-gitsync-core","setup":"SSH-form repo_url; ambient GIT_SSH/GIT_SSH_COMMAND/SSH_ASKPASS/GIT_ASKPASS/GIT_CONFIG* and SSH_AUTH_SOCK set in the parent env","action":"build the git child environment for an SSH fetch and inspect the constructed env slice","expected":"GIT_SSH, GIT_SSH_COMMAND, SSH_ASKPASS, GIT_ASKPASS, and ambient GIT_CONFIG* stripped; SSH_AUTH_SOCK kept; GIT_TERMINAL_PROMPT=0 set; no key material read or stored by the package","check":"go test ./internal/gitsync","surfaces":[]},{"id":"git-source-fetch","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.2"],"owner":"01-reposync-gitsync-core","setup":"local fixture repo (git init + commits) cloned over file://, anonymous","action":"ListGitSource + GetGitSourceFile, then upstream commit + refresh","expected":"listing and file contents match the fixture; refresh sees the new commit; missing repo/branch/directory return classified errors; corrupted cache re-clones","check":"go test -race ./internal/gitsync","surfaces":[]},{"id":"git-credential-injection","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.2","AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.3"],"owner":"01-reposync-gitsync-core","setup":"fixture repo behind a fake credential helper that records what git sends","action":"fetch with a configured username/token; fetch with a server that emits the token in stderr","expected":"helper receives the credential from the environment; token absent from URLs, argv, returned errors, and logs; no interactive prompt possible","check":"go test -race ./internal/gitsync","surfaces":[]},{"id":"gitsync-concurrent-fetch","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.2"],"owner":"01-reposync-gitsync-core","setup":"one cache directory, N concurrent List/Get calls","action":"run concurrent reads under -race","expected":"per-cache mutex serializes clone/fetch; single clone; no race or partial cache","check":"go test -race ./internal/gitsync","surfaces":[]}]}
```

## Lifecycle evidence

- Concurrent work (applicable): per-cache mutex serializes clone/fetch/read —
  owned scenario `gitsync-concurrent-fetch`, AC-003.2, `go test -race`.
- Pause/resume, restart/recovery, duplicate/stale delivery, ownership
  changes, entry paths: excluded — this order adds no scheduling,
  persistence, or delivery path; those invariants live in the sync services
  (tasks 02/03) and are recorded there.

## Verification

```bash
cd apps/backend && go test -race -trimpath ./internal/reposync/... ./internal/gitsync/... ./internal/workflowsync/... ./internal/promptsync/... -count=1
bash scripts/lint-go-changed $(git status --porcelain -- apps/backend | sed -n 's/^...//p' | grep '\.go$')
```

The last command runs from the repo root and lints every changed or new Go
package in this order.

## Files likely touched

- `apps/backend/internal/reposync/source.go`, `source_test.go`, `reader.go`,
  `reader_test.go`, `doc.go`
- `apps/backend/internal/gitsync/` (new: client/cache + tests)

## Dependencies

None.

## Risks

- git CLI flag behavior varies by version; fixture tests must assert behavior
  (listing/contents), not flag echoes.
- `--filter=blob:none` rejection handling must be tested with a server that
  rejects it (fake remote or `git -c` simulation); fallback path proven.
- SSH clean-environment assertions must not depend on a live sshd; live SSH
  authentication is optional manual validation owned by the plan, not this
  order.

## Parallelism

sequential

## Inputs

- Requirement and system-design sections above.
- `internal/reposync` current contract; `internal/gitcheckout/credential_scrub.go`;
  `internal/gitlab/pat_client_repo_contents.go` (1 MiB cap reference).

## Results

- Implemented the `reposync` git target (`ProviderGit`, `Target.RepoURL`,
  `normalizeGit`, `validateGitSourceURL` split per URL scheme to keep
  cyclomatic complexity under the limit) and the five new failure sentinels
  in `reposync/failure.go`.
- Implemented `internal/gitsync`: per-URL shallow/sparse fetch cache with a
  per-cache mutex registry, clone-with-filter and fallback, fetch + hard
  reset refresh, cone sparse rules, shallow directory listing, and
  per-file reads with self-heal and the shared 1 MiB cap. HTTPS
  authentication runs through a credential helper injected via
  `GIT_CONFIG_COUNT`/`KEY_0`/`VALUE_0` reading the child environment; SSH
  sources never consult the lookup and run in a clean git environment.
- All git commands route through `subproc.NewGitCommand` +
  `RunGitCombinedOutputClass` (GitBackground). Failures are classified onto
  the reposync sentinels and scrubbed (token, URL userinfo, credential
  assignments) before leaving the package; diagnostics are capped at 4096
  bytes.
- The partial-clone filter fallback is exercised through the fake exec seam:
  git 2.53 accepts `--filter=blob:none` over `file://` with only a warning,
  so a rejecting server cannot be simulated with a local fixture. The clone,
  sparse-checkout, reset, and ls-tree behaviors were probe-verified against
  the real git binary before the tests were written.
- Verification: `go test -race -trimpath ./internal/reposync/...
  ./internal/gitsync/... ./internal/workflowsync/... ./internal/promptsync/...
  -count=1` all ok; `bash scripts/lint-go-changed` over the changed files
  reports 0 issues (two findings fixed during the run: `validateGitSourceURL`
  complexity and an `ensureCache` nested block).
