---
id: "02-untracked-status-ui"
specification_version: 1
title: "Explain untracked status and make the saved notice dismissible"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-008
  - REQ-WORKSPACES-TASK-ENV-MANAGER-010
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-008.5
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.5
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.6
system_design:
  - ../../specs/workspaces/system-design/task-environment-focus.md
---

# Task 02: Explain untracked status and make the saved notice dismissible

## Summary

Separate "no launch record" from "check failed" in the Environment panel, and
tell the user how to start tracking. Replace the chat banner's copy for the
save-only case and let the user dismiss it. Label the two toolbar Settings links.

## In scope

- `environment-pending.ts`: `untracked` panel status; `saved` chat mode.
- `environment-panel.tsx`: untracked copy, no Retry; `unknown` keeps Retry.
- `composer-status-notices.tsx`: saved copy, Dismiss calls
  `clearEnvironmentApplyPending(sessionId)`.
- `environment-toolbar.tsx` / `environment-group.tsx`: labeled Settings links.
- New `task.json` keys in every locale; regenerate pseudo; revert unrelated
  catalog churn.
- Update `runFreshnessIdentityJourney` and add `runFreshnessSavedNoticeJourney`.
- Review remediation: untracked copy recommends a new session and mentions
  Reset environment only where Executor settings offers it; a successful reset
  clears that environment's save signals (`clearTaskEnvironmentApplyPending`)
  and re-checks freshness; a save with no environment sets no signal; 44px
  targets on phone widths for toolbar links and notice actions; stronger
  warm-resume and Dismiss E2E assertions. The freshness identity uses the
  execution agentctl reports ready, so the client re-checks after a resume.
- Test feedback: undoing a change after a resume left the unverified chat
  warning, which has no Dismiss. An untracked answer now drops the last known
  warning, so chat shows the saved notice or nothing.

## Out of scope

- Backend changes (Task 01), reset buttons, and changes to the verified-pending
  warning.

## Acceptance

- `untracked=true` from a successful check shows the untracked copy with no
  Retry; it recommends a new session and qualifies Reset environment by
  availability. `recorded=false` without `untracked`, such as for an unbound
  workspace slot, and a failed check show unknown with Retry.
- A successful reset drops the save signals of the reset environment.
- A save without verification shows the saved notice; Dismiss removes it and it
  stays gone until the next save; a verified difference shows no Dismiss.
- Undoing a change after a resume replaces the chat warning with the
  dismissible saved notice; a failed or inconclusive check keeps the warning.
- Both toolbar links show their scope as visible text on desktop and phone.

## ASCII UI preview

Full preview: [plan.md, ASCII UI preview](plan.md#ascii-ui-preview) (UI-01,
UI-02). AC-010.5, AC-010.6, AC-008.5.

```text
UI-01 After
|                       [ext Workspace secrets]  [ext Global secrets] |
| Kandev can't compare this session's environment with your       |
| current settings, so it can't tell whether the agent has your   |
| latest changes. To track changes, start a new session. If       |
| Executor settings offers Reset environment, resetting also works |
| but may discard uncommitted work.                                |

UI-02 After
| You changed environment settings after this agent started. It    |
| may not have them until the environment is replaced. Replacing   |
| the environment may discard uncommitted work.                    |
|                                  [View environment]  [Dismiss]   |
```

Phone: same content. Links wrap under the chips. Links and actions use 44px
touch targets on phone widths and coarse pointers.

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/task/environment/environment-pending.ts","apps/web/components/task/environment/environment-pending.test.ts","apps/web/components/task/environment/environment-panel.tsx","apps/web/components/task/environment/environment-panel.test.tsx","apps/web/components/task/environment/environment-toolbar.tsx","apps/web/components/task/environment/environment-group.tsx","apps/web/components/task/chat/composer-status-notices.tsx","apps/web/components/task/chat/composer-status-notices.test.tsx","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json","apps/web/src/locales/pseudo/task.json","apps/web/e2e/tests/task/task-environment-freshness-flows.ts","apps/web/e2e/tests/task/task-environment-saved-notice-flows.ts","apps/web/e2e/tests/task/task-environment-panel-helpers.ts","docs/public/executors.md","apps/web/e2e/tests/task/task-environment-panel.spec.ts","apps/web/e2e/tests/task/mobile-task-environment-panel.spec.ts","apps/web/lib/state/slices/ui/environment-apply-actions.ts","apps/web/lib/state/slices/ui/environment-apply-actions.test.ts","apps/web/lib/state/app-state-types.ts","apps/web/hooks/domains/session/use-task-environment.ts","apps/web/e2e/tests/task/task-environment-freshness-journeys.ts","apps/web/lib/state/task-environment-freshness.ts","apps/web/components/task/environment/task-environment-freshness.test.ts","apps/web/components/task/mobile/mobile-sessions-section.tsx","apps/web/e2e/pages/session-page.ts","apps/web/lib/ws/task-environment.ts","apps/web/lib/ws/task-environment.test.ts","apps/web/lib/types/task-environment.ts","apps/web/components/task/environment/environment-remote.test.ts","apps/web/components/task/environment/environment-apply-notice.test.tsx","apps/web/e2e/tests/task/task-environment-slot-freshness.ts"],"scenarios":[{"id":"untracked-panel","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.3","AC-WORKSPACES-TASK-ENV-MANAGER-010.5","AC-WORKSPACES-TASK-ENV-MANAGER-008.5"],"owner":"02-untracked-status-ui","setup":"routed pending response environment=true recorded=false","action":"open Environment; then switch to a failed check, Retry, then a verified matching record","expected":"data-status=untracked only when the response sets untracked with new-session guidance, Reset environment qualified by Executor settings availability, and no Retry; failed check shows unknown with Retry; verified record shows current; toolbar shows Workspace secrets and Global secrets text with 44px phone targets; an unrecorded answer without untracked, such as an unbound workspace slot, stays unknown with Retry","check":"managed Playwright runFreshnessIdentityJourney, runFreshnessSlotJourney","surfaces":["desktop/untracked","phone/untracked","desktop/unknown"]},{"id":"saved-notice","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.6"],"owner":"02-untracked-status-ui","setup":"routed pending response recorded=false; save a repository binding from the panel","action":"read chat notice, click Dismiss, then trigger a visibility refresh without reloading","expected":"saved copy with View environment and Dismiss at 44px phone targets; after Dismiss no env-chat-warning; the refreshed verified pending response shows the pending warning without Dismiss","check":"managed Playwright runFreshnessSavedNoticeJourney","surfaces":["desktop/saved-notice","phone/saved-notice"]},{"id":"reset-clears-save-signal","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.6"],"owner":"02-untracked-status-ui","setup":"save signals for two sessions in env-1 and one in env-2; a save with no environment","action":"clearTaskEnvironmentApplyPending(env-1), as a successful reset does; mark a save with a null environment","expected":"only the env-2 signal remains; the null-environment save sets no signal","check":"vitest environment-apply-actions.test.ts","surfaces":[]},{"id":"phone-launch-target","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.5"],"owner":"02-untracked-status-ui","setup":"phone viewport on a task page","action":"open the sessions sheet from the sessions pill","expected":"the New session button the untracked copy points to is at least 44px tall and opens the New agent dialog","check":"pnpm e2e:run --project mobile-chrome tests/session/mobile-new-session-dialog.spec.ts tests/session/mobile-new-session-advanced-settings.spec.ts","surfaces":[]},{"id":"revert-after-resume","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.5","AC-WORKSPACES-TASK-ENV-MANAGER-010.6"],"owner":"02-untracked-status-ui","setup":"real backend; save a repository binding from the panel, then stop and resume the session","action":"remove the binding from the panel, read chat, click Dismiss","expected":"chat stays pending through the resume; after the removal the panel shows untracked and chat shows the saved notice instead of the unverified warning; Dismiss removes it","check":"managed Playwright runFreshnessRevertAfterResumeJourney; vitest task-environment-freshness.test.ts","surfaces":[]}]}
```

## Verification

Write the unit cases first and confirm they fail:
`environment-pending.test.ts` (`untracked` vs `unknown`, `saved` vs
`unverified`), `composer-status-notices.test.tsx` (Dismiss clears the save
signal; no Dismiss in `pending`), `environment-panel.test.tsx` (no Retry for
untracked; labeled toolbar links). Then update the E2E journeys. Apply the UI
review to desktop and phone captures: wrapping, touch targets, contrast and
keyboard focus on Dismiss.

- untracked-panel (AC-010.3, 010.5, 008.5): see the scenario.
- saved-notice (AC-010.6): see the scenario.
- reset-clears-save-signal (AC-010.6): see the scenario.
- revert-after-resume (AC-010.5, AC-010.6): see the scenario.
- phone-launch-target (AC-010.5): the shared phone launch helper asserts a 44px New session button; see the scenario.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/environment components/task/chat/composer-status-notices.test.tsx lib/state/slices/ui/environment-apply-actions.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/task/task-environment-panel.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-new-session-dialog.spec.ts tests/session/mobile-new-session-advanced-settings.spec.ts)
git diff --check
```

## Files likely touched

- `apps/web/components/task/environment/environment-pending.ts` and test
- `apps/web/components/task/environment/environment-panel.tsx` and test
- `apps/web/components/task/environment/environment-toolbar.tsx`
- `apps/web/components/task/environment/environment-group.tsx`
- `apps/web/components/task/chat/composer-status-notices.tsx` and test
- `apps/web/src/locales/*/task.json`
- `apps/web/e2e/tests/task/task-environment-freshness-flows.ts` and both panel specs

## Dependencies

None

## Risks

- A fresh launch can briefly answer `recorded=false` before its record write.
  Confirm in the identity journey that an automatic refresh (panel activation
  or visibility) replaces untracked with current, since there is no Retry.
- i18n generators touch unrelated catalogs; revert them.

## Parallelism

`parallel-safe`

## Inputs

- [System design: Inventory and Refresh](../../specs/workspaces/system-design/task-environment-focus.md#refresh)
- Existing freshness E2E helpers and `routePendingEnvironmentResponses`.

## Results

Six new unit cases failed first for the expected reasons, then passed. Web checks pass: vitest (4841 tests across environment, chat and state), typecheck, oxlint, i18n:check and prettier. Full `task-environment-panel.spec.ts` (chromium) and `mobile-task-environment-panel.spec.ts` (mobile-chrome) pass 13/13 each. The first saved-notice run failed because the Environment tab hid chat; the journey now re-selects the chat tab. Phone review found the notice text crowded beside two actions; actions now wrap below on phone and the capture was retaken. Review remediation: new untracked copy in every locale, reset invalidates save signals and re-checks freshness, saves without an environment set no signal, 44px targets at phone widths, and stronger E2E assertions. The freshness identity now follows the execution agentctl reports ready; without it the client never re-checked after a resume. Both full panel specs pass 13/13 on chromium and mobile-chrome.

```json
[
  {
    "id": "untracked-panel",
    "attempt": 1,
    "revision": "867600e62a+dirty",
    "digest": "0a0bb829878ec661eaf2e71a32b277e5557ad9443d54fb5225026eb0b24d22a3",
    "observed": "A failed check shows Unknown with Retry. A recorded=false answer shows the untracked explanation naming Reset environment, with no Retry. A visibilitychange refresh with a verified record shows Up to date. The toolbar links read Workspace secrets and Global secrets on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/desktop/run.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/desktop/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/fix-unknown-env/phone/run.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/phone/freshness-evidence.ndjson"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/desktop/run.log": "7f7d3bf9d85afddd521545141d2bf0ef51ddde8222c08d927eb0420489da2611",
      "~/.cache/kdev-control/runs/fix-unknown-env/desktop/freshness-evidence.ndjson": "1521f99bac2eeb79d4dad4651f5994828334a559c8f11e2db26d3a5acf7c9678",
      "~/.cache/kdev-control/runs/fix-unknown-env/phone/run.log": "7e415cade0066d5f93e93ea7706f776983d4eef5628f115fbac15a7de286b067",
      "~/.cache/kdev-control/runs/fix-unknown-env/phone/freshness-evidence.ndjson": "b791ea8166c160b15fbd3f63338c4a6455575c7f484db16f0ad0b04f03bd4e69",
      "~/.cache/kdev-control/runs/fix-unknown-env/desktop/desktop-untracked.png": "500ecc65eaa6cfac0e701b7035ca046cca13e231bc20356d8a8c7fd56104f194",
      "~/.cache/kdev-control/runs/fix-unknown-env/phone/phone-untracked.png": "013efcdcdea85f96cf7f79ca8542c8de2793f0688f071adeba80d87d31a95232",
      "~/.cache/kdev-control/runs/fix-unknown-env/desktop/desktop-unknown.png": "5cf6b89fc44733dd4e3f60cbad2e6cf1392a39eee74b7076f373ecb2174f4b82"
    },
    "verdict": "pass",
    "review": {
      "desktop/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/desktop/desktop-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "One status line explains the state and the fix; no dead-end Retry",
        "visual_verdict": "pass",
        "visual": "Copy wraps cleanly under the labeled toolbar links without clipping"
      },
      "phone/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/phone/phone-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same explanation as desktop with no extra controls",
        "visual_verdict": "pass",
        "visual": "Toolbar links fit on one row at phone width; text is readable and unclipped"
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/desktop/desktop-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failed check keeps its single Retry action",
        "visual_verdict": "pass",
        "visual": "Unchanged failed-check layout with labeled toolbar links"
      }
    }
  },
  {
    "id": "saved-notice",
    "attempt": 1,
    "revision": "867600e62a+dirty",
    "digest": "0a0bb829878ec661eaf2e71a32b277e5557ad9443d54fb5225026eb0b24d22a3",
    "observed": "After saving a binding with recorded=false, chat shows the saved-changes copy with View environment and Dismiss. Dismiss removes it. After reload with a verified pending answer, the warning is data-state=pending with no Dismiss.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/desktop/run.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/phone/run.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/desktop/run.log": "7f7d3bf9d85afddd521545141d2bf0ef51ddde8222c08d927eb0420489da2611",
      "~/.cache/kdev-control/runs/fix-unknown-env/phone/run.log": "7e415cade0066d5f93e93ea7706f776983d4eef5628f115fbac15a7de286b067",
      "~/.cache/kdev-control/runs/fix-unknown-env/desktop/desktop-saved-notice.png": "f789bd447df638b22bed95167f813b5847ac03d5186366fed5fa9292e59ffc75",
      "~/.cache/kdev-control/runs/fix-unknown-env/phone/phone-saved-notice.png": "810d284c02c3480c7fad7acd7c22578b685bb607d26fc6ab44afc4d211358844"
    },
    "verdict": "pass",
    "review": {
      "desktop/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/desktop/desktop-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two actions beside one sentence group; nothing else added",
        "visual_verdict": "pass",
        "visual": "Text and actions share one row without crowding"
      },
      "phone/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/phone/phone-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Actions move under the text instead of squeezing it",
        "visual_verdict": "pass",
        "visual": "First phone capture crowded the text into a narrow column; after max-md:basis-full the text spans the notice and actions sit below"
      }
    }
  },
  {
    "id": "untracked-panel",
    "attempt": 2,
    "revision": "867600e62a+dirty",
    "digest": "863aa78a1fe7c6cbed249f7e066dda63e3d6bffd30df0dfacfa1731a0d4ccab0",
    "observed": "A failed check shows Unknown with Retry. A recorded=false answer shows the untracked explanation naming Reset environment, with no Retry. A visibilitychange refresh with a verified record shows Up to date. The toolbar links read Workspace secrets and Global secrets on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/desktop/run.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/desktop/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/phone/run.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/phone/freshness-evidence.ndjson"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/desktop/run.log": "7a1cae579027bae39d02056dcadad014685e58324bf86778c783bba5d665d481",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/desktop/freshness-evidence.ndjson": "becfb5b1d029b7b5a1cb9e943360c7a065e3938e56e69e4c144d4fbb0d6a92fc",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/phone/run.log": "44249bee9d2459c4b92a446960141bbad629eea16333893bf0a855c31da9a108",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/phone/freshness-evidence.ndjson": "6b3254e04bc9d7b1a1242058c302ba0ef593cea4d74df67583dfb3bb2f2b1211",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/desktop/desktop-untracked.png": "6a211c7780ba2b9fa99249e0ac6cbe9779f293204de0a9da09e72732bc6c3f3c",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/phone/phone-untracked.png": "013efcdcdea85f96cf7f79ca8542c8de2793f0688f071adeba80d87d31a95232",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/desktop/desktop-unknown.png": "72ce06501fd5d28ba5a32e11379e85b66a9e469202e7de4d1d94399e461fc49b"
    },
    "verdict": "pass",
    "review": {
      "desktop/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/desktop/desktop-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "One status line explains the state and the fix; no dead-end Retry",
        "visual_verdict": "pass",
        "visual": "Copy wraps cleanly under the labeled toolbar links without clipping"
      },
      "phone/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/phone/phone-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same explanation as desktop with no extra controls",
        "visual_verdict": "pass",
        "visual": "Toolbar links fit on one row at phone width; text is readable and unclipped"
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/desktop/desktop-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failed check keeps its single Retry action",
        "visual_verdict": "pass",
        "visual": "Unchanged failed-check layout with labeled toolbar links"
      }
    },
    "resolution": "Attempt 1 omitted two E2E helpers and the public doc from the scenario inputs. The inputs were declared, the order reopened, and both journeys rerun with fresh captures against the new digest."
  },
  {
    "id": "saved-notice",
    "attempt": 2,
    "revision": "867600e62a+dirty",
    "digest": "863aa78a1fe7c6cbed249f7e066dda63e3d6bffd30df0dfacfa1731a0d4ccab0",
    "observed": "After saving a binding with recorded=false, chat shows the saved-changes copy with View environment and Dismiss. Dismiss removes it. After reload with a verified pending answer, the warning is data-state=pending with no Dismiss.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/desktop/run.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/phone/run.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/desktop/run.log": "7a1cae579027bae39d02056dcadad014685e58324bf86778c783bba5d665d481",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/phone/run.log": "44249bee9d2459c4b92a446960141bbad629eea16333893bf0a855c31da9a108",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/desktop/desktop-saved-notice.png": "a31214e92b82e63f7a8258561c7df771e83f166670e2446c64d4ac79d40f823a",
      "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/phone/phone-saved-notice.png": "810d284c02c3480c7fad7acd7c22578b685bb607d26fc6ab44afc4d211358844"
    },
    "verdict": "pass",
    "review": {
      "desktop/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/desktop/desktop-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two actions beside one sentence group; nothing else added",
        "visual_verdict": "pass",
        "visual": "Text and actions share one row without crowding"
      },
      "phone/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/attempt2/phone/phone-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Actions move under the text instead of squeezing it",
        "visual_verdict": "pass",
        "visual": "First phone capture crowded the text into a narrow column; after max-md:basis-full the text spans the notice and actions sit below"
      }
    },
    "resolution": "Attempt 1 omitted two E2E helpers and the public doc from the scenario inputs. The inputs were declared, the order reopened, and both journeys rerun with fresh captures against the new digest."
  },
  {
    "id": "untracked-panel",
    "attempt": 3,
    "revision": "6f5e97be63+dirty",
    "digest": "692630b36f3529e469ead5d793550fa4844cf399058bc7edd37b45b134814742",
    "observed": "A failed check shows Unknown with Retry. A recorded=false answer shows the new copy recommending a new session and qualifying Reset environment by Executor settings, with no Retry. A visibility refresh with a verified record shows Up to date. Toolbar links read Workspace secrets and Global secrets and are 44px tall on the phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/run.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/phone/run.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/phone/freshness-evidence.ndjson"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/run.log": "56faca8579e1eb3f64185f81a4c4055eb2ffc570c270b25ef7bc779e685bc40f",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/phone/run.log": "827f3f5b6ba214f84d4646c054a30f96688a32a823e88061f7dff774f521392c",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/freshness-evidence.ndjson": "108ff1dee1a2246d9302b964d954dc182928c3b639be80429372387df29751b0",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/phone/freshness-evidence.ndjson": "aba9dd5ce14f5b662f129f5cbb3414acd712b58c1d57acdfe39ab74ed6590e03",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/desktop-untracked.png": "0fb46027e349b710da2e1d5019fdaff5dd9a1e57832c94fbcd88f5e49f15a2b9",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/phone/phone-untracked.png": "0a10655363594c8cf46797bb4a119321e5f31c50815233451b5c49721a7e3ad9",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/desktop-unknown.png": "d3e527156f94c3fbcc190b863b6d384c623610c03ff171831794088acfd37e68"
    },
    "verdict": "pass",
    "resolution": "Review found the untracked copy pointed to a Reset control that worktree and standalone executors lack, phone-width targets were below 44px, and the Dismiss and warm-resume steps could pass from cached state. The copy, targets and journeys were updated and rerun.",
    "review": {
      "desktop/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/desktop-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "One status line states the fact, the consequence and the fix; no dead-end Retry",
        "visual_verdict": "pass",
        "visual": "Three-line copy wraps under the labeled links without clipping"
      },
      "phone/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/review/phone/phone-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same explanation as desktop with no extra controls",
        "visual_verdict": "pass",
        "visual": "Links are touch-sized on one row; copy wraps over five readable lines"
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/desktop-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failed check keeps its single Retry action",
        "visual_verdict": "pass",
        "visual": "Unchanged failed-check layout with labeled toolbar links"
      }
    }
  },
  {
    "id": "saved-notice",
    "attempt": 3,
    "revision": "6f5e97be63+dirty",
    "digest": "692630b36f3529e469ead5d793550fa4844cf399058bc7edd37b45b134814742",
    "observed": "After saving a binding with recorded=false, chat shows the saved-changes copy with View environment and Dismiss. Dismiss removes it. A visibility refresh without reload then shows the verified pending warning with no Dismiss.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/run.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/phone/run.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/run.log": "56faca8579e1eb3f64185f81a4c4055eb2ffc570c270b25ef7bc779e685bc40f",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/phone/run.log": "827f3f5b6ba214f84d4646c054a30f96688a32a823e88061f7dff774f521392c",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/desktop-saved-notice.png": "3716b899552c4570248f4f3d8e77c57a50b3c47f38fd8d31f15fbd17ca9c7d1c",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/phone/phone-saved-notice.png": "810d284c02c3480c7fad7acd7c22578b685bb607d26fc6ab44afc4d211358844"
    },
    "verdict": "pass",
    "resolution": "Review found the untracked copy pointed to a Reset control that worktree and standalone executors lack, phone-width targets were below 44px, and the Dismiss and warm-resume steps could pass from cached state. The copy, targets and journeys were updated and rerun.",
    "review": {
      "desktop/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/desktop-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two actions beside one sentence group; nothing else added",
        "visual_verdict": "pass",
        "visual": "Text and actions share one row without crowding"
      },
      "phone/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/review/phone/phone-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Actions sit under the text instead of squeezing it",
        "visual_verdict": "pass",
        "visual": "Text spans the notice; View environment and Dismiss are touch-sized and right-aligned"
      }
    }
  },
  {
    "id": "reset-clears-save-signal",
    "attempt": 1,
    "revision": "6f5e97be63+dirty",
    "digest": "692630b36f3529e469ead5d793550fa4844cf399058bc7edd37b45b134814742",
    "observed": "clearTaskEnvironmentApplyPending(env-1) leaves only the env-2 signal, and a save with no environment sets no signal. Both cases failed before the change. A ready agentctl execution now changes the freshness identity, so the client re-checks after a resume.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/review/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/review/vitest.log": "019669bed139fd92731cb5104f6972e426ef3f7cb27dd437d05ab6c972599e2c"
    },
    "verdict": "pass"
  },
  {
    "id": "untracked-panel",
    "attempt": 4,
    "revision": "9edc32e4ce+dirty",
    "digest": "fd266f7072cbfcbf86daa5840aa9f0807c0ffc9286ea2ef38f56a323173d3a66",
    "observed": "Vitest, typecheck, lint and i18n:check pass; desktop 13/13 and phone 13/13 environment journeys pass, including the untracked copy without Retry.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/vitest.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/static.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/environment-journeys.ndjson"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/vitest.log": "b3bdff7d387ef361d1389429bc506da7ed4f836f1efff35ab0fe2a062656dec3",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/static.log": "ac3a74a6261727f58f9c2dc818f293199285d0dfb2c32734238571ad23d63762",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop.log": "3dc04eb380f6243135e61b3010a75cb3cbb7a5119df7e58fee69c99ccc22d8f3",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone.log": "12d4d56847fa9ec0a9cfdccbcf3a49a35881dd972d824447301f66080eb76afe",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/freshness-evidence.ndjson": "108ff1dee1a2246d9302b964d954dc182928c3b639be80429372387df29751b0",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/freshness-evidence.ndjson": "aba9dd5ce14f5b662f129f5cbb3414acd712b58c1d57acdfe39ab74ed6590e03",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/environment-journeys.ndjson": "74a8e0c2fa6608120c645150b276b602105e5dabb88d92de09f3a8b03c9a2a59",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/environment-journeys.ndjson": "cb1e7b874419afb0a8c0caa850a2c655a1e676861952b69d52f0d068f7ca2a4f",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/desktop-untracked.png": "549b772fccbd3ef39017f6d2303608a6baa684827bb6679e59adee024c1f23ff",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/phone-untracked.png": "0a10655363594c8cf46797bb4a119321e5f31c50815233451b5c49721a7e3ad9",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/desktop-unknown.png": "daa7f9d093992b909aced0212e7762dc6fd15e53e50448558079ddc8db01f99d"
    },
    "verdict": "pass",
    "resolution": "The linked system design gained the workspace-only carry rule, and the phone New session button the untracked copy points to became a 44px target. Re-ran the task's verification on the new inputs.",
    "review": {
      "desktop/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/desktop-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "One status line states the fact, the consequence and the fix; no dead-end Retry",
        "visual_verdict": "pass",
        "visual": "Three-line copy wraps under the labeled links without clipping"
      },
      "phone/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/phone-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same explanation as desktop with no extra controls",
        "visual_verdict": "pass",
        "visual": "Links are touch-sized on one row; copy wraps over five readable lines"
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/desktop-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failed check keeps its single Retry action",
        "visual_verdict": "pass",
        "visual": "Unchanged failed-check layout with labeled toolbar links"
      }
    }
  },
  {
    "id": "saved-notice",
    "attempt": 4,
    "revision": "9edc32e4ce+dirty",
    "digest": "fd266f7072cbfcbf86daa5840aa9f0807c0ffc9286ea2ef38f56a323173d3a66",
    "observed": "The saved notice appears after a binding save and Dismiss removes it without a reload on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/vitest.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/static.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/environment-journeys.ndjson"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/vitest.log": "b3bdff7d387ef361d1389429bc506da7ed4f836f1efff35ab0fe2a062656dec3",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/static.log": "ac3a74a6261727f58f9c2dc818f293199285d0dfb2c32734238571ad23d63762",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop.log": "3dc04eb380f6243135e61b3010a75cb3cbb7a5119df7e58fee69c99ccc22d8f3",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone.log": "12d4d56847fa9ec0a9cfdccbcf3a49a35881dd972d824447301f66080eb76afe",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/freshness-evidence.ndjson": "108ff1dee1a2246d9302b964d954dc182928c3b639be80429372387df29751b0",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/freshness-evidence.ndjson": "aba9dd5ce14f5b662f129f5cbb3414acd712b58c1d57acdfe39ab74ed6590e03",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/environment-journeys.ndjson": "74a8e0c2fa6608120c645150b276b602105e5dabb88d92de09f3a8b03c9a2a59",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/environment-journeys.ndjson": "cb1e7b874419afb0a8c0caa850a2c655a1e676861952b69d52f0d068f7ca2a4f",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/desktop-saved-notice.png": "75f5f71569bcbb02a64ace4864e231c673cc8f9050fdd1390539e77741c87709",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/phone-saved-notice.png": "810d284c02c3480c7fad7acd7c22578b685bb607d26fc6ab44afc4d211358844"
    },
    "verdict": "pass",
    "resolution": "The linked system design gained the workspace-only carry rule, and the phone New session button the untracked copy points to became a 44px target. Re-ran the task's verification on the new inputs.",
    "review": {
      "desktop/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/desktop-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two actions beside one sentence group; nothing else added",
        "visual_verdict": "pass",
        "visual": "Text and actions share one row without crowding"
      },
      "phone/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/phone-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Actions sit under the text instead of squeezing it",
        "visual_verdict": "pass",
        "visual": "Text spans the notice; View environment and Dismiss are touch-sized and right-aligned"
      }
    }
  },
  {
    "id": "reset-clears-save-signal",
    "attempt": 2,
    "revision": "9edc32e4ce+dirty",
    "digest": "fd266f7072cbfcbf86daa5840aa9f0807c0ffc9286ea2ef38f56a323173d3a66",
    "observed": "Vitest covers clearing the environment's save signals after reset; journeys pass on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/vitest.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/static.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/environment-journeys.ndjson"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/vitest.log": "b3bdff7d387ef361d1389429bc506da7ed4f836f1efff35ab0fe2a062656dec3",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/static.log": "ac3a74a6261727f58f9c2dc818f293199285d0dfb2c32734238571ad23d63762",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop.log": "3dc04eb380f6243135e61b3010a75cb3cbb7a5119df7e58fee69c99ccc22d8f3",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone.log": "12d4d56847fa9ec0a9cfdccbcf3a49a35881dd972d824447301f66080eb76afe",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/freshness-evidence.ndjson": "108ff1dee1a2246d9302b964d954dc182928c3b639be80429372387df29751b0",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/freshness-evidence.ndjson": "aba9dd5ce14f5b662f129f5cbb3414acd712b58c1d57acdfe39ab74ed6590e03",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/desktop/environment-journeys.ndjson": "74a8e0c2fa6608120c645150b276b602105e5dabb88d92de09f3a8b03c9a2a59",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/phone/environment-journeys.ndjson": "cb1e7b874419afb0a8c0caa850a2c655a1e676861952b69d52f0d068f7ca2a4f"
    },
    "verdict": "pass",
    "resolution": "The linked system design gained the workspace-only carry rule, and the phone New session button the untracked copy points to became a 44px target. Re-ran the task's verification on the new inputs."
  },
  {
    "id": "phone-launch-target",
    "attempt": 1,
    "revision": "9edc32e4ce+dirty",
    "digest": "fd266f7072cbfcbf86daa5840aa9f0807c0ffc9286ea2ef38f56a323173d3a66",
    "observed": "With the old h-7 class, both phone launch journeys failed at the new assertion (received 28, expected >= 44). With h-11, 6/6 phone new-session journeys pass, and on the test instance the button measures 44px and matches the session rows.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/launch-target-red.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/launch-target-green.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/launch-target-red.log": "e54591a5d9781644d59f39051973f8f88272775d1a45774ea6a2dce7c3d096b0",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/web/launch-target-green.log": "695935c8efe55cef62c1e85c9e1b15e0485989481132e184383baa3b5811aa08"
    },
    "verdict": "pass"
  },
  {
    "id": "untracked-panel",
    "attempt": 5,
    "revision": "4429fea030+dirty",
    "digest": "fd891a57c8ef4050daa3f8f973d178c02dd75c3780549c4f0b70ba44648693ea",
    "observed": "Untracked appears only when the response sets untracked; an unbound workspace slot in upstream's slot journey and a failed check show unknown with Retry. The first E2E attempt failed because the route mock dropped the untracked field; after forwarding it, desktop 14/14 and phone 20/20 pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/vitest.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/static.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop-attempt1-mock-dropped-untracked.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone-attempt1-mock-dropped-untracked.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/vitest.log": "8cdfa3dab7169b152636c4e9a0c336403081e6ccd9de91dac526a098fe85224c",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/static.log": "f39fb766c41d609d34109037ecabb59a9af2b4d7fb01dc85275d0901a9388684",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop.log": "a9f66f772ae5c58f5d6270b69d76481e24a074b380264d9bf40a2b437f43a458",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone.log": "77e7121fc96312c5a12f75278238006d28fe2dae326538a2d1c366cdbfcc0c25",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop-attempt1-mock-dropped-untracked.log": "799a70118c82f240be4c698fbc21c2554cbcb6e991932df1ab49d38dbff8a203",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone-attempt1-mock-dropped-untracked.log": "03ca3863712ed8a7ac396f99d29f0a0dcd22b756547b1854416a62a3178ddbc5",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop/desktop-untracked.png": "53703ab04cd389b6c33fbd9c59638ad2ac6d06cc6c26535b1b5f08a0a9ce2102",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone/phone-untracked.png": "0a10655363594c8cf46797bb4a119321e5f31c50815233451b5c49721a7e3ad9",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop/desktop-unknown.png": "3667311d15a24a1b3253e18c09e07e88b5905f4d53c68e5ca7b7f3d9f56efac3"
    },
    "verdict": "pass",
    "resolution": "Rebased onto upstream main, whose workspace-slot freshness change carries the baseline only for a reattached process and reports an unbound slot as unknown. A replacement resume and a reopened workspace now carry the baseline differences-only, the pending response marks untracked sessions explicitly, and all scenarios were rerun.",
    "review": {
      "desktop/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop/desktop-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "One status line states the fact, the consequence and the fix; no dead-end Retry",
        "visual_verdict": "pass",
        "visual": "Three-line copy wraps under the labeled links without clipping"
      },
      "phone/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone/phone-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same explanation as desktop with no extra controls",
        "visual_verdict": "pass",
        "visual": "Links are touch-sized on one row; copy wraps over five readable lines"
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop/desktop-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failed check keeps its single Retry action",
        "visual_verdict": "pass",
        "visual": "Unchanged failed-check layout with labeled toolbar links"
      }
    }
  },
  {
    "id": "saved-notice",
    "attempt": 5,
    "revision": "4429fea030+dirty",
    "digest": "fd891a57c8ef4050daa3f8f973d178c02dd75c3780549c4f0b70ba44648693ea",
    "observed": "The saved notice appears after a binding save, Dismiss removes it without a reload, and a verified pending answer shows the pending warning on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/vitest.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/static.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop-attempt1-mock-dropped-untracked.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone-attempt1-mock-dropped-untracked.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/vitest.log": "8cdfa3dab7169b152636c4e9a0c336403081e6ccd9de91dac526a098fe85224c",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/static.log": "f39fb766c41d609d34109037ecabb59a9af2b4d7fb01dc85275d0901a9388684",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop.log": "a9f66f772ae5c58f5d6270b69d76481e24a074b380264d9bf40a2b437f43a458",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone.log": "77e7121fc96312c5a12f75278238006d28fe2dae326538a2d1c366cdbfcc0c25",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop-attempt1-mock-dropped-untracked.log": "799a70118c82f240be4c698fbc21c2554cbcb6e991932df1ab49d38dbff8a203",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone-attempt1-mock-dropped-untracked.log": "03ca3863712ed8a7ac396f99d29f0a0dcd22b756547b1854416a62a3178ddbc5",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop/desktop-saved-notice.png": "efccd25a2cf9a207e9d49e975d0ecfbf69a4b9fe5fde5489a608aa68c70d034b",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone/phone-saved-notice.png": "f5830cde3c90f8f5185acd0c8d3668052c58b5290e4ee35a0249ff829bae1261"
    },
    "verdict": "pass",
    "resolution": "Rebased onto upstream main, whose workspace-slot freshness change carries the baseline only for a reattached process and reports an unbound slot as unknown. A replacement resume and a reopened workspace now carry the baseline differences-only, the pending response marks untracked sessions explicitly, and all scenarios were rerun.",
    "review": {
      "desktop/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/desktop/desktop-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two actions beside one sentence group; nothing else added",
        "visual_verdict": "pass",
        "visual": "Text and actions share one row without crowding"
      },
      "phone/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone/phone-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Actions sit under the text instead of squeezing it",
        "visual_verdict": "pass",
        "visual": "Text spans the notice; View environment and Dismiss are touch-sized and right-aligned"
      }
    }
  },
  {
    "id": "reset-clears-save-signal",
    "attempt": 3,
    "revision": "4429fea030+dirty",
    "digest": "fd891a57c8ef4050daa3f8f973d178c02dd75c3780549c4f0b70ba44648693ea",
    "observed": "Vitest: clearing an environment keeps other environments' save signals and a null-environment save sets none; 1137 tests pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/vitest.log": "8cdfa3dab7169b152636c4e9a0c336403081e6ccd9de91dac526a098fe85224c"
    },
    "verdict": "pass",
    "resolution": "Rebased onto upstream main, whose workspace-slot freshness change carries the baseline only for a reattached process and reports an unbound slot as unknown. A replacement resume and a reopened workspace now carry the baseline differences-only, the pending response marks untracked sessions explicitly, and all scenarios were rerun."
  },
  {
    "id": "phone-launch-target",
    "attempt": 2,
    "revision": "4429fea030+dirty",
    "digest": "fd891a57c8ef4050daa3f8f973d178c02dd75c3780549c4f0b70ba44648693ea",
    "observed": "The phone new-session journeys pass with the 44px assertion in the shared helper.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/web/phone.log": "77e7121fc96312c5a12f75278238006d28fe2dae326538a2d1c366cdbfcc0c25"
    },
    "verdict": "pass",
    "resolution": "Rebased onto upstream main, whose workspace-slot freshness change carries the baseline only for a reattached process and reports an unbound slot as unknown. A replacement resume and a reopened workspace now carry the baseline differences-only, the pending response marks untracked sessions explicitly, and all scenarios were rerun."
  },
  {
    "id": "untracked-panel",
    "attempt": 6,
    "revision": "b801f6899c",
    "digest": "96cdaa4bf98fc4d6c106575aaba03ffee59c2cbbc278f3783e42291c0bdd0ea7",
    "observed": "Untracked shows new-session guidance without Retry; a failed check and an unbound slot show unknown with Retry; a verified record shows current, on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/vitest.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/desktop.log": "4e7a60424a02e27812d09291356d56e30c4701bc1930cacf6f62b8e125d99e81",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/phone.log": "901c4dc8cd4fc6c39ef57759bd15aaf1a1ba204c0acdbbdcf7eddad8a791c4d4",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/vitest.log": "9092f90b974b802f5694f9fa6797a7f8306f1be0404032932b05d57eaa7ed39d",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/static.log": "9d1b6b48436b971640e4dd5e0ea26a3592a50b65ee7b4b3d825e0bf622fc9a09",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/desktop/desktop-untracked.png": "53703ab04cd389b6c33fbd9c59638ad2ac6d06cc6c26535b1b5f08a0a9ce2102",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/phone/phone-untracked.png": "0a10655363594c8cf46797bb4a119321e5f31c50815233451b5c49721a7e3ad9",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/desktop/desktop-unknown.png": "4c1f015927839aaab403b59058f49e103521ffd0f5ccc4d4c26b3290dca2018b"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (38849ea314). Conflicts were additive (locale keys, one struct field, one test helper); behavior is unchanged and all scenarios were rerun.",
    "review": {
      "desktop/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/desktop/desktop-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "One short paragraph explains the state and the fix; no dead-end Retry",
        "visual_verdict": "pass",
        "visual": "Copy wraps to three lines under the labeled links without clipping"
      },
      "phone/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/phone/phone-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same explanation as desktop with no extra controls",
        "visual_verdict": "pass",
        "visual": "Links fit on one row; copy wraps over five readable lines"
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/desktop/desktop-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unbound slot keeps a single Retry action",
        "visual_verdict": "pass",
        "visual": "Status and Retry share one row under the labeled links"
      }
    }
  },
  {
    "id": "saved-notice",
    "attempt": 6,
    "revision": "b801f6899c",
    "digest": "96cdaa4bf98fc4d6c106575aaba03ffee59c2cbbc278f3783e42291c0bdd0ea7",
    "observed": "The saved notice appears after a binding save, Dismiss removes it without a reload, and a verified pending answer shows the pending warning on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/desktop.log": "4e7a60424a02e27812d09291356d56e30c4701bc1930cacf6f62b8e125d99e81",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/phone.log": "901c4dc8cd4fc6c39ef57759bd15aaf1a1ba204c0acdbbdcf7eddad8a791c4d4",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/vitest.log": "9092f90b974b802f5694f9fa6797a7f8306f1be0404032932b05d57eaa7ed39d",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/desktop/desktop-saved-notice.png": "9ffca5c89605f4657aebe9411bffcfc8535440b3b7d7a20557befabccc340434",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/phone/phone-saved-notice.png": "7bdd3c2db699f37028420208ef6c9ae7e230c7198beabdd5415585db7fa1758a"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (38849ea314). Conflicts were additive (locale keys, one struct field, one test helper); behavior is unchanged and all scenarios were rerun.",
    "review": {
      "desktop/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/desktop/desktop-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two actions beside one sentence group; nothing else added",
        "visual_verdict": "pass",
        "visual": "Text and actions share one row without crowding"
      },
      "phone/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/phone/phone-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Actions sit under the text instead of squeezing it",
        "visual_verdict": "pass",
        "visual": "Text spans the notice; both actions are right-aligned and unclipped"
      }
    }
  },
  {
    "id": "reset-clears-save-signal",
    "attempt": 4,
    "revision": "b801f6899c",
    "digest": "96cdaa4bf98fc4d6c106575aaba03ffee59c2cbbc278f3783e42291c0bdd0ea7",
    "observed": "Clearing an environment keeps other environments' save signals and a null-environment save sets none; 12783 tests pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/vitest.log": "9092f90b974b802f5694f9fa6797a7f8306f1be0404032932b05d57eaa7ed39d"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (38849ea314). Conflicts were additive (locale keys, one struct field, one test helper); behavior is unchanged and all scenarios were rerun."
  },
  {
    "id": "phone-launch-target",
    "attempt": 3,
    "revision": "b801f6899c",
    "digest": "96cdaa4bf98fc4d6c106575aaba03ffee59c2cbbc278f3783e42291c0bdd0ea7",
    "observed": "The phone new-session journeys pass with the 44px assertion in the shared helper.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/web/phone.log": "901c4dc8cd4fc6c39ef57759bd15aaf1a1ba204c0acdbbdcf7eddad8a791c4d4"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (38849ea314). Conflicts were additive (locale keys, one struct field, one test helper); behavior is unchanged and all scenarios were rerun."
  },
  {
    "id": "untracked-panel",
    "attempt": 7,
    "revision": "41fb7de894",
    "digest": "8c01169b85c2306d5f18726ee22e45f60750d0bc04ec9747740df651fac0d14a",
    "observed": "Untracked shows new-session guidance without Retry; a failed check and an unbound slot show unknown with Retry; a verified record shows current, on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/vitest.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/desktop.log": "1fe866d4ee565479adf516c55564ded7972df02695f26735efe4c45de9d38657",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/phone.log": "a6f80c60fa40eba64f297d9fa20751b61a1d212c0eaf44043e5e0825e560f2a2",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/vitest.log": "e1ffbb00a406ae4b0a7c856870a6a17a7b489669848e26679d52c0c0efb22508",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/static.log": "6ccee764922380894ff756037ad9d7666c2807a13093d2b0e35b430ad1b2a452",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/desktop/desktop-untracked.png": "d523b5c639f7a9470c338c874ecef746cb39159763a949faead9e11c82f949ef",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/phone/phone-untracked.png": "0a10655363594c8cf46797bb4a119321e5f31c50815233451b5c49721a7e3ad9",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/desktop/desktop-unknown.png": "57866d9caacacbc67627a59097336b6ee5bbb5c673f06b4b52d3c9018c148719"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (902f6d2ae4) without conflicts, and an untracked answer now clears the last known chat warning. All scenarios were rerun.",
    "review": {
      "desktop/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/desktop/desktop-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "One short paragraph explains the state and the fix; no dead-end Retry",
        "visual_verdict": "pass",
        "visual": "Copy wraps to three lines under the labeled links without clipping"
      },
      "phone/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/phone/phone-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same explanation as desktop with no extra controls",
        "visual_verdict": "pass",
        "visual": "Links fit on one row; copy wraps over five readable lines"
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/desktop/desktop-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unbound slot keeps a single Retry action",
        "visual_verdict": "pass",
        "visual": "Status and Retry share one row under the labeled links"
      }
    }
  },
  {
    "id": "saved-notice",
    "attempt": 7,
    "revision": "41fb7de894",
    "digest": "8c01169b85c2306d5f18726ee22e45f60750d0bc04ec9747740df651fac0d14a",
    "observed": "The saved notice appears after a binding save, Dismiss removes it without a reload, and a verified pending answer shows the pending warning on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/desktop.log": "1fe866d4ee565479adf516c55564ded7972df02695f26735efe4c45de9d38657",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/phone.log": "a6f80c60fa40eba64f297d9fa20751b61a1d212c0eaf44043e5e0825e560f2a2",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/vitest.log": "e1ffbb00a406ae4b0a7c856870a6a17a7b489669848e26679d52c0c0efb22508",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/desktop/desktop-saved-notice.png": "f4a4232cd4668efed8a7eba6c7259a2ec898878bfc09915a6d872411ce0079cc",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/phone/phone-saved-notice.png": "7bdd3c2db699f37028420208ef6c9ae7e230c7198beabdd5415585db7fa1758a"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (902f6d2ae4) without conflicts, and an untracked answer now clears the last known chat warning. All scenarios were rerun.",
    "review": {
      "desktop/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/desktop/desktop-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two actions beside one sentence group; nothing else added",
        "visual_verdict": "pass",
        "visual": "Text and actions share one row without crowding"
      },
      "phone/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/phone/phone-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Actions sit under the text instead of squeezing it",
        "visual_verdict": "pass",
        "visual": "Text spans the notice; both actions are right-aligned and unclipped"
      }
    }
  },
  {
    "id": "reset-clears-save-signal",
    "attempt": 5,
    "revision": "41fb7de894",
    "digest": "8c01169b85c2306d5f18726ee22e45f60750d0bc04ec9747740df651fac0d14a",
    "observed": "Clearing an environment keeps other environments' save signals and a null-environment save sets none; the unit test passes.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/vitest.log": "e1ffbb00a406ae4b0a7c856870a6a17a7b489669848e26679d52c0c0efb22508"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (902f6d2ae4) without conflicts, and an untracked answer now clears the last known chat warning. All scenarios were rerun."
  },
  {
    "id": "phone-launch-target",
    "attempt": 4,
    "revision": "41fb7de894",
    "digest": "8c01169b85c2306d5f18726ee22e45f60750d0bc04ec9747740df651fac0d14a",
    "observed": "The phone new-session journeys pass with the 44px assertion in the shared helper.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/phone-session.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/phone-session.log": "10222828ddf3df73b9bc3a9941cb4d8645824b3aac21801f09cff19f1fe91d43"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (902f6d2ae4) without conflicts, and an untracked answer now clears the last known chat warning. All scenarios were rerun."
  },
  {
    "id": "revert-after-resume",
    "attempt": 1,
    "revision": "41fb7de894",
    "digest": "8c01169b85c2306d5f18726ee22e45f60750d0bc04ec9747740df651fac0d14a",
    "observed": "Before the fix chat showed the unverified warning after the removal; now it stays pending through the resume, shows the saved notice after the removal and Dismiss removes it, on desktop and phone. Failed and inconclusive checks keep the warning.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/red-desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/vitest.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/red-desktop.log": "5c9cdf2fd29830c861e70d19e8072d59389372b7684ada9e0c2b9afd2a523be8",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/desktop.log": "1fe866d4ee565479adf516c55564ded7972df02695f26735efe4c45de9d38657",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/phone.log": "a6f80c60fa40eba64f297d9fa20751b61a1d212c0eaf44043e5e0825e560f2a2",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/vitest.log": "e1ffbb00a406ae4b0a7c856870a6a17a7b489669848e26679d52c0c0efb22508",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/web/static.log": "6ccee764922380894ff756037ad9d7666c2807a13093d2b0e35b430ad1b2a452"
    },
    "verdict": "pass"
  },
  {
    "id": "untracked-panel",
    "attempt": 8,
    "revision": "f160a9b7e9",
    "digest": "3feca1a524e2f4d2a71afd369f7b6cf541b9c39c077122151eff73599d5c985c",
    "observed": "Untracked shows new-session guidance without Retry; a failed check and an unbound slot show unknown with Retry; a verified record shows current, on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/vitest.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/desktop.log": "77542d48d43693f3fb4452ac8deee4967e327b229543f7f394a1058c3b9970e7",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/phone.log": "8a0b8e232ced62f02769b6a671ff808f39d3e6e2cee62d6295fbc1ce9a15e649",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/vitest.log": "8dd592f884d4f0eb30e365e5b3fc8776505fcafeccbe12d576cfd081fff0279d",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/static.log": "7bbc53a1d6aad7f9f34f014b0feacdb319e420153a037385ab07858807275e5b",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/desktop/desktop-untracked.png": "ff82a505a5269a7ab53cc3c320b092ea5943f402a0c11f81e27c617f4d0d3802",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/phone/phone-untracked.png": "0a10655363594c8cf46797bb4a119321e5f31c50815233451b5c49721a7e3ad9",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/desktop/desktop-unknown.png": "c98a2958bef7547ca02cce470ada12e811cd919612191f3daa5cac28b97e5e3d"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed reset, Sandbox resume and record handling. All scenarios were rerun on the fixed code.",
    "review": {
      "desktop/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/desktop/desktop-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "One short paragraph explains the state and the fix; no dead-end Retry",
        "visual_verdict": "pass",
        "visual": "Copy wraps to three lines under the labeled links without clipping"
      },
      "phone/untracked": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/phone/phone-untracked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same explanation as desktop with no extra controls",
        "visual_verdict": "pass",
        "visual": "Links fit on one row; copy wraps over five readable lines"
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/desktop/desktop-unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unbound slot keeps a single Retry action",
        "visual_verdict": "pass",
        "visual": "Status and Retry share one row under the labeled links"
      }
    }
  },
  {
    "id": "saved-notice",
    "attempt": 8,
    "revision": "f160a9b7e9",
    "digest": "3feca1a524e2f4d2a71afd369f7b6cf541b9c39c077122151eff73599d5c985c",
    "observed": "The saved notice appears after a binding save, Dismiss removes it without a reload, and a verified pending answer shows the pending warning on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/desktop.log": "77542d48d43693f3fb4452ac8deee4967e327b229543f7f394a1058c3b9970e7",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/phone.log": "8a0b8e232ced62f02769b6a671ff808f39d3e6e2cee62d6295fbc1ce9a15e649",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/vitest.log": "8dd592f884d4f0eb30e365e5b3fc8776505fcafeccbe12d576cfd081fff0279d",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/desktop/desktop-saved-notice.png": "251507c1c201b2e17157fcf2786649bc9c58baef5c56842125dac00287cc1909",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/phone/phone-saved-notice.png": "7bdd3c2db699f37028420208ef6c9ae7e230c7198beabdd5415585db7fa1758a"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed reset, Sandbox resume and record handling. All scenarios were rerun on the fixed code.",
    "review": {
      "desktop/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/desktop/desktop-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two actions beside one sentence group; nothing else added",
        "visual_verdict": "pass",
        "visual": "Text and actions share one row without crowding"
      },
      "phone/saved-notice": {
        "capture": "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/phone/phone-saved-notice.png",
        "simplicity_verdict": "pass",
        "simplicity": "Actions sit under the text instead of squeezing it",
        "visual_verdict": "pass",
        "visual": "Text spans the notice; both actions are right-aligned and unclipped"
      }
    }
  },
  {
    "id": "reset-clears-save-signal",
    "attempt": 6,
    "revision": "f160a9b7e9",
    "digest": "3feca1a524e2f4d2a71afd369f7b6cf541b9c39c077122151eff73599d5c985c",
    "observed": "Clearing an environment keeps other environments' save signals and a null-environment save sets none; the unit test passes.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/vitest.log": "8dd592f884d4f0eb30e365e5b3fc8776505fcafeccbe12d576cfd081fff0279d"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed reset, Sandbox resume and record handling. All scenarios were rerun on the fixed code."
  },
  {
    "id": "phone-launch-target",
    "attempt": 5,
    "revision": "f160a9b7e9",
    "digest": "3feca1a524e2f4d2a71afd369f7b6cf541b9c39c077122151eff73599d5c985c",
    "observed": "The phone new-session journeys pass with the 44px assertion in the shared helper.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/phone-session.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/phone-session.log": "2b091450b45f9fc2c5dbe2e2920f3461642a84f305ab615d71868a9e5f15b469"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed reset, Sandbox resume and record handling. All scenarios were rerun on the fixed code."
  },
  {
    "id": "revert-after-resume",
    "attempt": 2,
    "revision": "f160a9b7e9",
    "digest": "3feca1a524e2f4d2a71afd369f7b6cf541b9c39c077122151eff73599d5c985c",
    "observed": "Before the fix chat showed the unverified warning after the removal; now it stays pending through the resume, shows the saved notice after the removal and Dismiss removes it, on desktop and phone. Failed and inconclusive checks keep the warning.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/red-desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/desktop.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/phone.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/vitest.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/red-desktop.log": "5c9cdf2fd29830c861e70d19e8072d59389372b7684ada9e0c2b9afd2a523be8",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/desktop.log": "77542d48d43693f3fb4452ac8deee4967e327b229543f7f394a1058c3b9970e7",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/phone.log": "8a0b8e232ced62f02769b6a671ff808f39d3e6e2cee62d6295fbc1ce9a15e649",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/vitest.log": "8dd592f884d4f0eb30e365e5b3fc8776505fcafeccbe12d576cfd081fff0279d",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/web/static.log": "7bbc53a1d6aad7f9f34f014b0feacdb319e420153a037385ab07858807275e5b"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed reset, Sandbox resume and record handling. All scenarios were rerun on the fixed code."
  }
]
```
