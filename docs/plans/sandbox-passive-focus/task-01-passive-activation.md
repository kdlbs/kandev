---
id: "01-passive-activation"
title: "Preserve idle-suspended Sandboxes during passive launch"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-K8S-SANDBOX-001
acceptance_criteria:
  - AC-EXECUTORS-K8S-SANDBOX-001.4
system_design:
  - ../../specs/executors/system-design/kubernetes-agent-sandbox.md
---

# Preserve idle-suspended Sandboxes during passive launch

Extend the canonical passive activation classification to stopped runtime rows carrying idle-suspension provenance. Suppress both session-open and session-focus launches. Preserve active Sandbox eligibility, plain-Pod behavior, explicit activation, and automatic event resume.

Scope: `session_sandbox_recovery.go`, `session_launch.go`, their focused tests, the directly affected executor specifications, and the three public guides describing focus resume. Exclude defaults, retained-agent compatibility, state-home configuration, deployments, and shared-dev mutations.

## Acceptance and lifecycle evidence

- Passive open and focus on a persisted waiting Sandbox/SandboxClaim must return suppression with unchanged session, resume token, environment identity, and suspended runtime. Repeat the request and reconstruct the service to cover passive retries/restart readback. Exercise the real `LaunchSession` entry and real repository; mock only agent/runtime work.
- Explicit Resume and automatic-origin Resume must reach agent launch with the saved token after suppression. An idle-suspended plain Pod remains an adjacent focus-resume control. Existing workflow parking, manual stop, admission/provenance, and Sandbox passive-transition tests remain in the focused selection.
- Revalidate passive eligibility under existing lifecycle coordination. The reaper holds the orchestrator session lifecycle lock only during revalidation, releases it before `SuspendIdle`, and the lifecycle manager then takes the separate `remoteInstanceLifecycleMu` for the exact execution. The session lock does not serialize the entire suspension operation. The focused selection includes the existing exact-dispatch-claim and lost-provenance replay tests. No new delivery, queue, cancellation, or ownership mechanism is introduced, so their independent suites remain unchanged.

The public executor, agent-profile, and task-workflow guides also describe the Sandbox exception. This is a documentation conformance refinement; no frontend or API shape changes are needed. Their primary content remains how-to guidance.

## Commands

From `apps/backend`:

```sh
go test -trimpath -race ./internal/orchestrator -run 'TestPassiveSandbox|TestFocusTaskSession|TestIdleSuspensionResumeShortcut|TestSessionOpenRecovery|TestIdleFocusResumeRequiresExactDispatchClaim|TestDeferredIdleFocusResume' -count=1 -timeout=5m
go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'TestKubernetes(FinalStopSuspendsSandbox|Sandbox)' -count=1 -timeout=5m
```

From the repository root:

```sh
bash scripts/lint-go-changed apps/backend/internal/orchestrator/session_sandbox_recovery.go apps/backend/internal/orchestrator/session_launch.go apps/backend/internal/orchestrator/session_sandbox_recovery_test.go
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

The pre-fix regression reached executor resume through `LaunchSession` and failed with `workspace Sandbox is paused` for both Sandbox root kinds and both passive activation sources. Only `session_focus` traversed `resumeFocusedIdleSuspension`; `session_open` used the ordinary resume path. The plain-Pod focus control passed on the original production code. Earlier fixture setup failures were corrected before this behavioral reproduction.

The initial focused orchestrator race selection passed (7.852s). It covers passive preservation, repeat requests with a reconstructed Service, actionable manual/automatic Resume, plain-Pod focus, and adjacent focus/provenance/session-open recovery regressions. The unchanged Sandbox lifecycle race selection passed (4.970s), including the passive paused-Sandbox transition rejection and replacement-Pod resume tests. These tests use SQLite and controlled agent/cluster boundaries; they do not establish live browser behavior or a real external-event producer journey.

Public-doc validator tests passed (63 tests), and public-page validation passed (57 pages). Documentation catalog validation (485 decisions, 2242 specifications), specification lint, and `git diff --check` passed. The first changed-file Go lint run reported zero issues but exceeded its five-minute timeout after an initial package build; the unchanged repeat with populated caches passed with zero issues.

Two fresh read-only Ship reviewers independently performed Correctness and Integration and Plan Conformance and Evidence reviews of the stable working diff. Both reported no actionable findings. They traced passive status/open/focus and locked admission, the idle reaper, actionable activation controls, and the test oracles. Their initial reports preceded completion of the race checks; the main session verified the completed results above. A targeted evidence-review follow-up checked the public-guide refinement against the same boundary and found no actionable product-documentation issue; its correction to the source-specific pre-fix call-path description is reflected above.

Implementation validation did not deploy changes, mutate shared-dev, or run a live patched-build browser/controller journey. A future isolated patched-build acceptance run can keep the task detail page open across idle suspension, verify no replacement Pod or Failed transition, then use explicit Resume and a genuine external event to verify same-conversation/workspace recovery. Existing shared-dev logs establish the original failure only.


## AI review remediation

CodeRabbit identified an intermittent provenance-read failure that could admit passive session-open Resume after an intervening successful read. A regression exercises that real launch path with selected inventory reads failing; it reproduced the paused-Sandbox error before the repair. Canonical Sandbox inventory now suppresses passive activation when provenance is unavailable. A plain-Pod control verifies that an inventory error does not misclassify it as a Sandbox.

The new focus preflight is restricted to the Sandbox activation reason, leaving queued-launch decisions for other runtimes with their existing focus admission owner. A focused regression reproduced the prior preflight returning a queued response for a plain Pod and now requires delegation to the original focus path; session-open still reports its queued disposition. This does not claim that arbitrary focus bypasses queued-launch ownership: the existing focus admission and exact claimed-replay rules still apply.

Public guidance now tells users to send a message for a waiting conversation and reserves Resume guidance for eligible stopped or failed sessions. The lock description and focused test selection above were corrected. CodeRabbit's two provenance-read suggestions describe the same failure and are handled by the same repair.

A real patched browser/controller acceptance run remains unverified. The maintained Kind fixture explicitly requires Linux/x64 (`requireSupportedHost` in `apps/web/e2e/fixtures/kubernetes-tools.ts`); this execution host is macOS/ARM64. No unsupported fixture bypass, shared-dev change, or new test infrastructure was introduced to claim that evidence. The review's end-to-end suggestion remains a validation follow-up for a supported isolated runner; implementation completion here refers to the local source repair and focused verification, not completed live acceptance.

Post-review verification: the expanded orchestrator race selection passed (8.277s), changed-package Go lint passed with zero issues, public-doc validator tests passed (63 tests), all 57 public pages validated, and the documentation catalog/specification and diff checks passed. The unchanged Sandbox lifecycle race result above remains applicable because no lifecycle/runtime code changed in this remediation.

## Maintainer review correction

The passive activation guard now also blocks a Sandbox runtime row in the persisted `agent_stopped` state. The idle-parking lifecycle can write this state after stopping the agent and before it completes the Sandbox suspension. A SQLite-backed `LaunchSession` regression checks successful suppression, zero agent launches, and equal session and runtime records before and after the request. The actionable Resume test also covers manual and automatic activation from both `agent_stopped` and `suspended` rows.

This implements the existing `AC-EXECUTORS-K8S-SANDBOX-001.4` contract. The user-visible behavior and public guidance do not change, so no requirement, system-design, or public-guide update is needed.

### Review correction verification

From `apps/backend`, the pre-fix regression failed as expected with `workspace Sandbox is paused`:

```sh
go test -p=2 -trimpath -run '^TestPassiveSandboxAgentStoppedIdleSuspensionPreservesSession$' ./internal/orchestrator -count=1 -timeout=5m
```

After the guard change, the focused Sandbox and actionable Resume tests passed in 2.290s:

```sh
go test -p=2 -trimpath -run '^(TestPassiveSandboxAgentStoppedIdleSuspensionPreservesSession|TestPassiveSandboxIdleSuspensionRetainsActionableResume)$' ./internal/orchestrator -count=1 -timeout=5m
```

The expanded race-enabled orchestrator selection passed in 10.262s:

```sh
go test -p=2 -trimpath -race ./internal/orchestrator -run 'TestPassiveSandbox|TestFocusTaskSession|TestIdleSuspensionResumeShortcut|TestSessionOpenRecovery|TestIdleFocusResumeRequiresExactDispatchClaim|TestDeferredIdleFocusResume' -count=1 -timeout=5m
```

Changed-file Go lint passed with zero issues. The first two attempts exceeded the local package-loading timeout while other worktrees were building; the retry passed after the Go cache warmed. The command was:

```sh
bash scripts/lint-go-changed apps/backend/internal/orchestrator/session_sandbox_recovery.go apps/backend/internal/orchestrator/session_sandbox_recovery_test.go
```

`git diff --check` passed.
