---
created: 2026-12-03
status: complete
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
legacy_specs: []
---

# Remote Credentials authentication mode in Settings

## Overview

Wave 3A, Phase 2 UI and Docs, initiative Task 04. This package uses `main` at
`862dcfeb1eea`, which contains #5610 (`aed7d1e115c2`) and #5634 (`419fbda7782b`).
Start with the shared card and profile editing. Then wire the create forms and
document the resulting behavior. Implement only the work orders in this directory.

- [Remote agent credentials requirements](../../specs/executors/requirements/remote-agent-credentials.md#req-executors-remote-agent-credentials-002-unified-managed-vs-executor-auth-mode-binding-scopes-and-settings-ui)
- [Authentication mode and migration design](../../specs/executors/system-design/remote-agent-credentials.md#auth-mode-binding-scope-and-migration)
- [Remote Credentials settings UI design](../../specs/executors/system-design/remote-agent-credentials.md#remote-credentials-settings-ui)

## Scope

- `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.5` covers create and edit in
  Settings for `ssh`, `local_docker`, `remote_docker`, `sprites`, and `k8s`.
  It includes localization, dirty state, Reset, and desktop and phone tests.
- `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.6` covers public guidance on modes,
  legacy profiles, Codex and Claude Code subscription credentials, and recovery.
  The Kubernetes guide already describes the `split-v1` layout from #5610.

### Exclusions

The Go auth policy and profile persistence already ship in #5634. The durable
state, `agentctl`, `llm_proxy.v1`, and enterprise provider work have separate owners.
The coordinator retains ownership of `docs/plans/long-term-remote-auth/` and its work orders.
Local, Worktree, and plugin executor profiles use their existing interfaces.

## Technical approach

### Profile configuration and legacy behavior

`authmode.FromConfig` distinguishes a missing `config.auth_mode` from an exact
`managed` or `executor` value. `ResolveDetails` returns both mode and explicitness.
An explicit mode wins. With an omitted key, the backend uses `managed` for
selected `agent:` methods, nonblank `agent:` secret bindings, or provider
environment declared for the selected agent. Otherwise it uses `executor` for
SSH and `managed` for the other supported remote types. The launch resolver
has the selected agent and its profile. The settings editor has the saved mode
and the executor-profile fields.

| Profile state | What Settings shows | What a save sends |
| --- | --- | --- |
| New SSH | `executor` selected. Choose `managed` to reveal its methods. | The selected mode in the new profile's `config.auth_mode`. |
| New Local Docker, Remote Docker, Sprites, or Kubernetes | `managed` selected. | The selected mode in the new profile's `config.auth_mode`. |
| Saved profile with a mode | The stored choice, or the user's pending selection. | The key for a changed choice. The backend preserves the stored value on omission. |
| Saved profile with the key omitted | Automatic behavior, with the profile default described below the two unselected radios. Either radio can set an explicit choice. | An unrelated save omits the key. An explicit selection sends its exact value. Reset before saving restores omission. |

Base the automatic hint on executor type and the selected files or bindings in
the form. Explain that provider environment for the selected agent can affect
launch. Keep the existing credential controls available in automatic mode.
The hint must leave the auth mode draft and save revision clean on its own.
This preserves inherited provider environment behavior for legacy profiles.
Explicit `managed` can clear inherited provider keys before delivery.

The HTTP and WebSocket profile handlers accept and return a string map. On
update, `profileConfigForUpdate` preserves a stored mode transactionally when
the request omits the key. Keep Kubernetes cluster auth (`kubeconfig` or
`in_cluster`) in the parent executor configuration. Leave `proxy_upstream_url`
outside the profile form and its write fields. The server owns upstream routing.

### UI integration

`RemoteCredentialsCard` owns presentation. The forms own the mode draft,
credential selections, and save payload. Hide file and secret controls and
their auth badges in explicit `executor` mode. Keep Git identity visible for
remote profiles. Keep portable configuration bundles available independently
and retain saved and draft method selections across toggles. The status notice
describes reuse of remote logins and authentication dotfiles.

`new/[type]/page.tsx` uses the common form for Local Docker and Sprites. It
routes SSH, Remote Docker, and Kubernetes to dedicated create pages. Those
pages must use the same credentials card and add its configuration to the
profile write. The existing profile edit route covers all five types.

## ASCII UI preview

### UI-01: Remote Credentials Auth Mode Selector

Open **Settings > Executors**, then open a remote profile or choose one of the
five remote create forms. The selector comes before the accordion. The
Settings page body owns scrolling. The existing Save/Reset bar stays outside
that scroll body with its safe-area clearance. SSH and Remote Docker create
use the existing Test Connection, Trust this host, and Save controls after
the card. The previews show the card only. Labels and icons are illustrative.

**Desktop, managed**

```text
+-----------------------------------------------------------------------+
| Remote Credentials                                                    |
| Authentication mode                                                   |
| +------------------------------+ +----------------------------------+ |
| | (o) Kandev managed           | | ( ) Use remote host credentials  | |
| |     Supply selected methods. | |     Use the existing login.      | |
| +------------------------------+ +----------------------------------+ |
| > Git identity                                                        |
| > Codex                                            [Files selected]   |
| > Claude Code                                      [Not configured]   |
+-----------------------------------------------------------------------+
```

**Desktop, executor**

```text
+-----------------------------------------------------------------------+
| Remote Credentials                                                    |
| Authentication mode                                                   |
| +------------------------------+ +----------------------------------+ |
| | ( ) Kandev managed           | | (o) Use remote host credentials  | |
| +------------------------------+ +----------------------------------+ |
| (i) Kandev reuses existing logins and authentication dotfiles.        |
| > Git identity                                                        |
+-----------------------------------------------------------------------+
```

**Phone at 375px, executor**

```text
+----------------------------------------+
| Remote Credentials                     |
| Authentication mode                    |
| +------------------------------------+ |
| | ( ) Kandev managed                 | |
| |     Supply selected methods.       | |
| +------------------------------------+ |
| +------------------------------------+ |
| | (o) Use remote host credentials    | |
| |     Use the existing login.        | |
| +------------------------------------+ |
| (i) Kandev reuses existing logins and  |
|     authentication dotfiles.           |
| > Git identity                         |
+----------------------------------------+
```

In automatic mode the two radios are unchecked and the profile-default hint
takes the place of the executor notice. When portable bundles exist, their
agent rows can appear below Git identity in either mode.

Use the labelled cards in `SettingsMenuModeCard` as the closest Settings
example. Place both choices inline because the user needs to see each choice
and the effect on the credential rows at once. Use one controlled radio group
with the Settings phone breakpoint (`isMobile`, below 768px). This includes
the preview's below-640px phone layout. Stack full-width cards on phones.
Each card provides a hit area of at least 44px on phones and coarse pointers.
Keep compact desktop spacing and let localized labels wrap without overflow.

## Tests and E2E

| Criterion | Planned evidence |
| --- | --- |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.5`, edit | Vitest covers defaults, save payloads, and reset/rebase behavior. `executor-agent-config.spec.ts` in `chromium` and `mobile-executor-agent-config.spec.ts` in `mobile-chrome` cover the selector and persistence. |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.5`, create | Vitest covers create payloads and the Remote Docker second write. The desktop Settings specs cover defaults and SSH and Kubernetes create/save. The existing mobile Kubernetes Settings flow covers create/save by touch. |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.6` | Both public-docs validators and a source check of credential copy and recovery claims. |

Each work order lists the exact commands and owns its verification results.

## Work orders

- [x] [Task 01. Edit profile authentication mode](task-01-edit-auth-mode.md)
- [x] [Task 02. Set authentication mode at profile creation](task-02-create-auth-mode.md)
- [x] [Task 03. Document remote agent authentication](task-03-document-remote-auth.md)

## Risks

- A displayed default can become an unintended migration if the serializer
  uses it as a save value. Test for key absence in the request and stored profile.
- A profile update can race with a mode change in another editor. Omit an
  untouched mode and use the committed profile as the reset source.
- A shared provider configuration row can contain portable bundles and auth
  methods together. Hide only auth UI in `executor` mode.
- A surviving remote process and its native transcript have different recovery
  requirements. Tie public claims to the shipped runtime and credential path.

## Verification results

- `python3 scripts/list-docs.py validate` passed for 477 decisions and 2,197 specifications.
- `python3 scripts/lint-spec-files.py --all` and `git diff --check` passed.
- The plan links, ASCII previews, command syntax, and whitespace passed checks
  that included all four new files. The PR documentation preflight accepted
  the planned UI entry points with all three work orders.

Implementation checks:

- Full web Vitest suite passed all 3579 files (32,894 tests, 4 skipped).
- `pnpm --dir apps/web run typecheck`, `lint`, and `i18n:check` passed.
- Public docs validators passed.
- Desktop Playwright passed `executor-agent-config.spec.ts` (6),
  `kubernetes-executor.spec.ts` (4), and `remote-docker-create.spec.ts` (3).
- Mobile Playwright passed `mobile-executor-agent-config.spec.ts` (2) and
  `mobile-kubernetes-executor.spec.ts` (3). The earlier
  `mobile-remote-docker-create.spec.ts` run also passed (2).
