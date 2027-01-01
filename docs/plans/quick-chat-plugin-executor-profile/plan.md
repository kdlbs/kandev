---
created: 2026-12-08
status: complete
requirements:
  - REQ-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002
system_design:
  - ../../specs/tasks/system-design/quick-chat-opening-composer.md
legacy_specs: []
---

# Fix plan for Quick Chat on plugin executors

## Overview

Quick Chat must resolve an executor profile before it prepares a session on a
plugin executor. The task system owns this decision at chat creation. The
executor system supplies the authorized profile list and performs launch checks.
[Issue #5779](https://github.com/kdlbs/kandev/issues/5779)

## Root cause and evidence

In a workspace with a plugin as its default executor, create one profile for
that executor. Open Quick Chat with no repository and send a prompt.
`httpStartQuickChat` records the executor ID but omits the profile ID from the
task and `IntentPrepare` request. The prepared session carries that empty ID
into `preparePluginExecutorLaunch`, where the profile lookup fails.

A temporary Go test at checkout `6d1c5df764ee` confirmed that the handler
returns HTTP 200 and passes the plugin executor ID to session preparation.
The profile ID was empty when the fixture had one profile. The test stopped
at the orchestrator boundary. Its repository overlay was removed after the run.
The same handler omission is present on GitHub main at `1ac5319b91dd`.

## Scope

- Select the sole profile the requesting user can use for the effective plugin executor.
- Reject a new chat before allocation when profile selection is missing or ambiguous.
- Carry the selected profile through preparation and keyed creation retries.
- Explain the Worktree choice in the repository picker and public Quick Chat docs.

### Out of scope

- Workspace-level executor profile defaults and a Quick Chat executor picker.
- Profile schema changes, plugin provider changes, and repair of allocated sessions with no binding.
- Configuration Chat and normal task creation.

## Technical approach

Use the existing profile list in the request's authorization context. Count
only profiles for the selected plugin executor that the caller can use.
Persist the ID in task metadata and pass it to session preparation. Use the
persisted binding when a retry continues that creation.

Return the existing definitive rejection envelope with a reason for zero or
multiple profiles. Present the localized reason in the current setup error
region. The repository picker explains Worktree on both desktop and phone.
[Quick Chat design](../../specs/tasks/system-design/quick-chat-opening-composer.md#executor-selection-for-ordinary-quick-chat)

| Selection | Expected behavior | Proof |
| --- | --- | --- |
| Plugin with one authorized profile, no repository | Persist that profile and prepare its session. | Go handler test and browser session readback |
| Plugin with zero or multiple authorized profiles, no repository | Reject before allocation and keep the draft. | Go handler test and desktop or phone browser test |
| Any executor, at least one repository | Use the built-in Worktree executor. | Go handler test and desktop and phone repository flows |
| Built-in executor, no repository | Use the normal preparation path. | Existing Quick Chat preparation and opening-payload tests |

## ASCII UI preview

**UI-01. Profile error after Send** in the existing Quick Chat setup.

```text
Quick Chat
[Opening prompt and attachments                ]
[Add repository] [Attach]                  [Send]
Failed to start Quick Chat
Add a profile for this plugin in Settings > Executors.
[Agent profile]
```

For multiple profiles, show `Quick Chat needs one executor profile. Use
New Task to choose a profile.` The error wraps inside the setup scroll
area on desktop and phone. The phone retains its fixed Quick Chat navigation
and full-height surface.

**UI-02. Repository note** in the existing Add repository picker.

```text
Desktop popover                       Phone bottom sheet
+--------------------------------+    +--------------------------------+
| [Search repositories]          |    | Add repository                 |
| Uses Worktree on the host.     |    | [Search repositories]          |
| repository                     |    | Uses Worktree on the host.     |
+--------------------------------+    | repository                     |
                                      +--------------------------------+
```

The note is visible before a repository is chosen. Use the existing
repository options, scrolling, and focus return. The layout is approximate.
The error region and location of the note implement
`AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.2` and `.4`.

## Verification

The Go regression `TestHTTPStartQuickChatPluginExecutorProfile` will
reproduce the empty ID first. The same suite will cover ownership filtering,
pre-allocation refusal, and the Worktree override. Extend
`TestQuickChatCreationIdentity` for retries and older incomplete tasks.
The work order lists the exact commands and acceptance mappings.

### E2E tests

- In `chromium`, submit against the real backend with no profile. Add one
  profile and submit the retained draft. Read back the prepared session's
  profile ID. This covers `AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.1` and `.2`.
- In `mobile-chrome`, submit with two authorized profiles. Check the inline
  error, retained draft, and viewport fit. This covers
  `AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.2`.
- Extend the desktop and phone repository-picker scenarios to check the
  note before selection. This covers
  `AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.4`.

## Work orders

- [x] [Task 01. Resolve the plugin executor profile](task-01-resolve-plugin-executor-profile.md)

## Verification results

Implemented and verified:

- `httpStartQuickChat` resolves the sole visible profile for a plugin executor,
  persists it in task metadata, and passes it to `IntentPrepare`. Fresh
  zero-profile and multi-profile requests return the definitive rejection
  envelope before task allocation. Incomplete creations keep their recorded
  profile across retries; older tasks resolve one on first preparation and
  keep their receipt when resolution fails.
- Repository selection keeps the built-in Worktree executor and does not
  resolve a plugin profile. A repository retry clears a stored plugin profile
  before preparation, preparation rejects profiles that belong to another
  explicit executor, and a failed binding write keeps the incomplete receipt.
- `TestHTTPStartQuickChatPluginExecutorProfile` covers selection, ownership
  filtering, explicit executors, rejection, lookup failure, Worktree, and
  binding-write failures. `TestQuickChatCreationIdentity` covers
  recorded-profile retries and older tasks. The orchestrator regression checks
  the prepared session binding against a stored plugin profile.
- The setup error maps the two profile rejection codes to localized copy, and
  the shared repository picker shows the Worktree note on desktop and phone.
- Go handler and lifecycle suites, `golangci` changed-file lint, web typecheck,
  changed-file Oxlint, `i18n:check`, and the targeted Chromium and
  mobile-Chrome Playwright scenarios pass. Specification catalog validation,
  specification lint, and public documentation validation pass.

## Risks

- A profile can disappear or lose access after selection. The launch must
  honor the current eligibility check and the recorded profile ID.
- The packaged test provider serves a fake HTTPS appliance. Browser evidence
  covers Quick Chat admission and session binding. The Go lifecycle fixture
  covers the provider handshake with agentctl.
