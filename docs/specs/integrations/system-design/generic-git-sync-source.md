---
status: draft
system: integrations
requirements:
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-001
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-002
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-003
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-004
created: 2026-12-21
owners:
  - kandev
---

# Generic Git Sync Source System Design

## Purpose and boundaries

Workflow Sync and Prompt Sync already share one repository-source contract:
`internal/reposync` normalizes a `Target`, and `reposync.Reader` dispatches
directory listings and file reads to `GitHubClientProvider` or
`GitLabClientProvider`, each backed by a workspace provider connection
(`internal/github`, `internal/gitlab`). This design adds a third provider,
`git`, whose reads bypass provider connections and REST APIs entirely: a new
`internal/gitsync` package fetches the source with the `git` CLI into a local
cache and reads the configured directory from the checked-out tree.

Boundaries this design respects:

- No host-specific code. Azure DevOps, Bitbucket, Gitea, and self-hosted
  forges are covered because they speak git over HTTPS or SSH. Azure DevOps
  stays a plugin (`kandev-plugin-azure-devops`); this design adds no Azure
  code to the host and does not change the plugin contract.
- Provider connections are not consulted for `git` sources. The Prompt Sync
  credential workspace keeps its authorization role only.
- Existing `github`/`gitlab` paths, pollers, circuit breakers, apply logic,
  and API shapes are unchanged apart from additive fields.
- The generic clone machinery in `internal/repoclone` and the credential
  broker in `internal/gitcredentials` serve task repository clones with
  repository identities; sync sources are arbitrary URLs, not registered
  repositories, so `gitsync` is a separate small cache manager rather than a
  `repoclone` reuse. Error scrubbing reuses `internal/gitcheckout`'s
  credential scrubbing, and the SSH clean-environment pattern follows
  `repoclone`'s `cleanGitEnvironment`.
- SSH authentication follows the existing task-clone model: the backend
  host's own SSH identities (keys under the backend user's SSH directory and
  ssh-agent). No per-source SSH key is stored, uploaded, or requested.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-INTEGRATIONS-GIT-SYNC-SOURCE-001` | [Components](#components-and-responsibilities), [Data and contracts](#data-and-contracts), [Control flow](#control-flow) |
| `REQ-INTEGRATIONS-GIT-SYNC-SOURCE-002` | [Components](#components-and-responsibilities), [Data and contracts](#data-and-contracts) |
| `REQ-INTEGRATIONS-GIT-SYNC-SOURCE-003` | [Credentials and security](#credentials-and-security), [Failure and recovery](#failure-and-recovery) |
| `REQ-INTEGRATIONS-GIT-SYNC-SOURCE-004` | [Credentials and security](#credentials-and-security), [Failure and recovery](#failure-and-recovery) |

## Components and responsibilities

### `internal/reposync` — source contract

- Add `ProviderGit = "git"` and `Target.RepoURL` / `Source.RepoURL`.
- `Target.Normalize` gains a `normalizeGit` branch: `repo_url` required;
  must parse as a credential-free HTTPS URL (`https://host/path`) or an SSH
  URL (`ssh://[user@]host[:port]/path` or scp-style `[user@]host:path`);
  `git://`, plain `http://`, and URLs carrying a password (HTTPS userinfo
  password or `ssh://user:password@`) are rejected with the caller's
  invalid-config sentinel; GitHub/GitLab coordinate fields are cleared, as
  provider switching does today.
- Add the read interface and dispatch:

```go
// GitSourceProvider exposes git-protocol reads of one sync source.
type GitSourceProvider interface {
    ListGitSource(ctx context.Context, src Source) ([]Entry, error)
    GetGitSourceFile(ctx context.Context, src Source, path string) ([]byte, error)
}
```

`Reader.List` and `Reader.Getter` dispatch on `src.Provider == ProviderGit`.
`IsFileTooLarge` also recognizes the gitsync size error.

### `internal/gitsync` — git source reader (new)

Owns the per-source fetch cache and git process invocation:

- **Cache layout.** One cache directory per source URL under the backend data
  directory (`config.ResolvedDataDir()`), keyed by a hash of the normalized
  `repo_url` (branch changes reuse the cache; URL changes get a new cache).
- **Fetch.** First use: shallow clone (`--depth 1`, `--no-checkout`) with a
  cone-mode sparse checkout limited to the configured directory. Refresh:
  `git fetch --depth 1 origin <branch>` plus a hard reset to the fetched
  commit. Partial-clone `--filter=blob:none` is attempted and dropped on
  servers that reject it. No command ever fetches full history.
- **Reads.** `ListGitSource` returns the immediate children of the checked
  out directory as `reposync.Entry` (a directory listing from the filesystem
  is complete; no truncation class exists). `GetGitSourceFile` reads the file
  from the checkout and enforces the same 1 MiB per-file limit as the provider
  readers, surfacing the shared too-large error. Symlink entries are treated
  as files.
- **Concurrency.** A per-cache-directory mutex serializes clone/fetch/read;
  the sync services' existing per-config mutexes still serialize config
  mutation against in-flight syncs. Prompt Sync (install-wide) and Workflow
  Sync (per workspace) may run concurrently; different sources never share a
  cache directory.
- **Self-healing.** A corrupted or missing cache is detected and re-cloned;
  a failed fetch never deletes a usable cache. Config removal deletes the
  cache directory best-effort.
- **SSH sources.** An `ssh://` or scp-style URL clones/fetches with the same
  shallow sparse mechanics. Authentication uses the backend host's SSH
  identities: the git child keeps `SSH_AUTH_SOCK` and the default `ssh`
  binary (so `~/.ssh` keys and the agent work), while `GIT_SSH`,
  `GIT_SSH_COMMAND`, `SSH_ASKPASS`, `GIT_ASKPASS`, and ambient `GIT_CONFIG*`
  are stripped and `GIT_TERMINAL_PROMPT=0` is set, mirroring `repoclone`'s
  `cleanGitEnvironment`. No credential helper is supplied for SSH sources;
  the HTTPS credential is never applied to an SSH fetch. Host key trust
  follows the host's `known_hosts`; an unknown host key fails the run
  (classified as an auth failure) rather than prompting.
- **Errors.** git stderr is scrubbed of credential material (reuse
  `gitcheckout` scrubbing) before it is returned or logged. Auth failures are
  classified so the services can suspend polling (see failure table).

### `internal/workflowsync` and `internal/promptsync` — config and status

- `Config`/`SetConfigRequest` gain `RepoURL`; `Normalize` routes through
  `reposync.Target.Normalize`, so validation is shared. The config fingerprint
  includes `RepoURL`.
- Stores gain an idempotent `repo_url TEXT NOT NULL DEFAULT ''` column
  (existing `ADD COLUMN` migration pattern). `provider` stays a free text
  column; `git` needs no constraint change.
- `Reader` wiring: both services' `Provide` functions take a
  `reposync.GitSourceProvider` (always wired in production; fakes in tests).
- Failure mapping onto the existing `authcircuit` classes: definite auth or
  access failure (401/403, credential required) suspends polling with an
  actionable reason and resumes on save, **Sync now**, or credential change,
  exactly like the GitLab path. Missing repository/branch/directory suspends
  with a reason. Network/TLS failures are transient (existing backoff). No
  provider-admission or quota semantics exist for git sources; the GitHub
  quota path stays GitHub-only.
- Prompt Sync specifics: the credential workspace remains required and
  authorized (existing ACs), but `git` reads never call its connection.
  `ErrListingIncomplete` stays GitHub-only.

### Credentials

- Workflow Sync credential: encrypted secret, workspace scope, owned key
  `workflowsync:<workspace_id>:git_credential` (username + token pair stored
  as the secret value). Prompt Sync credential: global scope,
  `promptsync:git_credential`. Keys follow the existing secrets store
  contracts; the work order confirms store validation accepts them.
- Write-only: `POST /config` accepts `git_username` + `git_token`; `GET
  /config` returns `repo_url` and `git_credential_configured` only. An empty
  pair on save removes the credential. Config removal deletes the secret.
- `gitsync` receives the credential per fetch and injects it into the git
  child process through a credential helper that reads it from the child's
  environment; the token never appears in a URL, argv, log, or error. The
  credential applies to HTTPS sources only; SSH sources authenticate with the
  host SSH identity and store no key material.

### HTTP

No new routes. Additive payload fields on the existing endpoints:

- `POST /api/v1/workflow-sync/config` and `POST /api/v1/prompt-sync/config`:
  `provider: "git"`, `repo_url`, optional `git_username`, `git_token`.
- `GET` responses: `repo_url`, `git_credential_configured` (bool).
- Validation failures map to 400 through the existing `ErrInvalidConfig`
  sentinels; authorization is unchanged.

### Frontend

- `lib/types/workflow-sync.ts`: `WorkflowSyncProvider` gains `"git"`.
- `lib/settings/repo-sync-form.ts`: form state and payloads gain `repo_url`;
  `displayUrl` returns `repo_url` for git; git URL validity accepts
  credential-free HTTPS and SSH forms (`ssh://`, scp-style) and rejects
  plain HTTP, `git://`, and password-bearing URLs (no owner/repo parsing).
- `components/settings/repo-sync-fields.tsx`: `SYNC_PROVIDERS` gains `"git"`;
  `RepoUrlField` renders a clone-URL input for git (placeholder
  `https://dev.azure.com/{organization}/{project}/_git/{repository}`, helper
  copy noting SSH clone links are also accepted); a new
  `GitCredentialFields` (username + password-type token, hidden-value
  semantics, "optional, for private HTTPS repositories" hint) renders when
  the provider is git.
- `workflow-sync-dialog.tsx` and `prompt-sync-dialog.tsx` /
  `prompt-sync-section.tsx` compose `GitCredentialFields`; the saved config
  redacts the token and shows "credential configured".
- Hooks: `use-workflow-sync` and the prompt-sync API/hook carry the new
  fields; a configured token is never round-tripped into the form.
- i18n: new copy keys in `workflows.json` and `settings.json` across every
  shipped locale (en, fr, ja, ko, pt-pt, zh-cn, zh-hk, zh-tw; pseudo is
  generated).
- Mobile: the provider tab row, URL field, and credential fields reuse the
  existing shared settings controls (same components render on phone);
  touch sizing follows the existing control conventions. No new phone-only
  composition is introduced.

## Data and contracts

| Store | Change |
| --- | --- |
| `workflow_sync_configs` | `ADD COLUMN repo_url TEXT NOT NULL DEFAULT ''` (idempotent); `provider` accepts `git` |
| `prompt_sync_config` | same additive column |
| `secrets` | sync-owned keys above; no schema change |

`reposync.Target`/`Source` gain `RepoURL`. `gitsync.Source` reads consume
`reposync.Source` directly. The git fetch contract is: fetch the configured
branch of `repo_url` at depth 1, materialize only `Source.Path`, return the
immediate listing and file contents, or a classified error.

## Control flow

1. **Save (git):** validate (`repo_url` HTTPS or SSH, coordinates cleared) →
   store config + credential secret (HTTPS credential only) → first fetch and apply (existing save
   flow: Workflow Sync stores then the poller/sync-now applies; Prompt Sync
   runs the first sync with conflict choices) → status recorded.
2. **Poll tick:** due config → per-config mutex → `gitsync` fetch (clone on
   first use, fetch + reset after) → `Reader.List`/`Getter` → parse/apply →
   status, warnings, circuit state as today. Unchanged source URL and commit
   still re-reads and reports `Unchanged` via the existing hash path.
3. **Failure:** classify → transient: backoff; auth/config: suspend with
   reason; every failure records sanitized status and never partial-applies.
4. **Provider switch / removal:** existing replacement semantics; removal
   deletes the secret and cache directory, releasing synced entities first.

## Failure and recovery

| Condition | Behavior |
| --- | --- |
| `repo_url` plain HTTP / `git://` / carries a password | 400 at save with actionable message |
| Repository or branch missing | Run fails before apply; polling suspends with a reason naming URL and branch |
| Configured directory missing | Run fails before apply; polling suspends with a reason naming the directory |
| Directory empty | Successful sync applying an empty file set (deletes previously synced entities), matching providers |
| Host unreachable / TLS failure | Transient: recorded failure + existing backoff; poller continues |
| Auth required, no credential configured (HTTPS) | Run fails directing the user to add a credential; polling suspends |
| Wrong/expired credential (HTTPS) | Treated as auth failure: suspend + resume on credential change |
| SSH host key unknown | Run fails before apply naming the host; polling suspends with a reason pointing at the host's `known_hosts` |
| SSH key auth denied (no usable key/agent) | Run fails before apply naming the host; polling suspends with a reason pointing at the backend host's SSH keys/agent |
| git binary missing or fails to start | Actionable failure; service stays up, other workspaces unaffected |
| Cache corrupted or deleted between runs | Detected and re-cloned on next fetch |
| File exceeds 1 MiB | Existing too-large warning path (invalid-file warning; entity unchanged) |
| Credential in git stderr | Scrubbed before storage/logging (REQ-...-003.3) |

## Credentials and security

- The token is stored only in the encrypted secrets store under the sync-owned
  keys above; it is never returned by any API, never placed in a clone URL,
  argv, log, or stored error, and is scrubbed from git output before
  persistence.
- Credential scope follows the config owner: workspace-scoped secret for
  Workflow Sync, install-wide for Prompt Sync. Workspace authorization for
  config mutations is unchanged.
- `gitsync` executes `git` with a restricted environment: no ambient
  credential helpers or prompts (`GIT_TERMINAL_PROMPT=0`), credential helper
  supplied only for authenticated HTTPS sources, `GIT_SSH`/`GIT_SSH_COMMAND`/
  `SSH_ASKPASS`/`GIT_ASKPASS`/ambient `GIT_CONFIG*` stripped for every fetch,
  so a fetch can never block on interactive input or silently use another
  identity. SSH fetches keep `SSH_AUTH_SOCK` and the default `ssh` binary so
  the host's keys and agent work; no SSH key ever enters the secrets store.
- Only credential-free HTTPS and SSH clone URLs are accepted; plain HTTP and
  `git://` stay rejected for sync (the plugin repository opt-in does not
  extend to sync sources).

## Observability

No new metrics: existing sync metrics (runs, failures, suspended polls) are
provider-agnostic. Logs name the source URL, branch, and directory but never
credential material. The circuit state columns already exposed on both config
APIs carry git failures unchanged.

## Verification boundaries

- `reposync` normalization and `gitsync` fetch/list/read are proven against
  local fixture repositories (`git init` + `file://` clones in
  `t.TempDir()`), including the authenticated HTTPS path with a recording
  fake credential helper; no network host is required.
- SSH is proven without a live host: URL normalization (`ssh://` and
  scp-style accepted; password-bearing rejected), clean-environment
  construction (assert the stripped env slice and `GIT_TERMINAL_PROMPT=0`),
  and auth-failure classification via injected fake errors. A live SSH run
  is optional manual validation, like the live Azure DevOps run.
- Service/store/handler tests cover the additive columns, write-only
  credential lifecycle, failure classification, and suspension/resume.
- Browser E2E (desktop and phone) covers the Git tab, URL validation (HTTPS
  and SSH forms), credential fields, save payload, and status, using the
  existing API interception patterns; the real git mechanics are owned by
  the backend tests above.
