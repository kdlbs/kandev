---
id: "01-empty-balance"
specification_version: 1
title: "Recognize the OpenCode Go empty balance diagnostic"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-OPENCODE-CREDIT-001
acceptance_criteria:
  - AC-AGENTS-OPENCODE-CREDIT-001.8
  - AC-AGENTS-OPENCODE-CREDIT-001.9
system_design:
  - ../../specs/agents/system-design/opencode-credit-classification.md
---

# Task 01 – Recognize the OpenCode Go empty balance diagnostic

## Summary

Replay the sanitized error through the classifier and recovery tests before
extending the existing Go quota rule. Keep production changes in the rule table.

## In scope

Use the saved ACP prompt message with RPC code `-32603`, agent `opencode-acp`
and model `opencode-go/deepseek-v4.1-flash`.

> Internal error: invalid_request_error: Your OpenCode Go limit is used up. Use balance is on, but your balance is empty. Add balance at to keep going, or wait until the limit resets

## Out of scope

Live prompts, new provider state, replay policy, UI and accounting changes.

## Acceptance

- Identify the full error even when the trailing instructions are removed.
- Reject ambiguous text and preserve period hints and structured precedence.
- Verify manual fixed recovery and default dynamic fallback with shared credentials.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/routingerr/rules.go",
    "apps/backend/internal/agent/runtime/routingerr/routingerr.go",
    "apps/backend/internal/agent/runtime/routingerr/opencode_go_usage_limit_test.go",
    "apps/backend/internal/agent/runtime/dynamic/engine.go",
    "apps/backend/internal/agent/runtime/dynamic/engine_provider_quota_test.go",
    "apps/backend/internal/orchestrator/event_handlers_transient_messages.go",
    "apps/backend/internal/orchestrator/event_handlers_transient_opencode_test.go"
  ],
  "scenarios": [
    {
      "id": "prompt",
      "ac": ["AC-AGENTS-OPENCODE-CREDIT-001.8","AC-AGENTS-OPENCODE-CREDIT-001.9"],
      "owner": "01-empty-balance",
      "setup": "Fixed OpenCode profile and saved ACP prompt error",
      "action": "Pass the failure through classifyKanbanFailure and Decide",
      "expected": "High-confidence hard quota, fallback eligible, no reset hint and manual fixed recovery",
      "check": "TestClassifyKanbanFailure_OpenCodeGoEmptyBalance in orchestrator",
      "surfaces": []
    },
    {
      "id": "boundaries",
      "ac": ["AC-AGENTS-OPENCODE-CREDIT-001.8"],
      "owner": "01-empty-balance",
      "setup": "Full and suffix-free fixtures, bare wrapper, balance alone, fenced and quoted examples, other agent, HTTP 429 and 401, timed period notice",
      "action": "Classify each input in routingerr",
      "expected": "Both complete signatures and 429 yield Go quota, 401 keeps auth, period keeps its reset, unrelated inputs never acquire Go quota",
      "check": "Extend TestClassify_OpenCodeGoUsageLimit cases in routingerr",
      "surfaces": []
    },
    {
      "id": "recovery",
      "ac": ["AC-AGENTS-OPENCODE-CREDIT-001.9"],
      "owner": "01-empty-balance",
      "setup": "Two candidates share a binding and a third is healthy",
      "action": "Apply the classified prompt failure, select in another session, advance the clock and release a successful probe",
      "expected": "Both sessions select healthy, one probe runs at expiry and success clears the suspension",
      "check": "TestEngineRoutesProviderQuotaNotices in dynamic",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the root. Save verbose failing and passing output for each scenario.
The highest risk is suspending an unrelated account. Verify the negative
cases alongside the healthy binding decision. All checks are nonvisual.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/agent/runtime/routingerr ./internal/agent/runtime/dynamic ./internal/orchestrator -run 'TestClassify_OpenCodeGoUsageLimit|TestEngineRoutesProviderQuotaNotices|TestClassifyKanbanFailure_OpenCodeGoEmptyBalance')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agent/runtime/routingerr ./internal/agent/runtime/dynamic)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

Under `apps/backend/internal/` change only `agent/runtime/routingerr/rules.go`
and the three test files listed in Scenarios.

## Dependencies

None.

## Risks

Preserve the existing Go signature when adding the second form. Keep matches
on one line to avoid joining unrelated evidence.

## Parallelism

`sequential`

## Inputs

Use the linked design's Classification and Recovery sections and the sanitized
fixture above. Extend the existing Go and dynamic tables.

## Results

```json
[
  {
    "id": "boundaries",
    "attempt": 1,
    "revision": "b6c93146a811 plus dirty implementation inputs",
    "digest": "85088a6f7a08a3bcc2d5ef47c568792983857e3d975ab7af799cedd6a3940304",
    "observed": "The full and suffix-free empty-balance diagnostics failed as agent_runtime_error, as expected before the rule change. Existing Go usage wording, negative cases, and the period reset case passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/red-focused.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/red-focused.txt": "ca88634d1320270413dc88d8376a812d77e451e44884b491577c9e210ae620f5"
    },
    "verdict": "fail"
  },
  {
    "id": "boundaries",
    "attempt": 2,
    "revision": "b6c93146a811 plus dirty implementation inputs",
    "digest": "85088a6f7a08a3bcc2d5ef47c568792983857e3d975ab7af799cedd6a3940304",
    "observed": "Full and suffix-free signatures classify as high-confidence hard quota_limited. The existing Go phrase and period notice retain their rule and reset hint; wrapper-only, balance-only, quoted, fenced, and other-provider cases do not match the Go rule. HTTP 401 keeps auth and HTTP 429 retains the existing hard-quota exception.",
    "evidence": [
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/green-focused.txt",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/green-routingerr.txt",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/race-routing-dynamic.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/green-focused.txt": "6d460a4692c23f9b7a16330017c41141615bddbb56b63fb9cacae9c7e19adf83",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/green-routingerr.txt": "47a88c5656f0f3fee7facdff46c39a2937e7a45a27d9c998e39a6e29e93a2820",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/race-routing-dynamic.txt": "1d96711b73f84072698158a4f5b9b5b6bc97fe3026e1cc4955509ad166405e60"
    },
    "verdict": "pass",
    "resolution": "Added a bounded line-leading alternative to the existing Go usage rule and ignored fenced examples. The exact focused test command and affected routing-error package checks passed."
  },
  {
    "id": "prompt",
    "attempt": 1,
    "revision": "b6c93146a811 plus dirty implementation inputs",
    "digest": "85088a6f7a08a3bcc2d5ef47c568792983857e3d975ab7af799cedd6a3940304",
    "observed": "The first focused run returned exit 1 during orchestrator compilation because shared Go build-cache export files were missing; the prompt-boundary assertion did not run.",
    "evidence": [
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/red-focused.txt",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/execution-notes.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/red-focused.txt": "ca88634d1320270413dc88d8376a812d77e451e44884b491577c9e210ae620f5",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/execution-notes.txt": "c5ab55581685c07aa923e1f48a00bbe55f9fea994977edd2ea83ed6f2a660d05"
    },
    "verdict": "blocked"
  },
  {
    "id": "prompt",
    "attempt": 2,
    "revision": "b6c93146a811 plus dirty implementation inputs",
    "digest": "85088a6f7a08a3bcc2d5ef47c568792983857e3d975ab7af799cedd6a3940304",
    "observed": "The retry reproduced the classifier and dynamic red cases, then was interrupted with exit 130 while the orchestrator test package compiled behind shared-host Go builds.",
    "evidence": [
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/red-focused-retry.txt",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/execution-notes.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/red-focused-retry.txt": "efc39dc3fafcd4a731653df8fcb20694a8fc6455f433e2811a9c68b18709e9f5",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/execution-notes.txt": "c5ab55581685c07aa923e1f48a00bbe55f9fea994977edd2ea83ed6f2a660d05"
    },
    "verdict": "blocked",
    "resolution": "After the rule change, reran the exact focused command. It passed, including the saved ACP prompt through classifyKanbanFailure and the fixed-profile manual decision."
  },
  {
    "id": "prompt",
    "attempt": 3,
    "revision": "b6c93146a811 plus dirty implementation inputs",
    "digest": "85088a6f7a08a3bcc2d5ef47c568792983857e3d975ab7af799cedd6a3940304",
    "observed": "The saved ACP prompt error with RPC code -32603 and model opencode-go/deepseek-v4.1-flash classified as high-confidence hard quota_limited with fallback eligibility and no reset hint. Fixed-profile recovery remained manual; RPC -32603 with only the generic wrapper did not classify as quota.",
    "evidence": [
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/green-focused.txt",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/execution-notes.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/green-focused.txt": "6d460a4692c23f9b7a16330017c41141615bddbb56b63fb9cacae9c7e19adf83",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/execution-notes.txt": "c5ab55581685c07aa923e1f48a00bbe55f9fea994977edd2ea83ed6f2a660d05"
    },
    "verdict": "pass",
    "resolution": "The compiled orchestrator boundary test passed after the shared build cache recovered."
  },
  {
    "id": "recovery",
    "attempt": 1,
    "revision": "b6c93146a811 plus dirty implementation inputs",
    "digest": "85088a6f7a08a3bcc2d5ef47c568792983857e3d975ab7af799cedd6a3940304",
    "observed": "The OpenCode Go empty-balance input classified as agent_runtime_error, so the existing dynamic route test could not select the healthy binding before the fix.",
    "evidence": [
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/red-focused.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/red-focused.txt": "ca88634d1320270413dc88d8376a812d77e451e44884b491577c9e210ae620f5"
    },
    "verdict": "fail"
  },
  {
    "id": "recovery",
    "attempt": 2,
    "revision": "b6c93146a811 plus dirty implementation inputs",
    "digest": "85088a6f7a08a3bcc2d5ef47c568792983857e3d975ab7af799cedd6a3940304",
    "observed": "The default dynamic policy skipped both candidates sharing the exhausted credential, selected the healthy binding for the failed and other session, admitted one primary probe at cooldown expiry, and cleared the suspension on successful probe release.",
    "evidence": [
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/green-focused.txt",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/green-routing-dynamic-full.txt",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/race-routing-dynamic.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/green-focused.txt": "6d460a4692c23f9b7a16330017c41141615bddbb56b63fb9cacae9c7e19adf83",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/green-routing-dynamic-full.txt": "52d07a41ed58e47deb78baca7886957bddf0b8dca2d545fee2add311ba00404b",
      "/root/.cache/kdev-control/runs/task-594e32c5-opencode-go-empty-balance/race-routing-dynamic.txt": "1d96711b73f84072698158a4f5b9b5b6bc97fe3026e1cc4955509ad166405e60"
    },
    "verdict": "pass",
    "resolution": "The existing dynamic engine and credential circuit implementation required no production change; its selection, cooldown and probe cycle passed with the new classification."
  }
]
```
