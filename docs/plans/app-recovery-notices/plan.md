---
created: 2026-12-29
status: implemented
requirements:
  - REQ-UI-APPLICATION-RECOVERY-NOTICES-001
  - REQ-UI-APPLICATION-RECOVERY-NOTICES-002
  - REQ-UI-WS-CONNECTIVITY-WARNING-001
  - REQ-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001
system_design:
  - ../../specs/ui/system-design/application-recovery-notices.md
  - ../../specs/platform/system-design/backend-restart-page-recovery.md
legacy_specs: []
---

# Implementation Plan: Application Recovery Notices

## Overview

Replace the large red alert boxes with one slim notice bar. Then reload untouched
pages automatically after a restart, and improve full-page failures. The bar
comes before automatic reload because both change the reload notice. The
full-page work is independent.

## Scope

### In scope

- One prioritized notice bar for restart, agent runtime, and lost connection.
- One automatic reload for a page the user has not touched.
- Clear startup, route, and offline failure pages.
- Desktop, phone, and all supported locales.

### Out of scope

- An application-wide registry of unsaved edits.
- Changes to reconnect, retry, or runtime recovery behavior.
- Publication is deferred to the assigned PR step. The user has requested a PR.

## Technical approach

- `AppStatusSurfaceProvider` mounts one `AppNoticeRegion`. Existing hooks remain
  the notice sources, so no new store is needed.
- A capture-phase listener records the first user input. The existing reload
  coordinator uses it with a 60-second session marker, like stale-chunk recovery.
- `ErrorRecoveryContent` serves all in-app full-page failures. `offline.html`
  stays standalone because it loads without the application bundle.

This reuses existing state, tokens, and recovery patterns. Tracking every unsaved
edit would touch every editor and plugin and could still miss one.

## ASCII UI preview

Bar height, order, tones, copy, and phone action placement are requirements.
ASCII spacing is illustrative.

```text
UI-01: One notice, desktop task route
+--------------------------------------------------------------------+
| (i) Kandev restarted  Reload to get live data. Unsaved...  [Reload] |
+--------------------------------------------------------------------+
| repo > Task title                                        2 PRs  ... |

UI-01: Other states, same bar
| (!) Agents are stopped  Your work is saved. [Restart Kandev][Retry] |
| (!) Agents are stopped  Restart Kandev from your terminal...        |
| (!) Agents are stopped  Ask a workspace admin to restart them...    |
| (!) Agents did not restart  Try again...    [Restart Kandev][Retry] |
| (o) Restarting agents...  Your work is saved.                       |
| (~) Connection lost  What you see may be out of date. Reconnecting..|

UI-02: Two notices, collapsed then expanded
| (!) Agents are stopped ...      [+1 more] [Restart Kandev] [Retry]  |
| (i) Kandev restarted ...                                  [Reload]  |

UI-03: Phone, 44px action beside the text
+--------------------------------------+
| (i) Kandev restarted       [ Reload ]|
|     Unsaved edits will be lost.      |
+--------------------------------------+
| = Task title                         |

UI-04: Full page, same composition on desktop and phone
                 (!)
        Kandev could not start
 Reload to try again. If it keeps failing,
        check the Kandev logs.
              [Reload]

UI-05: Route failure, navigation stays
                 (!)
          This page crashed
   The rest of Kandev still works.
   [Copy error details]  [Reload]

UI-06: Offline page
         Cannot reach Kandev
 Check that Kandev is running and your
 network is up. This page retries itself.
             [Try now]
```

## Tests

- `AC-UI-APPLICATION-RECOVERY-NOTICES-001.*` and `AC-UI-WS-CONNECTIVITY-WARNING-001.9-10`: component tests in `apps/web/components/app-status-bar/`.
- `AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.7-15`: coordinator, interaction tracker, and generation guard tests.
- `AC-UI-APPLICATION-RECOVERY-NOTICES-002.*`: `app-error-boundary.test.tsx` and `service-worker.test.ts`.

## E2E tests

- Notices: existing restart, runtime, and connectivity specs in `chromium` and
  `mobile-chrome`.
- Automatic reload: the restart specs, with touched and untouched pages.
- Full-page failures: `full-page-failures.spec.ts` and its mobile counterpart.

## Work orders

- [x] [Task 01: Show application problems in one slim bar](task-01-slim-notice-bar.md)
- [x] [Task 02: Reload an untouched page after a restart](task-02-reload-untouched-page.md)
- [x] [Task 03: Give full-page failures a clear recovery page](task-03-full-page-failures.md)

## Decisions

- 2026-12-29: During implementation of `AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.13`
  and `001.14`, the touched rule grew to include `click`, `input`, and focus in an
  embedded frame. Typing in a plugin or preview frame, and dictation, do not
  reach the page as pointer or key events. The change only prevents reloads, so
  it follows the approved rule that typed text is never lost. Repeat
  `touched-page-kept`.

- 2026-12-29: The fixed phone task header and fixed preview panels covered the
  notice and its actions. The notice region now publishes its height and that
  chrome starts below it. This follows the approved rule that notices do not
  cover navigation. Repeat `phone-notices`.

## Verification results

At `2bf76c4d58` on `main` `1373a115a3`: focused unit tests (583) and 30 desktop
and phone browser tests passed. Typecheck, lint and i18n checks passed.
The full web unit run had 13 failures in Docker, git and build tooling tests.
Twelve also fail on `main` alone, and the other passes when run alone.
`quick-terminal-recovery` "failed start" fails on `main` too with a reused
build.

## Risks

- About 160 browser test files restart the backend. Automatic reload can change
  their timing. Focused specs run locally and PR CI runs the broad suite.
- The original report is not reproduced in Vivaldi. Chromium and Brave load a
  fresh page when a closed tab is reopened. The fix does not depend on the cause.
