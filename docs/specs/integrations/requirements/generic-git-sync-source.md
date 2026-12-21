---
status: draft
system: integrations
created: 2026-12-21
owners:
  - kandev
---

# Generic Git Sync Source Requirements

## Overview

Workflow Sync and Prompt Sync read repository directories through a
provider-specific client: today exactly GitHub or GitLab, reached through the
workspace's existing provider connection. A team whose repositories live on
any other git host — Azure DevOps, Bitbucket, Gitea, a self-hosted forge —
cannot sync workflows or prompts at all, because no Kandev provider integration
exists for that host and building one per host does not scale.

A generic **Git sync source** adds a third provider value, `git`, that reads
any repository reachable over the git protocol with HTTPS or SSH: the user
supplies the clone URL, and the sync reads the configured directory from it
without a provider connection, a provider REST API, or host-specific code.
Azure DevOps repositories are covered this way without adding Azure DevOps
code to the host, which stays consistent with the rule that Azure DevOps is
a plugin. An HTTPS source may carry an optional username + token credential;
an SSH source authenticates with the SSH identity already present on the
Kandev host and never stores a per-source key. Prompt Sync's existing
requirements and Workflow Sync's GitHub/GitLab requirements are unchanged;
this capability extends both with one new source.

The integration system owns this contract because repository-backed sync
sources, their credentials, and their failure behavior are integration
contracts (see [Prompt Sync](prompt-sync.md) and
[GitLab Workflow Sync](gitlab-workflow-sync.md)).

## Terminology

- **Git source:** A sync configuration with provider `git`, identified by one
  credential-free HTTPS or SSH clone URL, a branch, and a directory.
- **Git credential:** The optional username and password/token pair an HTTPS
  Git source may carry for hosts that require authentication.
- **Host SSH identity:** The SSH keys and ssh-agent available to the backend
  process; SSH sources authenticate with it without storing key material.
- **Source fetch:** One git read of a Git source: the directory listing and
  the files under it at the configured branch.

## Requirements

### REQ-INTEGRATIONS-GIT-SYNC-SOURCE-001: Git source for Workflow Sync

**Intent:** A workspace can sync workflow definitions from any HTTPS or SSH
git repository, not only GitHub or GitLab.

**User story:** As a workspace maintainer, I want to sync workflows from our
Azure DevOps (or any other git) repository, so that workflow changes are
reviewed and versioned where our code already lives.

#### Acceptance criteria

- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.1:** The Workflow Sync provider
  selection shall accept `git` in addition to `github` and `gitlab`. A `git`
  configuration shall require `repo_url`, a credential-free HTTPS or SSH clone
  URL, and shall reject GitHub and GitLab coordinates; branch, directory,
  interval, and auto-sync validation shall be unchanged. Accepted SSH forms
  are `ssh://[user@]host[:port]/path` and scp-style `[user@]host:path`. A
  plain-HTTP, `git://`, or credential-bearing clone URL shall be rejected at
  save time with an actionable error.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.2:** A sync of a `git` configuration
  shall read the configured directory from the repository branch through the
  git protocol, without a workspace provider connection or provider REST API.
  Parsing, validation, apply/reconcile, warnings, blockers, synced-workflow
  ownership, and the recorded sync status shall behave exactly as for the
  existing providers.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.3:** The first sync of a `git`
  configuration shall fetch the repository; later syncs shall fetch updates.
  When the repository, branch, or directory does not exist, or cannot be
  fetched, the run shall fail before any workflow changes, with a message
  naming the URL, branch, and directory.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.4:** Auto-sync, backoff, the
  failure circuit, **Sync now**, and removal shall apply to a `git`
  configuration unchanged. A definite credential or access failure shall
  suspend automatic polling with an actionable reason; saving the
  configuration, **Sync now**, or a credential change shall resume it.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.5:** On desktop and phone, the
  Workflow Sync settings shall offer the `git` source with a clone URL field,
  branch, directory, auto-sync, and interval. Switching provider shall keep
  the existing replacement warning. A workspace shall be able to save and run
  a `git` configuration with no GitHub or GitLab connection configured.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.6:** Existing `github` and `gitlab`
  configurations shall keep their behavior, scheduling, and results unchanged
  after this capability ships.

### REQ-INTEGRATIONS-GIT-SYNC-SOURCE-002: Git source for Prompt Sync

**Intent:** An installation can source shared prompts from any HTTPS or SSH
git repository.

**User story:** As an installer, I want shared prompts to live in our Azure
DevOps (or any other git) repository, so that prompt review happens in the
same place as code review.

#### Acceptance criteria

- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.1:** The Prompt Sync provider
  selection shall accept `git` with the same `repo_url` rules as
  AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.1. The credential workspace shall stay
  selected and authorized as today; for a `git` source its provider connection
  shall not be used for reads.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.2:** A sync of a `git` configuration
  shall read the prompt files from the Git source directory. File selection,
  reconciliation, conflicts, overrides, read-only ownership, and reference
  warnings shall behave exactly as for the existing providers. The
  truncated-listing failure shall apply only to the GitHub contents API; a
  Git source directory listing reflects the actual directory and is never
  treated as possibly truncated.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.3:** On desktop and phone, the
  Prompt Sync settings shall offer the `git` source with a clone URL field,
  branch, directory, auto-sync, interval, and the optional Git credential
  fields of AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.4:** Auto-sync, backoff, circuit,
  **Sync now**, removal, and sanitized errors shall apply to a `git`
  configuration as they do for the existing providers, with the same
  credential-failure suspension behavior as
  AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.4.

### REQ-INTEGRATIONS-GIT-SYNC-SOURCE-003: Git source credential

**Intent:** Private repositories on hosts without a Kandev integration remain
syncable, without ever exposing the credential.

**User story:** As a maintainer, I want to give a Git source a read token, so
that private repositories sync while the token stays secret.

#### Acceptance criteria

- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1:** A `git` configuration shall
  accept an optional HTTPS credential (username and password/token). The
  credential shall be stored encrypted, scoped to the configuration that owns
  it,
  write-only (never returned by any read API, which shall report only whether
  a credential is configured), replaceable on a configuration save, and
  deleted when the configuration is removed.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.2:** An HTTPS source fetch shall
  authenticate with the stored credential when one exists and anonymously
  when none does. When authentication is required and no credential is
  configured, the run shall fail with a message directing the user to add one.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.3:** Credential material shall never
  appear in a clone URL, a log line, a stored error, a sync status, or an API
  response. Stored and returned errors shall be sanitized as the existing
  sync errors are.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.4:** A credential change shall not
  require re-creating the configuration; the next fetch shall use the new
  credential, and a failed fetch with the new credential shall not discard the
  previously synced workflows or prompts.

### REQ-INTEGRATIONS-GIT-SYNC-SOURCE-004: SSH source authentication

**Intent:** SSH repositories sync with the identity the Kandev host already
has, without storing key material in a sync configuration.

**User story:** As a maintainer, I want to sync from an SSH repository using
the deploy key already present on the Kandev host, so that no private key
enters Kandev configuration or a database.

#### Acceptance criteria

- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.1:** A `git` source with an SSH clone
  URL shall authenticate with the SSH identities available to the backend
  process (keys under the backend user's SSH directory and the ssh-agent).
  The system shall not store, request, or transmit a per-source SSH key.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.2:** An SSH fetch shall run git in a
  clean environment: `GIT_SSH`, `GIT_SSH_COMMAND`, `SSH_ASKPASS`,
  `GIT_ASKPASS`, and ambient `GIT_CONFIG*` variables shall not reach the git
  process, and interactive prompts shall be disabled.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.3:** An unknown host key or a key
  authentication failure shall fail the run before any workflow or prompt
  changes, with a message naming the host and the missing key or agent, and
  shall suspend automatic polling with an actionable reason as other definite
  auth failures do.
- **AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.4:** The HTTPS credential of
  AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1 shall apply only to HTTPS sources and
  shall never be applied to an SSH fetch.

## Out of scope

- Writing workflows or prompts back to a repository; sync stays read-only.
- Plain-HTTP and `git://` clone URLs.
- Per-source SSH key storage, upload, or passphrase handling; SSH uses the
  host identity only.
- Per-host API integrations (Azure DevOps, Bitbucket, Gitea) and
  plugin-mediated repository reads for sync; the generic git path covers those
  hosts over HTTPS or SSH.
- Multiple sync sources per workspace or installation (unchanged).
- Recursive directory sync and webhook-driven sync (unchanged).
- Reusing a workspace's GitHub/GitLab connection, or a plugin connection, for
  a `git` source read.
- Changing the GitHub/GitLab providers' behavior, scheduling, or results.
