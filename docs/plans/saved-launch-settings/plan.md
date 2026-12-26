---
created: 2026-12-25
status: complete
requirements:
  - REQ-PLATFORM-SAVED-LAUNCH-SETTINGS-001
  - REQ-PLATFORM-SAVED-LAUNCH-SETTINGS-002
system_design:
  - ../../specs/platform/system-design/saved-launch-settings.md
legacy_specs: []
---

# Implementation Plan: Saved launch settings

## Overview

Addresses [#6180](https://github.com/kdlbs/kandev/issues/6180) with the smallest
durable change. A saved option value that the agent no longer offers is skipped
and removed, and the session continues. Saved settings gain a format version.

#6147 and #6179 are already fixed. This gap remains on `dd66aed2de`:

| Path | Evidence | Result |
| --- | --- | --- |
| Inherited value not offered | Temporary test | Session starts, nothing is reported, value stays saved |
| Session choice not offered | Temporary test | Session starts with a warning, value stays saved |
| Reset when the agent rejects a saved value | `TestManager_ResetAgentContext_FailsClosedOnRuntimeConfigRestore` | Reset fails after the conversation was replaced |

**Root cause:** startup and reset send a saved value without checking the offered
choices. A rejected value stays saved, so a later reset replays it and fails.

## Scope

### In scope

- Format version, migration and frozen samples.
- Skipping and removing unavailable values at start, resume and reset.
- One muted chat line.

### Out of scope

- Stopping a launch, a recovery card, or a list of affected tasks. The issue asks
  for a stop; the
  [decision](../../decisions/2026-12-25-versioned-launch-settings.md) explains
  the difference.
- Saving agent or protocol versions.
- Values that the agent offers and then refuses.
- Workspace rebind, which replays live values and not saved choices.
- Release upgrade suite scenarios, tracked by #6148.

Publication is deferred to the assigned PR step.

## Technical approach

Stamp the version in `MarshalJSON`. Add one availability function on top of the
existing catalog helpers, and use it in both startup layers and the shared restore
function. Reuse the session models event type, the route-guarded metadata update,
the session state event and the chat status message. No table, endpoint, dependency or feature flag is needed.

| Agent evidence | Saved value | Result |
| --- | --- | --- |
| Unique option | Offered or equivalent | Sent as today |
| Unique option | Not offered, explicit choice | Skipped, removed, one line |
| Older report | Current unique catalog confirms value absent and saved value still matches | Skipped value is removed and reported; otherwise retained |
| Unique option | Not offered, from the profile | Skipped, logged only |
| Requested model not applied exactly, or provider-restored recovery | Not offered | Skipped, kept |
| Codex speed, at start or reset | Equivalent | Converted and sent |
| Option or choices missing, partial or duplicated | Any | As today |
| Unique option | Offered but refused | As today |

The rules use ACP option data, so they apply to every ACP agent and executor.

## ASCII UI preview

### UI-01: Removed setting in task chat, desktop and phone

```text
(i) Effort changed from max to High. max is no longer available.
```

Required: muted information style, no button, normal transcript flow, wrapping on
phone (AC 002.3). The wording is illustrative.

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.1-.5 | `launch_settings_test.go`, `launch_settings_store_test.go` |
| 002.1, 002.4, 002.5 | `launch_settings_availability_test.go` |
| 002.2, 002.3 | `event_handlers_launch_settings_test.go`, `launch-settings-notice.test.tsx` and E2E |

## E2E tests

`tests/session/unavailable-launch-setting.spec.ts` (chromium) and its `mobile-`
counterpart (mobile-chrome) cover 002.1-.3. The mock agent offers `max` effort
only for `mock-smart`, so no fixture change is needed.

## Work orders

- [x] [Task 01: Version saved launch settings](task-01-versioned-record.md)
- [x] [Task 02: Continue without unavailable values](task-02-unavailable-values.md)

## Verification results

Task 01 saved-record regressions passed. Task 02 focused backend and race regressions, 33 web unit tests, locale checks, targeted lint, public-doc validation, desktop Chromium E2E (18 tests), mobile Chromium E2E (1 test), `gofmt`, and `git diff --check` passed. Desktop and phone captures were reviewed for the muted notice and selector state.

## Risks

- An agent that reports an incomplete choice list could remove a valid choice.
  The chat line shows the change, and the user can select the value again.
- Tests that compare whole metadata objects may need the version field.
