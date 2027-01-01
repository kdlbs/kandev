---
created: 2026-12-16
status: implemented
requirements:
  - REQ-AGENTS-OPENCODE-CREDIT-001
system_design:
  - ../../specs/agents/system-design/opencode-credit-classification.md
legacy_specs: []
---

# OpenCode Go empty balance

## Overview

Recognize the saved ACP failure and verify both recovery paths in one pass.
[Agents owns the classification](../../specs/agents/requirements/opencode-credit-classification.md).
The existing policy already handles hard quota failures.

## Scope

Include the combined Go exhaustion and empty balance notice. Exclude live
requests, numerical usage tracking, new timers, routing changes and UI work.

## Technical approach

Extend `ruleOpenCodeGoUsageLimit` in `routingerr/rules.go` with a bounded
alternative using `mustRuleOutsideMarkdownFences`. Keep the original phrase,
rule identity, flags and priority. Reuse the current policy and circuit keys.

| Provider and transport | Evidence | Expected handling | Check |
| --- | --- | --- | --- |
| OpenCode ACP prompt | Combined notice | Hard quota | Saved prompt fixture |
| OpenCode ACP or stderr | Period notice with reset | Keep period hint | Correlation test |
| Other agents or partial messages | Unsupported diagnostic | Existing rules | Negative cases |

## Tests

- AC-AGENTS-OPENCODE-CREDIT-001.8 uses the positive, negative and timed cases in
  `opencode_go_usage_limit_test.go` and `TestClassifyKanbanFailure_OpenCodeGoEmptyBalance`
  in `event_handlers_transient_opencode_test.go`.
- AC-AGENTS-OPENCODE-CREDIT-001.9 uses the same fixed-profile test and
  `TestEngineRoutesProviderQuotaNotices` in `engine_provider_quota_test.go`
  for the full selection, suspension and probe cycle.

## Work orders

- [x] [Task 01 – Recognize the empty balance diagnostic](task-01-empty-balance.md)

## Verification results

Implementation checks passed: the focused classifier, ACP prompt and dynamic
route tests; full routing-error and dynamic suites; race suites for those
packages; changed-file Go lint; and `make -C apps/backend build-kandev`. Plan
validation, document inventory validation, spec lint, `plan.py next`,
`plan.py handoff`, and `git diff --check` also passed. Scenario commands and
evidence hashes are recorded in the work-order Results. A second full
`make -C apps/backend build` attempt waited on the shared Go build lock during
other workspace builds and was interrupted at `build-agentctl`; the
cross-target helper portion remains unverified.

## Risks

A broad match could suspend healthy profiles sharing a credential. A match
limited to the model name could miss the same account error on other models.
