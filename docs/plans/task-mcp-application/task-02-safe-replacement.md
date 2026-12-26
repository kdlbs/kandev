---
id: "02-safe-replacement"
title: "Replace executions at safe boundaries"
status: done
wave: 4
depends_on:
  - 06-generation-binding
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-APPLY-001
  - REQ-AGENTS-MCP-APPLY-002
  - REQ-AGENTS-MCP-APPLY-003
acceptance_criteria:
  - AC-AGENTS-MCP-APPLY-001.2
  - AC-AGENTS-MCP-APPLY-001.3
  - AC-AGENTS-MCP-APPLY-001.4
  - AC-AGENTS-MCP-APPLY-001.6
  - AC-AGENTS-MCP-APPLY-002.1
  - AC-AGENTS-MCP-APPLY-002.2
  - AC-AGENTS-MCP-APPLY-002.3
  - AC-AGENTS-MCP-APPLY-003.1
  - AC-AGENTS-MCP-APPLY-003.2
  - AC-AGENTS-MCP-APPLY-003.3
  - AC-AGENTS-MCP-APPLY-003.4
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
---

# Task 02: Replace executions at safe boundaries

## Summary

Add a coordinator that claims safe sessions and replaces one provider generation inside the same runtime execution without starting a turn.
Keep adapter capability disabled until work order 03 supplies conformance evidence.

## In scope

Share admission with prompt, resume, cancellation, and workflow dispatch. Preserve workspace resources and delivery identities.
Implement failure stages, persisted provider-generation fencing, startup reconciliation, bounded retries, and human Retry authorization.
Extend the existing execution claim to include helper incarnation, source process generation, binding ID, and configuration revision.
Use work order 06 protocol receipts and current-binding pointers. The same execution ID cannot prove the source provider is unchanged.
Use a fake conforming provider for coordinator tests.

## Out of scope

Automatic interruption, Start fresh, and unsupported-provider enablement.

## Acceptance

1. Running, uncertain, question-blocked, provider-background-active, and stopped/completed sessions never undergo an automatic disruptive restart.
2. Eligible idle replacement preserves identity, independent workspace services, and queued input with no new prompt or completion side effect.
3. Crash-stage recovery and duplicate events never create overlapping processes or reset failed-attempt limits.

## Verification

Use TDD for changed logic. Run commands from the repository root. New test paths are targets created by this work order.

```bash
(cd apps/backend && go test ./internal/orchestrator ./internal/agent/runtime/lifecycle -run 'Test(BuiltinApplication|MCPProviderReplacement|ResumePromptQueue)' -count=1)
(cd apps/backend && go test -race ./internal/orchestrator ./internal/agent/runtime/lifecycle -run TestBuiltinApplication -count=1)
bash scripts/lint-go-changed $(git ls-files --modified --others --exclude-standard -- '*.go')
```

## Files likely touched

- `apps/backend/internal/orchestrator/builtin_mcp_application.go (new)`
- `apps/backend/internal/orchestrator/builtin_mcp_application_test.go (new)`
- `apps/backend/internal/agent/runtime/runtime.go`
- `apps/backend/internal/agent/runtime/lifecycle/provider_replacement.go` (new)
- `apps/backend/internal/task/repository/sqlite/builtin_application_claim.go`
- `apps/backend/internal/orchestrator/task_operations.go`

## Dependencies

06-generation-binding

## Risks

A generic Stop path can cancel the session or remove workspace resources. Use the provider-only protocol and retain the runtime owner.

## Parallelism

Sequential. No delegation is authorized.

## Inputs

- [Requirements](../../specs/agents/requirements/task-mcp-application.md).
- [System design](../../specs/agents/system-design/task-mcp-application.md).
- [Plan and test mapping](plan.md).
- Scoped backend/web guidance and existing builtin MCP tests.

## Results

The automatic coordinator is wired from committed human task saves and a service-lifetime reconciliation worker. It recovers requests from SQL and uses the retained provider control seam. Session lifecycle and prompt admission serialize application. Queue insertion resumes after the durable dispatch barrier, while dispatch waits for acceptance.

Concurrent-save tests cover prepare, retirement, activation, and acceptance. Lost responses reconcile without another provider start. Running work, unsupported providers, pending questions, and unavailable evidence defer application. Reverts to the accepted selection settle without replacement. Explicit Retry is versioned and cannot replay a failed request automatically.

`builtin_mcp_application_test.go`, `builtin_mcp_application_concurrency_test.go`, `builtin_mcp_queue_test.go`, and the messagequeue admission tests own these checks. Final validation is recorded in the plan. No live user task was restarted.

## Lifecycle evidence

The following checks apply to this provider-only lifecycle change. Paths are under `apps/backend/internal/`.

| Scenario | Criterion | Observable invariant and permanent proof | Command |
| --- | --- | --- | --- |
| Pause/wait and resume | AC-AGENTS-MCP-APPLY-001.2, AC-AGENTS-MCP-APPLY-001.3 | Pending questions do not acquire provider control; native resume retains the conversation. `TestBuiltinApplicationPendingQuestionDefersWithoutProviderControl`; `TestProviderReplacementManagedCodexConformance` | L1, L2 |
| Restart and recovery | AC-AGENTS-MCP-APPLY-003.2 | A new manager reopening the journal retains closed admission. `TestProviderReplacementRecoveryDoesNotForgetClosedAdmission` | L1 |
| Duplicate and stale delivery | AC-AGENTS-MCP-APPLY-002.3, AC-AGENTS-MCP-APPLY-003.2 | Lost replies cannot cause another start; queued input retains order. `TestBuiltinApplicationLostResponsesReconcileWithoutDuplicateStart`; `TestBuiltinApplicationInputArrivesDuringActivationAndRemainsInOrder` | L1 |
| Ownership changes | AC-AGENTS-MCP-APPLY-002.1 | Saved actors lose revoked account authority; recovery requires a fresh authenticated owner. `TestBuiltinApplicationUsesCurrentAccountAuthority`; `TestProviderReplacementRecoveryRequiresFreshAuthenticatedOwner` | L1 |
| Concurrent work | AC-AGENTS-MCP-APPLY-001.6, AC-AGENTS-MCP-APPLY-002.2 | Latest saved selection wins; independent terminal/preview/editor resources survive. `TestBuiltinApplicationConcurrentSaveAppliesOnlyLatestSelection`; native conformance | L1, L2 |
| Entry paths | AC-AGENTS-MCP-APPLY-001.3, AC-AGENTS-MCP-APPLY-003.4 | Real task save persists intent; browser views use that saved request; the coordinator submits no prompt. Desktop/phone MCP specs; `TestBuiltinApplicationCoordinatorPreservesIdentityAndNeverPrompts` | L1, L3 |

L1, from `apps/backend`:

```bash
GOMEMLIMIT=12GiB GOMAXPROCS=2 go test -trimpath -race -p 1 ./internal/orchestrator ./internal/agentctl/server/process ./internal/backendapp -run 'TestBuiltin|TestProvider|TestMCPProvider' -count=1
```

L2 is the managed-binary native command in the plan. L3 is the desktop and phone managed Playwright commands in the plan. All assertions passed during implementation; the rebased delivery run repeats the affected package and browser checks. Exact results belong to the current PR-head validation record. Adding a new pause operation, task reassignment policy, or workspace restart is out of scope; this feature preserves their existing ownership boundaries.

For an isolated manual reproduction, run `scripts/dev-isolated --web` from the repository root. Use only the disposable URLs that it prints. Save a package change in a mock task to see the pending unsupported state. A native success check requires one of the proven managed Codex binaries; use L2 for automated isolated proof without credentials. Use the exact pidfile teardown command printed by `dev-isolated` when finished.

PR review remediation rechecks the current application requester at each stage. An authorized Retry changes application attribution while preserving the saved preference author. Same-policy equivalent saves retain one provider start and the original binding revision, including when another human saves. A revoked new requester cannot accept or open the staged candidate. Focused regressions cover all four command boundaries and later authorization recovery.

An isolated browser save on 2026-11-22 exposed an idle executor reporting `ready`. The coordinator regression now exercises this state with the real SQL repository. The patched browser rehearsal reached Applied with the same open MCP panel after 28 seconds. Connections showed `get_settings_kandev` under Configuration. The session used managed Codex 0.169.0 on Linux with a local model.

On 2026-12-07 an isolated chat with live Codex and `gpt-6.2-sol` reproduced a direct send while the helper held a preparation reservation. The direct message path now uses the same dispatch barrier as queue draining. An expired preparation returns to Pending after the helper confirms release. Tests cover a send during preparation, active MCP requests, and a lost release response.

In the browser, adding Configuration made the server Active and exposed `get_settings_kandev` in Connections. A follow-up sent during preparation for removal produced one user message and one agent reply. Connections removed the server, and the reply reported its removal. The task, Kandev session, and native Codex conversation were the same. This repeated-change run disabled the disposable provider's Code Mode host to isolate the send race from persistent provider background work.

A separate run with the Code Mode host enabled verified native tool discovery. The first reply reported that Configuration was absent. After the save, Connections showed Configuration as Active and the second reply identified `mcp__kandev_configuration__get_settings_kandev` from the live catalog. Both replies used the same conversation. A further save can remain pending while the Code Mode host runs and Kandev cannot verify that its work has settled.

On 2026-12-08 the late-admission regression reproduced `unknown_prompt_outcome` after a helper refused a prompt during preparation. The direct-send callback now checks replacement under provider admission before it writes a delivery record. The message handler defers the accepted input through the existing queue. The earlier acceptance check still queues new messages during replacement.

A temporary catalog read error after native resume leaves the candidate closed until verification succeeds or the deadline expires. `TestProviderReplacementRecoversCatalogOnSameCandidate` proves that catalog recovery retains the native conversation and provider process without sending a turn. Confirmed mismatches still fail. The provider workload probe also retains Code Mode hosts from earlier turns, including reparented hosts with the matching owner marker.

The isolated browser run used Codex 0.169.0 with `gpt-6.2-sol`. Connections and Codex both showed Configuration added and then removed. A message accepted during preparation for removal produced one transcript entry, one completed delivery submission, and one reply after acceptance. The native conversation ID stayed the same. In a separate chat, native tool discovery started the Code Mode host. A later plain-text reply arrived in that chat while the save stayed pending and the host stayed alive. The focused backend suites, managed Codex conformance, and specification validation passed.
