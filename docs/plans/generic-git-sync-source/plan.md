---
created: 2026-12-21
status: draft
requirements:
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-001
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-002
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-003
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-004
system_design:
  - ../../specs/integrations/system-design/generic-git-sync-source.md
legacy_specs: []
---

# Implementation Plan: Generic Git Sync Source

## Overview

Workflow Sync and Prompt Sync learn a third source provider, `git`, so a
workspace or installation can sync from any HTTPS or SSH git repository
(Azure DevOps, Bitbucket, Gitea, self-hosted forges) without host-specific
code.
Order: 01 builds the shared source contract and the git reader; 02 and 03
wire the provider into Workflow Sync and Prompt Sync (backend, credentials,
failure behavior); 04 adds the settings UI; 05 proves the integrated
desktop and phone journeys. 02 and 03 both touch `backendapp` wiring and the
shared `reposync` contract, so they run sequentially even though their
feature packages are independent.

## Scope

### In scope

- `reposync`: `provider=git` target normalization (HTTPS + SSH forms),
  `repo_url`, read dispatch.
- New `internal/gitsync`: shallow sparse-fetch cache, listing/reads, HTTPS
  credential injection, SSH host-identity fetch (clean git environment),
  error scrubbing, self-healing, per-source locking.
- `workflowsync` and `promptsync`: `repo_url` config/columns, write-only
  credential secrets, failure classification and suspension, wiring.
- Settings UI: Git provider tab, clone URL field, optional credential
  fields, saved-config redaction, i18n in all shipped locales.
- Tests: unit/integration with local git fixtures; desktop and phone E2E.

### Out of scope

- Write-back (exporting workflows/prompts to a repository).
- Plain-HTTP and `git://` clone URLs; per-source SSH key storage (SSH uses
  the backend host's identities only).
- Per-host API integrations and plugin-mediated sync reads.
- Multiple sources per workspace/installation; recursive directories;
  webhooks.
- Changing existing github/gitlab behavior. Publication is deferred to the
  assigned PR step.

## Technical approach

The shared provider path gains one row; existing rows are untouched:

| Provider | Transport | Identity | Behavior | Evidence | Unsupported-shape fallback |
| --- | --- | --- | --- | --- | --- |
| `github` | REST via workspace connection | `repo_owner`/`repo_name` (+host) | unchanged | existing suites | — |
| `gitlab` | REST via workspace connection | `project_path` | unchanged | existing suites | — |
| `git` | git protocol, HTTPS or SSH clone | `repo_url` (+optional HTTPS credential; SSH uses host identity) | new: `gitsync` cache | new suites | anonymous read of a private repo fails with "add a credential" guidance; SSH without a host key fails with host/key guidance |

- `apps/backend/internal/reposync`: `ProviderGit`, `Target.RepoURL`/
  `Source.RepoURL`, `normalizeGit` (credential-free HTTPS and SSH forms;
  rejects plain HTTP, `git://`, password-bearing URLs), `GitSourceProvider`
  interface, `Reader` dispatch, `IsFileTooLarge`.
- `apps/backend/internal/gitsync` (new): cache under the data dir keyed by
  URL hash; `git clone --depth 1 --no-checkout` + cone sparse checkout of the
  configured directory; refresh via `fetch --depth 1` + hard reset;
  `--filter=blob:none` with fallback; 1 MiB file cap matching the provider
  readers; HTTPS credential helper fed from the child environment; SSH fetch
  uses the host identities with a `repoclone`-style clean environment
  (`GIT_SSH`/`GIT_SSH_COMMAND`/`SSH_ASKPASS`/`GIT_ASKPASS`/ambient
  `GIT_CONFIG*` stripped, `SSH_AUTH_SOCK` kept); git stderr scrubbed via
  `gitcheckout` scrubbing; `GIT_TERMINAL_PROMPT=0`.
- `apps/backend/internal/workflowsync` / `promptsync`: additive
  `repo_url` column (idempotent `ADD COLUMN`), request/handler fields
  (`git_username`, `git_token` write-only; `git_credential_configured` on
  read), secret keys `workflowsync:<workspace_id>:git_credential` (workspace
  scope) and `promptsync:git_credential` (global scope), auth-failure
  suspension reusing `authcircuit`, `ErrListingIncomplete` stays GitHub-only.
- `apps/backend/internal/backendapp`: wire the always-available gitsync
  provider into both services (non-fatal convention unchanged).
- Frontend: `WorkflowSyncProvider` type, `repo-sync-form.ts` (`repo_url`),
  `repo-sync-fields.tsx` (Git tab + `GitCredentialFields`),
  `workflow-sync-dialog.tsx`, `prompt-sync-dialog.tsx`/section,
  `use-workflow-sync`/`use-prompt-sync`/`prompt-sync-api`, i18n keys in
  `workflows.json` + `settings.json` across en, fr, ja, ko, pt-pt, zh-cn,
  zh-hk, zh-tw.

This is the simplest sufficient solution: one new provider value and one
small cache package reuse the existing target normalization, pollers,
circuits, apply paths, and settings components; no per-host code, no plugin
contract changes, no new routes.

## ASCII UI preview

Full previews: `UI-01` (desktop Workflow Sync dialog, Git selected) and
`UI-02` (phone). The Prompt Sync section composes the same fields inside its
existing settings section. Structural requirements: the provider row keeps
its segmented-tab composition with a third tab; the URL field replaces the
owner/repo or project-path field for git; credential fields appear only for
git and are optional; branch/directory/auto-sync/interval controls are
unchanged; a configured token redacts to a "credential configured" note.

```text
UI-01: Workflow Sync dialog — desktop, Git selected (fixed frame, scrolling body)
+--------------------------------------------------------------------------+
| Workflow Sync                                                        [x] |
| Automatically sync workflow definitions from a repository into this ...  |
|                                                                          |
| Sync from                                                                |
| +-------------+-------------+-------------+                              |
| |   GitHub    |   GitLab    |     Git     |   <- segmented tabs           |
| +-------------+-------------+-------------+                              |
|                                                                          |
| Repository URL                                                           |
| +----------------------------------------------------------------------+ |
| | https://dev.azure.com/contoso/platform/_git/workflows                | |
| +----------------------------------------------------------------------+ |
| Any git host over HTTPS or SSH. Paste the repository clone link.         |
|                                                                          |
| Username (optional)                 Token (optional)                     |
| +--------------------------+        +--------------------------+         |
| |                          |        | +---------------------  |         |
| +--------------------------+        +--------------------------+         |
| For private HTTPS repositories. SSH sources use the Kandev host keys.    |
|                                                                          |
| Branch                        Directory                                  |
| +--------------------+        +-----------------------------+            |
| | main               |        | .kandev/workflows            |            |
| +--------------------+        +-----------------------------+            |
|                                                                          |
| (o) Auto-sync            [ 300 ] seconds                                 |
|                                                                          |
|                                              +------------------------+  |
|                                              | Save                   |  |
|                                              +------------------------+  |
+--------------------------------------------------------------------------+

State after a save with a token: the Username/Token row is replaced by
"Username + token configured" (the token value is never returned or shown).

UI-02: same dialog — phone (Pixel-class viewport)
+----------------------------+
| Workflow Sync         [x]  |
| Sync from                  |
| [GitHub|GitLab|Git]        |  <- tabs shrink, remain one row
| Repository URL             |
| [https://dev.azure.com/...] | <- full-width input, 44px+ touch height
| Username (optional)        |
| [                        ] |
| Token (optional)           |
| [••••                  ]   |
| Branch        Directory    |
| [main]  [.kandev/workflows]|
| (o) Auto-sync  [300] s     |
|             [ Save ]       |  <- existing phone action placement
+----------------------------+
One scroll owner; no document horizontal overflow; credential inputs are
password-type and touch-sized per the existing control conventions.
```

Maps to AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.5, -002.3, -003.1.

## Tests

- `AC-...-001.1` (target validation): `internal/reposync/source_test.go`
  git cases; handler 400 cases in `internal/workflowsync/handlers_test.go`,
  `internal/promptsync/handlers_test.go`.
- `AC-...-001.2`, `AC-...-002.2` (fetch/apply): `internal/gitsync` fixture
  tests (local `git init` + `file://`); service tests extend
  `service_test.go`/`service_github_test.go` patterns with a fake
  `GitSourceProvider`.
- `AC-...-001.3`, `AC-...-002.4` (failures/suspension): store/service tests
  for auth suspend + resume, missing branch/directory, transient backoff.
- `AC-...-001.4`, `AC-...-002.4` (lifecycle): restart/resume, config-mutation
  vs in-flight sync, provider-switch cache isolation (see work orders).
- `AC-...-001.5`, `AC-...-002.3` (UI): component tests for
  `workflow-sync-dialog.test.tsx`, `prompt-sync-section.test.tsx`,
  `repo-sync-form` unit tests.
- `AC-...-003.1`–`003.4` (credential): secret lifecycle tests in both
  services; scrubbing test in `internal/gitsync`; write-only handler tests.
- `AC-...-004.1`–`004.4` (SSH): normalization cases for `ssh://` and
  scp-style URLs (password-bearing rejected); clean-environment construction
  assertions in `internal/gitsync`; SSH auth-failure classification in both
  services via injected fake errors.

## E2E tests

- `tests/workflow/workflow-sync-git.spec.ts` (chromium): Git tab, URL
  validation (HTTPS and SSH forms), save payload, sync-now, status —
  mirrors `workflow-sync-gitlab.spec.ts` interception patterns. AC-001.5.
- `tests/settings/prompt-sync.spec.ts` extension or
  `tests/settings/prompt-sync-git.spec.ts`: Git tab + credential fields +
  configured-state redaction. AC-002.3, AC-003.1.
- `tests/workflow/mobile-workflow-sync-git.spec.ts` and
  `tests/settings/mobile-prompt-sync.spec.ts` extension (mobile-chrome):
  phone composition, touch targets, no horizontal overflow. AC-001.5,
  AC-002.3.

## Work orders

- [x] [Task 01: reposync git target and gitsync reader](task-01-reposync-gitsync-core.md)
- [x] [Task 02: Workflow Sync git source](task-02-workflow-sync-git.md)
- [x] [Task 03: Prompt Sync git source](task-03-prompt-sync-git.md)
- [x] [Task 04: settings UI for the git source](task-04-settings-ui-git-source.md)
- [x] [Task 05: E2E git sync journeys](task-05-e2e-git-sync.md)

## Verification results

All five work orders done; each task file records its own results.
Package-level verification:

- Backend (tasks 01-03): `internal/reposync`, `internal/gitsync`,
  `internal/workflowsync`, and `internal/promptsync` suites green, including
  the credential-lifecycle and SSH-normalization cases; see each work order.
- Web (task 04): targeted vitest suites for the changed components
  (475 files / 3590 tests), oxlint `--deny-warnings`, typecheck,
  and the i18n guards clean; 9 new keys across 8 locales plus pseudo.
- E2E (task 05): desktop git journeys 3/3 (chromium), mobile journeys 6/6
  (mobile-chrome, Pixel-class), regression `workflow-sync-gitlab.spec.ts` +
  `prompt-sync.spec.ts` 11/11, `lint:e2e-sleeps` clean. Full vitest
  suite: 35931 passed, 4 skipped, 1 failed; the failure is pre-existing
  (git 2.53.0 wording change in `seed-repository-origin.test.ts`, fails
  identically without this diff).

## Risks

- git CLI behavior varies by version (shallow/sparse/partial-clone flags);
  fixture tests run against the host git, CI pins its own.
- Servers rejecting `--filter=blob:none` fall back to a full depth-1 blob
  download; a huge monorepo with a small sync directory is the worst case.
- Credential leakage through git stderr or process listings; scrubbing and
  environment-scoped helper injection are tested, but any new git flag must
  keep the token out of argv.
- `reposync.Target` is shared: order 01 must keep the existing
  workflowsync/promptsync suites green before services change.
- i18n completeness across 8 locales; the translation lint gates the PR.
- SSH depends on the backend host's environment (keys, agent, `known_hosts`);
  unknown host keys and missing keys fail with actionable guidance rather
  than prompting, and live SSH validation is manual.

## Decisions (confirmed by the user via the question panel)

1. Scope: both Workflow Sync and Prompt Sync.
2. Sync stays read-only (no write-back to repositories).
3. Transport: HTTPS and SSH clone URLs.
4. Prompt Sync keeps its credential workspace selector required for git
   sources (authorization anchor; its connection is not used for reads).
5. SSH authenticates with the backend host's SSH identities (keys + agent),
   never a per-source key.
