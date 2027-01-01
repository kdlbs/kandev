---
id: "03-automation-validation"
title: "Validate effective MCP inputs as the automation creator"
status: completed
wave: 3
depends_on:
  - "02-runtime-delivery"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-SHARED-SECRETS-003
  - REQ-WORKSPACES-SHARED-SECRETS-005
acceptance_criteria:
  - AC-WORKSPACES-SHARED-SECRETS-005.2
  - AC-WORKSPACES-SHARED-SECRETS-005.3
  - AC-WORKSPACES-SHARED-SECRETS-005.6
  - AC-WORKSPACES-SHARED-SECRETS-005.7
  - AC-WORKSPACES-SHARED-SECRETS-005.8
  - AC-WORKSPACES-SHARED-SECRETS-005.11
  - AC-WORKSPACES-SHARED-SECRETS-005.12
system_design:
  - ../../specs/workspaces/system-design/shared-secrets.md
---

# Task 03: Validate effective MCP inputs as the automation creator

## Summary

Make existing automation credential validation include its effective MCP inputs using saved creator authority and the Task 02 validation path. Prove that run/retry authorization remains current and independent from personal profile choices.

## In scope

- Pass the automation selection contribution and applicable target-mode context through the existing lifecycle credential-validation request. Reuse `PrepareAutomationCredentialActorContext` and native selection composition.
- Validate at enabled-save, enablement, and launch; return safe MCP/input validation context without values or runtime use rows.
- Reuse native run/retry paths to supply real creator/run/task/session identity at delivery. Preserve fixed creator, private-executor permission, process-bound selection contributions, and failed-run semantics.
- Verify repo-free automation, unselected invalid MCPs, creator membership loss between save and run, retry after eligibility restoration, and a same-named profile personal choice.

## Out of scope

New MCP grant rows, profile input slots, org secrets, changes to existing repository grant contracts, and real schedule activation.

## Acceptance

1. Eligible saved creators can enable and run a repo-free automation with selected Shared MCPs; ineligible creators fail selected-input preflight. Validation writes no use row and returns no value.
2. A saved valid definition becomes ineligible before execution and records the existing failed-run result without provider effects. A supported explicit retry after authority restoration rechecks and succeeds, attributing real delivery to the creator/run.
3. Effective selections and exclusions match runtime context. An unselected invalid definition cannot block the run, and profile choices or repository grants cannot replace/authorize an MCP input merely because its name matches.

## Verification

Run from repository root. Actual regression locations and results are recorded below.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run 'AutomationCredential|AutomationMCP|MCP|Shared' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/automation ./internal/agent/runtime/lifecycle ./internal/orchestrator -run 'Automation.*(Credential|MCP|Mcp|Retry)|Shared|MCP.*Automation' -count=1)
git diff --check
```

Reachable history: save an enabled eligible automation -> persist creator/selection -> narrow its Shared policy or remove creator membership -> request native run/retry -> observe failed-run and zero provider effects. A direct validator call alone does not prove runtime enforcement. Restore eligibility and explicitly retry with all ordinary executor/profile preconditions satisfied. Verify the real delivery row carries the real run ID; do not add it from the test afterward.

## Files likely touched

- `apps/backend/internal/backendapp/automation_credential_validator.go`, `automation_credential_validator_shared_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/automation_credential_environment.go`, existing credential request types and validation tests
- `apps/backend/internal/agent/runtime/lifecycle/manager_profile.go` and existing automation selection contribution helper only if needed to share traversal
- Existing `internal/automation` credential validation and `internal/orchestrator` automation launch/retry tests

## Dependencies

Task 02 and its deliver/insert/admission prerequisite evidence. Read the [automation design extension](../../specs/workspaces/system-design/shared-secrets.md#automation-preflight) and existing [automation credential authority](../../decisions/2026-11-26-automation-credential-authority.md).

## Risks

Before a run exists there is no real run/session ID; preflight must not manufacture usage or incorrectly omit automation-only selections. Normal-task target mode needs actual target selection context at launch. If that context is not available at the existing validation call, revise that request contract before writing a separate composition engine.

## Parallelism

`sequential`

## Results

PR remediation: normal-task templates apply only before task creation. For an existing normal-task target, omit the current template contribution and validate the target's actual selections and session exclusions. Extend the real SQLite target regression with an unavailable template-only binding: continued task succeeds, a new task fails, and an unavailable actual target binding still fails. Apply the saved-task fallback only under reuse-thread policy. Preserve private-run contribution behavior. Focused race verification passed; see the [PR remediation results](plan.md#pr-remediation-results) for the exact command and package outcomes.

Implemented validation through the effective resolver with saved creator, actual executor/profile transport policy, current candidate MCP contribution, and actual target task/session. Explicit empty targets prevent stale continuation pointers affecting new tasks. Native continuation and reserved retry both carry session exclusions; preflight writes no use record. Same-named personal profile choices remain separate.

Focused checks passed for selected Shared preflight denial/allow, unselected invalid definitions, validate-only output/use boundaries, candidate changes/clears and native continuation/reserved retry target propagation. Real SQLite `TestAutomationMCPCredentialTargetSessionSelections` has opposite controls: exclusion permits an unavailable inherited binding, session-only selection rejects, and validation leaves zero uses.

Latest focused command: `(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp ./internal/orchestrator -run '^TestAutomationMCPCredential|^TestAutomationCredential|^TestCredentialValidator' -count=1)` passed (backendapp 1.827s, orchestrator 1.697s). Final broader results are recorded in the plan.

The native browser history in Task 04 exercises enabled save and real firing after policy revocation/restoration. There is no manual retry API for a preflight failure: the supported explicit action is another Run now firing, producing a distinct run. Reserved automatic retry target context is separately covered; do not describe a fresh run as retrying the same run ID.
