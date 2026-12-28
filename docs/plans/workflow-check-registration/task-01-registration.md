---
id: "01-registration"
specification_version: 1
title: "Verify registration and explain missing evidence"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-003
  - REQ-TASKS-STEP-AUTHORITY-004
  - REQ-TASKS-STEP-AUTHORITY-005
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-003.1
  - AC-TASKS-STEP-AUTHORITY-003.2
  - AC-TASKS-STEP-AUTHORITY-003.3
  - AC-TASKS-STEP-AUTHORITY-004.1
  - AC-TASKS-STEP-AUTHORITY-004.2
  - AC-TASKS-STEP-AUTHORITY-005.2
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
---

# Task 01 Verify registration and explain missing evidence

## Summary

Replay the [registration failures](plan.md#root-cause)
and implement the [correction](plan.md#technical-approach) in one slice.

## In scope

GitHub completion reads, producer and trigger matching, localized status
labels, [approval classification and recovery](plan.md#approval-and-recovery),
and desktop and phone fixtures.

## Out of scope

Changing rules, requesting privileges, mutating GitHub or moving live tasks.

## Acceptance

- All seven current passes satisfy CI across stable reads. Advance once only
  after every configured condition, including human review, passes.
- A wrong producer, stale label run, missing result or changed identity keeps
  the step open even if the remaining checks pass.
- Registration and read failures give distinct accurate messages after reload.
  Both views distinguish verified workflow, deployment and PR approvals and expose
  the correct run or PR link, retry progress and recovery without clipping.

## ASCII UI preview

[UI-01](plan.md#ascii-ui-preview), selected conversation after reload,
AC-TASKS-STEP-AUTHORITY-005.2. Preserve the existing detail rows below.

```text
Desktop
Kandev couldn't verify all required checks.  View PR  [Check again]

Phone
Kandev couldn't verify all
required checks.
View PR   [Check again]
```

[UI-02](plan.md#ascii-ui-preview). Delivery waiting for GitHub approval in the selected conversation.
AC-TASKS-STEP-AUTHORITY-003.3 and 005.2. Keep the existing details and
retry control. The link opens GitHub for a human decision.

```text
Desktop
Waiting for workflow approval        View run  [Check again]

Phone
Waiting for workflow approval
View run   [Check again]
```

Use "Waiting for deployment approval" for a verified environment review
and "Waiting for PR review" with "View PR" for a missing human review.
After approval show "Required checks are running" only once jobs are running.
Follow the [reason and action mapping](plan.md#headline-mapping), including
"Automatic checks paused" with retry timing after exhaustion.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/github/completion_ci.go",
    "apps/backend/internal/github/completion_evidence.go",
    "apps/backend/internal/github/completion_rules.go",
    "apps/backend/internal/github/completion_ci_regression_test.go",
    "apps/backend/internal/github/completion_rules_test.go",
    "apps/backend/internal/github/workflow_trigger_evidence.go",
    "apps/backend/internal/github/workflow_trigger_evidence_test.go",
    "apps/backend/internal/github/gh_client.go",
    "apps/backend/internal/github/pat_client.go",
    "apps/backend/internal/github/client_helpers.go",
    "apps/backend/internal/github/completion_budget_test.go",
    "apps/web/components/task/workflow-completion-status.tsx",
    "apps/web/components/task/workflow-completion-status.test.tsx",
    "apps/web/e2e/helpers/workflow-completion-fixture.ts",
    "apps/web/e2e/helpers/workflow-completion-capture.ts",
    "apps/web/e2e/tests/workflow/workflow-completion.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-completion.spec.ts",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/fr/workflows.json",
    "apps/web/src/locales/ja/workflows.json",
    "apps/web/src/locales/ko/workflows.json",
    "apps/web/src/locales/pseudo/workflows.json",
    "apps/web/src/locales/pt-pt/workflows.json",
    "apps/web/src/locales/zh-cn/workflows.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/workflows.json",
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/github/workflow_attention.go",
    "apps/backend/internal/github/check_selection.go",
    "apps/backend/internal/github/completion_provider.go",
    "apps/backend/internal/github/gh_client_completion_budget_test.go",
    "apps/backend/internal/github/completion_budget.go",
    "apps/backend/internal/github/client_helpers_merge_test.go",
    "apps/web/lib/api/domains/workflow-completion-api.ts",
    "apps/backend/internal/task/service/workflow_completion.go",
    "apps/backend/internal/task/statussummary/workflow_completion.go",
    "apps/backend/internal/github/workflow_attention_test.go",
    "apps/backend/internal/backendapp/workflow_completion_provider.go",
    "apps/backend/internal/backendapp/workflow_provider_test.go",
    "apps/backend/internal/task/statussummary/workflow_completion_test.go",
    "apps/backend/internal/orchestrator/completion_verification.go",
    "apps/backend/internal/orchestrator/workflow_completion_recovery_test.go",
    "apps/backend/internal/github/service_routing.go",
    "apps/backend/internal/github/graphql.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_completion.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_recovery_test.go",
    "apps/backend/internal/task/handlers/workflow_commit_test.go",
    "apps/backend/internal/github/completion_sources.go",
    "apps/backend/internal/github/completion_definitions.go",
    "apps/backend/internal/github/completion_replay_test.go",
    "apps/backend/internal/github/workflow_provider_test.go"
  ],
  "scenarios": [
    {
      "id": "current-checks",
      "ac": ["AC-TASKS-STEP-AUTHORITY-003.2", "AC-TASKS-STEP-AUTHORITY-003.3"],
      "owner": "01-registration",
      "setup": "Opened-ready PR with one pinned status, three label workflow jobs and three ordinary checks",
      "action": "Evaluate opened-ready at creation time, verify an exact-head push while draft, promote a draft with a same-head pass, then try timestamp-only status evidence, mixed ready triggers, partial reruns, a wrong bot and a stale attempt.",
      "expected": "Head-only workflow passes survive draft promotion and replacement checks stay pending. Timestamp-only legacy statuses after promotion, ambiguous triggers, changed proof and stale evidence block.",
      "check": "TestWorkflowCompletionCIRequiresStableBaseAndPromotionEvidence, TestWorkflowCompletionAllowsVerifiedHeadPushForDraft and TestWorkflowCompletionSelectsReplacementFromPartialRerun",
      "surfaces": []
    },
    {
      "id": "retry",
      "ac": ["AC-TASKS-STEP-AUTHORITY-003.3", "AC-TASKS-STEP-AUTHORITY-005.2"],
      "owner": "01-registration",
      "setup": "Blocked registration or provider read failure",
      "action": "Reload conversation, inspect link and retry with keyboard or touch",
      "expected": "Distinct neutral labels, reachable controls, checking then recovery",
      "check": "Vitest status mapping and managed workflow-completion specs",
      "surfaces": [
        "desktop/blocked",
        "phone/blocked",
        "desktop/retry",
        "phone/retry"
      ]
    },
    {
      "id": "provider-replay",
      "ac": ["AC-TASKS-STEP-AUTHORITY-003.2", "AC-TASKS-STEP-AUTHORITY-003.3"],
      "owner": "01-registration",
      "setup": "PAT and gh HTTP fixtures with four bare paths and seven required results",
      "action": "Count base reads, one extra check-run or workflow page, human review, pending deployments and combined overflow separately. Vary fork and base file origins and private app visibility.",
      "expected": "Base fits 29 and each single extra fits 31. Overflow stops before request 33. Invalid provenance and hidden apps stay unverified.",
      "check": "TestWorkflowCompletionProviderReplay with client request log",
      "surfaces": []
    },
    {
      "id": "job-outcomes",
      "ac": ["AC-TASKS-STEP-AUTHORITY-003.2", "AC-TASKS-STEP-AUTHORITY-003.3"],
      "owner": "01-registration",
      "setup": "One current job among six passes",
      "action": "Vary job state, add conflicting same-name status and change attempt between reads",
      "expected": "Pending, held and failed stay distinct, conflicts and drift cannot pass",
      "check": "TestWorkflowCompletionJobOutcomes with reason assertions",
      "surfaces": []
    },
    {
      "id": "clear-condition",
      "ac": ["AC-TASKS-STEP-AUTHORITY-003.3", "AC-TASKS-STEP-AUTHORITY-005.2"],
      "owner": "01-registration",
      "setup": "Stale condition/blocked summary and a separate wait/waiting with waiting_for_event",
      "action": "Reconnect to an empty recovery GET, switch tasks during retry and replay with a wait",
      "expected": "Obsolete condition clears, new task and independent wait remain intact",
      "check": "Vitest recovery races and desktop and phone workflow completion journeys",
      "surfaces": ["desktop/cleared", "phone/cleared"]
    },
    {
      "id": "approval-classification",
      "ac": ["AC-TASKS-STEP-AUTHORITY-003.2", "AC-TASKS-STEP-AUTHORITY-003.3"],
      "owner": "01-registration",
      "setup": "Pinned required workflow with a jobless fork gate, named-only rule, required deployment and optional downstream hold",
      "action": "Compare empty, null and unreadable jobs, mixed required and optional jobs, timer, custom rule, incomplete review-thread pagination, missing capability, ambiguous HTTP errors, rejection and cancellation",
      "expected": "Only proven required holds get approval labels. Null or incomplete jobs and incomplete thread pagination stay unknown. Named-only jobless evidence stays unknown. Optional deployments cannot veto a green required job. Only confirmed capability denial gets access guidance.",
      "check": "TestWorkflowCompletionApprovalHolds, TestWorkflowCompletionProofRequiresCompleteReviewThreads through both GitHub clients, TestWorkflowProvider and TestWorkflowCompletionSummary",
      "surfaces": []
    },
    {
      "id": "approval-recovery",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-003.1",
        "AC-TASKS-STEP-AUTHORITY-004.1",
        "AC-TASKS-STEP-AUTHORITY-004.2"
      ],
      "owner": "01-registration",
      "setup": "Two required approvals plus current human review policy",
      "action": "Release one at a time, start jobs, change head, dismiss review, retry and duplicate the final wake before and after the allowed retry time",
      "expected": "No stale approval or partial success advances. All current results and an eligible review advance once within budget.",
      "check": "TestWorkflowCompletionAutomaticRecovery with controlled clock and transition count",
      "surfaces": []
    },
    {
      "id": "approval-banner",
      "ac": ["AC-TASKS-STEP-AUTHORITY-003.3", "AC-TASKS-STEP-AUTHORITY-005.2"],
      "owner": "01-registration",
      "setup": "Selected conversation blocked on approval",
      "action": "Reload UI-02, inspect canonical run and fallback PR links, simulate approval, queued then running jobs and exhausted retry timing",
      "expected": "Correct localized blocker and destination, running state and cleared banner only after success",
      "check": "Desktop and mobile workflow completion specs plus Vitest",
      "surfaces": [
        "desktop/fork-approval",
        "desktop/deployment-approval",
        "desktop/pr-review",
        "desktop/running",
        "phone/fork-approval",
        "phone/deployment-approval",
        "phone/pr-review",
        "phone/running"
      ]
    }
  ]
}
```

## Verification

Keep one integrated order because the same evaluator, reason contract and
fixture drive the recovery journey. Work through three focused stages.
Run the relevant checks after each stage and reuse unchanged evidence.

### Registration

Follow the [edge case order](plan.md#edge-cases-and-implementation-order).
Use the [request budget](plan.md#request-budget) as fixture ceilings. Assert
no outbound request 33 and no success on partial evidence. Test fork head,
base target and push identities, creation-second equality, draft to ready
without a rerun, and strict promotion timing for ready-only triggers.
Start at the HTTP boundary with bare paths and real response shapes.
Record request counts by endpoint for both clients, including the final
read. Test incomplete pagination, a wrong file origin, a changed attempt
with identical display fields and a same-name failed status. Confirm
pending, held and failed jobs return their own reasons. Prove an empty
condition GET clears an old banner before a task update while an independent
wait survives. Delay the first response across a task switch.

Start with failing TestWorkflowCompletionAppBoundRegistration in
completion_ci_regression_test.go, isolating app and label inputs before
combining them. Exercise PAT and gh response decoding, lost permissions,
incomplete pages and request bounds. Keep a same-name wrong-bot success among
six valid passes to expose accidental admission. Test stale promotion, mixed
ready triggers, pending and failed conclusions. Record actual evaluator
reasons and red/green test output. Extend the existing status tests first.

### Approval and recovery

Add a failing TestWorkflowCompletionApprovalHolds using raw fixtures before
classification changes. Do not prefill Held or registration flags. Record
request traces, zero mutation calls, reason codes and links. Exercise an
optional hold alone, a partially released pair, a new attempt, stale or
ineligible review, disabled review policy and automatic retry exhaustion.
Record the transition count and verify manual retry after timeout.
Verify the guarded retry window via TestWorkflowCommit through the task
service and SQLite. Cover the actual ErrGitHubCapabilityDenied path and
ambiguous 401/403, hidden app 404 and provider timeouts separately.

### UI and integrated checks

Use genuine condition and wait fixtures. Update both specs and the shared
capture helper. Assert all headline rows, run versus PR fallback destinations,
and omitted summary recovery before the later task update.
Save desktop and phone screenshots of UI-01, UI-02 and retry, with accessible
status assertions. Run from repository root with Node 24 and Go.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -run 'WorkflowProvider|WorkflowCompletion|WorkflowTriggerEvidence|UnrestrictedRequiredStatusCheck|RunGHAPIPages|MergeChecks|WorkflowAttention' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp ./internal/task/statussummary ./internal/orchestrator -run '^(TestWorkflowProvider|TestWorkflowCompletionSummary|TestWorkflowCompletionAutomaticRecovery)$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/handlers ./internal/task/repository/sqlite -run '^(TestWorkflowCommit|TestWorkflowCompletionRecovery.*|TestGetCurrentWorkflowCompletionEvaluation)$' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/task/workflow-completion-status.test.tsx)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run tests/workflow/workflow-completion.spec.ts --project=chromium)
(cd apps/web && pnpm e2e:run tests/workflow/mobile-workflow-completion.spec.ts --project=mobile-chrome)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

Use the scenario input paths above. Include any new helpers or fixtures in
inputs before collecting proof.

## Dependencies

None. Use local provider fixtures, with no live credentials required.

## Risks

Fail closed on identity ambiguity. Preserve request budgets and host isolation.

## Parallelism

One integrated order.

## Inputs

[Requirements](../../specs/tasks/requirements/workflow-completion.md)
and [design](../../specs/tasks/system-design/workflow-completion.md).

## Resume

```json
{
  "progress": "Committed and pushed fixup 30118a7d7d. All eight implementation scenarios pass with current-head evidence; the four Greptile threads are replied to and resolved.",
  "files": "GitHub completion reads and evidence, exact-head selection, the Delivery banner, their tests, and the workflow-completion design and work order.",
  "evidence": "~/.cache/kdev-control/runs/reg-approval/fixup-go, fixup-web, fixup-static, fixup-desktop and fixup-phone; replies on PR #6382.",
  "remaining": "No implementation work remains. PR #6382 current-head checks and automated review are pending.",
  "next": "Refresh PR #6382 checks, review threads and mergeability; update the linked Kandev plan with the fixup evidence."
}
```

## Results

```json
[
  {
    "id": "current-checks",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "4c4454ac100b76cdf875148facf7c747788693418aa4400dc60858a4af5b88ca",
    "observed": "Same-head label checks survived promotion. A mismatched bot and mixed readiness evidence blocked verification.",
    "evidence": ["~/.cache/kdev-control/runs/reg-approval/reg-go5"],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-go5": "a2138f5c591cfa81c8e62e54b63e36b4db80299e47b027e985ca3dc3eab2455f"
    }
  },
  {
    "id": "retry",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "4c4454ac100b76cdf875148facf7c747788693418aa4400dc60858a4af5b88ca",
    "observed": "Reload kept the neutral verification warning. Retry showed progress and cleared the warning on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone"
    ],
    "verdict": "pass",
    "review": {
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-completion-recovery-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The verification warning keeps retry and PR navigation together.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-completion-recovery-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The verification warning keeps retry and PR navigation together.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Progress replaces the controls during verification.",
        "visual_verdict": "pass",
        "visual": "The progress text fits on one line below the tabs."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Progress replaces the controls during verification.",
        "visual_verdict": "pass",
        "visual": "The progress text fits on one line below the tabs."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final": "da1fa3742ba37070b0c877349df5376213bf9de11c382b18c87c7f1bdd4649ac",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture": "7abfa6a7a646ab777828e6cf54ea2c8139eed15f1fcbcd7a817c1d1b8c31ebea",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone": "17b8c477524ecefcaa842384c1717a1bd51242d6d59381d15be658ccb3dad5d3",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-completion-recovery-desktop.png": "8046922f3b3d6f789335a3c8c530242a65ff40dfdef44de32f284cbf6bbfd3ad",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-completion-recovery-phone.png": "e10f3d107aa0250903bd863d163b47d69f8d4bcfd4f5d44d1dd3016027b5a6ac",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-retry.png": "f93b899a4c8558931f05cc6f6002c24e5f83c605d724e707e29636e859cb7aa7",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-retry.png": "a3d6eba4078f0fed61e5f5b5be523d6225ce996cd6137af09fda5584a1626034"
    }
  },
  {
    "id": "provider-replay",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "4c4454ac100b76cdf875148facf7c747788693418aa4400dc60858a4af5b88ca",
    "observed": "Both clients verified seven results across four workflows in 29 calls, 31 with pagination or review. Combined overflow stopped at the 32-call limit.",
    "evidence": ["~/.cache/kdev-control/runs/reg-approval/reg-go5"],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-go5": "a2138f5c591cfa81c8e62e54b63e36b4db80299e47b027e985ca3dc3eab2455f"
    }
  },
  {
    "id": "job-outcomes",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "4c4454ac100b76cdf875148facf7c747788693418aa4400dc60858a4af5b88ca",
    "observed": "Queued, running, held and failed results remained distinct. An unrelated waiting deployment left a green required job intact.",
    "evidence": ["~/.cache/kdev-control/runs/reg-approval/reg-go5"],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-go5": "a2138f5c591cfa81c8e62e54b63e36b4db80299e47b027e985ca3dc3eab2455f"
    }
  },
  {
    "id": "clear-condition",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "4c4454ac100b76cdf875148facf7c747788693418aa4400dc60858a4af5b88ca",
    "observed": "Empty recovery cleared the obsolete condition. Late responses left the new task and separate wait intact.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone"
    ],
    "verdict": "pass",
    "review": {
      "desktop/cleared": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conversation returns without a redundant success banner.",
        "visual_verdict": "pass",
        "visual": "No gap remains between the tabs and conversation."
      },
      "phone/cleared": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conversation returns without a redundant success banner.",
        "visual_verdict": "pass",
        "visual": "No gap remains between the tabs and conversation."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final": "da1fa3742ba37070b0c877349df5376213bf9de11c382b18c87c7f1bdd4649ac",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture": "7abfa6a7a646ab777828e6cf54ea2c8139eed15f1fcbcd7a817c1d1b8c31ebea",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone": "17b8c477524ecefcaa842384c1717a1bd51242d6d59381d15be658ccb3dad5d3",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-cleared.png": "3ac1442818dc912271132c29c8881110e498959d87cdc1a5d273b244e3fb493a",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-cleared.png": "6c9150b4b507744750fbb1c2afffee4ca04e87fb6ce179058cc23c9eb5a98f6d"
    }
  },
  {
    "id": "approval-classification",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "4c4454ac100b76cdf875148facf7c747788693418aa4400dc60858a4af5b88ca",
    "observed": "Pinned jobless fork approval and waiting deployment with reviewers produced separate reasons. Unverified holds did not imply access denial.",
    "evidence": ["~/.cache/kdev-control/runs/reg-approval/reg-go5"],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-go5": "a2138f5c591cfa81c8e62e54b63e36b4db80299e47b027e985ca3dc3eab2455f"
    }
  },
  {
    "id": "approval-recovery",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "4c4454ac100b76cdf875148facf7c747788693418aa4400dc60858a4af5b88ca",
    "observed": "Provider tests rejected stale and dismissed reviews. SQLite enforced the retry boundary and duplicate wake did not repeat successful verification.",
    "evidence": ["~/.cache/kdev-control/runs/reg-approval/reg-go5"],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-go5": "a2138f5c591cfa81c8e62e54b63e36b4db80299e47b027e985ca3dc3eab2455f"
    }
  },
  {
    "id": "approval-banner",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "4c4454ac100b76cdf875148facf7c747788693418aa4400dc60858a4af5b88ca",
    "observed": "Both layouts distinguished workflow approval, deployment review, PR review and running jobs. Component tests covered fallback links and exhausted retries.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone"
    ],
    "verdict": "pass",
    "review": {
      "desktop/fork-approval": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-fork-approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "Workflow approval points to the run.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "desktop/deployment-approval": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-deployment-approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "Deployment review identifies the run needing attention.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "desktop/pr-review": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-pr-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The review prompt directs the user to the PR.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "desktop/running": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "Running checks are visible without asking for approval.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "phone/fork-approval": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-fork-approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "Workflow approval points to the run.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      },
      "phone/deployment-approval": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-deployment-approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "Deployment review identifies the run needing attention.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      },
      "phone/pr-review": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-pr-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The review prompt directs the user to the PR.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      },
      "phone/running": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "Running checks are visible without asking for approval.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final": "da1fa3742ba37070b0c877349df5376213bf9de11c382b18c87c7f1bdd4649ac",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture": "7abfa6a7a646ab777828e6cf54ea2c8139eed15f1fcbcd7a817c1d1b8c31ebea",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone": "17b8c477524ecefcaa842384c1717a1bd51242d6d59381d15be658ccb3dad5d3",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-fork-approval.png": "9ecac8d7a09ac9987939478fc92c1857cd55a959e7ba65ea34d4bf7dffce0934",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-deployment-approval.png": "451e40ab9a5a3dead3c08a3d326f2a6ed9817e8ddcec7891357fe86850eb7092",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-pr-review.png": "3bb43e6958373d17ba55f2bdce6916db22b836b331046d2e2e42abc2d2039b9d",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-running.png": "0b665186d49a05d36574179dd2bf7e1b7c66187c7ac9adc24ececeaf3772a7ff",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-fork-approval.png": "2df4869e4f823afb1d2f995fbf3cc1412dc9274437b2d7d8f7a8f77342579a46",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-deployment-approval.png": "9dd49102ced80869dc6398a51784274374a5e2fadf1280c805405d22257bc77f",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-pr-review.png": "46668956d903d45af4c2596723a215c111171122640fc069bb984061b47f1bf0",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-running.png": "df1a5c5ba474522af3e1528eb734e52a03b395437a9bd84ff338a978e0c37a20"
    }
  },
  {
    "id": "current-checks",
    "attempt": 2,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "3d77f32c5b21701e46b3e309ef221a7216559c3c88ad114ceb3e3d1fc878968d",
    "observed": "Same-head label checks survived promotion. A mismatched bot and mixed readiness evidence blocked verification.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/reg-go5",
      "~/.cache/kdev-control/runs/reg-approval/reg-go6"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-go5": "a2138f5c591cfa81c8e62e54b63e36b4db80299e47b027e985ca3dc3eab2455f",
      "~/.cache/kdev-control/runs/reg-approval/reg-go6": "86625837ff9ea57088592ccd1edb5099df7d81b4f6d1ce2f24eab6f559dc295f"
    },
    "resolution": "Linked the continuity design and repeated the focused Go tests on the same implementation."
  },
  {
    "id": "retry",
    "attempt": 2,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "3d77f32c5b21701e46b3e309ef221a7216559c3c88ad114ceb3e3d1fc878968d",
    "observed": "Reload kept the neutral verification warning. Retry showed progress and cleared the warning on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone",
      "~/.cache/kdev-control/runs/reg-approval/reg-unit6"
    ],
    "verdict": "pass",
    "review": {
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-completion-recovery-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The verification warning keeps retry and PR navigation together.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-completion-recovery-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The verification warning keeps retry and PR navigation together.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Progress replaces the controls during verification.",
        "visual_verdict": "pass",
        "visual": "The progress text fits on one line below the tabs."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Progress replaces the controls during verification.",
        "visual_verdict": "pass",
        "visual": "The progress text fits on one line below the tabs."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final": "da1fa3742ba37070b0c877349df5376213bf9de11c382b18c87c7f1bdd4649ac",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture": "7abfa6a7a646ab777828e6cf54ea2c8139eed15f1fcbcd7a817c1d1b8c31ebea",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone": "17b8c477524ecefcaa842384c1717a1bd51242d6d59381d15be658ccb3dad5d3",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-completion-recovery-desktop.png": "8046922f3b3d6f789335a3c8c530242a65ff40dfdef44de32f284cbf6bbfd3ad",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-completion-recovery-phone.png": "e10f3d107aa0250903bd863d163b47d69f8d4bcfd4f5d44d1dd3016027b5a6ac",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-retry.png": "f93b899a4c8558931f05cc6f6002c24e5f83c605d724e707e29636e859cb7aa7",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-retry.png": "a3d6eba4078f0fed61e5f5b5be523d6225ce996cd6137af09fda5584a1626034",
      "~/.cache/kdev-control/runs/reg-approval/reg-unit6": "a6686b396f15dd7e44074a9d760a294696d2b98755588f3bafd94835489ea6cc"
    },
    "resolution": "Linked the continuity design and repeated the focused unit tests. Verified hashes for unchanged browser inputs and captures."
  },
  {
    "id": "provider-replay",
    "attempt": 2,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "3d77f32c5b21701e46b3e309ef221a7216559c3c88ad114ceb3e3d1fc878968d",
    "observed": "Both clients verified seven results across four workflows in 29 calls, 31 with pagination or review. Combined overflow stopped at the 32-call limit.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/reg-go5",
      "~/.cache/kdev-control/runs/reg-approval/reg-go6"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-go5": "a2138f5c591cfa81c8e62e54b63e36b4db80299e47b027e985ca3dc3eab2455f",
      "~/.cache/kdev-control/runs/reg-approval/reg-go6": "86625837ff9ea57088592ccd1edb5099df7d81b4f6d1ce2f24eab6f559dc295f"
    },
    "resolution": "Linked the continuity design and repeated the focused Go tests on the same implementation."
  },
  {
    "id": "job-outcomes",
    "attempt": 2,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "3d77f32c5b21701e46b3e309ef221a7216559c3c88ad114ceb3e3d1fc878968d",
    "observed": "Queued, running, held and failed results remained distinct. An unrelated waiting deployment left a green required job intact.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/reg-go5",
      "~/.cache/kdev-control/runs/reg-approval/reg-go6"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-go5": "a2138f5c591cfa81c8e62e54b63e36b4db80299e47b027e985ca3dc3eab2455f",
      "~/.cache/kdev-control/runs/reg-approval/reg-go6": "86625837ff9ea57088592ccd1edb5099df7d81b4f6d1ce2f24eab6f559dc295f"
    },
    "resolution": "Linked the continuity design and repeated the focused Go tests on the same implementation."
  },
  {
    "id": "clear-condition",
    "attempt": 2,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "3d77f32c5b21701e46b3e309ef221a7216559c3c88ad114ceb3e3d1fc878968d",
    "observed": "Empty recovery cleared the obsolete condition. Late responses left the new task and separate wait intact.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone",
      "~/.cache/kdev-control/runs/reg-approval/reg-unit6"
    ],
    "verdict": "pass",
    "review": {
      "desktop/cleared": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conversation returns without a redundant success banner.",
        "visual_verdict": "pass",
        "visual": "No gap remains between the tabs and conversation."
      },
      "phone/cleared": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conversation returns without a redundant success banner.",
        "visual_verdict": "pass",
        "visual": "No gap remains between the tabs and conversation."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final": "da1fa3742ba37070b0c877349df5376213bf9de11c382b18c87c7f1bdd4649ac",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture": "7abfa6a7a646ab777828e6cf54ea2c8139eed15f1fcbcd7a817c1d1b8c31ebea",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone": "17b8c477524ecefcaa842384c1717a1bd51242d6d59381d15be658ccb3dad5d3",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-cleared.png": "3ac1442818dc912271132c29c8881110e498959d87cdc1a5d273b244e3fb493a",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-cleared.png": "6c9150b4b507744750fbb1c2afffee4ca04e87fb6ce179058cc23c9eb5a98f6d",
      "~/.cache/kdev-control/runs/reg-approval/reg-unit6": "a6686b396f15dd7e44074a9d760a294696d2b98755588f3bafd94835489ea6cc"
    },
    "resolution": "Linked the continuity design and repeated the focused unit tests. Verified hashes for unchanged browser inputs and captures."
  },
  {
    "id": "approval-classification",
    "attempt": 2,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "3d77f32c5b21701e46b3e309ef221a7216559c3c88ad114ceb3e3d1fc878968d",
    "observed": "Pinned jobless fork approval and waiting deployment with reviewers produced separate reasons. Unverified holds did not imply access denial.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/reg-go5",
      "~/.cache/kdev-control/runs/reg-approval/reg-go6"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-go5": "a2138f5c591cfa81c8e62e54b63e36b4db80299e47b027e985ca3dc3eab2455f",
      "~/.cache/kdev-control/runs/reg-approval/reg-go6": "86625837ff9ea57088592ccd1edb5099df7d81b4f6d1ce2f24eab6f559dc295f"
    },
    "resolution": "Linked the continuity design and repeated the focused Go tests on the same implementation."
  },
  {
    "id": "approval-recovery",
    "attempt": 2,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "3d77f32c5b21701e46b3e309ef221a7216559c3c88ad114ceb3e3d1fc878968d",
    "observed": "Provider tests rejected stale and dismissed reviews. SQLite enforced the retry boundary and duplicate wake did not repeat successful verification.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/reg-go5",
      "~/.cache/kdev-control/runs/reg-approval/reg-go6"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-go5": "a2138f5c591cfa81c8e62e54b63e36b4db80299e47b027e985ca3dc3eab2455f",
      "~/.cache/kdev-control/runs/reg-approval/reg-go6": "86625837ff9ea57088592ccd1edb5099df7d81b4f6d1ce2f24eab6f559dc295f"
    },
    "resolution": "Linked the continuity design and repeated the focused Go tests on the same implementation."
  },
  {
    "id": "approval-banner",
    "attempt": 2,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "3d77f32c5b21701e46b3e309ef221a7216559c3c88ad114ceb3e3d1fc878968d",
    "observed": "Both layouts distinguished workflow approval, deployment review, PR review and running jobs. Component tests covered fallback links and exhausted retries.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone",
      "~/.cache/kdev-control/runs/reg-approval/reg-unit6"
    ],
    "verdict": "pass",
    "review": {
      "desktop/fork-approval": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-fork-approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "Workflow approval points to the run.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "desktop/deployment-approval": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-deployment-approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "Deployment review identifies the run needing attention.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "desktop/pr-review": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-pr-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The review prompt directs the user to the PR.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "desktop/running": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "Running checks are visible without asking for approval.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "phone/fork-approval": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-fork-approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "Workflow approval points to the run.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      },
      "phone/deployment-approval": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-deployment-approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "Deployment review identifies the run needing attention.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      },
      "phone/pr-review": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-pr-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The review prompt directs the user to the PR.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      },
      "phone/running": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "Running checks are visible without asking for approval.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final": "da1fa3742ba37070b0c877349df5376213bf9de11c382b18c87c7f1bdd4649ac",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture": "7abfa6a7a646ab777828e6cf54ea2c8139eed15f1fcbcd7a817c1d1b8c31ebea",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone": "17b8c477524ecefcaa842384c1717a1bd51242d6d59381d15be658ccb3dad5d3",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-fork-approval.png": "9ecac8d7a09ac9987939478fc92c1857cd55a959e7ba65ea34d4bf7dffce0934",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-deployment-approval.png": "451e40ab9a5a3dead3c08a3d326f2a6ed9817e8ddcec7891357fe86850eb7092",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-pr-review.png": "3bb43e6958373d17ba55f2bdce6916db22b836b331046d2e2e42abc2d2039b9d",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-running.png": "0b665186d49a05d36574179dd2bf7e1b7c66187c7ac9adc24ececeaf3772a7ff",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-fork-approval.png": "2df4869e4f823afb1d2f995fbf3cc1412dc9274437b2d7d8f7a8f77342579a46",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-deployment-approval.png": "9dd49102ced80869dc6398a51784274374a5e2fadf1280c805405d22257bc77f",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-pr-review.png": "46668956d903d45af4c2596723a215c111171122640fc069bb984061b47f1bf0",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-running.png": "df1a5c5ba474522af3e1528eb734e52a03b395437a9bd84ff338a978e0c37a20",
      "~/.cache/kdev-control/runs/reg-approval/reg-unit6": "a6686b396f15dd7e44074a9d760a294696d2b98755588f3bafd94835489ea6cc"
    },
    "resolution": "Linked the continuity design and repeated the focused unit tests. Verified hashes for unchanged browser inputs and captures."
  },
  {
    "id": "current-checks",
    "attempt": 3,
    "revision": "30118a7d7d06da2545405236580178fe222fbe03",
    "digest": "2c89d0e886ebaeb361d0f433fec3f39cce33e75fe1f44bd8d4751739913647ac",
    "observed": "Exact-head draft pushes register; legacy status timestamps after promotion stay unknown; current rerun reduction and stale-attempt cases pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/fixup-go",
      "~/.cache/kdev-control/runs/reg-approval/fixup-static"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/fixup-go": "9b01a18552c94982ce28c7fc785e9b4dc4da800a81b5ac098329be5eec01dac3",
      "~/.cache/kdev-control/runs/reg-approval/fixup-static": "6ef732cc302c3e26f11174ebf7b0cfca6e1dce66a48768fe21ea88b26015c4f9"
    },
    "resolution": "Addressed the current producer, readiness and partial-rerun findings; exact-head push and stale status regressions now pass."
  },
  {
    "id": "retry",
    "attempt": 3,
    "revision": "30118a7d7d06da2545405236580178fe222fbe03",
    "digest": "2c89d0e886ebaeb361d0f433fec3f39cce33e75fe1f44bd8d4751739913647ac",
    "observed": "All 20 component tests pass. Desktop and phone workflow recovery suites each pass five cases, including chooser stability across equivalent summary refreshes.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/fixup-web",
      "~/.cache/kdev-control/runs/reg-approval/fixup-static",
      "~/.cache/kdev-control/runs/reg-approval/fixup-desktop",
      "~/.cache/kdev-control/runs/reg-approval/fixup-phone",
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone",
      "~/.cache/kdev-control/runs/reg-approval/reg-unit6"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/fixup-web": "529f30dc0b4f171b59900ef265b683162291e1cdeceeebdf9a5d9e5c0323bc50",
      "~/.cache/kdev-control/runs/reg-approval/fixup-static": "6ef732cc302c3e26f11174ebf7b0cfca6e1dce66a48768fe21ea88b26015c4f9",
      "~/.cache/kdev-control/runs/reg-approval/fixup-desktop": "e89023607c5d61ede627698fc0163b5a480283e32af71763cfe018d1c33bee62",
      "~/.cache/kdev-control/runs/reg-approval/fixup-phone": "26da0a497494ec7d2facf73c9b5695d6ee0aae26af5a86492f76b2618b56c680",
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final": "da1fa3742ba37070b0c877349df5376213bf9de11c382b18c87c7f1bdd4649ac",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture": "7abfa6a7a646ab777828e6cf54ea2c8139eed15f1fcbcd7a817c1d1b8c31ebea",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone": "17b8c477524ecefcaa842384c1717a1bd51242d6d59381d15be658ccb3dad5d3",
      "~/.cache/kdev-control/runs/reg-approval/reg-unit6": "a6686b396f15dd7e44074a9d760a294696d2b98755588f3bafd94835489ea6cc",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-completion-recovery-desktop.png": "8046922f3b3d6f789335a3c8c530242a65ff40dfdef44de32f284cbf6bbfd3ad",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-completion-recovery-phone.png": "e10f3d107aa0250903bd863d163b47d69f8d4bcfd4f5d44d1dd3016027b5a6ac",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-retry.png": "f93b899a4c8558931f05cc6f6002c24e5f83c605d724e707e29636e859cb7aa7",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-retry.png": "a3d6eba4078f0fed61e5f5b5be523d6225ce996cd6137af09fda5584a1626034"
    },
    "review": {
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-completion-recovery-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The verification warning keeps retry and PR navigation together.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-completion-recovery-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The verification warning keeps retry and PR navigation together.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Progress replaces the controls during verification.",
        "visual_verdict": "pass",
        "visual": "The progress text fits on one line below the tabs."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Progress replaces the controls during verification.",
        "visual_verdict": "pass",
        "visual": "The progress text fits on one line below the tabs."
      }
    },
    "resolution": "Made recovery refreshes compare stable summary content and use the active locale for retry timing."
  },
  {
    "id": "provider-replay",
    "attempt": 3,
    "revision": "30118a7d7d06da2545405236580178fe222fbe03",
    "digest": "2c89d0e886ebaeb361d0f433fec3f39cce33e75fe1f44bd8d4751739913647ac",
    "observed": "Focused provider replay and HTTP boundary tests pass for status filtering, request limits, producer identity and invalid workflow provenance.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/fixup-go",
      "~/.cache/kdev-control/runs/reg-approval/fixup-static"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/fixup-go": "9b01a18552c94982ce28c7fc785e9b4dc4da800a81b5ac098329be5eec01dac3",
      "~/.cache/kdev-control/runs/reg-approval/fixup-static": "6ef732cc302c3e26f11174ebf7b0cfca6e1dce66a48768fe21ea88b26015c4f9"
    },
    "resolution": "Limited status reads to required contexts and kept producer, provenance and request-budget checks fail-closed."
  },
  {
    "id": "job-outcomes",
    "attempt": 3,
    "revision": "30118a7d7d06da2545405236580178fe222fbe03",
    "digest": "2c89d0e886ebaeb361d0f433fec3f39cce33e75fe1f44bd8d4751739913647ac",
    "observed": "Focused evaluator and provider tests pass with current pending, held and failed outcomes preserved.",
    "evidence": ["~/.cache/kdev-control/runs/reg-approval/fixup-go"],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/fixup-go": "9b01a18552c94982ce28c7fc785e9b4dc4da800a81b5ac098329be5eec01dac3"
    },
    "resolution": "Preserved current pending, held and failed outcomes and required confirmed registration before surfacing a hold."
  },
  {
    "id": "clear-condition",
    "attempt": 3,
    "revision": "30118a7d7d06da2545405236580178fe222fbe03",
    "digest": "2c89d0e886ebaeb361d0f433fec3f39cce33e75fe1f44bd8d4751739913647ac",
    "observed": "Recovery and independent waits remain distinct; empty condition reads clear the stale banner and desktop/phone journeys pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/fixup-web",
      "~/.cache/kdev-control/runs/reg-approval/fixup-desktop",
      "~/.cache/kdev-control/runs/reg-approval/fixup-phone",
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone",
      "~/.cache/kdev-control/runs/reg-approval/reg-unit6"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/fixup-web": "529f30dc0b4f171b59900ef265b683162291e1cdeceeebdf9a5d9e5c0323bc50",
      "~/.cache/kdev-control/runs/reg-approval/fixup-desktop": "e89023607c5d61ede627698fc0163b5a480283e32af71763cfe018d1c33bee62",
      "~/.cache/kdev-control/runs/reg-approval/fixup-phone": "26da0a497494ec7d2facf73c9b5695d6ee0aae26af5a86492f76b2618b56c680",
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final": "da1fa3742ba37070b0c877349df5376213bf9de11c382b18c87c7f1bdd4649ac",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture": "7abfa6a7a646ab777828e6cf54ea2c8139eed15f1fcbcd7a817c1d1b8c31ebea",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone": "17b8c477524ecefcaa842384c1717a1bd51242d6d59381d15be658ccb3dad5d3",
      "~/.cache/kdev-control/runs/reg-approval/reg-unit6": "a6686b396f15dd7e44074a9d760a294696d2b98755588f3bafd94835489ea6cc",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-cleared.png": "3ac1442818dc912271132c29c8881110e498959d87cdc1a5d273b244e3fb493a",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-cleared.png": "6c9150b4b507744750fbb1c2afffee4ca04e87fb6ce179058cc23c9eb5a98f6d"
    },
    "review": {
      "desktop/cleared": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conversation returns without a redundant success banner.",
        "visual_verdict": "pass",
        "visual": "No gap remains between the tabs and conversation."
      },
      "phone/cleared": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conversation returns without a redundant success banner.",
        "visual_verdict": "pass",
        "visual": "No gap remains between the tabs and conversation."
      }
    },
    "resolution": "Kept recovery actions mounted across equivalent summary refreshes while preserving condition clearing and independent waits."
  },
  {
    "id": "approval-classification",
    "attempt": 3,
    "revision": "30118a7d7d06da2545405236580178fe222fbe03",
    "digest": "2c89d0e886ebaeb361d0f433fec3f39cce33e75fe1f44bd8d4751739913647ac",
    "observed": "Confirmed approval holds require proven registration; incomplete pages, null jobs, unknown producers and stale snapshots remain unverified.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/fixup-go",
      "~/.cache/kdev-control/runs/reg-approval/fixup-static"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/fixup-go": "9b01a18552c94982ce28c7fc785e9b4dc4da800a81b5ac098329be5eec01dac3",
      "~/.cache/kdev-control/runs/reg-approval/fixup-static": "6ef732cc302c3e26f11174ebf7b0cfca6e1dce66a48768fe21ea88b26015c4f9"
    },
    "resolution": "Rejected null job collections and incomplete thread evidence; approval holds remain gated by verified registration."
  },
  {
    "id": "approval-recovery",
    "attempt": 3,
    "revision": "30118a7d7d06da2545405236580178fe222fbe03",
    "digest": "2c89d0e886ebaeb361d0f433fec3f39cce33e75fe1f44bd8d4751739913647ac",
    "observed": "Focused service, orchestrator and SQLite checks pass for bounded recovery, stale proof and idempotent wake handling.",
    "evidence": ["~/.cache/kdev-control/runs/reg-approval/fixup-go"],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/fixup-go": "9b01a18552c94982ce28c7fc785e9b4dc4da800a81b5ac098329be5eec01dac3"
    },
    "resolution": "Revalidated current hold and run evidence while preserving bounded retry and stale-snapshot behavior."
  },
  {
    "id": "approval-banner",
    "attempt": 3,
    "revision": "30118a7d7d06da2545405236580178fe222fbe03",
    "digest": "2c89d0e886ebaeb361d0f433fec3f39cce33e75fe1f44bd8d4751739913647ac",
    "observed": "Localized approval and running labels, validated destinations, retry timing and desktop/phone recovery journeys pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/reg-approval/fixup-web",
      "~/.cache/kdev-control/runs/reg-approval/fixup-static",
      "~/.cache/kdev-control/runs/reg-approval/fixup-desktop",
      "~/.cache/kdev-control/runs/reg-approval/fixup-phone",
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone",
      "~/.cache/kdev-control/runs/reg-approval/reg-unit6"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/reg-approval/fixup-web": "529f30dc0b4f171b59900ef265b683162291e1cdeceeebdf9a5d9e5c0323bc50",
      "~/.cache/kdev-control/runs/reg-approval/fixup-static": "6ef732cc302c3e26f11174ebf7b0cfca6e1dce66a48768fe21ea88b26015c4f9",
      "~/.cache/kdev-control/runs/reg-approval/fixup-desktop": "e89023607c5d61ede627698fc0163b5a480283e32af71763cfe018d1c33bee62",
      "~/.cache/kdev-control/runs/reg-approval/fixup-phone": "26da0a497494ec7d2facf73c9b5695d6ee0aae26af5a86492f76b2618b56c680",
      "~/.cache/kdev-control/runs/reg-approval/reg-web-final": "da1fa3742ba37070b0c877349df5376213bf9de11c382b18c87c7f1bdd4649ac",
      "~/.cache/kdev-control/runs/reg-approval/reg-desktop-capture": "7abfa6a7a646ab777828e6cf54ea2c8139eed15f1fcbcd7a817c1d1b8c31ebea",
      "~/.cache/kdev-control/runs/reg-approval/reg-phone": "17b8c477524ecefcaa842384c1717a1bd51242d6d59381d15be658ccb3dad5d3",
      "~/.cache/kdev-control/runs/reg-approval/reg-unit6": "a6686b396f15dd7e44074a9d760a294696d2b98755588f3bafd94835489ea6cc",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-fork-approval.png": "9ecac8d7a09ac9987939478fc92c1857cd55a959e7ba65ea34d4bf7dffce0934",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-deployment-approval.png": "451e40ab9a5a3dead3c08a3d326f2a6ed9817e8ddcec7891357fe86850eb7092",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-pr-review.png": "3bb43e6958373d17ba55f2bdce6916db22b836b331046d2e2e42abc2d2039b9d",
      "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-running.png": "0b665186d49a05d36574179dd2bf7e1b7c66187c7ac9adc24ececeaf3772a7ff",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-fork-approval.png": "2df4869e4f823afb1d2f995fbf3cc1412dc9274437b2d7d8f7a8f77342579a46",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-deployment-approval.png": "9dd49102ced80869dc6398a51784274374a5e2fadf1280c805405d22257bc77f",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-pr-review.png": "46668956d903d45af4c2596723a215c111171122640fc069bb984061b47f1bf0",
      "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-running.png": "df1a5c5ba474522af3e1528eb734e52a03b395437a9bd84ff338a978e0c37a20"
    },
    "review": {
      "desktop/fork-approval": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-fork-approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "Workflow approval points to the run.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "desktop/deployment-approval": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-deployment-approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "Deployment review identifies the run needing attention.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "desktop/pr-review": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-pr-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The review prompt directs the user to the PR.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "desktop/running": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/workflow-completion--workflow-desktop-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "Running checks are visible without asking for approval.",
        "visual_verdict": "pass",
        "visual": "The heading and controls fit above the details without overlapping the side panel."
      },
      "phone/fork-approval": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-fork-approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "Workflow approval points to the run.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      },
      "phone/deployment-approval": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-deployment-approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "Deployment review identifies the run needing attention.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      },
      "phone/pr-review": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-pr-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The review prompt directs the user to the PR.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      },
      "phone/running": {
        "capture": "~/.cache/kdev-control/runs/reg-approval/mobile-workflow-completion--workflow-phone-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "Running checks are visible without asking for approval.",
        "visual_verdict": "pass",
        "visual": "Actions fit under the heading and details wrap within the phone width."
      }
    },
    "resolution": "Added localized retry-time formatting and resilient destination parsing; desktop and phone recovery cases pass."
  }
]
```
