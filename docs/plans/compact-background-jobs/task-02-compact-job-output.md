---
id: "02-compact-job-output"
specification_version: 1
title: "Compact the job output viewer"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-004
  - REQ-AGENTS-BACKGROUND-WORK-005
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-004.2
  - AC-AGENTS-BACKGROUND-WORK-004.5
  - AC-AGENTS-BACKGROUND-WORK-005.4
  - AC-AGENTS-BACKGROUND-WORK-005.5
  - AC-AGENTS-BACKGROUND-WORK-005.7
  - AC-AGENTS-BACKGROUND-WORK-005.11
system_design:
  - ../../specs/agents/system-design/background-work.md
---


# Task 02: Compact the job output viewer

## Summary

Keep output near the top of shell detail and make the original command easy
to inspect or copy. Use the existing job actions, output behavior, and mobile
navigation.

## In scope

- Compose desktop status, output search, auto-scroll and clear, and supported
  actions into the same toolbar where they fit. Status and supported actions
  stay reachable on narrow splits. Preserve exit metadata, unavailable output,
  action errors, and the input form.
- Present a shell command as a one-line preview, with a named disclosure and a
  visible copy action. Expanded text wraps inside the detail's existing scroll
  region. Carry an optional exact shell `command` separately from its display
  title through provider observations, persistence, and workload APIs. Use the
  shared `copyToClipboard` utility with that command; title-only legacy rows
  remain visible without command actions.
- Add a touch-sized copy affordance next to the full command in the existing
  phone detail. Localize labels and copy feedback. Update the public
  inspection instructions in the same delivery.

## Out of scope

- Provider lifecycle, job capability semantics, a full mobile toolbar redesign,
  and changes to retained output, search semantics, or the local-clear anchor.
  The optional exact command field required for verbatim copy is in scope.

## Acceptance

- Normal desktop detail shows one toolbar and one collapsed command line.
  Narrow layouts keep controls and the log end reachable in the panel.
- Users can expand a long command and copy the exact original on desktop.
  The phone detail shows the wrapped command with an accessible copy action.
- Output search, auto-scroll, clear and subsequent live output remain usable,
  and capability-gated actions retain their selected workload.

## ASCII UI preview

[Full preview and mobile composition](plan.md#ascii-ui-preview).

UI-02: Desktop detail from a shell row, with the collapsed preview at entry.
AC-005.7, AC-005.11, AC-004.2, AC-004.5.

```text
Running | Read-only | Search | Follow | Clear
Command preview...             [Show command] [Copy]
Log output
```

With Show command active, the full original text wraps above the logs while
the toolbar and Hide command remain reachable.

UI-03: Phone full-height detail through the current drawer, AC-005.4 and
AC-005.11. The body scrolls under the fixed Back and Close header.

```text
[Back]   Job details       [Close]
Running
Command                    [Copy]
Full wrapped command
Log output
Safe area
```

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  ".changelog/pr-5978.json",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude_terminal.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_background.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_background_command_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go",
  "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/activity.go",
  "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/background_work.go",
  "apps/backend/internal/agentctl/types/streams/background_work_contract.go",
  "apps/backend/internal/office/testharness/background_work.go",
  "apps/backend/internal/orchestrator/background_work_compatibility_test.go",
  "apps/backend/internal/orchestrator/event_handlers_background_work.go",
  "apps/backend/internal/task/handlers/background_work_handlers.go",
  "apps/backend/internal/task/handlers/background_work_handlers_test.go",
  "apps/backend/internal/task/models/background_work.go",
  "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
  "apps/backend/internal/task/repository/sqlite/background_work.go",
  "apps/backend/internal/task/repository/sqlite/background_work_capabilities_test.go",
  "apps/backend/internal/task/repository/sqlite/base_migrations.go",
  "apps/backend/internal/task/service/background_work.go",
  "apps/backend/internal/task/service/background_work_command_read_interleaving_test.go",
  "apps/backend/internal/task/service/background_work_command_write_race_test.go",
  "apps/backend/internal/task/service/background_work_evidence_test.go",
  "apps/backend/internal/task/service/background_work_test.go",
  "apps/web/components/task/chat/background-work/background-work-clear-window.test.tsx",
  "apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx",
  "apps/web/components/task/chat/background-work/background-work-panel.test.tsx",
  "apps/web/components/task/chat/background-work/background-work-panel.tsx",
  "apps/web/components/task/chat/background-work/background-work.test.tsx",
  "apps/web/components/task/chat/background-work/presentation.ts",
  "apps/web/components/task/chat/background-work/workload-command-copy.tsx",
  "apps/web/e2e/fixtures/test-base.ts",
  "apps/web/e2e/helpers/api-client.ts",
  "apps/web/e2e/helpers/dockview-resize.ts",
  "apps/web/e2e/tests/task/background-work-narrow-toolbar.spec.ts",
  "apps/web/e2e/tests/task/background-work-command-provenance.spec.ts",
  "apps/web/e2e/tests/task/background-work-viewer-helpers.ts",
  "apps/web/e2e/tests/task/background-work-viewer.spec.ts",
  "apps/web/e2e/tests/task/mobile-background-work-viewer.spec.ts",
  "apps/web/e2e/tests/task/opencode-background-work.spec.ts",
  "apps/web/hooks/domains/session/use-cleared-background-output.ts",
  "apps/web/lib/background-work/capabilities.ts",
  "apps/web/lib/state/slices/session-runtime/background-work-state.test.ts",
  "apps/web/lib/state/slices/session-runtime/session-runtime-background-work.ts",
  "apps/web/lib/types/background-work.ts",
  "apps/web/lib/utils/copy-to-clipboard.ts",
  "apps/web/src/locales/en/task.json",
  "apps/web/src/locales/fr/task.json",
  "apps/web/src/locales/ja/task.json",
  "apps/web/src/locales/ko/task.json",
  "apps/web/src/locales/pseudo/chat.json",
  "apps/web/src/locales/pseudo/projects.json",
  "apps/web/src/locales/pseudo/sidebar.json",
  "apps/web/src/locales/pseudo/task.json",
  "apps/web/src/locales/pt-pt/task.json",
  "apps/web/src/locales/zh-cn/task.json",
  "apps/web/src/locales/zh-hk/task.json",
  "apps/web/src/locales/zh-tw/task.json",
  "docs/public/tasks-and-workflows.md"
 ],
 "scenarios": [
  {
   "id": "compact-output-layout",
   "ac": [
    "AC-AGENTS-BACKGROUND-WORK-005.7",
    "AC-AGENTS-BACKGROUND-WORK-005.11"
   ],
   "owner": "02-compact-job-output",
   "setup": "Seed a readable shell job with a long multiline command, an unbroken token, and distinct command and output end markers. Open its detail from the overview.",
   "action": "Inspect the collapsed viewer, expand the command, resize the desktop split, and scroll from the command to the retained logs. In a 252 CSS px right dock, copy the command and measure both command actions after success feedback. Then switch to Portuguese (Portugal), resize the right dock to 200 CSS px, measure output and command actions before copying, toggle auto-scroll, clear local output, and copy the exact command.",
   "expected": "At normal panel width status and output controls occupy one row, and logs start below a one-line command preview. Narrow layouts wrap controls within the panel. At 252 CSS px, Show and Copy remain contained and receive pointer input after feedback. At 200 CSS px in Portuguese, both output and command actions stay within the pane with no horizontal overflow; their centers receive pointer input before and after Copy feedback. Clear removes the retained text locally, Copy returns the exact command, and Show stays reachable. Every command segment and the log end are reachable in the same vertical scroller.",
   "check": "Extend the long-command and tall-command cases in background-work-viewer.spec.ts. At 1440x900 with the detail in a 252 CSS px right dock, assert command-control bounds and center hit tests after copy feedback, then physically click Copy and Show. In background-work-narrow-toolbar.spec.ts use Chromium at 1440x900, locale pt-pt, and a 200 CSS px right dock. Record geometry before actions and after Copy feedback, assert both toolbar groups fit and hit targets receive physical clicks, read the exact clipboard, and capture both states.",
   "surfaces": [
    "desktop/detail-collapsed",
    "desktop/detail-expanded",
    "desktop/detail-narrow"
   ]
  },
  {
   "id": "desktop-command-copy",
   "ac": [
    "AC-AGENTS-BACKGROUND-WORK-005.11"
   ],
   "owner": "02-compact-job-output",
   "setup": "Seed a shell workload with a distinct display title and command containing leading spaces, quotes, and a newline. Grant clipboard access in the browser fixture.",
   "action": "Copy the collapsed command, expand and copy again, then inspect a non-shell job.",
   "expected": "Clipboard readback matches the command field exactly from both shell states. The copy control gives success feedback and applies to commands.",
   "check": "Use a browser clipboard readback in background-work-viewer.spec.ts and localized success and failure assertions in background-work.test.tsx.",
   "surfaces": [
    "desktop/command-copied"
   ]
  },
  {
   "id": "command-copy-run-provenance",
   "ac": [
    "AC-AGENTS-BACKGROUND-WORK-005.11"
   ],
   "owner": "02-compact-job-output",
   "setup": "Record a readable shell workload with a distinct title and exact command under one run ID.",
   "action": "Copy the command, send a command-less metadata update for the same run, then record a command-less replacement with a new run ID and provider revision zero. Gate a delayed command observation for the earlier run immediately before its repository compare-and-swap, commit the replacement while visible title and other fields stay equal, then release the older write. Read detail and list, reload the browser, and supply the successor's command while an earlier clipboard promise is pending.",
   "expected": "Same-run metadata refresh preserves the command and current viewer state. Detail and list reads identify the same committed run as their title and command projection. A command-less replacement with provider revision zero advances the workload revision even when its visible fields match; an earlier command writer then fails compare-and-swap, retries, and cannot replace the successor or restore the earlier command. A replacement without command has no Copy/Show actions after live update and API reload; if its command arrives later, its controls start collapsed without earlier feedback, and a late copy completion from the prior run does not report success for it.",
   "check": "Run the SQLite-backed service interleaving test for detail and list plus a channel-gated service/SQLite race that commits command-less run B with provider revision zero while run A's command writer is paused at compare-and-swap; retain same-run, stale-write retry, command replacement, and previous-stable upgrade manifest/replay checks. Run background-work-command-provenance.spec.ts and mobile-background-work-viewer.spec.ts for clipboard readback, replacement control reset, and delayed completion. Run frontend state and rendered-control tests. Verify the v0.93.0 upgrade manifest requires the migrated command column.",
   "surfaces": [
    "desktop/replacement-run-command-hidden"
   ]
  },
  {
   "id": "phone-command-copy",
   "ac": [
    "AC-AGENTS-BACKGROUND-WORK-005.4",
    "AC-AGENTS-BACKGROUND-WORK-005.11"
   ],
   "owner": "02-compact-job-output",
   "setup": "Seed a shell job with a long command in the mobile-chrome viewer fixture.",
   "action": "Open it in full-height detail, tap Copy, then use Back.",
   "expected": "The wrapped command and copy action fit the phone body. The visible target is at least 44px, the clipboard contains the raw text, and Back returns to the originating list and focus.",
   "check": "Extend the contained-command case in mobile-background-work-viewer.spec.ts. Measure bounds, read the clipboard, verify focus, and capture detail.",
   "surfaces": [
    "phone/detail-copy"
   ]
  },
  {
   "id": "output-controls-retained",
   "ac": [
    "AC-AGENTS-BACKGROUND-WORK-004.2",
    "AC-AGENTS-BACKGROUND-WORK-004.5",
    "AC-AGENTS-BACKGROUND-WORK-005.7"
   ],
   "owner": "02-compact-job-output",
   "setup": "Use the real retained-output store fixture with a readable shell and one observation-only job.",
   "action": "Search retained output, toggle auto-scroll, clear, append output through window rollover, and inspect jobs with available and absent controls.",
   "expected": "Search and auto-scroll still work and the next output appears after local clear. The view shows unavailable output or read-only control state as applicable. Capability-gated job controls remain reachable.",
   "check": "Run background-work-clear-window.test.tsx and background-work.test.tsx, and inspect the unavailable-output state in background-work-viewer.spec.ts.",
   "surfaces": [
    "desktop/detail-output-unavailable"
   ]
  },
  {
   "id": "command-copy-locales-and-docs",
   "ac": [
    "AC-AGENTS-BACKGROUND-WORK-005.5",
    "AC-AGENTS-BACKGROUND-WORK-005.11"
   ],
   "owner": "02-compact-job-output",
   "setup": "Review the command controls, feedback strings and the existing Inspect background work guide.",
   "action": "Run locale and public documentation validation. Read the guide against both rendered routes.",
   "expected": "Supported catalogs cover new labels and feedback. The guide explains desktop expand/copy and access to the full phone command.",
   "check": "Run i18n:check and the public documentation validator. Inspect the help paragraph against both rendered routes.",
   "surfaces": []
  },
  {
   "id": "localized-minimum-toolbar",
   "ac": [
    "AC-AGENTS-BACKGROUND-WORK-005.7",
    "AC-AGENTS-BACKGROUND-WORK-005.11"
   ],
   "owner": "02-compact-job-output",
   "setup": "Seed a readable running shell with a command and output. Select Portuguese (Portugal) in a 1440x900 Chromium window.",
   "action": "At the supported 180 CSS px minimum right dock, measure both Auto-scroll labels, toggle off and back on, then physically clear the output. At 200 CSS px, measure output and command actions before copying, toggle auto-scroll, clear the view, copy the exact command, then repeat Copy and open Show after feedback.",
   "expected": "At 180 CSS px, both Portuguese Auto-scroll labels wrap within the toolbar and remain reachable alongside Clear; Clear removes the visible output. At 200 CSS px, output and command actions remain contained and receive pointer input before and after feedback; clipboard readback matches the original command and Show remains reachable.",
   "check": "Run background-work-narrow-toolbar.spec.ts. Attach toolbar and command bounds, client and scroll widths, button content-fit measurements, and center hit tests in both Auto-scroll states at 180 CSS px and before actions, after clear, and after Copy feedback at 200 CSS px. Inspect the 180px on, off, and cleared captures plus the 200px post-copy capture.",
   "surfaces": [
    "desktop/detail-180-pt-autoscroll-on",
    "desktop/detail-180-pt-autoscroll-off",
    "desktop/detail-180-pt-cleared",
    "desktop/detail-200-pt",
    "desktop/detail-200-pt-copy-feedback"
   ]
  }
 ]
}
```

## Verification

Run the following from the repository root, sequentially for the browser
projects. In a checkout without workspace dependencies, first run
`pnpm --dir apps install --frozen-lockfile`.

```bash
pnpm --dir apps/web test components/task/chat/background-work/presentation.test.ts components/task/chat/background-work/background-work.test.tsx components/task/chat/background-work/background-work-panel.test.tsx components/task/chat/background-work/background-work-clear-window.test.tsx lib/state/slices/session-runtime/background-work-state.test.ts
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web run typecheck
pnpm --dir apps/web exec oxlint -c oxlint.config.mjs --deny-warnings components/task/chat/background-work/background-work-panel.tsx components/task/chat/background-work/background-work-mobile-surface.tsx components/task/chat/background-work/background-work.test.tsx components/task/chat/background-work/background-work-panel.test.tsx components/task/chat/background-work/background-work-clear-window.test.tsx components/task/chat/background-work/presentation.ts components/task/chat/background-work/presentation.test.ts components/task/chat/background-work/workload-command-copy.tsx e2e/tests/task/background-work-command-provenance.spec.ts e2e/tests/task/background-work-narrow-toolbar.spec.ts e2e/tests/task/background-work-viewer.spec.ts e2e/tests/task/background-work-viewer-helpers.ts e2e/tests/task/mobile-background-work-viewer.spec.ts e2e/helpers/api-client.ts lib/state/slices/session-runtime/session-runtime-background-work.ts lib/state/slices/session-runtime/background-work-state.test.ts lib/types/background-work.ts
E2E_PORT_OFFSET=26 CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium -- tests/task/background-work-command-provenance.spec.ts tests/task/background-work-viewer.spec.ts tests/task/background-work-narrow-toolbar.spec.ts tests/task/opencode-background-work.spec.ts -- --retries=0
E2E_PORT_OFFSET=25 CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome -- tests/task/mobile-background-work-viewer.spec.ts -- --retries=0
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
(cd apps/backend && go test -trimpath -p=1 ./internal/task/service -run '^TestBackgroundWorkReadKeepsCommandWithRunDuringReplacement$' -count=1)
(cd apps/backend && go test -race -trimpath -p=1 ./internal/task/service -run '^TestBackgroundWorkReadKeepsCommandWithRunDuringReplacement$' -count=1)
(cd apps/backend && go test -trimpath -p=1 ./internal/task/service ./internal/task/repository/sqlite ./internal/task/handlers -run 'BackgroundWork' -count=1)
(cd apps/backend && go test -trimpath -p=1 ./internal/persistence/storeconformance -run '^Test(UpgradeFixtureManifest|PreviousStableUpgrade)$' -count=1)
```

Capture the default, expanded, narrow, 180px and 200px Portuguese viewers, unavailable output, and
phone copy. Include real clipboard readback, before/after geometry, and compare each capture with the
[UI review guide](../../../.agents/skills/qa/references/ui-review.md).
Attach captures through Playwright `testInfo.outputPath` and preserve the
reports for the work-order Results.

## Files likely touched

- `apps/web/components/task/chat/background-work/background-work-panel.tsx`,
  `background-work-mobile-surface.tsx`, and the shared
  `workload-command-copy.tsx` action (new).
- Existing viewer tests, the affected `task.json` catalogs, and
  `docs/public/tasks-and-workflows.md`.
- The E2E workload seed accepts an explicit capability declaration so output
  controls can be verified without inferring support from retained text.

## Dependencies

None. The desktop overview and phone Views entry can open detail independently.

## Risks

- An expanded command taller than the pane could push logs outside a fixed
  header. Prove that the command end and log end share one scroll path.
- A visual label may omit command text. Compare clipboard contents to the raw
  observation, including whitespace and quoting.
- Moving toolbar controls may hide readable output or supported operations.
  Cover both readable and observation-only workloads.

## Parallelism

`sequential`

## Inputs

- [Background work requirements](../../specs/agents/requirements/background-work.md)
  and [Command and output layout](../../specs/agents/system-design/background-work.md#command-and-output-layout).
- Existing retained-output, capability, shared clipboard, and mobile drawer
  implementations.

## Results

Current-base verification for the consistent run snapshot, successor control state, and provider-revision reset race is recorded in the latest attempt entries below. Full historical attempts and their exact proof metadata remain in the private archive at `.kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json`. The correction is awaiting independent recheck; it has not been pushed or used to update the PR.

```json
[{"id":"compact-output-layout","attempt":1,"revision":"7e9761fcedf91cc8d2e5dfa4e009829efc49150f-dirty-format-recheck","digest":"1e18d6d88751966d940d25343a71d3cda5a29da224faa1396333445553800dd7","verdict":"pass","observed":"Full historical passing result, checks, screenshots, and hashes are preserved verbatim in the referenced archive. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"}},{"id":"compact-output-layout","attempt":2,"revision":"11f1b6c011a0c8b8b8a42f98add329363ba3ebe2-dirty-37-path-candidate","digest":"763e2cfb925db5ecc8a5cffc767b6091a88b158f0d4482c7a78da644b8509d39","verdict":"pass","observed":"Full historical passing result, checks, screenshots, and hashes are preserved verbatim in the referenced archive. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"This historical result is retained in the verbatim archive; the current-base correction has a fresh result below."},{"id":"compact-output-layout","attempt":3,"revision":"874b81c1ae15-dirty-attempt-48-replacement-command; base origin/main 5c7be37b6617","digest":"2da419474ba77d2bc6e6465e3e672bf3f02476be4beaa8f4a984697f389999ac","verdict":"pass","observed":"Current-base desktop Chromium passed collapsed, expanded, narrow, long-command scrolling, and unavailable-output layouts. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"Rechecked on the current origin/main base after the command provenance correction; earlier attempts and their evidence remain recorded."},{"id":"compact-output-layout","attempt":4,"revision":"874b81c1ae159fddf16d0b4ebfba81c753476afd-dirty-attempt-50-consistent-provenance; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"473624766c9704d264fe0a14b26762be3193bc601507f53e63b3a5ddbd7ecce1","verdict":"pass","observed":"Current desktop Chromium passed collapsed and expanded command layouts, long-command scrolling, narrow controls, and unavailable-output presentation. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"Current-base recheck re-ran the relevant scenario after the consistent run snapshot and successor control-state correction. Earlier red attempts remain preserved."},{"id":"compact-output-layout","attempt":5,"revision":"HEAD 874b81c1ae159fddf16d0b4ebfba81c753476afd; dirty attempt 51; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"b2c60c63597e05c6f3b1bb2ada7106f59311a40e3b999245b71859331d4d1ac9","observed":"Desktop Chromium passed collapsed and expanded command layouts, long-command scrolling, narrow controls, and unavailable-output presentation on the current service build.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/desktop-e2e.log"],"verdict":"pass","commands":["cd apps/web && E2E_PORT_OFFSET=29 CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --shards 1 --project chromium -- tests/task/background-work-command-provenance.spec.ts tests/task/background-work-viewer.spec.ts"],"review":{"desktop/detail-collapsed":{"capture":".kandev/runs/compact-background-jobs/attempt-49-read-and-command-state/attempt-02-local-recheck/browser-evidence/desktop/background-work-viewer--background-work-detail-collapsed.png","simplicity":"The command preview is short and leaves the output controls visible.","simplicity_verdict":"pass","visual":"The shell detail keeps its command preview above the retained log output.","visual_verdict":"pass"},"desktop/detail-expanded":{"capture":".kandev/runs/compact-background-jobs/attempt-49-read-and-command-state/attempt-02-local-recheck/browser-evidence/desktop/background-work-viewer--background-work-detail-expanded.png","simplicity":"Show exposes the complete command and Hide returns to the preview.","simplicity_verdict":"pass","visual":"The expanded command and logs remain in the same scroll region.","visual_verdict":"pass"},"desktop/detail-narrow":{"capture":".kandev/runs/compact-background-jobs/attempt-49-read-and-command-state/attempt-02-local-recheck/browser-evidence/desktop/background-work-viewer--background-work-detail-narrow.png","simplicity":"Narrow command actions stay within the detail pane.","simplicity_verdict":"pass","visual":"The command row wraps without horizontal overflow.","visual_verdict":"pass"}},"sha256":{".kandev/runs/compact-background-jobs/attempt-49-read-and-command-state/attempt-02-local-recheck/browser-evidence/desktop/background-work-viewer--background-work-detail-collapsed.png":"a90abddd0783553855d38c933163d16f782515fae95073b973131dce4fa5c634",".kandev/runs/compact-background-jobs/attempt-49-read-and-command-state/attempt-02-local-recheck/browser-evidence/desktop/background-work-viewer--background-work-detail-expanded.png":"9abe6fa8cb4dbf48a17e7d499002ba7fb754dd398c6a51d6a5b3fedc5d9ff678",".kandev/runs/compact-background-jobs/attempt-49-read-and-command-state/attempt-02-local-recheck/browser-evidence/desktop/background-work-viewer--background-work-detail-narrow.png":"9ba9d2d3b0d86a0d42355746e04de86284784a16d3530c18dd8b66bac6cedcee",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/desktop-e2e.log":"4bcf7179736115cab3a201afc2062c23007d67980e5aa6ed271e92f0ace485b1"},"resolution":"This current-base attempt reruns affected behavior after the provider-revision compare-and-swap fence; earlier red attempts remain preserved."},{"id":"desktop-command-copy","attempt":1,"revision":"7e9761fcedf91cc8d2e5dfa4e009829efc49150f-dirty-format-recheck","digest":"1e18d6d88751966d940d25343a71d3cda5a29da224faa1396333445553800dd7","verdict":"pass","observed":"Full historical passing result, checks, screenshots, and hashes are preserved verbatim in the referenced archive. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"}},{"id":"desktop-command-copy","attempt":2,"revision":"11f1b6c011a0c8b8b8a42f98add329363ba3ebe2-dirty-37-path-candidate","digest":"763e2cfb925db5ecc8a5cffc767b6091a88b158f0d4482c7a78da644b8509d39","verdict":"pass","observed":"Full historical passing result, checks, screenshots, and hashes are preserved verbatim in the referenced archive. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"This historical result is retained in the verbatim archive; the current-base correction has a fresh result below."},{"id":"desktop-command-copy","attempt":3,"revision":"874b81c1ae15-dirty-attempt-48-replacement-command; base origin/main 5c7be37b6617","digest":"2da419474ba77d2bc6e6465e3e672bf3f02476be4beaa8f4a984697f389999ac","verdict":"pass","observed":"Current-base desktop Chromium read back the exact raw command in collapsed and expanded states and kept both actions usable after copy feedback. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"Rechecked on the current origin/main base after the command provenance correction; earlier attempts and their evidence remain recorded."},{"id":"desktop-command-copy","attempt":4,"revision":"874b81c1ae159fddf16d0b4ebfba81c753476afd-dirty-attempt-50-consistent-provenance; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"473624766c9704d264fe0a14b26762be3193bc601507f53e63b3a5ddbd7ecce1","verdict":"pass","observed":"Desktop Chromium read back the exact raw command and kept Show and Copy usable after feedback. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"Current-base recheck re-ran the relevant scenario after the consistent run snapshot and successor control-state correction. Earlier red attempts remain preserved."},{"id":"desktop-command-copy","attempt":5,"revision":"HEAD 874b81c1ae159fddf16d0b4ebfba81c753476afd; dirty attempt 51; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"b2c60c63597e05c6f3b1bb2ada7106f59311a40e3b999245b71859331d4d1ac9","observed":"Desktop Chromium read back the exact raw command and kept Show and Copy usable after success feedback.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/desktop-e2e.log"],"verdict":"pass","commands":["cd apps/web && E2E_PORT_OFFSET=29 CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --shards 1 --project chromium -- tests/task/background-work-command-provenance.spec.ts tests/task/background-work-viewer.spec.ts"],"review":{"desktop/command-copied":{"capture":".kandev/runs/compact-background-jobs/attempt-49-read-and-command-state/attempt-02-local-recheck/browser-evidence/desktop/background-work-viewer--background-work-command-copied.png","simplicity":"Copy reads the optional command field exactly, including whitespace and newlines.","simplicity_verdict":"pass","visual":"Success feedback appears beside the command controls without clipping.","visual_verdict":"pass"}},"sha256":{".kandev/runs/compact-background-jobs/attempt-49-read-and-command-state/attempt-02-local-recheck/browser-evidence/desktop/background-work-viewer--background-work-command-copied.png":"658edc70c671b740938580465db03adb081ef73da1e2ddc94ca177ae7f4bef9c",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/desktop-e2e.log":"4bcf7179736115cab3a201afc2062c23007d67980e5aa6ed271e92f0ace485b1"},"resolution":"This current-base attempt reruns affected behavior after the provider-revision compare-and-swap fence; earlier red attempts remain preserved."},{"id":"command-copy-run-provenance","attempt":1,"revision":"874b81c1ae15-dirty-attempt-48-replacement-command; base origin/main 5c7be37b6617","digest":"2da419474ba77d2bc6e6465e3e672bf3f02476be4beaa8f4a984697f389999ac","verdict":"fail","observed":"Independent recheck reproduced the blocker: a command-less replacement run under the same work ID inherited the earlier run's command in the API and Copy action. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"}},{"id":"command-copy-run-provenance","attempt":2,"revision":"874b81c1ae15-dirty-attempt-48-replacement-command; base origin/main 5c7be37b6617","digest":"2da419474ba77d2bc6e6465e3e672bf3f02476be4beaa8f4a984697f389999ac","verdict":"pass","observed":"Same-run metadata refresh retained the exact command. A command-less replacement returned no command after API reload, rendered no Copy or Show actions, and a delayed earlier run left the replacement title and command unchanged. Scoped Go lint passed in three sequential changed-file batches after the combined 19-file batch timed out with no lint issues; SQL guard and the full race-enabled store-conformance suite passed. The first SQL-guard attempt stopped at log redirection and did not invoke the check; the corrected run passed. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"The command now follows the invocation that established it. New runs clear omitted commands, and stale earlier-run observations leave the current projection intact."},{"id":"command-copy-run-provenance","attempt":3,"revision":"874b81c1ae159fddf16d0b4ebfba81c753476afd-dirty-attempt-50-consistent-provenance; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"473624766c9704d264fe0a14b26762be3193bc601507f53e63b3a5ddbd7ecce1","verdict":"pass","observed":"Detail and list interleaving returned a coherent committed projection; same-run refresh and successor runs passed API, desktop, phone, late-copy, and delayed-old-run checks. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"This corrects the interleaved projection and successor viewer state. The independent red probe remains under attempt-49-read-and-command-state/attempt-01-red. PostgreSQL was not available locally (no KANDEV_TEST_POSTGRES_DSN); the current SQL path was verified with SQLite and the previous-stable upgrade manifest/replay."},{"id":"command-copy-run-provenance","attempt":4,"revision":"HEAD 874b81c1ae159fddf16d0b4ebfba81c753476afd; dirty attempt 51; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"b2c60c63597e05c6f3b1bb2ada7106f59311a40e3b999245b71859331d4d1ac9","observed":"The reviewer-reproduced revision-free replacement schedule passed three race-enabled repetitions; the consistent detail/list snapshot case, same-run refresh and delayed-write cases passed, as did desktop and mobile replacement flows.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/red/go-late-command-replacement.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/independent-review/rev-free-command-race-red.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/independent-review/rev-free-command-race-test.go",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/go-focused-race.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/go-background-work-race.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/go-command-provenance.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/go-lint.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/desktop-e2e.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/mobile-e2e.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/web-focused-tests.log",".kandev/runs/compact-background-jobs/attempt-50-consistent-provenance/previous-stable-upgrade.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/go-reviewer-race-replay.log"],"verdict":"pass","commands":["cd apps/backend && go test -race -trimpath ./internal/task/service -run '^(TestBackgroundWorkLateCommandCannotOverwriteCommandlessReplacement|TestBackgroundWorkReadKeepsCommandWithRunDuringReplacement|TestBackgroundWorkCommandBelongsToCurrentRun|TestRecordBackgroundWorkRetriesStalePairWrite)$' -count=1","cd apps/web && E2E_PORT_OFFSET=29 CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --shards 1 --project chromium -- tests/task/background-work-command-provenance.spec.ts tests/task/background-work-viewer.spec.ts","cd apps/web && E2E_PORT_OFFSET=28 CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --shards 1 --project mobile-chrome -- tests/task/mobile-background-work-viewer.spec.ts","cd apps/backend && go test -race -trimpath ./internal/task/service -run '^TestBackgroundWorkLateCommandCannotOverwriteCommandlessReplacement$' -count=3"],"review":{"desktop/replacement-run-command-hidden":{"capture":".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/independent-review/desktop-successor-before-copy.png","simplicity":"The commandless replacement starts with its own run identity and no prior command controls or feedback.","simplicity_verdict":"pass","visual":"The replacement command disclosure is collapsed and does not display the previous run command.","visual_verdict":"pass"}},"sha256":{".kandev/runs/compact-background-jobs/attempt-50-consistent-provenance/previous-stable-upgrade.log":"9e193019b6da2b6c1a79a8d4a3564300ea74f51bde016cd1f53da5eedb265850",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/desktop-e2e.log":"4bcf7179736115cab3a201afc2062c23007d67980e5aa6ed271e92f0ace485b1",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/go-background-work-race.log":"6ad90b422cdfb6d4c4e4f0ba237741cd30a783005aa83113c0cc4636167494e0",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/go-command-provenance.log":"779a3a91a4a90826641fd246df4cd89c1c8e49a52e9452707536706d50854fcb",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/go-focused-race.log":"44d3d93ff9bf4a2e25f52e1e55ba838ab573f43fae193d800aa9fc6a5e64c80b",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/go-lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/mobile-e2e.log":"7095a1e9cfa2ba87a508aa54a84cb17ada72d1183232ee7ac7f4363af3c80451",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/web-focused-tests.log":"d0d92add261bc82e47bcdb0918e875404af6579fffa04ac490d272bc0e9a45b2",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/independent-review/desktop-successor-before-copy.png":"ddd24a0e50e979f2b81a4fb1f522f1a644047e9e2ac7866e4e8593d9ac86c241",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/independent-review/rev-free-command-race-red.log":"eff4c9bdb441ae608fd245c3085e5917e9696b93594db027fe1d6e91ed05d333",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/independent-review/rev-free-command-race-test.go":"454aba59cf68b7a1d6a91c15104f14daa891a2f061cd2aad33b9b995c0db2d43",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/red/go-late-command-replacement.log":"1b5bf850a22143e2a358e5578b8c16d8132403a00666c66e9a26ac0363f65ca0",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/go-reviewer-race-replay.log":"17dd218eb83f5ca96a850d72a1630ae284c0727a260282782e84ec944bce0087"},"resolution":"This current-base attempt reruns affected behavior after the provider-revision compare-and-swap fence; earlier red attempts remain preserved."},{"id":"phone-command-copy","attempt":1,"revision":"7e9761fcedf91cc8d2e5dfa4e009829efc49150f-dirty-format-recheck","digest":"1e18d6d88751966d940d25343a71d3cda5a29da224faa1396333445553800dd7","verdict":"pass","observed":"Full historical passing result, checks, screenshots, and hashes are preserved verbatim in the referenced archive. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"}},{"id":"phone-command-copy","attempt":2,"revision":"11f1b6c011a0c8b8b8a42f98add329363ba3ebe2-dirty-37-path-candidate","digest":"763e2cfb925db5ecc8a5cffc767b6091a88b158f0d4482c7a78da644b8509d39","verdict":"pass","observed":"Full historical passing result, checks, screenshots, and hashes are preserved verbatim in the referenced archive. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"This historical result is retained in the verbatim archive; the current-base correction has a fresh result below."},{"id":"phone-command-copy","attempt":3,"revision":"874b81c1ae15-dirty-attempt-48-replacement-command; base origin/main 5c7be37b6617","digest":"2da419474ba77d2bc6e6465e3e672bf3f02476be4beaa8f4a984697f389999ac","verdict":"pass","observed":"Current-base mobile Chromium passed the wrapped command and touch-sized Copy action with the phone detail flow intact. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"Rechecked on the current origin/main base after the command provenance correction; earlier attempts and their evidence remain recorded."},{"id":"phone-command-copy","attempt":4,"revision":"874b81c1ae159fddf16d0b4ebfba81c753476afd-dirty-attempt-50-consistent-provenance; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"473624766c9704d264fe0a14b26762be3193bc601507f53e63b3a5ddbd7ecce1","verdict":"pass","observed":"Current mobile Chromium passed all 6 viewer cases, including exact clipboard readback, the successor command reset, touch-sized Copy, and Back focus recovery. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"The first mobile attempt collided with another workspace on port 18108; the retry used free offset 25 and passed. The first attempt is preserved in mobile-e2e.log."},{"id":"phone-command-copy","attempt":5,"revision":"HEAD 874b81c1ae159fddf16d0b4ebfba81c753476afd; dirty attempt 51; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"b2c60c63597e05c6f3b1bb2ada7106f59311a40e3b999245b71859331d4d1ac9","observed":"Mobile Chromium passed all 6 viewer cases, including exact clipboard readback, successor control reset, touch-sized Copy, and Back focus recovery.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/mobile-e2e.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/mobile-successor-before-copy.png",".kandev/runs/compact-background-jobs/attempt-50-consistent-provenance/browser-evidence/mobile/mobile-background-work-viewer--mobile-background-work-command-copy.png"],"verdict":"pass","commands":["cd apps/web && E2E_PORT_OFFSET=28 CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --shards 1 --project mobile-chrome -- tests/task/mobile-background-work-viewer.spec.ts"],"review":{"phone/detail-copy":{"capture":".kandev/runs/compact-background-jobs/attempt-50-consistent-provenance/browser-evidence/mobile/mobile-background-work-viewer--mobile-background-work-command-copy.png","simplicity":"The full wrapped command has a reachable 44px Copy target and Back returns to the originating list.","simplicity_verdict":"pass","visual":"The phone detail presents the complete command with clear Copy and navigation controls.","visual_verdict":"pass"}},"sha256":{".kandev/runs/compact-background-jobs/attempt-50-consistent-provenance/browser-evidence/mobile/mobile-background-work-viewer--mobile-background-work-command-copy.png":"18c00cfc81900964a31da91a0b981074d024ddf8ba877336871055366f8c0720",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/mobile-successor-before-copy.png":"5820c9874956b531762b3d6f70435834eab0dea77d8cbcd2159863d5e588ae56",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/mobile-e2e.log":"7095a1e9cfa2ba87a508aa54a84cb17ada72d1183232ee7ac7f4363af3c80451"},"resolution":"This current-base attempt reruns affected behavior after the provider-revision compare-and-swap fence; earlier red attempts remain preserved."},{"id":"output-controls-retained","attempt":1,"revision":"7e9761fcedf91cc8d2e5dfa4e009829efc49150f-dirty-format-recheck","digest":"1e18d6d88751966d940d25343a71d3cda5a29da224faa1396333445553800dd7","verdict":"pass","observed":"Full historical passing result, checks, screenshots, and hashes are preserved verbatim in the referenced archive. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"}},{"id":"output-controls-retained","attempt":2,"revision":"11f1b6c011a0c8b8b8a42f98add329363ba3ebe2-dirty-37-path-candidate","digest":"763e2cfb925db5ecc8a5cffc767b6091a88b158f0d4482c7a78da644b8509d39","verdict":"pass","observed":"Full historical passing result, checks, screenshots, and hashes are preserved verbatim in the referenced archive. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"This historical result is retained in the verbatim archive; the current-base correction has a fresh result below."},{"id":"output-controls-retained","attempt":3,"revision":"874b81c1ae15-dirty-attempt-48-replacement-command; base origin/main 5c7be37b6617","digest":"2da419474ba77d2bc6e6465e3e672bf3f02476be4beaa8f4a984697f389999ac","verdict":"pass","observed":"The current-base React and desktop suites passed search, auto-scroll, local clear, output rollover, and unavailable-output behavior. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"Rechecked on the current origin/main base after the command provenance correction; earlier attempts and their evidence remain recorded."},{"id":"output-controls-retained","attempt":4,"revision":"874b81c1ae159fddf16d0b4ebfba81c753476afd-dirty-attempt-50-consistent-provenance; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"473624766c9704d264fe0a14b26762be3193bc601507f53e63b3a5ddbd7ecce1","verdict":"pass","observed":"Desktop Chromium passed search, auto-scroll, local clear, Portuguese minimum-width controls, and output-unavailable behavior. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"Current-base recheck re-ran the relevant scenario after the consistent run snapshot and successor control-state correction. Earlier red attempts remain preserved."},{"id":"output-controls-retained","attempt":5,"revision":"HEAD 874b81c1ae159fddf16d0b4ebfba81c753476afd; dirty attempt 51; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"b2c60c63597e05c6f3b1bb2ada7106f59311a40e3b999245b71859331d4d1ac9","observed":"The focused React suite passed 48 tests, and desktop Chromium covered search, auto-scroll, local clear, Portuguese minimum-width controls, and output-unavailable behavior.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/web-focused-tests.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/desktop-e2e.log"],"verdict":"pass","commands":["cd apps/web && pnpm test -- components/task/chat/background-work/background-work-panel.test.tsx components/task/chat/background-work/background-work.test.tsx lib/state/slices/session-runtime/background-work-state.test.ts","cd apps/web && E2E_PORT_OFFSET=29 CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --shards 1 --project chromium -- tests/task/background-work-command-provenance.spec.ts tests/task/background-work-viewer.spec.ts"],"review":{"desktop/detail-output-unavailable":{"capture":".kandev/runs/compact-background-jobs/attempt-49-read-and-command-state/attempt-02-local-recheck/browser-evidence/desktop/background-work-viewer--background-work-detail-output-unavailable.png","simplicity":"Unavailable output actions remain clearly disabled or absent.","simplicity_verdict":"pass","visual":"The detail retains a readable empty or unavailable-output state without crowding its toolbar.","visual_verdict":"pass"}},"sha256":{".kandev/runs/compact-background-jobs/attempt-49-read-and-command-state/attempt-02-local-recheck/browser-evidence/desktop/background-work-viewer--background-work-detail-output-unavailable.png":"b4d2ed536b2fd6a8a0966edbded07c8668ff0d37a7945a99e415b42b8ef87b15",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/desktop-e2e.log":"4bcf7179736115cab3a201afc2062c23007d67980e5aa6ed271e92f0ace485b1",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/web-focused-tests.log":"d0d92add261bc82e47bcdb0918e875404af6579fffa04ac490d272bc0e9a45b2"},"resolution":"This current-base attempt reruns affected behavior after the provider-revision compare-and-swap fence; earlier red attempts remain preserved."},{"id":"command-copy-locales-and-docs","attempt":1,"revision":"7e9761fcedf91cc8d2e5dfa4e009829efc49150f-dirty-format-recheck","digest":"1e18d6d88751966d940d25343a71d3cda5a29da224faa1396333445553800dd7","verdict":"pass","observed":"Full historical passing result, checks, screenshots, and hashes are preserved verbatim in the referenced archive. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"}},{"id":"command-copy-locales-and-docs","attempt":2,"revision":"11f1b6c011a0c8b8b8a42f98add329363ba3ebe2-dirty-37-path-candidate","digest":"763e2cfb925db5ecc8a5cffc767b6091a88b158f0d4482c7a78da644b8509d39","verdict":"pass","observed":"Full historical passing result, checks, screenshots, and hashes are preserved verbatim in the referenced archive. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"This historical result is retained in the verbatim archive; the current-base correction has a fresh result below."},{"id":"command-copy-locales-and-docs","attempt":3,"revision":"874b81c1ae15-dirty-attempt-48-replacement-command; base origin/main 5c7be37b6617","digest":"2da419474ba77d2bc6e6465e3e672bf3f02476be4beaa8f4a984697f389999ac","verdict":"pass","observed":"Current-base i18n parity, typecheck, scoped lint, documentation validation, specification catalog, and full specification lint passed. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"Rechecked on the current origin/main base after the command provenance correction; earlier attempts and their evidence remain recorded."},{"id":"command-copy-locales-and-docs","attempt":4,"revision":"874b81c1ae159fddf16d0b4ebfba81c753476afd-dirty-attempt-50-consistent-provenance; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"473624766c9704d264fe0a14b26762be3193bc601507f53e63b3a5ddbd7ecce1","verdict":"pass","observed":"Scoped Oxlint, typecheck, i18n parity, 63 public-doc tests, 61-page public-doc validation, docs catalog validation, and full specification lint passed. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"The first Oxlint invocation used repository-root paths from apps/web and reported no files; corrected web-relative paths passed. The failed invocation is preserved as oxlint-path-error.log."},{"id":"command-copy-locales-and-docs","attempt":5,"revision":"HEAD 874b81c1ae159fddf16d0b4ebfba81c753476afd; dirty attempt 51; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"b2c60c63597e05c6f3b1bb2ada7106f59311a40e3b999245b71859331d4d1ac9","observed":"Scoped Oxlint with warnings denied, web typecheck, i18n parity, documentation coverage, spec catalog and full spec lint passed.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/oxlint.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/typecheck.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/i18n.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/docs-validation.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/spec-lint.log"],"verdict":"pass","commands":["cd apps/web && pnpm run i18n:check","cd apps/web && pnpm run typecheck","cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings --format json <the 16 changed web files>","python3 scripts/list-docs.py validate","python3 scripts/lint-spec-files.py --all"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/docs-validation.log":"42ebb29a3199702eeaa9a16b5baf9fc7a9dc8a696b3f5c85bf590e5719a523e6",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/i18n.log":"d53c81554a8dae93fe1c07f20c477ac9edf61c0c6d1ca85f6e6e18ffe3c05217",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/oxlint.log":"16d23c0e1fc87f61ade5327720f1a6ee940e3dc2622be4af387d836d913636e0",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/spec-lint.log":"1fdd2681d062978da8045adf91e7a39fd3801763fe55ac6291880eaa0f4fd115",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/typecheck.log":"b85252647309154ffda6239529730f75a5be16b9df81377c726e7b18da961252"},"resolution":"This current-base attempt reruns affected behavior after the provider-revision compare-and-swap fence; earlier red attempts remain preserved."},{"id":"localized-minimum-toolbar","attempt":1,"revision":"7e9761fcedf91cc8d2e5dfa4e009829efc49150f-dirty-format-recheck","digest":"1e18d6d88751966d940d25343a71d3cda5a29da224faa1396333445553800dd7","verdict":"pass","observed":"Full historical passing result, checks, screenshots, and hashes are preserved verbatim in the referenced archive. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"}},{"id":"localized-minimum-toolbar","attempt":2,"revision":"11f1b6c011a0c8b8b8a42f98add329363ba3ebe2-dirty-37-path-candidate","digest":"763e2cfb925db5ecc8a5cffc767b6091a88b158f0d4482c7a78da644b8509d39","verdict":"pass","observed":"Full historical passing result, checks, screenshots, and hashes are preserved verbatim in the referenced archive. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"This historical result is retained in the verbatim archive; the current-base correction has a fresh result below."},{"id":"localized-minimum-toolbar","attempt":3,"revision":"874b81c1ae15-dirty-attempt-48-replacement-command; base origin/main 5c7be37b6617","digest":"2da419474ba77d2bc6e6465e3e672bf3f02476be4beaa8f4a984697f389999ac","verdict":"pass","observed":"Current-base Chromium passed both 180px Portuguese auto-scroll states plus physical Clear and the 200px command controls before and after Copy feedback. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"Rechecked on the current origin/main base after the command provenance correction; earlier attempts and their evidence remain recorded."},{"id":"localized-minimum-toolbar","attempt":4,"revision":"874b81c1ae159fddf16d0b4ebfba81c753476afd-dirty-attempt-50-consistent-provenance; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"473624766c9704d264fe0a14b26762be3193bc601507f53e63b3a5ddbd7ecce1","verdict":"pass","observed":"Current desktop Chromium passed the Portuguese 180px Auto-scroll on/off and Clear states plus 200px command and output controls before and after Copy feedback. Full attempt record, commands, captures, hashes, and raw evidence are preserved in the private history archive.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json"],"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/task-02-results-history-before-compaction.json":"79e3a8eed1a2328155990a4bc1fde889c4ae881d126bd5702f54cd8eade8d203"},"resolution":"Current-base recheck re-ran the relevant scenario after the consistent run snapshot and successor control-state correction. Earlier red attempts remain preserved."},{"id":"localized-minimum-toolbar","attempt":5,"revision":"HEAD 874b81c1ae159fddf16d0b4ebfba81c753476afd; dirty attempt 51; base origin/main 5c7be37b66178ccabd1a47f7455308feb98ef9f6","digest":"b2c60c63597e05c6f3b1bb2ada7106f59311a40e3b999245b71859331d4d1ac9","observed":"Current Chromium checks passed both pt-PT auto-scroll labels and Clear at 180px, then output and command actions at 200px before and after Copy feedback.","evidence":[".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/desktop-narrow-toolbar-e2e.log",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-180-autoscroll-on.png",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-180-autoscroll-off.png",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-180-cleared.png",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-200-output-before-actions.png",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-200-command-copied.png"],"verdict":"pass","commands":["cd apps/web && E2E_PORT_OFFSET=26 CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --shards 1 --project chromium -- tests/task/background-work-narrow-toolbar.spec.ts"],"review":{"desktop/detail-180-pt-autoscroll-on":{"capture":".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-180-autoscroll-on.png","simplicity":"The enabled label and Clear remain reachable at the minimum supported dock width.","simplicity_verdict":"pass","visual":"Both controls fit inside the Portuguese toolbar.","visual_verdict":"pass"},"desktop/detail-180-pt-autoscroll-off":{"capture":".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-180-autoscroll-off.png","simplicity":"The disabled label wraps and its full target remains reachable.","simplicity_verdict":"pass","visual":"The localized off label stays inside the 180px pane.","visual_verdict":"pass"},"desktop/detail-180-pt-cleared":{"capture":".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-180-cleared.png","simplicity":"Clear remains reachable after toggling the auto-scroll state.","simplicity_verdict":"pass","visual":"The local output is cleared while the compact toolbar remains contained.","visual_verdict":"pass"},"desktop/detail-200-pt":{"capture":".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-200-output-before-actions.png","simplicity":"Output and command actions remain reachable before Copy.","simplicity_verdict":"pass","visual":"The 200px toolbar groups wrap within the detail pane.","visual_verdict":"pass"},"desktop/detail-200-pt-copy-feedback":{"capture":".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-200-command-copied.png","simplicity":"Both command actions receive pointer input after Copy feedback.","simplicity_verdict":"pass","visual":"Copy feedback fits without horizontal overflow.","visual_verdict":"pass"}},"sha256":{".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-180-autoscroll-off.png":"35612de3e8094b1d57368559b774db8c6950c70bc0eff24cb8604c2a70b8d93c",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-180-autoscroll-on.png":"f0c60e32bccf996d8febf984148d87f5911d1fb47d0abae443267d935ef079c7",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-180-cleared.png":"6dfb22ba134915d5bc4c321fd2956ee018d2927a2ba9e7a52aea856d1c70ff1e",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-200-command-copied.png":"34a2abecec7907846b1a27dc3337c025eace7cecb35ff826f677ffe0034aa49b",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/captures/pt-200-output-before-actions.png":"a9a571dd680a74861281c86c70a1d6d27caa4a6eb168db2c272f3372911410dd",".kandev/runs/compact-background-jobs/attempt-51-successor-consistency/green/desktop-narrow-toolbar-e2e.log":"711bdfc142508faf4159d6ccbf6759771e0feb18a1b9787dd9e17ac394e2a685"},"resolution":"This current-base attempt reruns affected behavior after the provider-revision compare-and-swap fence; earlier red attempts remain preserved."}]
```

## Review history

2026-12-17 — Task 02 complete. No authorized corrections changed the approved
acceptance criteria.

- The desktop shell detail now combines status, output search, auto-scroll,
  clear, exit metadata, and available job actions in one responsive toolbar.
  Shell commands start as one-line previews with Show/Hide and Copy actions;
  expanded command text and retained output share the existing scroll region.
  Phone detail shows the wrapped command with a 44px Copy target. Copy uses the
  exact optional command value, including whitespace and newlines; display
  titles are never copied. Title-only historical rows remain inspectable
  without command actions.
- The explicit capability field added to the E2E seed path remains test support
  for readable-output scenarios. A separate optional command field now flows
  through provider observations, persistence, APIs, and the viewer because
  `AC-AGENTS-BACKGROUND-WORK-005.11` requires verbatim command copy. Provider
  capability semantics did not change. Localized feedback is present in all
  supported catalogs, and the public inspection guide covers desktop and phone
  access.

### Review correction — provider revision reset fence — 2026-12-18

Source: independent reviewer session `55669e91-a367-43d7-9312-eed6a5c2d86f`,
rechecking identity `bc658e7aa2cd6db7874a106f2d7f0bc92615283696ee71856a4afadccdb20c50`
on `origin/main` `5c7be37b66178ccabd1a47f7455308feb98ef9f6`. The reviewer
found that an older command observation could be prepared against run A, then
pass a revision-only compare-and-swap after a command-less run B committed with
provider revision zero and otherwise unchanged visible fields. The service now
advances the durable workload revision when run identity changes, forcing the
older write to retry against B. A channel-gated service regression exercises
that schedule through SQLite and verifies detail and list keep B with no
command. `AC-AGENTS-BACKGROUND-WORK-005.11` is unchanged; no acceptance
criterion or expected behavior was replaced. The independent red reproduction
and current green evidence are under
`.kandev/runs/compact-background-jobs/attempt-51-successor-consistency/`.

### Checks

- After rebasing onto the reviewed target SHA `7e9761fcedf91cc8d2e5dfa4e009829efc49150f`, the focused React suite passed 6 files and 57 tests. It covers command labels and exact copy feedback, output search, auto-scroll, local clear, output rollover, compact tabs, and dock activation.
- i18n parity passed with 11,517 referenced keys, every supported locale and pseudo catalog complete, and 866 existing orphan entries. Web typecheck and the production build passed. The typecheck emitted the existing release-notes fallback for the absent `pluginsdk/v0.9.0` changelog entry. Vite retained its existing `advancedChunks` deprecation, ineffective dynamic-import, and large-chunk warnings.
- Desktop Chromium passed 17 affected and adjacent tests; mobile Chromium passed 6. The browser checks read back the exact command, verify post-feedback action hit targets, exercise the 200px and 180px Portuguese toolbar states, and cover narrow tabs, restoration, phone copy, Back, and focus recovery. Fresh desktop and phone captures are under `.kandev/runs/compact-background-jobs/attempt-44-main-rebase/public-captures/`.
- The backend testharness Go package passed with explicit fixture workload capabilities. Public documentation validation passed 63 tests and validated 61 published pages. Spec catalog validation covered 504 decisions and 2,338 specifications, and full spec lint passed. Scoped Oxlint with `--deny-warnings` and `git diff --check` passed.

    pnpm --dir apps/web test components/task/chat/background-work/presentation.test.ts components/task/chat/background-work/background-work.test.tsx components/task/chat/background-work/background-work-clear-window.test.tsx components/task/tab-context-menu.test.tsx lib/state/dockview-background-work-panel.test.ts
    pnpm --dir apps/web run i18n:check
    pnpm --dir apps/web run typecheck
    pnpm --dir apps/web run build
    E2E_PORT_OFFSET=22 CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/background-work-viewer.spec.ts tests/task/opencode-background-work.spec.ts tests/layout/narrow-tab-strip.spec.ts tests/task/claude-monitor-lifecycle.spec.ts
    E2E_PORT_OFFSET=22 CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/background-work-viewer.spec.ts
    E2E_PORT_OFFSET=22 CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-background-work-viewer.spec.ts tests/task/mobile-claude-monitor-lifecycle.spec.ts
    go test -trimpath ./internal/office/testharness -count=1
    node --test scripts/validate-public-docs.test.mjs && node scripts/validate-public-docs.mjs
    python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
    git diff --check

Run the backend Go command from `apps/backend`. Final logs are under
`.kandev/runs/compact-background-jobs/attempt-25-final-checks/`,
`attempt-26-final-recheck/`, `attempt-27-production-build/`,
`attempt-28-final-desktop/`, `attempt-29-final-mobile/`,
`attempt-30-final-repo-checks/`, and `attempt-31-final-desktop-captures/`.

### Browser evidence

Final-code desktop captures were inspected at 1280×720, and phone captures at
mobile-chrome dimensions. Geometry and flow assertions verified the compact
normal and narrow toolbar, shared command/log scroller, exact clipboard
readback, 44px phone copy action, wrapped command, Monitor identification,
and Back/focus recovery.

| Capture | SHA-256 |
| --- | --- |
| `.kandev/runs/compact-background-jobs/attempt-31-final-desktop-captures/detail-collapsed.png` | `34a8372607ed130bf1b74326ace6b4a1568771771d3e4f2fdc6eeba91ad446ce` |
| `.kandev/runs/compact-background-jobs/attempt-31-final-desktop-captures/detail-expanded.png` | `2323874ffe0f719adc6df06107e349831906c43612f8aa455bebf1316723e513` |
| `.kandev/runs/compact-background-jobs/attempt-31-final-desktop-captures/detail-narrow.png` | `43b126164f606d0e185f5271c3ec43009f51c14e812caecb34f2a25be1fec026` |
| `.kandev/runs/compact-background-jobs/attempt-31-final-desktop-captures/command-copied.png` | `87ae1678176080dfd66a692573fedd043598b16cbc996f60bf80310c830b5753` |
| `.kandev/runs/compact-background-jobs/attempt-29-final-mobile/detail-copy.png` | `eb93c6d46e4b255ab20512bed119b43c40d01f6dea275fbfd054c40e67d16bcf` |
| `.kandev/runs/compact-background-jobs/attempt-29-final-mobile/history.png` | `ec90b30551985e19c1508d23cbe5cea91a6370bac9d73c67d110039fa6962a2f` |

### Attempts and recovery
### Attempts and recovery

Failed attempts remain under .kandev/runs/compact-background-jobs/:

- attempt-07-red captured the expected pre-fix failure: command copy UI was not
  implemented yet.
- attempt-08-unit recorded new UI assertions failing before implementation and
  existing clear-output assertions matching a hidden command pre element. The
  hidden element was removed; expanded command text now mounts only while open.
- attempt-09-unit recorded matcher setup, a stale collapsed-command selector,
  and the locale's existing copied-status wording. The assertions now use the
  available matcher, the preview selector, and the resolved localized wording.
- attempt-11-desktop recorded stale expanded-command assumptions, an E2E seed
  lacking explicit readable-output capability, and an outdated unavailable
  state assertion. The seed can declare capabilities and the updated viewer
  assertions passed.
- attempt-13-desktop recorded status badges wrapping at the default width; the
  status group now retains its width.
- attempts 14 and 16 recorded a split-resize check that widened the main pane
  instead of narrowing it. The check now asserts the detail width after the
  corrected resize and verifies control bounds.
- attempt 19 recorded the spec system-design file-size limit; the padded table
  formatting was compacted without changing table content, and full spec lint
  passed afterward.
- attempt 21 recorded the first implementation handoff rejection because
  scenario results were not yet machine-readable. The final work-order Results
  map every scenario to passing evidence and per-surface visual reviews.
- attempt 20's standalone production build passed with existing Vite chunking
  and dynamic-import warnings.
- Final integrated desktop attempt 22 passed 14 tests; mobile attempt 23 passed
  6 tests. Desktop capture attempt 24 passed 9 tests and supplied all declared
  desktop review captures. The 320px fine-pointer summary and restored hydrated
  tab are captured and inspected there.

Logs for the final build, browser, unit, localization, backend, docs, and spec
checks are in the corresponding attempt directories. The final production build log is
.kandev/runs/compact-background-jobs/attempt-27-production-build/build.log;
the earlier successful build remains under attempt-20-production-build/. The
initial full spec lint failure is preserved at
.kandev/runs/compact-background-jobs/attempt-19-spec-lint-failure/lint.log; it
identified the design file's byte limit and passed after the table formatting
adjustment. The incomplete first handoff output remains at
.kandev/runs/compact-background-jobs/attempt-21-handoff-invalid/handoff.log.
No acceptance criterion remains open.

2026-12-17 independent-review correction source: review session `55669e91-a367-43d7-9312-eed6a5c2d86f`. The reviewer found Copy feedback extending the command scroller in a 1440px window with a 252px right dock and reported configured Oxlint size violations. The correction tightens the AC-AGENTS-BACKGROUND-WORK-005.7 narrow-wrap check and the AC-AGENTS-BACKGROUND-WORK-005.11 repeated-copy check; no approved acceptance criterion was replaced. The toolbar and tests were split into focused pieces under the configured 100-line function and 600-line file limits. The work-order digest `c787cf362224862ab561720e04aa165a96f899b1ba0826d5ace1e118ffcfc291` against origin/main `7e9761fcedf91cc8d2e5dfa4e009829efc49150f` is historical and superseded by the current correction recheck.



2026-12-17 additional independent-review evidence source: review session `55669e91-a367-43d7-9312-eed6a5c2d86f`. A pt-PT shell detail in a 1440px Chromium window and a 200 CSS px right dock exposed overflow in both the output-action group and the Copy command row. The output group now has a width bound and wraps; the earlier command-action wrap remains in place. The localized minimum-toolbar scenario records geometry before actions and after Copy feedback, verifies hit testing and physical clicks, clears output, and reads back the exact command. No approved acceptance criterion was replaced. Failed proof from the original review and the current-tree red run remains under `.kandev/runs/compact-background-jobs/attempt-35-review-red/`.

### Prior independent review recheck — 2026-12-17

The follow-up from independent review session `55669e91-a367-43d7-9312-eed6a5c2d86f` requested the Portuguese toolbar states at the supported 180px minimum as well as the earlier 200px action and Copy-feedback boundary. Attempt 40 preserved the red off-label geometry at x=1443.40625; attempt 41 preserved a test-helper assertion failure, corrected by measuring command-button content fit. Attempt 42 then passed both localized E2E cases: at 180px both Auto-scroll labels and Clear fit and receive pointer hits through toggling and clearing, and at 200px Copy feedback leaves both command actions reachable for repeat Copy and Show. Attempt 43 passed 15 desktop and 6 mobile E2E tests. The refreshed implementation suite also passed 57 focused React tests, scoped Oxlint, typecheck, locale parity, testharness Go tests, public-doc validation, and spec validation. Screenshots, geometry, logs, red proof, and helper failure remain under `.kandev/runs/compact-background-jobs/attempt-40-review-red/` through `attempt-43-final-review-recheck/`. The corrected review validator approved identity `339a1ddecec297f5d6f6599a4d5f9dfda811f51ae82092cc3f8ed40357015513`; earlier failed identity `8c32bb64bf75bcbab161eae772638e0b69705d20c1fbc6ea5f5754a5aab88cfb` remains historical evidence. That approval applies to its reviewed snapshot; the later exact-command API and leading-flag label corrections require a fresh independent verdict. No acceptance criterion was replaced.

### Current correction recheck — 2026-12-17

The current candidate adds the optional exact shell `command` field and skips a
leading option when deriving timed shell tab labels. Existing criteria
`AC-AGENTS-BACKGROUND-WORK-005.3`, `.7`, and `.11` remain unchanged; the
authorized exact-command correction narrows the earlier API exclusion as noted
above. The focused React suite passed 61 tests across six files. Current
desktop checks passed three exact-copy and 252px feedback cases, one leading
flag label case, and two Portuguese 180px/200px toolbar cases. Mobile Chromium
passed five viewer cases. Scoped Oxlint, typecheck, i18n parity, production web
build, spec validation, public documentation validation, SQL guard, and
`git diff --check` passed. Nine focused Go packages passed command persistence,
migration, and provider-projection tests.

The earlier broad backend package attempt also timed out in SQLite setup and
cleanup under concurrent workspace load; `backend-focused.log` preserves that
failed attempt and `backend-targeted.log` records the successful focused run.

The first scoped Go lint attempt failed while importing missing build-cache
exports. A sequential retry reported zero issues but exceeded its five-minute
limit while unrelated workspace Go tests were running. Store conformance also
failed on missing shared-cache exports during that contention and is awaiting a
sequential retry. No local PostgreSQL DSN is configured. These attempts and the
current logs are preserved under
`.kandev/runs/compact-background-jobs/attempt-46-command-title-follow-up/`.
Independent review of this corrected snapshot is pending; no commit or push
for the current corrections has been made.

### Review correction — command provenance — 2026-12-18

Source: independent reviewer session `55669e91-a367-43d7-9312-eed6a5c2d86f`,
rechecking the current candidate against `origin/main` at
`a6c2b6791ab5cb43fc172650abf8a2f689d98cf9`. The reviewer found that a
replacement run with the same workload ID and no command could inherit the
previous run's executable text in service merge, durable storage, and web-state
fallback. The correction ties command retention to the current run ID, exposes
that ID on workload reads, and covers same-run refresh, replacement, stale
earlier-run updates, API reload, and the previous-stable command-column upgrade.
`AC-AGENTS-BACKGROUND-WORK-005.11` is clarified to require command attribution
to the invocation that established it; no approved criterion is replaced.

Attempt 48 preserves the initial red frontend regression: both replacement-run
live-update and snapshot-merge cases retained the old command. Its first
backend test compile also exposed that the API read model did not yet expose a
run ID. Those red tests and the independent reviewer reproduction are under
`.kandev/runs/compact-background-jobs/attempt-48-replacement-command/attempt-01-red/`.

### Current-base verification — 2026-12-18

`origin/main` advanced to `5c7be37b66178ccabd1a47f7455308feb98ef9f6`. The
feature branch was rebased onto that tip locally and the review corrections
reapplied without conflicts. On this tree, 16 desktop Chromium cases and 6
mobile Chromium cases passed, including same-run copy retention, replacement
run clearing after API reload, stale earlier-run delivery, 252px copy feedback,
both 180px Portuguese auto-scroll states, physical Clear, and phone Copy.

The focused React suite passed 65 tests. Backend service, SQLite, handler, and
previous-stable SQLite upgrade checks passed. Typecheck, scoped Oxlint with
warnings denied, i18n parity, public-doc validation, specification catalog and
lint, and `git diff --check` passed. Current captures and logs are under
`.kandev/runs/compact-background-jobs/attempt-48-replacement-command/attempt-03-current-main-recheck/`;
the corrected replacement state is shown in
`browser-evidence/desktop/replacement-run-command-hidden-after-reload.png`.

The first current-base phone run had one fixture restart exit before `/ready`
on port 18109 after five phone cases passed. The isolated retry and the full
phone suite passed on port 18103. A service assertion initially compared the
typed run state to a string; the assertion was corrected and the service suite
passed. One first log target was mislocated under `apps/`; the checks were
rerun with logs under the attempt directory. These attempts remain preserved.
PostgreSQL upgrade conformance was not run because
`KANDEV_TEST_POSTGRES_DSN` is not configured. Independent review is pending;
no push or PR mutation has been made.

### Review correction — consistent run snapshot and successor controls — 2026-12-18

Source: independent reviewer session `55669e91-a367-43d7-9312-eed6a5c2d86f`,
rechecking implementation identity `1e9e5acf` on base
`5c7be37b66178ccabd1a47f7455308feb98ef9f6`. The reviewer found that a detail
or list read could combine a workload row from run A with run B's ID during a
SQLite replacement write. It also found that command disclosure and copy
feedback could survive from A into B, including a late completion of A's copy.
The correction reads the workload and latest run ID in one SQL statement and
keys command-view state by run ID and command value. The SQLite interleaving
test drives the write through the real service and repository; desktop and
phone coverage check the successor's collapsed state, absent prior feedback,
and exact clipboard value. `AC-AGENTS-BACKGROUND-WORK-005.11` is unchanged.
The review's red probe and reproduction remain under
`.kandev/runs/compact-background-jobs/attempt-49-read-and-command-state/attempt-01-red/`.
The current correction recheck passed the service interleaving regression for
both detail and list, the service/SQLite/handler and previous-stable upgrade
tests, 66 React tests, scoped Oxlint, typecheck, and i18n parity. Desktop
Chromium passed all 17 relevant cases; mobile Chromium passed all 6 viewer
cases after retrying on a free port. The first mobile attempt collided with a
different workspace on port 18108 and remains preserved. Fresh logs and
successor screenshots are under
`.kandev/runs/compact-background-jobs/attempt-50-consistent-provenance/`.
The first scoped Oxlint invocation used repository-root paths from the web
directory and found no files; the corrected web-relative run passed. That
empty lint attempt is also preserved in the same directory.
