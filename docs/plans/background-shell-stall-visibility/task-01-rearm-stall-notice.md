---
id: "01-rearm-stall-notice"
specification_version: 1
title: "Repeat the stall notice after each silence"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-STALL-RECOVERY-001
acceptance_criteria:
  - AC-AGENTS-AGENT-STALL-RECOVERY-001.2
  - AC-AGENTS-AGENT-STALL-RECOVERY-001.8
  - AC-AGENTS-AGENT-STALL-RECOVERY-001.15
system_design:
  - ../../specs/agents/system-design/agent-stall-recovery.md
---

# Task 01: Repeat the stall notice after each silence

## Summary

Report each uninterrupted silence once, instead of once per prompt. This applies
to all agents and to both the waiting and dispatch-only watchdogs.

## In scope

- Track the last reported activity epoch in both watchdogs.
- Extend the existing desktop and phone stall journey with a second silence.

## Out of scope

- Threshold, cancellation, and turn-settlement changes.
- Provider-specific behavior.

## Acceptance

- Silence, activity, then silence yields two stall events in both watchdogs.
- Continued silence and metadata-only frames yield no additional event.
- The second notice is visible and actionable after reload.

## ASCII UI preview

See Views A and B in the [plan](plan.md#ascii-ui-preview). This task uses the
existing generic text (AC-AGENTS-AGENT-STALL-RECOVERY-001.2).

```text
Still waiting for the agent.   [Cancel turn]
```

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/session.go","apps/backend/internal/agent/runtime/lifecycle/manager_dispatched_stall.go","apps/backend/internal/agent/runtime/lifecycle/stall_acceptance_test.go","apps/backend/internal/agent/runtime/lifecycle/dispatched_prompt_stall_test.go","apps/web/e2e/helpers/silent-prompt-stall.ts","apps/web/e2e/tests/session/stall-notice-recovery.spec.ts","apps/web/e2e/tests/session/mobile-stall-notice-recovery.spec.ts"],"scenarios":[{"id":"rearm-waiting","ac":["AC-AGENTS-AGENT-STALL-RECOVERY-001.2","AC-AGENTS-AGENT-STALL-RECOVERY-001.8","AC-AGENTS-AGENT-STALL-RECOVERY-001.15"],"owner":"01-rearm-stall-notice","setup":"accepted prompt with a waiter","action":"silence, activity, silence, metadata","expected":"exactly two stall events","check":"TestWaitForPromptDone_ReportsEachSilenceOnce","surfaces":[]},{"id":"rearm-dispatched","ac":["AC-AGENTS-AGENT-STALL-RECOVERY-001.2","AC-AGENTS-AGENT-STALL-RECOVERY-001.8","AC-AGENTS-AGENT-STALL-RECOVERY-001.15"],"owner":"01-rearm-stall-notice","setup":"accepted dispatch-only prompt","action":"silence, activity, silence, metadata","expected":"exactly two stall events","check":"TestDispatchOnlyPromptReportsEachSilenceOnce","surfaces":[]},{"id":"second-notice","ac":["AC-AGENTS-AGENT-STALL-RECOVERY-001.2","AC-AGENTS-AGENT-STALL-RECOVERY-001.8","AC-AGENTS-AGENT-STALL-RECOVERY-001.15"],"owner":"01-rearm-stall-notice","setup":"mock turn with two silent gates","action":"release output, wait for silence, reload","expected":"one visible new notice with Cancel turn","check":"managed Playwright","surfaces":["desktop","phone"]}]}
```

## Verification

Run from the repository root:

```bash
(cd apps/backend && go test -count=1 -trimpath -run 'Stall|WaitForPromptDone|DispatchOnly' ./internal/agent/runtime/lifecycle)
(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/session/stall-notice-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome tests/session/mobile-stall-notice-recovery.spec.ts)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_dispatched_stall.go`
- The lifecycle tests and E2E helper listed in Scenarios.

## Dependencies

None.

## Risks

- A test that relies on one notice per generation needs an explicit silence boundary.

## Parallelism

`sequential`

## Inputs

- [Stall design](../../specs/agents/system-design/agent-stall-recovery.md), Repeated silence.
- `reportPromptStall`, `capturePromptStall`, `markLifecycleActivity`.

## Results

Before the change both lifecycle regressions failed with one stall event instead
of two. After it, the lifecycle selection passed, also with `-race`.

Browser runs: `chromium` 6 passed, `mobile-chrome` 5 passed, shared with Task 02.
Two earlier phone runs failed in existing fixture assertions. One measured a 44px
target as 43.99997px. The other waited 5 seconds while prompt admission took 4.
The test now rounds the height and allows 20 seconds.

One later desktop rerun failed during cleanup because `session.stop` could not
confirm shutdown. All notice assertions had passed. The case then passed 8 of 8
repeats and the final run. Its cause is not established. This change does not edit
the shutdown path.


```json
[{"id": "rearm-waiting", "attempt": 1, "revision": "be638727ba plus uncommitted changes", "digest": "bd070fed6ed627695cd1c24673f4f4e6ec41f9e8bc44d8d1cad0a86f65c26352", "observed": "Two events for two silences; none for continued silence or metadata", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/lifecycle.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/lifecycle.txt": "325022aa7452b6fe98b654e7f8afc06b82e6a89046358a7b8eea147fdbeb5d45"}}, {"id": "rearm-dispatched", "attempt": 1, "revision": "be638727ba plus uncommitted changes", "digest": "bd070fed6ed627695cd1c24673f4f4e6ec41f9e8bc44d8d1cad0a86f65c26352", "observed": "Two events for two silences; none for continued silence or metadata", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/lifecycle.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/lifecycle.txt": "325022aa7452b6fe98b654e7f8afc06b82e6a89046358a7b8eea147fdbeb5d45"}}, {"id": "second-notice", "attempt": 1, "revision": "be638727ba plus uncommitted changes", "digest": "bd070fed6ed627695cd1c24673f4f4e6ec41f9e8bc44d8d1cad0a86f65c26352", "observed": "Two stored notices, one visible and actionable after reload", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/chromium.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/mobile-chrome.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/chromium.txt": "927d4d2e217cb36ccf0a900d36693083640a096186f4bc5fd9fad081ecb20674", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/mobile-chrome.txt": "6c8175d6ada25aade14a88418996b079120bbd2d3dc2cf6f5be3dce2dd16870f", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/chromium/silent-prompt-stall--desktop-repeated-silence.png": "91141f5bc48bc2947a7e08e085b5b143c2831992233bf960f365ccac7f0c0a15", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/mobile-chrome/silent-prompt-stall--phone-repeated-silence.png": "7938bad2d7bc5d2310ad7b39d3904757332bd3ef95513e9ca8cfda8494f2e5b5"}, "review": {"desktop": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/chromium/silent-prompt-stall--desktop-repeated-silence.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}, "phone": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/mobile-chrome/silent-prompt-stall--phone-repeated-silence.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}}}, {"id": "rearm-waiting", "attempt": 2, "revision": "be638727ba plus uncommitted changes", "digest": "97b5bd8ca91fc36ca1ecc5af908362af9120af02d6f670db6116c33096842cf4", "observed": "Two events for two silences; none for continued silence or metadata", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/lifecycle.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/lifecycle.txt": "f0c3365f1db686ee73933c78a049bdc4f3747dbc85cea0caf061fb978a4d644b"}, "resolution": "Rerun after the documented command syntax changed the order digest; no code changed"}, {"id": "rearm-dispatched", "attempt": 2, "revision": "be638727ba plus uncommitted changes", "digest": "97b5bd8ca91fc36ca1ecc5af908362af9120af02d6f670db6116c33096842cf4", "observed": "Two events for two silences; none for continued silence or metadata", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/lifecycle.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/lifecycle.txt": "f0c3365f1db686ee73933c78a049bdc4f3747dbc85cea0caf061fb978a4d644b"}, "resolution": "Rerun after the documented command syntax changed the order digest; no code changed"}, {"id": "second-notice", "attempt": 2, "revision": "be638727ba plus uncommitted changes", "digest": "97b5bd8ca91fc36ca1ecc5af908362af9120af02d6f670db6116c33096842cf4", "observed": "Notice assertions passed; desktop cleanup could not confirm session shutdown", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/chromium-attempt2-failed.txt"], "verdict": "fail", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/chromium-attempt2-failed.txt": "2d065f7e171af389ebd5bb035a78af5452e3168cfb1ca36b7c5aab7f35c7dbe4"}, "resolution": "Rerun after the documented command syntax changed the order digest; no code changed"}, {"id": "second-notice", "attempt": 3, "revision": "be638727ba plus uncommitted changes", "digest": "97b5bd8ca91fc36ca1ecc5af908362af9120af02d6f670db6116c33096842cf4", "observed": "Two stored notices, one visible and actionable after reload", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/chromium.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/mobile-chrome.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/chromium.txt": "6d52831f1bed4a8431d151fb29e99451d2001d31f02a754c640e45e2d1900f0b", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/mobile-chrome.txt": "4cb0cadd690f8da89b6afdee392694f13819053e390c707b67d573b55de06742", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/chromium/silent-prompt-stall--desktop-repeated-silence.png": "27de7329a319ec8f7713c08dd61635c20c63da538ba57fb0018cac1346c2a975", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/mobile-chrome/silent-prompt-stall--phone-repeated-silence.png": "9c45eddae3c3a89f475e10f318d82387a718f44b151573aa02ba0816a6053f44"}, "review": {"desktop": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/chromium/silent-prompt-stall--desktop-repeated-silence.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}, "phone": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/t1/mobile-chrome/silent-prompt-stall--phone-repeated-silence.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}}, "resolution": "The cleanup failure did not recur in 8 repeated runs or this rerun; no code changed"}, {"id": "rearm-waiting", "attempt": 3, "revision": "be638727ba plus uncommitted changes", "digest": "bfdb55667e0d75d05bda46c383a1fb2190b1823f23cdee1b207755c208af8e26", "observed": "Two events for two silences; none for continued silence or metadata", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/lifecycle.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/lifecycle.txt": "b1fc1fb70cebff231b05d6f853f09aebe81c67a216bf9c0402bfa48380666c96"}, "resolution": "Rerun after documentation edits and the relocation test fixture fix"}, {"id": "rearm-dispatched", "attempt": 3, "revision": "be638727ba plus uncommitted changes", "digest": "bfdb55667e0d75d05bda46c383a1fb2190b1823f23cdee1b207755c208af8e26", "observed": "Two events for two silences; none for continued silence or metadata", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/lifecycle.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/lifecycle.txt": "b1fc1fb70cebff231b05d6f853f09aebe81c67a216bf9c0402bfa48380666c96"}, "resolution": "Rerun after documentation edits and the relocation test fixture fix"}, {"id": "second-notice", "attempt": 4, "revision": "be638727ba plus uncommitted changes", "digest": "bfdb55667e0d75d05bda46c383a1fb2190b1823f23cdee1b207755c208af8e26", "observed": "Two stored notices, one visible and actionable after reload", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/chromium.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/mobile-chrome.txt"], "verdict": "pass", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/chromium.txt": "4835d7c9a211bcb1a008b83454dc2f772a4e7df9f7bb98f8cc2441abe3e1c7fc", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/mobile-chrome.txt": "0cccadb9fe1ed13bc23001e55111c0b3600f9bca7374cfc47c74635dd8afe065", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/silent-prompt-stall--desktop-repeated-silence.png": "5ae049b39be1ea4867f3e43ec86f7c02a918d88830cb70f2cb9145f3bf6465e1", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/silent-prompt-stall--phone-repeated-silence.png": "e57597120aa7d469d5124e70facebaa42f8f9f449d3009385a61545fd23e26db"}, "review": {"desktop": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/silent-prompt-stall--desktop-repeated-silence.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}, "phone": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a3/silent-prompt-stall--phone-repeated-silence.png", "simplicity_verdict": "pass", "simplicity": "One inline row states what the turn waits for and offers one action", "visual_verdict": "pass", "visual": "Copy and Cancel turn fit on one line without clipping or overlap"}}, "resolution": "Rerun after documentation edits and the relocation test fixture fix"}, {"id": "second-notice", "attempt": 5, "revision": "2263911ae387d523ecafff671d238d40c9629a75 plus exit-code fix in working tree", "digest": "bc9d12f3b7307abad12552ef96eb2be126a50c4270b9cf42a8b729d3bc1b8555", "observed": "Two stored notices; the second remains visible and actionable after reload", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/stall-chromium.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/stall-mobile-chrome.txt"], "verdict": "pass", "resolution": "Reverified after the PR review fix; this scenario was rerun on the updated package.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/stall-chromium.txt": "130dcd98c6c4388fe31d74771db4b0a85bd1660cb7849439f22e3dad35eb343a", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/stall-mobile-chrome.txt": "581148095b1eaea16e060ba20997b4f5be93c9b73ac4ac8e0e268208da90e1e1", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/silent-prompt-stall--desktop-repeated-silence.png": "c93ba53942f5e8c8261a52899b2afc64808e4238869719f264e748ed1c6fb9fa", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/silent-prompt-stall--phone-repeated-silence.png": "92467a2b69c9c128994a121bc220c9228a3e2f6aedd255e87eda0e385b6238f1"}, "review": {"desktop": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/silent-prompt-stall--desktop-repeated-silence.png", "simplicity_verdict": "pass", "simplicity": "The repeated notice stays in the existing inline recovery row.", "visual_verdict": "pass", "visual": "Copy and Cancel turn are visible without clipping."}, "phone": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/silent-prompt-stall--phone-repeated-silence.png", "simplicity_verdict": "pass", "simplicity": "The repeated notice keeps Cancel turn reachable inline.", "visual_verdict": "pass", "visual": "Copy and the 44px cancellation target fit the phone chat."}}}, {"id": "rearm-waiting", "attempt": 4, "revision": "2263911ae387d523ecafff671d238d40c9629a75 plus exit-code fix in working tree", "digest": "bc9d12f3b7307abad12552ef96eb2be126a50c4270b9cf42a8b729d3bc1b8555", "observed": "Exactly two stall events for two silences; continued silence and metadata add none", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/lifecycle.txt"], "verdict": "pass", "resolution": "Rerun after the review fix and documentation/plan updates.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/lifecycle.txt": "df83e28fda5ef90155a08c842423257e7efdf483ce6f145d1e7d65f1c228d5b7"}}, {"id": "rearm-dispatched", "attempt": 4, "revision": "2263911ae387d523ecafff671d238d40c9629a75 plus exit-code fix in working tree", "digest": "bc9d12f3b7307abad12552ef96eb2be126a50c4270b9cf42a8b729d3bc1b8555", "observed": "Exactly two stall events for two silences; continued silence and metadata add none", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/lifecycle.txt"], "verdict": "pass", "resolution": "Rerun after the review fix and documentation/plan updates.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a6/lifecycle.txt": "df83e28fda5ef90155a08c842423257e7efdf483ce6f145d1e7d65f1c228d5b7"}}, {"id": "rearm-waiting", "attempt": 5, "revision": "7841f657d0cbe5e3c8fa01d97407c404c8d34691", "digest": "a6135d29a5ea6fda1adf43f82be41d9a2c1d2ae70364e99909345b885d7a703b", "observed": "Exactly two stall events for two silences; continued silence and metadata add none", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/lifecycle.txt"], "verdict": "pass", "resolution": "Rerun after rebasing onto main; product inputs were retested at the rebased head.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/lifecycle.txt": "77c5fee00ad9743174f6dd6fa9b96219420d51731f22dec14eba20c89c0fb685"}}, {"id": "rearm-dispatched", "attempt": 5, "revision": "7841f657d0cbe5e3c8fa01d97407c404c8d34691", "digest": "a6135d29a5ea6fda1adf43f82be41d9a2c1d2ae70364e99909345b885d7a703b", "observed": "Exactly two stall events for two silences; continued silence and metadata add none", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/lifecycle.txt"], "verdict": "pass", "resolution": "Rerun after rebasing onto main; product inputs were retested at the rebased head.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/lifecycle.txt": "77c5fee00ad9743174f6dd6fa9b96219420d51731f22dec14eba20c89c0fb685"}}, {"id": "second-notice", "attempt": 6, "revision": "7841f657d0cbe5e3c8fa01d97407c404c8d34691", "digest": "a6135d29a5ea6fda1adf43f82be41d9a2c1d2ae70364e99909345b885d7a703b", "observed": "Two stored notices; the second remains visible and actionable after reload", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/stall-chromium.txt", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/stall-mobile-chrome.txt"], "verdict": "pass", "resolution": "Rerun after rebasing onto main; product inputs were retested at the rebased head.", "sha256": {"/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/stall-chromium.txt": "640f636ffbfdcd4be5ef42b4aa26c75410d4060b62b5c43b343660f09ee52119", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/stall-mobile-chrome.txt": "e0b0cdaf2c23e8c4c1ca9ceb9705e6e3710a9a784d46a7a2527cbbca2edbc056", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/silent-prompt-stall--desktop-repeated-silence.png": "256cb7eb7cad835029f8d9d03ab860262e83fa5867dce80e09e85d620dd904b3", "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/silent-prompt-stall--phone-repeated-silence.png": "b68bf26ef86ce487eff4c155a1dcafc08181d4fbee7b29d4a74fc539222c733d"}, "review": {"desktop": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/silent-prompt-stall--desktop-repeated-silence.png", "simplicity_verdict": "pass", "simplicity": "The repeated notice stays in the existing inline recovery row.", "visual_verdict": "pass", "visual": "Copy and Cancel turn are visible without clipping."}, "phone": {"capture": "/Users/cfl12/.cache/kdev-control/runs/background-shell-stall/a7/silent-prompt-stall--phone-repeated-silence.png", "simplicity_verdict": "pass", "simplicity": "The repeated notice keeps Cancel turn reachable inline.", "visual_verdict": "pass", "visual": "Copy and the cancellation target fit the phone chat."}}}]
```
