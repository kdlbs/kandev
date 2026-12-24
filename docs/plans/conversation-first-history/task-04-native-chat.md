---
id: "04-native-chat"
specification_version: 1
title: Activate conversation-first native chat
status: in_progress
wave: 5
depends_on: ["00-baseline", "01-projection", "02-reconciliation", "03-inspection"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-CONVERSATION-FIRST-001
acceptance_criteria:
  - AC-UI-CONVERSATION-FIRST-001.3
  - AC-UI-CONVERSATION-FIRST-001.4
  - AC-UI-CONVERSATION-FIRST-001.5
  - AC-UI-CONVERSATION-FIRST-001.6
  - AC-UI-CONVERSATION-FIRST-001.7
  - AC-UI-CONVERSATION-FIRST-001.8
  - AC-UI-CONVERSATION-FIRST-001.9
  - AC-UI-CONVERSATION-FIRST-001.10
  - AC-UI-CONVERSATION-FIRST-001.11
  - AC-UI-CONVERSATION-FIRST-001.12
  - AC-UI-CONVERSATION-FIRST-001.13
  - AC-UI-CONVERSATION-FIRST-001.14
system_design:
  - ../../specs/ui/system-design/conversation-first-history.md
---

# Task 04: Activate conversation-first native chat

## Summary

Switch direct task boot and compact native chat together. Keep inspection,
navigation, keyboard focus and scroll ownership intact on desktop and phone.

## In scope

Negotiate partial history in the served shell, defer unsupported web enrichment, prevent concurrent raw startup
loads, render summaries directly and preserve completed-turn and permission
controls. Keep partial pages out of the visible transcript until positioned.
Switch every reader in Task 02's audited Consumer migration inventory, including
hidden panel rechecks and recovery. In `completed-turns.ts` require positive
group eligibility and contiguous prompt-to-answer coverage. Handle underfill,
upward reader intent and pinned prompts. Connect Task 03 navigation and
disclosures. Align compact-activity, history freshness and
prompt visibility design notes with the activated path, retaining raw rules.

## Out of scope

Changing the composer, raw plugin lists, live agent execution or stored output.

## Acceptance

1. Entry and switch meet the frame budget from first reveal with no hidden
   raw history drain, including when a panel becomes measurable late.
2. Live and reconnected groups preserve actionable controls and reader intent.
3. Targeted navigation and disclosure work through paging, error and switch
   without loading unrelated groups or moving focus away from the reader.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview). UI-01 (.3-.4, .6-.8, .11-.14) entry and UI-02 (.5, .9-.10)
inspection share the same single scrolling column on desktop and phone.

```text
UI-01: Loading... -> Latest response
                     > 300 tools   Testing
                     Permission request [Review]
UI-02: v 300 tools   Testing
         Loading... | Unavailable [Retry]
         > Run checks [Show output]
         [Older operations]
       [Composer                Send]
```

Only the composer is fixed here. Retain full-height mobile entry, safe areas,
44px touch targets and single-line summary; labels are illustrative.

## Scenarios

```json
{"version":1,"inputs":[
".changelog/pr-6176.json",
"docs/decisions/2026-12-23-conversation-first-history.md",
"apps/web/e2e/helpers/unread-divider.ts",
"apps/web/components/task/dockview-panel-content.tsx","apps/web/components/task/dockview-panel-content.todos.test.tsx",
"apps/web/index.html","apps/web/src/main.tsx","apps/web/components/task/task-layout.tsx","apps/web/hooks/use-responsive-breakpoint.ts","apps/web/lib/layout/panel-portal-host.tsx","apps/web/lib/state/app-state-types.ts","apps/web/lib/state/hydration/hydrator-session-freshness.test.ts",
"apps/backend/internal/webapp/handler.go","apps/backend/internal/webapp/dev_handler.go","apps/backend/internal/webapp/payload.go","apps/backend/internal/webapp/handler_gzip_test.go","apps/backend/internal/backendapp/boot_state.go",
"apps/web/components/task/chat/transcript-auto-scroll.ts","apps/web/components/task/chat/transcript-auto-scroll.test.ts","apps/web/lib/session-unread-divider.test.ts",
"apps/web/components/task/chat/projected-chat.ts","apps/web/components/task/preview-plan-recovery.tsx","apps/web/e2e/tests/chat/conversation-first-cases.ts","apps/web/lib/session-unread-divider.ts",
"apps/web/components/task/chat/timeline-inspection.tsx","apps/web/components/task/chat/messages/activity-label.ts","apps/web/components/task/chat/use-prompt-history-pages.ts","apps/web/hooks/domains/session/load-message-window.ts","apps/web/components/task/chat/messages/turn-group-message.test.tsx",
"apps/web/lib/state/slices/session/timeline.ts","apps/web/lib/state/slices/session/session-slice.ts","apps/web/lib/types/session-timeline.ts",
"apps/backend/internal/backendapp/gateway.go","apps/backend/internal/task/service/service.go","apps/backend/internal/task/service/service_events.go","apps/backend/internal/task/service/timeline_activity.go","apps/backend/internal/task/service/timeline_live.go","apps/backend/internal/task/repository/sqlite/timeline.go",
"apps/web/e2e/tests/chat/conversation-first-frame.ts","apps/web/e2e/tests/chat/conversation-first-traffic.ts",
"apps/web/hooks/use-continue-turn-error.ts","apps/web/components/task/chat/messages/action-message-state.ts","apps/web/components/task/chat/background-work/wakeup-chip.tsx","apps/web/hooks/use-message-navigation.ts","apps/web/lib/ws/handlers/turns.ts","apps/web/lib/ws/handlers/empty-turn-notice.ts","apps/web/components/task/chat/message-renderer.tsx","apps/web/hooks/domains/session/use-clarification-group.ts","apps/web/hooks/use-late-clarification-message.ts","apps/web/components/task/chat/messages/use-assistant-sandbox-references.ts","apps/web/components/task/chat/messages/assistant-sandbox-references.ts","apps/web/components/task/chat/messages/git-push-error-dismiss-button.tsx",
"apps/web/hooks/domains/session/compact-reader-parity.test.tsx","apps/web/hooks/use-continue-turn-error.test.tsx","apps/web/hooks/use-message-navigation.test.ts","apps/web/lib/ws/handlers/turns.test.ts","apps/web/lib/ws/handlers/empty-turn-notice.test.ts","apps/web/components/task/chat/message-renderer.test.tsx","apps/web/hooks/use-late-clarification-message.refresh.test.tsx",
"apps/backend/internal/task/repository/interface.go","apps/backend/internal/task/repository/sqlite/message_turn_window.go","apps/backend/internal/task/repository/sqlite/timeline_test.go","apps/backend/internal/task/dto/dto.go","apps/web/hooks/processed-message-filtering.ts","apps/web/hooks/processed-message-filtering.test.ts","apps/web/hooks/domains/session/use-session-messages.test.ts","apps/web/lib/state/slices/session/types.ts",
"apps/web/components/task/chat/messages/tool-subagent-message.tsx","apps/web/components/task/chat/messages/activity-disclosure.tsx","apps/web/components/task/chat/timeline-inspection.test.tsx","apps/web/components/task/chat/tiptap-input.tsx","apps/web/components/task/chat/use-drain-older-messages.ts","apps/web/components/task/chat/use-drain-older-messages.test.ts","apps/web/hooks/domains/session/use-session-search.test.ts","apps/web/components/task/chat/messages/tool-subagent-message.nested.test.tsx",
"apps/web/lib/ssr/session-page-state.ts","apps/web/lib/ssr/session-page-state.test.ts","apps/web/src/boot-payload.ts","apps/web/lib/state/hydration/hydrator.ts","apps/web/hooks/use-task-pending-input.ts","apps/web/hooks/use-task-pending-input.test.tsx","apps/web/components/task/chat/message-history.ts","apps/web/components/task/chat/message-history.test.ts","apps/web/components/task/dockview-todo-panel-sync.ts","apps/web/components/task/dockview-todo-panel-sync.test.ts","apps/web/components/task/todos-panel-content.tsx","apps/web/components/session/prepare-progress.tsx","apps/web/components/session/prepare-progress.test.tsx",
"apps/web/components/task/new-session-dialog.tsx","apps/web/components/task/new-session-dialog.test.tsx","apps/web/components/task/new-subtask-dialog.tsx","apps/web/components/task/new-subtask-dialog.test.tsx","apps/web/hooks/use-prompt-suggestion.ts","apps/web/hooks/use-prompt-suggestion.test.ts","apps/web/hooks/domains/session/use-automatic-recovery-chat-owner.ts","apps/web/components/task/chat/messages/action-message-recovery-history.tsx","apps/web/components/task/chat/messages/agent-status.tsx","apps/web/components/task/chat/messages/agent-status.test.ts","apps/web/components/task/chat/completed-turns.ts","apps/web/components/task/chat/completed-turns.test.ts",
"apps/web/components/task/chat/message-list-native.test.tsx","apps/web/components/task/chat/message-list-native-scroll.test.ts","apps/web/hooks/domains/session/use-session-messages.live-refresh.test.tsx",
"apps/web/e2e/tests/chat/conversation-baseline.spec.ts","apps/web/e2e/tests/chat/compact-activity.spec.ts","apps/web/e2e/tests/chat/mobile-compact-activity.spec.ts","apps/web/e2e/tests/chat/compact-activity-helpers.ts","apps/web/e2e/tests/chat/completed-turn-helpers.ts","apps/web/e2e/tests/chat/message-pagination.spec.ts","apps/web/e2e/tests/chat/mobile-message-pagination.spec.ts","apps/web/e2e/tests/chat/message-pagination-helpers.ts","apps/web/e2e/tests/chat/unread-divider.spec.ts","apps/web/e2e/tests/chat/mobile-unread-divider.spec.ts","apps/web/e2e/tests/chat/subagent.spec.ts","apps/web/e2e/tests/chat/mobile-subagent.spec.ts","apps/web/e2e/tests/chat/reverse-search-focus.spec.ts","apps/web/e2e/tests/chat/mobile-reverse-search-focus.spec.ts",
"apps/backend/internal/task/repository/sqlite/message.go","apps/backend/internal/task/service/service_messages.go","apps/backend/internal/task/service/timeline.go","apps/backend/internal/task/service/timeline_test.go","apps/backend/internal/task/handlers/message_handlers.go","apps/backend/internal/task/handlers/timeline.go","apps/backend/internal/task/handlers/timeline_test.go","apps/backend/internal/task/service/testdata/timeline.json",
"apps/web/hooks/chat-activity.ts","apps/web/hooks/chat-activity.test.ts","apps/web/hooks/domains/session/use-session-messages.ts","apps/web/hooks/domains/session/use-session-timeline.ts","apps/web/hooks/domains/session/use-session-timeline.test.ts","apps/web/hooks/domains/session/timeline-pages.ts","apps/web/lib/api/domains/session-api.ts","apps/web/lib/ws/handlers/messages.ts","apps/web/lib/ws/handlers/messages.test.ts",
"apps/backend/internal/backendapp/boot_state_task_detail.go","apps/backend/internal/backendapp/boot_timeline_test.go","apps/web/components/task/chat/use-chat-panel-state.ts","apps/web/hooks/use-processed-messages.ts","apps/web/components/task/chat/message-list-native.tsx","apps/web/components/task/chat/message-list-native-scroll.ts","apps/web/components/task/chat/messages/turn-group-message.tsx","apps/web/components/task/task-chat-panel.tsx","apps/web/hooks/domains/session/use-session-search.ts","apps/web/hooks/use-lazy-load-messages.ts","apps/web/e2e/helpers/seed-session-messages.ts","apps/web/e2e/tests/chat/reading-stability-helpers.ts","apps/web/e2e/tests/chat/conversation-first-helpers.ts","apps/web/e2e/tests/chat/conversation-first.spec.ts","apps/web/e2e/tests/chat/mobile-conversation-first.spec.ts","apps/web/components/task/chat/messages/use-assistant-sandbox-references.test.tsx","apps/web/components/task/desktop-layout-loader.tsx","apps/web/e2e/helpers/session-entry-recovery.ts","apps/web/e2e/tests/chat/conversation-first-journeys.ts","apps/web/hooks/domains/session/use-session-timeline.legacy.test.ts","apps/web/e2e/playwright.config.ts"
],"scenarios":[
{"id":"short-entry","owner":"04-native-chat","cadence":"integrated","ac":["AC-UI-CONVERSATION-FIRST-001.3"],"setup":"Task 00 short-before direct URL fixtures with 2 and 50 prose rows","action":"Repeat five cold Chromium navigations per fixture on candidate with identical conditions","expected":"For each size, candidate median minus baseline median is at most 100 ms; correct initial target every time","check":"Managed running reload short direct-load case with identical frame sampler and recorded medians; inspect UI-01","surfaces":["desktop/short-direct","desktop/full-boot-window"]},
{"id":"no-raw-dependency","owner":"04-native-chat","cadence":"integrated","ac":["AC-UI-CONVERSATION-FIRST-001.4","AC-UI-CONVERSATION-FIRST-001.7","AC-UI-CONVERSATION-FIRST-001.9","AC-UI-CONVERSATION-FIRST-001.12","AC-UI-CONVERSATION-FIRST-001.13","AC-UI-CONVERSATION-FIRST-001.14"],"setup":"Task 02 audit matrix, first absent raw history then only one unrelated live row and historyInitialized false","action":"Exercise compact selectors, action handlers and turn completion with unfiltered raw requests rejected","expected":"All audited readers match hydrated controls without raw hydration, stale decisions, phantom notices or stuck tools","check":"Vitest compact-reader-parity.test.tsx with real store handlers and transport spies plus Task 02 audit reconciliation","surfaces":[]},
{"id":"running-reload","owner":"04-native-chat","cadence":"integrated","ac":["AC-UI-CONVERSATION-FIRST-001.3","AC-UI-CONVERSATION-FIRST-001.4","AC-UI-CONVERSATION-FIRST-001.6","AC-UI-CONVERSATION-FIRST-001.7","AC-UI-CONVERSATION-FIRST-001.8","AC-UI-CONVERSATION-FIRST-001.12"],"setup":"Repeat baseline with pending permission, early unrelated live event and delayed panel restore","action":"Reload, switch away and back, scroll up during refresh, reconnect and settle, fail and retry entry","expected":"First visible target correct, passive drift at most 1 CSS px on every frame, no eager member traffic, one reachable pending action, live lag at most one second","check":"Managed running reload on both projects, frame probe from document start, boot and wire assertions, UI review","surfaces":["desktop/cold","phone/cold","desktop/live","phone/live","desktop/switched","phone/switched","desktop/reader","phone/reader","desktop/retry","phone/retry","desktop/empty","phone/empty"]},
{"id":"inspect-recover","owner":"04-native-chat","cadence":"integrated","ac":["AC-UI-CONVERSATION-FIRST-001.5","AC-UI-CONVERSATION-FIRST-001.9","AC-UI-CONVERSATION-FIRST-001.10"],"setup":"Task and Quick Chat with growing group, 300 direct children, nested search hit and unrelated sibling","action":"Expand, fail and retry, page during appends, open output, collapse, navigate to nested hit, jump to start and switch","expected":"Only selected path loads, latest child action visible when closed, output waits, focus returns, stale pages ignored, correct target visible","check":"Managed inspect and recover, scoped network counts, keyboard and touch, UI review","surfaces":["desktop/expanded","phone/expanded","desktop/member-error","phone/member-error","desktop/target","phone/target","desktop/quick-chat","phone/quick-chat","desktop/nested","phone/nested"]},
{"id":"reader-parity","owner":"04-native-chat","cadence":"integrated","ac":["AC-UI-CONVERSATION-FIRST-001.11","AC-UI-CONVERSATION-FIRST-001.12","AC-UI-CONVERSATION-FIRST-001.13","AC-UI-CONVERSATION-FIRST-001.14"],"setup":"Partial successful turn, protected mixed outcomes, prompt duplicates, setup and todo records outside window","action":"Join pages, inspect completed work, open todo and setup, recall prompt, open dialogs, then recover","expected":"Only complete eligible work folds; pending, prompts, progress, recovery and agent state match raw control","check":"Managed reader parity on both layouts, UI review and focused consumer tests","surfaces":["desktop/fold","phone/fold","desktop/prompts","phone/prompts","desktop/progress","phone/progress"]},
{"id":"boot-compatibility","owner":"04-native-chat","ac":["AC-UI-CONVERSATION-FIRST-001.3","AC-UI-CONVERSATION-FIRST-001.7","AC-UI-CONVERSATION-FIRST-001.8"],"setup":"Previous client hydration fixture and current client against raw server fixture","action":"Replay both deferred builders and old boot, subscribe, fail then retry","expected":"Previous reader requests raw history, new reader respects old raw generation; no false initialized empty or double fetch","check":"TestBootTimeline and session-page-state deferred history fixtures using base hydration logic and wire assertions","surfaces":[]}
]}
```

## Verification

Highest risk: the last frame looks correct but a partial window was visible
first. Install a frame sampler before navigation using the reading stability
helpers; record first painted row IDs, target offsets and bottom gap through
settlement. Fail on any wrong initial target or passive deviation above 1px
from baseline, not just adjacent-frame changes. Separate intentional user
scroll and viewport resize; include passive live reflow. Exercise saved, latest, explicit and unread
placements, group-only underfill, entry failure with and without cache,
clarification, and older prepends. Check zero member requests before intent
and no duplicate raw boot/WS payload. Repeat Task 00's five cold runs on
the same host with 300 and 2,000 calls; compare to the recorded Chromium
baseline and require fewer transferred history
bytes and lower median time to correctly placed content for tool-heavy entry.
For each short fixture record all five cold navigation-to-correct-paint
samples, both medians and their difference. Reject missing samples or more
than 100 ms regression on **either** size. Stop activation on failure;
evaluate complete prose-only boot up to 50 rows as described in the ADR
and rerun both mixed-version and placement checks before proceeding.

For `no-raw-dependency`, repeat the Task 02 audit against the activated
code and attach the reconciled dispositions. Fail any unresolved reader
or reliance on raw initialization. Exercise retry/accepted continuation,
stamp-matched reboot, cancellation followed by a newer prompt, previous/next
prompt IDs, foreground settlement versus detached jobs, subagent and command
empty-notice suppression, clarification siblings and late answers. Include
sandbox reference resolution and push-error dismissal. Assert no raw drain
or raw hydration flag change; user-only reads and scoped lookups are allowed.
Recheck affected contributor evidence after switching selectors.

Replay Task 01's 600-event stream while paging and measure receipt-to-paint
lag on the active header. Check every update or its superseding state within
one second, no normal conflicts and no lost permission. Test first-member
deletion, surviving nested target, empty entry, cached failure and a mixed
failed/cancelled turn. Confirm completed-turn helpers run via both compact
activity specs. Exercise both mixed-version fixtures before enabling.

Inspect desktop and phone captures against UI-01/02, including member loading,
failure, focus, touch geometry, safe-area and document overflow. Keep frame
samples, wire counts, screenshots and command receipts privately per attempt.
Update input lists for actual files, including locale catalogs, before proof.

```bash
(cd apps/backend && go test -trimpath ./internal/backendapp -run '^TestBootTimeline')
rg -n 'bySession|historyInitialized|listTaskSessionMessages|requestOlderMessages|useSessionMessages|useDrainOlderMessages' apps/web -g '*.{ts,tsx}' -g '!*.test.*' -g '!**/e2e/**'
(cd apps && pnpm --filter @kandev/web exec vitest run hooks/domains/session/compact-reader-parity.test.tsx hooks/use-continue-turn-error.test.tsx hooks/use-message-navigation.test.ts lib/ws/handlers/turns.test.ts lib/ws/handlers/empty-turn-notice.test.ts components/task/chat/message-renderer.test.tsx hooks/use-late-clarification-message.refresh.test.tsx)
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/message-list-native.test.tsx components/task/chat/message-list-native-scroll.test.ts hooks/domains/session/use-session-messages.live-refresh.test.tsx lib/ssr/session-page-state.test.ts hooks/use-task-pending-input.test.tsx components/task/chat/message-history.test.ts components/task/dockview-todo-panel-sync.test.ts components/session/prepare-progress.test.tsx components/task/new-session-dialog.test.tsx components/task/new-subtask-dialog.test.tsx hooks/use-prompt-suggestion.test.ts components/task/chat/messages/agent-status.test.ts components/task/chat/completed-turns.test.ts)
(cd apps && pnpm --filter @kandev/web typecheck)
(cd apps/web && pnpm e2e:run --project chromium tests/chat/conversation-first.spec.ts tests/chat/compact-activity.spec.ts tests/chat/message-pagination.spec.ts tests/chat/unread-divider.spec.ts tests/chat/subagent.spec.ts tests/chat/reverse-search-focus.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-conversation-first.spec.ts tests/chat/mobile-compact-activity.spec.ts tests/chat/mobile-message-pagination.spec.ts tests/chat/mobile-unread-divider.spec.ts tests/chat/mobile-subagent.spec.ts tests/chat/mobile-reverse-search-focus.spec.ts)
git diff --check
```

## Files likely touched

`boot_state_task_detail.go`, `use-chat-panel-state.ts`, `use-processed-messages.ts`,
native list, scroll and disclosure files, session search, locales and shared
E2E helpers listed above. Add a boot regression named `TestBootTimeline`.

## Dependencies

00-baseline for comparisons, 01-projection for reads, 02-reconciliation for
consumer data and 03-inspection for the opt-in disclosure and navigation.

## Risks

Avoid accidentally enabling both loaders in secondary panels. Old raw
offsets may have no surviving target; preserve the existing fallback.

## Parallelism

`sequential`

## Inputs

Design Placement and Inspection, compact activity and transcript auto-scroll
contracts, shared mobile and desktop activity fixtures.

## Resume

```json
{"progress":"All work orders have current receipts and the integrated browser matrices pass.","files":"Timeline projection, client timeline state, boot, inspection, navigation and browser journeys.","evidence":"Private conversation-first-52LLGmKP/r4; see Results.","remaining":"Publication and CI. Delayed panel restore has no separate case.","next":"Open the pull request and monitor CI."}
```

## Results

Local working tree over `4852921e10`. The focused Go boot tests, frontend
type-check and changed-file lint passed. The combined frontend check passed
711 tests in 32 suites. Managed Chromium passed 28 cases including the
comparison; mobile-chrome passed 24. The 300-operation disclosure in both
layouts stayed closed on reload and showed local retry on an injected 503;
expansion loaded 50 operations and paging supplied a before cursor. Reviewed
captures show one transcript above the composer and a usable retry control.
No claim of a full device or mixed-version review.

The later `layout2` desktop run passed 28 cases, including first paint with
the subscription reply held. Short samples (ms, rounded): 2 rows 575, 556,
616, 620, 587 (median change -276); 50 rows 1067, 1108, 1028, 957, 1045
(-43). Both and the long samples had zero displacement. See the manifest.
After the legacy metadata correction the targeted hydration regression and
typecheck passed. The focused run covered 708 tests in 32 suites. Strict
Oxlint reported the existing empty spread fallback in `hydrator.ts`.
The mobile batch passed 23/24. Repeats varied; the latest focused run passed
7/8, missing the initial command at `completed-turn-helpers.ts:135` before
inspection. Do not count earlier green runs as current approval.

The uninstrumented mobile repeat passed all 24 cases before the desktop
Todos routing correction. A separate audit found that the desktop Todos
panel could start a raw read before the first projected snapshot. It now
uses the shared native loader; Office remains raw. The focused Todos
regressions passed 40 cases across three suites.

The final short-entry measurement was 679.1 and 1058.9 ms, compared with
933.7 and 1173.3 ms on the refreshed baseline. Both passed the 100 ms
regression budget and had no measured displacement.

The 300/2,000-tool candidate measured 591/628 ms with no cursor traffic
or displacement. On both viewports a held member page completed during
live appends, with the updated count visible before the page returned.
The mobile matrix passed 24/24. The intermittent active unread failure was a
test race, not a divider defect: the composer accepts direct input while a
session is `CREATED`, so `waitForChatIdle` could return before the first turn.
Leaving then made the agent's later rows genuinely unread. The unmodified
build fails the same precondition (1 of 12 runs); faster first paint makes
it more frequent. A probe saw early idle in 4 of 24 repeats, with 0 to 2 of
5 rows persisted. The unread specs now wait for the persisted reply and a
settled session, and all 24 repeats passed. No product code changed for
this. An earlier rendered-boundary guard was removed as unnecessary.

The final parity pass found and fixed: client-only notices lost on refresh,
a missing todo indicator, unresolved sandbox references from earlier turns,
wrong placement after a failed entry, lazily loaded disclosures closing on a
live update, and nested search hits that never scrolled into view. An earlier
nested assertion matched the search dropdown, so it passed while navigation
was broken. Final matrices passed 32/32 desktop and 28/28 phone. Under a
load average near 20, live mock-agent cases sometimes exceeded their 5 s
startup wait; rows rendered within 6 ms of being persisted. Delayed panel
restore was not exercised separately.

```json
[
  {
    "id":"short-entry","attempt":1,"revision":"4852921e10 + working tree","digest":"82127439f72af73e012f3d22d07971ea5ea57ab4d8e51e67fcde85cde6b4174c",
    "observed":"Five correct paints at each size; medians improved by 254.6 ms (2 rows) and 114.4 ms (50 rows). Every sample had 0 px displacement.",
    "verdict":"pass",
    "evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-final-short/short-before.json"],
    "review":{
      "desktop/short-direct":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-final-short/short-2-run-1.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Prompt and answer in a single transcript.","visual":"Latest answer visible below preparation without an in-flow loader."},
      "desktop/full-boot-window":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-final-short/short-50-run-1.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"One window ending with the final answer.","visual":"Latest marker visible and not covered by the completion footer."}
    },
    "sha256":{
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-final-short/short-before.json":"8e23ee1b1101cfea2279adbb0eb825756b4cfcce5f8ef965ef51c7dc19fcb077",
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-final-short/short-2-run-1.png":"4a86e09e53c25541a97ea384c65cfd303915c180a1278fdaa64300f4e417517a",
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-final-short/short-50-run-1.png":"e3fe72672973b41ac285e57471d1c79fbcbdd892edef394c98060e8d57fb0e4b"
    }
  },
{"id":"short-entry","attempt":2,"revision":"4852921e10 + working tree","digest":"98a57b3281222b48a7d196effc268e0b2b466a2de40c027d030aa1c2f318838b","resolution":"Remeasured on the final build.","verdict":"pass","observed":"Medians 505 ms (2 rows, baseline 934) and 943 ms (50 rows, baseline 1173); every first paint correct.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/short.json"],"review":{
"desktop/short-direct":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-short-direct.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Prompt and answer in one transcript.","visual":"Latest answer visible with no in-flow loader."},
"desktop/full-boot-window":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-full-boot-window.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"One window ending with the final answer.","visual":"Latest marker visible above the completion footer."}},
"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/short.json":"d10ec654ef4212da9552c8157dcf6677e96750ca87a955798a81e085e93b1a84","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-short-direct.png":"658e89a806d66d784e4a66691fc8c251a60e2542ce5849e7b22ca6106c136731","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-full-boot-window.png":"ddf26d9c813484eccec8344dd534baa7409376bab79dd2a7da33162abd291924"}},
{"id":"no-raw-dependency","attempt":1,"revision":"4852921e10 + working tree","digest":"98a57b3281222b48a7d196effc268e0b2b466a2de40c027d030aa1c2f318838b","verdict":"pass","observed":"Reader parity, consumer and hydration suites passed (533 tests); audit reconciled.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/unit.log","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/audit.txt"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/unit.log":"70a9de8b1a86e0dfb6c94aac7a59c7dfeb4e75affdd204a852055f837fc72830","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/audit.txt":"c57cbceabc5631855aad505473328d5f666115ded02ced25b5a3b94d4cdb4948"}},
{"id":"running-reload","attempt":1,"revision":"4852921e10 + working tree","digest":"98a57b3281222b48a7d196effc268e0b2b466a2de40c027d030aa1c2f318838b","verdict":"pass","observed":"Running reload journey passed on both projects: held subscribe, switch, reader position, reconnect, empty and retry.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/desktop.log","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/phone.log"],"review":{
"desktop/cold":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-cold.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"One transcript with one pending action.","visual":"Newest rows and permission visible."},
"phone/cold":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-cold.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Single column with one pending action.","visual":"Large approve and deny targets above the composer."},
"desktop/live":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-live.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Live rows append in place.","visual":"Arriving row mid fade-in, earlier rows unmoved."},
"phone/live":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-live.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Live rows append in place.","visual":"Arriving row mid fade-in."},
"desktop/switched":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-switched.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Return shows the same transcript.","visual":"Rows sent while disconnected are present."},
"phone/switched":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-switched.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Return shows the same transcript.","visual":"Latest row and working state visible."},
"desktop/reader":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-reader.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Reader position is left alone.","visual":"Earlier notes held in view with a jump control."},
"phone/reader":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-reader.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Reader position is left alone.","visual":"Earlier notes held in view."},
"desktop/retry":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-retry.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"One error card with Retry.","visual":"Card sits above preparation without overlap."},
"phone/retry":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-retry.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"One error card with Retry.","visual":"Full-width Retry target."},
"desktop/empty":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-empty.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Single empty statement.","visual":"Centred, no loader."},
"phone/empty":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-empty.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Single empty statement.","visual":"Centred, no loader."}},
"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/desktop.log":"6b278e23b5d33a36a98afa1752a1c836620c05a1baf4207036eae566ff856c16","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/phone.log":"af56da87fd96f50f01a0abbff7a3f40e7183bf90dde1f4eb926e8c63fe412aeb",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-cold.png":"7a15d0f14b0f0bc97b1f7c09b3a6e601f33edd9acc688adffdc9550ad82f0171","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-cold.png":"9dd6ae8bfc1aa6e6edd3ba60e0064e13f235b6e7ed11d56b322b383a005ee5a4",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-live.png":"8d30198b9dca2343ba73a33126d7329c30ddc4b6557d08c5ca59f243398e087d","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-live.png":"9c9c72b16989b548773d400ac842facdabbeaa0a6a7eda44a84654cd1e81a080",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-switched.png":"7684ffa1ed09e68f9abefc06d61a8688ca68b4af6cbc4380215e2b006c9b4c2b","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-switched.png":"fe63f612504dfa1f535729417cb422fe76125a978ccbb8c6ad2648dd7136ed11",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-reader.png":"01c0f96a8ef83ad703f701394e55d9b61b5ded484a4432102b04295781b9e6cd","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-reader.png":"69d459b8e05429f7318f84f04100831f3c4bcc6b09d4d7302e52ffb87b9d9c41",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-retry.png":"63a0b03c542278795a31994521f15c925e2529710bbc3a962d962acf9ab2eb9c","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-retry.png":"5676e134ba623f46bfd680f39fbf30e1c72835d8f3940993bd93f31f6058e11b",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-empty.png":"6842e5fe65c166e87c3219159dfe2141d878c4ad091146236c1c5abbedad4da0","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-empty.png":"11c84650f1a798cb82716ddf6f30d3ac8897934f744e801c4a1eac6f5c541fd6"}},
{"id":"inspect-recover","attempt":1,"revision":"4852921e10 + working tree","digest":"98a57b3281222b48a7d196effc268e0b2b466a2de40c027d030aa1c2f318838b","verdict":"pass","observed":"Inspection, nested search, jump to start and Quick Chat cases passed after fixing nested-hit navigation and disclosure retention.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/desktop.log","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/phone.log"],"review":{
"desktop/expanded":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-expanded.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Operations listed inline.","visual":"Latest operations visible above the composer."},
"phone/expanded":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-expanded.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Operations listed inline.","visual":"One scroll owner, no horizontal overflow."},
"desktop/member-error":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-member-error.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Error and Retry stay local to the group.","visual":"Answer remains visible below."},
"phone/member-error":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-member-error.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Error and Retry stay local to the group.","visual":"Readable without overflow."},
"desktop/target":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-target.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Only the ancestor path opens.","visual":"Hit highlighted in the transcript beside the search results."},
"phone/target":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-target.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Only the ancestor path opens.","visual":"Hit highlighted below the search overlay; the existing overlay still clips at the left edge."},
"desktop/quick-chat":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-quick-chat.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Same disclosure as task chat.","visual":"Contained in the dialog."},
"phone/quick-chat":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-quick-chat.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Same disclosure as task chat.","visual":"Composer remains reachable."},
"desktop/nested":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-nested.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Nested card shows its child.","visual":"Indentation shows the hierarchy."},
"phone/nested":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-nested.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Nested card shows its child.","visual":"Indentation shows the hierarchy."}},
"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/desktop.log":"6b278e23b5d33a36a98afa1752a1c836620c05a1baf4207036eae566ff856c16","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/phone.log":"af56da87fd96f50f01a0abbff7a3f40e7183bf90dde1f4eb926e8c63fe412aeb",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-expanded.png":"804fcc40d9eaa34f459243bc683623a4030153e001fbc78e0e962c1c55389e09","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-expanded.png":"64d1a489be53f9c9b3b9b87d3f2d45d18d53283234abb5104fbb5df9f4286629",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-member-error.png":"72d533480aa94ebcdf88770de0c77485cce72b6deb77937f639861e9ac9df9b8","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-member-error.png":"986ae77550a600dc3cfc18fbe7f7560879a0ded69197768f09229280a9bfff66",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-target.png":"a76ff32f8fed8c2c15142b95ac85241f85be6c217266de3def621eef349c50d5","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-target.png":"8b3a6a115eb2054267ad538f6a2ab48efbfee5056e376bb5d50d22cab4472842",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-quick-chat.png":"40fd135714678556d586ebd171af08fed5b0cc12b64ea118bfcb161480afdfea","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-quick-chat.png":"929330f32ed7296960cb05a91f6176c8dd20afef38f4e978006c837aeb45efa0",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-nested.png":"a8c3bb090439998df1b3d7d4f56229ba32a4147b8e1c95db04a1964d5605d94b","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-nested.png":"7cf96d41698c45dfb0676849d60472ed945c201ad45b7f770d38bb6ffe80a963"}},
{"id":"reader-parity","attempt":1,"revision":"4852921e10 + working tree","digest":"98a57b3281222b48a7d196effc268e0b2b466a2de40c027d030aa1c2f318838b","verdict":"pass","observed":"Todo, setup, recall, jump to start and dialog prompt journey plus completed-turn folding passed on both projects.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/desktop.log","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/phone.log"],"review":{
"desktop/fold":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-fold.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Completed work folds to one line.","visual":"Answer directly follows the fold."},
"phone/fold":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-fold.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Completed work folds to one line.","visual":"Answer directly follows the fold."},
"desktop/prompts":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-prompts.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Recalled prompt fills the composer.","visual":"Prompt from outside the window is restored."},
"phone/prompts":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-prompts.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Recalled prompt fills the composer.","visual":"Prompt from outside the window is restored."},
"desktop/progress":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-progress.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"One todo indicator with its popover.","visual":"Counts match the seeded list."},
"phone/progress":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-progress.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"One todo indicator with its popover.","visual":"Counts match the seeded list."}},
"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/desktop.log":"6b278e23b5d33a36a98afa1752a1c836620c05a1baf4207036eae566ff856c16","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/phone.log":"af56da87fd96f50f01a0abbff7a3f40e7183bf90dde1f4eb926e8c63fe412aeb",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-fold.png":"469e19f02ac8f46ca1b48c3dbf4f961a9cf4d73122618acf5db8c54c4f266e3c","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-fold.png":"974f41a08239b0d3edc984428ebe27b8e4e9f50bdf1e406ffc4267f9f5c5de7d",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-prompts.png":"2321241ca9a7855471dcdacdd372cb8b5841021c6bbea6e51ed5d563004c23ab","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-prompts.png":"0f139edadb44014ee74393a79ca15f8fa920131f45ac01cbc7cf36275fc19cea",
"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/d-progress.png":"b1e2c10d7faff7d4bf39324d531f344557f4626175ded48ef2beec67d5f58f4e","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/p-progress.png":"c290ee610b1834621dc0100e2357ebc2a5cf452ad950ad7fd46d33817b139189"}},
{"id":"boot-compatibility","attempt":1,"revision":"4852921e10 + working tree","digest":"98a57b3281222b48a7d196effc268e0b2b466a2de40c027d030aa1c2f318838b","verdict":"pass","observed":"TestBootTimeline, deferred boot hydration and the older-server fallback tests passed.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/boot.log","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/unit.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/boot.log":"3bc2e3697e8268bf8655069d4c5e57aaded3fd6d3f952269d28d8db79a66dc66","~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/unit.log":"70a9de8b1a86e0dfb6c94aac7a59c7dfeb4e75affdd204a852055f837fc72830"}}
]
```
