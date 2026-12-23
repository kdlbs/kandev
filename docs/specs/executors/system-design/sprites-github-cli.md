---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-SPRITES-GH-001
---

# Sprites GitHub CLI system design

## Requirement mapping

REQ-EXECUTORS-SPRITES-GH-001 spans profile consent (.1), admission (.2),
launch (.3) and tool preparation (.4). See the
[host login decision](../../../decisions/2026-12-23-sprites-host-login.md)
and [resume contract](resume-remote-auth.md).

## Profile consent

Store only an optional validated login in executor_profiles.config under
`sprites_github_login`. Absence means off. No schema migration. Keep
`gh_cli_token` ignored and remove it on explicit replacement or dismissal.
Keep unrelated remote credentials through create, edit, cancel and reload.
Use the profile editor's remote auth state and serializers. Expose eligible
github.com logins through the settings client and store using ListGHAccounts
behind the same server authorization as save. Return names only. Limit
discovery to eligible users. Show a localized SettingsRow, keyboard accessible
selector, warning, loading, empty and retry states. Retain the saved missing
name until changed. Support removal even after eligibility changes.

## Admission

Validate the persisted profile on every launch and resume. Require positively
identified single-user mode, profile control, workspace and compute admission,
trusted task origin and a Sprite isolated to that trust context. Reject shared
or untrusted contribution execution, ambiguous ownership, metadata-only
overrides and competing gh_cli_env or GitHub token definitions before lookup.
Do not infer authority from a background context. Apply the existing explicit
profile override and executor_profile snapshot rules. Keep managed-only
contribution requirements intact and reject incompatible selections.
Leave workspace automation and agent provider credentials unchanged.

## Launch

At the orchestrator's selected Git credential boundary reuse
github.ResolveGHAccountToken with fixed github.com and the saved login.
Require named lookup support, strip ambient token overrides and verify the
returned identity through an authenticated GitHub viewer request before
delivery. Bound calls by launch cancellation and timeout. Use the existing
remote launch secret transport for GH_TOKEN and GITHUB_TOKEN in the new
agent's environment. Keep values separate from profile data and persistent
controller defaults. Rebuild on fresh process start even with a retained
controller. Never reuse stale session values on disable or account change.

Avoid feeding this credential to injectGitHubTokenIntoCloneURL. Use scoped
environment-backed Git helpers for authenticated checkout, with a clean
origin. Exclude token values from shell text, setup logs, SDK diagnostics,
snapshots and stored launch records. Restrict errors to reason and recovery
such as sign in again on the host or choose another account. Reconnecting
to an already running process leaves its environment in place and retains
the record that it received host credentials. A stopped agent must receive
current authorization before restart. Lazy workspace creation and
passthrough recovery use the same verified login resolver after checking
the workspace owner, profile, checkout kind and conflicting secrets.
Scope the controller's environment separately from later checkout commands.
Redact the selected credential before sending setup progress, including
when a token spans output chunks. Omitted profile config preserves the
transaction's current account selection.

## Tool preparation

Before delivering credentials, probe the real Sprite executable for
`gh pr comment --help` attachment support. For an incompatible or absent
binary, stage the official Linux gh 2.108.0 archive for the detected supported
architecture with a pinned release digest. Verify before extraction, install
atomically in a private versioned tools directory and prepend it to the agent
PATH. Recheck capability on reuse and verify the effective path in the child.
Avoid editing shell profiles, the base image or saved prepare scripts.
Fail closed on unsupported architecture, download or digest error. Clean
partial files and allow retry. Record version and outcome only. Test account
access with a read-only viewer request and keep publishing agent-initiated.
