---
created: 2026-12-30
status: in_progress
requirements:
  - REQ-AGENTS-READINESS-OVERVIEW-001
  - REQ-AGENTS-READINESS-OVERVIEW-002
  - REQ-AGENTS-READINESS-OVERVIEW-003
  - REQ-AGENTS-READINESS-OVERVIEW-004
system_design:
  - ../../specs/agents/system-design/agent-readiness-overview.md
legacy_specs: []
---

# Implementation Plan: Simplify agent sign-in

## Overview

Replace the separate sign-in bars, locks and badges from PR #5576 with one
readiness group and one button per agent. The user chose option B for Settings,
first run and Start Task on 2026-12-30.

Task 01 builds the shared result and uses it in Settings. Tasks 02 to 04 then
apply it to the menus, first run and Start Task. They are independent of each
other, apart from shared locale files.

## Scope

### In scope

- Readiness groups and one sign-in button in Settings and first run.
- Page, agent and profile menus for secondary actions in Settings.
- The Start Task footer message.
- Existing tests, all locales and public docs for the changed UI.

### Out of scope

- Backend, API, probe and credential changes.
- Sign-in dialog redesign, the install catalog and session recovery.
- Publication is deferred to the assigned PR step.

## Technical approach

- Add `agentReadiness` in `apps/web/lib/agent-readiness.ts` as the only
  classifier. This removes the current disagreement between capability status
  and host setup.
- Extract one `AgentSignInAction` from two existing implementations. It opens
  the current dialogs.
- Keep rows in one keyed list so an open dialog survives a group change.
- Reuse the existing dropdown, runtime manager, runtime details, collapse hook
  and task eligibility rule.

This is the smallest approach that gives all three screens the same answer. It
needs no backend change because both evidence fields already reach the client.

## ASCII UI preview

```text
UI-01 desktop, Settings > Agents
Agents                                  [... 2] [Install agents]

Ready
+--------------------------------------------------------------+
| (logo) Claude   1 profile                        [...]  [^]  |
|        Default (recommended)                          [...]  |
|        default, fallback: none, bypassPermissions            |
|        + New profile                                         |
+--------------------------------------------------------------+
Sign in to use
+--------------------------------------------------------------+
| (logo) Codex    1 profile            [Sign in]   [...]  [v]  |
| (logo) Gemini   1 profile            [Sign in]   [...]  [v]  |
+--------------------------------------------------------------+
Other agents
+--------------------------------------------------------------+
| (logo) Cursor   1 profile   Not installed        [...]  [v]  |
+--------------------------------------------------------------+
```

```text
UI-01 phone, same page scroll
Agents              [... 2] [Install agents]
Ready
| (logo) Claude  1 profile      [...] [^] |
|   Default (recommended)           [...] |
|   default, fallback: none               |
|   + New profile                         |
Sign in to use
| (logo) Codex  1 profile [Sign in][...][v] |
```

```text
UI-02 menus, desktop and phone
Page [...]                    Agent [...]            Profile [...]
  Agent runtime updates  2      Runtime details        Duplicate
  Options                       Update agent           Delete
  Terminal                      Check sign-in
  Rescan
  Add custom agent
```

```text
UI-03 first run, desktop and tablet
              Your agents
   You need one to start. Add more any time.
------------------------------------------------ scrolls
Ready
| (logo) Claude        Default (recommended) [v] |
Sign in to use
| (logo) Codex                         [Sign in] |
| (logo) Gemini                        [Sign in] |
> Install more agents
------------------------------------------------ fixed
                  =  .  .  .
[x Skip]                                [Next ->]
```

```text
UI-04 Start Task, desktop
| Task prompt                                         |
| [Codex            v]  [Local                     v] |
| Advanced settings v                                 |
|-----------------------------------------------------|
| Codex is not signed in. [Sign in]  [Cancel] [Start task |v] |

UI-04 Start Task, phone
| Task prompt                         | scrolls
| [Codex v]                           |
| [Local v]                           |
|-------------------------------------| fixed
| Codex is not signed in.   [Sign in] |
| existing footer actions             |

Short phone viewport: the message moves to the end of the
scrolling form. Footer actions keep their single row.
```

Group order, one sign-in action per row, menu contents and footer placement are
requirements. Spacing and icons are illustrative. UI-01 covers
AC-AGENTS-READINESS-OVERVIEW-001.1 to .7 and 002.1 to .5. UI-02 covers 002.3,
.5, .6 and .7. UI-03 covers 003.1 to .4. UI-04 covers 004.1 to .5.

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.1 to .3 | `lib/agent-readiness.test.ts` |
| 001.2, .4 to .6 | `components/settings/agent-sign-in-action.test.tsx` and readiness E2E |
| 002.1 to .4 | `installed-agent-card.test.tsx`, `use-collapsed-agent-blocks.test.ts` |
| 002.5 | `agents/agent-profiles-section.test.tsx` |
| 002.6 and .7 | Page options, runtime identity and runtime update E2E |
| 003.1 to .4 | `onboarding-agent-setup.spec.ts` and readiness E2E |
| 004.1 to .5 | `task-create-dialog-composition.test.tsx` and task setup E2E |

## E2E tests

- `agent-setup-readiness` and `mobile-agent-setup-readiness` projects cover
  001.2, .4, .7, 003.3, 003.4 and all of 004.
- `chromium` and `mobile-chrome` cover groups, collapse, menus and first run by
  extending the existing Settings specs.

## Work orders

- [ ] [Task 01: Group agents by readiness](task-01-settings-groups.md)
- [ ] [Task 02: Move secondary actions into menus](task-02-settings-menus.md)
- [ ] [Task 03: Simplify the first-run agent step](task-03-first-run.md)
- [ ] [Task 04: Move sign-in to the Start Task footer](task-04-start-task.md)

## Verification results

The four work orders were implemented on `e2d84f654a0d21883f62eedc34e792f2a3c2d1ea` with the uncommitted package changes. Their recorded results predate the coordinator review below, so the work orders stay `in_progress` until those results are refreshed. Results recorded before the review:

- Final unit/component batch: 22 files, 276 tests passed (`tmp/task04-verify/48-final-vitest.log`).
- `pnpm run typecheck`, `pnpm run i18n:check`, oxlint on changed web code and e2e sleep lint passed; `node scripts/validate-public-docs.mjs` validated 63 pages; `python3 scripts/list-docs.py validate` validated 543 decisions and 2570 specifications; `git diff --check` passed.
- Windows: desktop readiness 6/6 (three consecutive runs plus final rerun), mobile readiness 3/3, onboarding 11/11, task desktop 2/2, task mobile 2/2, recovery estimates desktop 1/1 and mobile 1/1.
- Settings menus: exact desktop suite 36/36 and mobile suite 16/16; additional profile order/delete, host CLI, bulk/self/Copilot update, browse, Antigravity, MiniMax, unified Grok, custom agent and composition specs passed.
- Dark captures: 16 required PNGs plus `settings-dialog-moved.png` and `firstrun-tablet.png` in `tmp/signin-shots/`, captured by `./tmp/capture-signin-shots.sh`.

Remaining notes for review: the 320px phone capture truncates long agent names to initials while staying contained; `starttask-phone.png` uses a 390x1300 viewport to show standard phone layout while 390x844 uses the compact in-form placement; the phone task footer keeps the existing stacked action set; `Update Claude` uses the existing localized `agents:updateAgent` key; `dialog-survives-move` still uses markReady plus rescan because E2E cannot inject an agent.available.updated broadcast directly.


## Risks

- A live update can close an open sign-in dialog if rows remount. Task 01 tests
  this before other work relies on it.
- About 25 existing browser specs use the current toolbar and row controls.
  Keep test IDs on moved actions and add a small menu-opening helper.
- A profile with its own API key can work while the server login is missing. It
  still appears under Sign in to use, as its current warning does. Settings
  keeps its profiles reachable.

## Coordinator review, 2026-12-30

The review changed the implementation after the recorded task results, so those
result digests are stale and must be refreshed before delivery. Changes:

- The Start Task sign-in note is pinned above the footer actions on every phone
  height. The recorded `phone-placement` result describes the earlier layout.
- On narrow rows the profile count hides before the name truncates. A failed
  check or the administrator hint moves to its own line.
- Settings shows its loading state until host discovery and the available-agent
  catalog have both answered.
- With no installed agent, the first-run section is titled **Install an agent**.
- Codex sign-in E2E waits for the live runtime revision before it opens the page.
