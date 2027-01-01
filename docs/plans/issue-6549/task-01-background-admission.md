---
id: "01-background-admission"
specification_version: 1
title: "Restore background work on exposed tasks"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-003
acceptance_criteria:
  - AC-WORKSPACES-ORG-SECRETS-003.3
  - AC-WORKSPACES-ORG-SECRETS-003.6
  - AC-WORKSPACES-ORG-SECRETS-003.7
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
---

# Task 01: Restore background work on exposed tasks

## Summary

Check identity-less work against the recorded actor so automatic prompts appear
in the chat again. Let shared commit and diff reads use live or retained
workspace executions.

## In scope

- The recorded-actor helper and its identity-less callers.
- Session-aware launch admission and refusal of denied workflow auto-starts.
- The history-read marker, live and retained execution selection, and its two
  callers.
- Regression tests for each.
- The subscription-check fixture change required to keep its queued wake
  observable during the assertion (test-only CI fix).
- Mobile subscriptions E2E test fixes surfaced by Full CI: split retry-state
  assertions from the row-removal journey and wait for each subscriptions GET
  before measuring the responsive watch chip.

## Out of scope

- Everything listed as out of scope in the [plan](plan.md#out-of-scope).

## Acceptance

1. An eligible recorded actor permits identity-less admission and transcript
   writes. Ineligible, inactive and unknown actors are denied. A denied workflow
   prompt is not sent and leaves queued input unclaimed.
2. Commits and cumulative diff load from a live or retained workspace execution
   when exec admission is denied. Retained history includes an execution whose
   agent has finished, and selecting it never starts compute. File reads stay
   denied. Without a registered execution, a history read recovers one only for
   a caller with `session.exec`; others get `ready: false`.
3. Requests with an identity, including a synthetic one, behave as before.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/service/service_access.go",
    "apps/backend/internal/task/service/shared_secret_access.go",
    "apps/backend/internal/task/service/org_secret_transfer_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/read_only_workspace_execution.go",
    "apps/backend/internal/agent/handlers/git_handlers.go",
    "apps/backend/internal/agent/handlers/git_handlers_test.go",
    "apps/backend/internal/agent/handlers/read_only_workspace_reuse_test.go",
    "apps/backend/internal/agent/handlers/read_only_workspace_retained_history_test.go",
    "apps/backend/internal/backendapp/org_secret_background_test.go",
    "apps/backend/internal/backendapp/org_secret_integration_test.go",
    "apps/backend/internal/backendapp/orchestrator.go",
    "apps/backend/internal/backendapp/orchestrator_wiring_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/service_scopes.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/session_launch_test.go",
    "apps/backend/internal/orchestrator/peer_message_initial_launch_test.go",
    "apps/backend/internal/orchestrator/workflow_auto_start_admission.go",
    "apps/backend/internal/orchestrator/workflow_auto_start_permission_test.go",
    "apps/backend/internal/orchestrator/workflow_callbacks_busy_consumer_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_change_request_test.go",
    "apps/web/e2e/tests/chat/mobile-subscriptions-panel.spec.ts",
    "apps/web/e2e/tests/chat/subscriptions-panel-helpers.ts",
    "docs/public/team-access.md",
    ".changelog/pr-6564.json"
  ],
  "scenarios": [
    {
      "id": "background-actor",
      "owner": "01-background-admission",
      "ac": ["AC-WORKSPACES-ORG-SECRETS-003.6"],
      "risk": "high",
      "cadence": "early",
      "setup": "Release an org secret into a task under admins_only and org. Vary the session actor and the task creator.",
      "action": "Without an identity, check session, task and environment admission and record a prompt through messageCreatorAdapter.",
      "expected": "Eligible recorded actors pass and the message is stored. Ineligible, inactive and unknown actors are denied and nothing is stored. The session actor wins over the creator.",
      "check": "TestOrgSecretBackgroundAdmissionUsesRecordedActor and TestOrgSecretBackgroundLaunchUsesSessionActor, with independent message readback, and TestAutoStartDeniedPromptIsNotSentOrClaimed",
      "surfaces": []
    },
    {
      "id": "history-read",
      "owner": "01-background-admission",
      "ac": ["AC-WORKSPACES-ORG-SECRETS-003.7"],
      "risk": "high",
      "cadence": "early",
      "setup": "Use a live shared workspace, a completed registered execution, a registered execution for a session without an environment, and a session with no registered execution. Install an exec checker that denies a viewer, permits an exec-capable caller, and permits an absent identity, as an eligible recorded actor does.",
      "action": "Request commits, cumulative diff and a file from the live workspace, request history from each retained execution as both callers, and request history without a registered execution as a viewer. Include concurrent viewer and exec-capable requests on an unrecovered workspace.",
      "expected": "Live and retained commits and diff load for a viewer. Retained selection never starts compute. The viewer file read is denied. Without a registered execution, a viewer gets ready false without starting anything, while an exec-capable caller recovers the workspace. A concurrent viewer cannot borrow the exec caller's recovery. Permission denial returns ready false, while infrastructure errors surface.",
      "check": "TestSharedGitReadsDoNotRequireExecAdmission, TestSharedGitHistoryReadsRetainedExecutions, TestSharedGitHistoryDoesNotRecoverForViewerWithoutRetainedExecution, TestSharedGitHistoryRecoveryUsesCallerSessionExec, TestSharedGitHistoryDoesNotBorrowConcurrentRecoveryAdmission, and TestSharedGitHistorySurfacesRecoveryInfrastructureErrors",
      "surfaces": []
    },
    {
      "id": "identity-unchanged",
      "owner": "01-background-admission",
      "ac": ["AC-WORKSPACES-ORG-SECRETS-003.3"],
      "setup": "Use the existing revocation, deletion, transfer and synthetic identity fixtures.",
      "action": "Run the existing tests unchanged.",
      "expected": "All existing denials and permissions hold.",
      "check": "TestOrgSecretMCPDeliveryRevocationAndDeletionAdmission and TestOrgSecretTransferUsesCurrentWorkspaceWithoutRewritingExposure",
      "surfaces": []
    }
  ]
}
```

## Verification

Add both regressions first and confirm they fail with
`shared_secret_not_permitted` and the denied exec check. The likeliest serious
failure is widening access, so keep the denied cases in each test.

```bash
(cd apps/backend && go test -trimpath -p 3 -count=1 -run '^(TestOrgSecret|TestSharedGitReads|TestReadOnly|TestWsGitCommits|TestWsCumulativeDiff)' ./internal/backendapp ./internal/task/service ./internal/agent/handlers)
(cd apps/backend && go test -trimpath -p 3 -count=1 -run 'Secret|Access|Scope|Prompt|Ownership|Admission|ReadOnly|WorkspaceExecution|GetOrEnsure|Serialized' ./internal/task/service ./internal/agent/runtime/lifecycle)
(cd apps/backend && go test -trimpath -p 3 -count=1 -run '^(TestAutoStart|TestPassthrough|TestLaunchSession|TestPeerMessage|TestTaskPromptChecker)' ./internal/orchestrator ./internal/backendapp)
(cd apps/backend && go test -trimpath -p 3 -count=1 -run '^TestAgentSubscriptionGitHubChecksFinished$' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -p 3 -count=1 -run '^(TestSharedGitReadsDoNotRequireExecAdmission|TestSharedGitHistoryReadsRetainedExecutions|TestSharedGitHistoryDoesNotRecoverForViewerWithoutRetainedExecution|TestSharedGitHistoryRecoveryUsesCallerSessionExec|TestSharedGitHistoryDoesNotBorrowConcurrentRecoveryAdmission|TestSharedGitHistorySurfacesRecoveryInfrastructureErrors|TestWsGitCommits_SingleflightDedupesConcurrentRequests|TestWsCumulativeDiff_SingleflightDedupesConcurrentRequests)$' ./internal/agent/handlers)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-subscriptions-panel.spec.ts -- --retries=0
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-subscriptions-panel.spec.ts -- --grep 'phone subscriptions panel removes a populated row into history|phone subscriptions panel shows retry and recovered delivery states|watch summary contains long translated content at responsive boundaries' --repeat-each=3 --retries=0
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

CI owns the full backend suite and lint.

## Files likely touched

- `apps/backend/internal/task/service/service_access.go`
- `apps/backend/internal/task/service/shared_secret_access.go`
- `apps/backend/internal/agent/runtime/lifecycle/read_only_workspace_execution.go`
- `apps/backend/internal/agent/handlers/git_handlers.go`
- `apps/backend/internal/agent/handlers/read_only_workspace_reuse_test.go`
- `apps/backend/internal/agent/handlers/read_only_workspace_retained_history_test.go`
- `apps/backend/internal/backendapp/org_secret_background_test.go`
- `apps/backend/internal/backendapp/orchestrator.go`
- `apps/backend/internal/backendapp/orchestrator_wiring_test.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/service_scopes.go`
- `apps/backend/internal/orchestrator/session_launch.go`
- `apps/backend/internal/orchestrator/session_launch_test.go`
- `apps/backend/internal/orchestrator/peer_message_initial_launch_test.go`
- `apps/backend/internal/orchestrator/workflow_auto_start_admission.go`
- `apps/backend/internal/orchestrator/workflow_auto_start_permission_test.go`
- `apps/backend/internal/orchestrator/workflow_callbacks_busy_consumer_test.go`
- `apps/backend/internal/orchestrator/agent_subscriptions_change_request_test.go` (delivery CI fixture fixup)
- `apps/web/e2e/tests/chat/mobile-subscriptions-panel.spec.ts` (delivery CI test fix)
- `apps/web/e2e/tests/chat/subscriptions-panel-helpers.ts` (delivery CI test fix)

## Dependencies

None.

## Risks

- Restoring the identity too early would apply workspace checks to internal
  callers. Limit it to the org check.
- Cumulative diff includes uncommitted changes to tracked files, so it can
  contain a delivered value an agent wrote to one. Live Git status events
  already carry working-tree patches under the same `workspace.read` scope.
  Limiting either requires one policy for both.

## Parallelism

`sequential`

## Inputs

- [Work without a request identity](../../specs/workspaces/system-design/org-owned-secrets.md#work-without-a-request-identity)
- `service_access.go`: `authorizeTaskScopeWithoutWorkspace`, `AuthorizeSessionScope`,
  `authorizeTaskSessionScope`, `AuthorizeTaskSessionPromptAccess`, `AuthorizeEnvironmentScope`.
- `shared_secret_access.go`: `authorizeSharedSecretUseAt`, `authorizeOrgSecretUse`.
- `executor_admission.go`: `ExecutorActorContext`, which restores an active account.
- `apps/backend/internal/orchestrator/executor/executor_ownership.go`:
  `prepareAutonomousExecutorActor`, the pattern for reading `GetTaskExecutorActor`.
- `apps/backend/internal/backendapp/adapters.go`: `messageCreatorAdapter.CreateUserMessage`.
- `org_secret_integration_test.go` and `newSharedMCPFixture` for the secret fixture.
- `newWorkspaceReuseFixture` for live and stopped workspaces.
- `cachedWorkspaceExecution` and `doSerializedExecution` for retained runtime
  admission and serialized ownership checks.

## Results

```json
[
  {
    "id": "background-actor",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty (regression tests before implementation)",
    "digest": "8dc8c9fb1829903684cbb1c7a8d170e17abff12f04a889eb31ae976a8ff16bfb",
    "observed": "The test-first backendapp regression failed because creator fallback admission returned shared_secret_not_permitted.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/tdd-red-attempts.md"],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/tdd-red-attempts.md": "2305ca5719f9c8efb7d7ed907ec6f13c5ecaa537a3f030b4a36dcecbe5aa5350"
    },
    "verdict": "fail"
  },
  {
    "id": "background-actor",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty",
    "digest": "f6f10da4c11ebb9642d644196941c7cb6b966a8905a17da118d5c945fa6e557a",
    "observed": "The first work-order Go command passed. The real-service integration regression covered session-actor precedence, creator fallback, inactive and unknown denial, prompt storage, and independent message readback.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-1.log"],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-1.log": "a9dbbc8bc18cff9b50e8d1f8f5483e47332588e0387c71409f1f4406cbc8ce81"
    },
    "verdict": "pass",
    "resolution": "Restored recorded-actor admission only for identity-less org-secret checks and kept the denial cases in the regression."
  },
  {
    "id": "history-read",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty (regression tests before implementation)",
    "digest": "8dc8c9fb1829903684cbb1c7a8d170e17abff12f04a889eb31ae976a8ff16bfb",
    "observed": "Both shared history subtests failed with session exec denied and the live workspace fixture recorded no hit.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/tdd-red-attempts.md"],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/tdd-red-attempts.md": "2305ca5719f9c8efb7d7ed907ec6f13c5ecaa537a3f030b4a36dcecbe5aa5350"
    },
    "verdict": "fail"
  },
  {
    "id": "history-read",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty",
    "digest": "f6f10da4c11ebb9642d644196941c7cb6b966a8905a17da118d5c945fa6e557a",
    "observed": "Live commits and cumulative diff returned successfully from the shared running workspace. File reads and stopped-workspace commits, diff, and file recovery remained denied without starting an operation.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-1.log"],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-1.log": "a9dbbc8bc18cff9b50e8d1f8f5483e47332588e0387c71409f1f4406cbc8ce81"
    },
    "verdict": "pass",
    "resolution": "Added a narrow lifecycle marker to the shared Git computations after per-caller workspace.read admission; the resolver and file reads retain exec admission."
  },
  {
    "id": "identity-unchanged",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty",
    "digest": "f6f10da4c11ebb9642d644196941c7cb6b966a8905a17da118d5c945fa6e557a",
    "observed": "Both focused work-order Go commands passed, including the existing org-secret revocation, deletion, transfer, admission, and synthetic identity cases.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-1.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-2.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-1.log": "a9dbbc8bc18cff9b50e8d1f8f5483e47332588e0387c71409f1f4406cbc8ce81",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-2.log": "fa34aed458d80e2e1a560edd2e31b4570ae96e8c9bb22d76384672e7cbc4f8b0"
    },
    "verdict": "pass"
  },
  {
    "id": "background-actor",
    "attempt": 3,
    "revision": "20e273c91fcb9eb0a0f07a30f369d11f36821923+dirty",
    "digest": "5ea5d002b4b676140f5cc66e535e3b5546719fa4701cffed6c12586d5f492f4c",
    "observed": "The first work-order Go command passed again after adding the PR release highlight to the package inputs. The real-service actor, denial, prompt storage, and independent message readback cases remained green.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-1-refresh.log"],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-1-refresh.log": "9935c8647412dd2854136d3564034cee4d57713313e5dbb671de5767c5d9e769"
    },
    "verdict": "pass",
    "resolution": "Refreshed the implementation proof against the complete PR input manifest, including the release highlight."
  },
  {
    "id": "history-read",
    "attempt": 3,
    "revision": "20e273c91fcb9eb0a0f07a30f369d11f36821923+dirty",
    "digest": "5ea5d002b4b676140f5cc66e535e3b5546719fa4701cffed6c12586d5f492f4c",
    "observed": "The first work-order Go command passed again: live commits and cumulative diff used the shared running workspace, while file reads and stopped-workspace recovery stayed denied.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-1-refresh.log"],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-1-refresh.log": "9935c8647412dd2854136d3564034cee4d57713313e5dbb671de5767c5d9e769"
    },
    "verdict": "pass",
    "resolution": "Refreshed the complete shared-history regression after adding the release note to the work-order inputs."
  },
  {
    "id": "identity-unchanged",
    "attempt": 2,
    "revision": "20e273c91fcb9eb0a0f07a30f369d11f36821923+dirty",
    "digest": "5ea5d002b4b676140f5cc66e535e3b5546719fa4701cffed6c12586d5f492f4c",
    "observed": "Both focused work-order Go commands passed again against the complete PR input manifest, including the org-secret revocation, deletion, transfer, admission, and synthetic identity cases.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-1-refresh.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-2-refresh.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-1-refresh.log": "9935c8647412dd2854136d3564034cee4d57713313e5dbb671de5767c5d9e769",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-implementation/workorder-2-refresh.log": "9ac41cbaf4d51053fcf47fc3c20f8af1127ae1aab2a98fd9361ecb1af09b503e"
    },
    "verdict": "pass",
    "resolution": "Reran both focused Go commands after completing the package input manifest."
  },
  {
    "id": "background-actor",
    "attempt": 4,
    "revision": "dbc05cc348424ad845ecde89dab218ec8b086f9a+dirty (review fixes)",
    "digest": "5a2c049ac31657e9ba7210022aa478052cf84479e735888d1f0e8350a3c4328a",
    "observed": "All work-order Go commands passed. On an isolated instance, an eligible automatic workflow prompt was recorded in chat. After revocation during a running turn, the next automatic prompt was not sent and the session waited. An explicit prompt worked after access was restored.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/work-order-go.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/live-denial-before-fix.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/live-denial-after-fix.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/work-order-go.log": "ec5a2ccea5ea537dda85752a6790da465adaee0e1e553382a265b2ca0df2705e",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/live-denial-before-fix.log": "14e5b74a22190d5deada279045dd9a743b82b4a1a24ad5e028679aa5ed2c5508",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/live-denial-after-fix.log": "7d85c3bb1c0373501aab7374c6dccd4e7e9a62cf1cbda214906f21b1cea3f5a2"
    },
    "verdict": "pass",
    "resolution": "Launch admission now uses the known session actor, and a denied workflow auto-start stops before claiming or sending input."
  },
  {
    "id": "history-read",
    "attempt": 4,
    "revision": "dbc05cc348424ad845ecde89dab218ec8b086f9a+dirty (review fixes)",
    "digest": "5a2c049ac31657e9ba7210022aa478052cf84479e735888d1f0e8350a3c4328a",
    "observed": "The first work-order Go command passed. On an isolated instance, the owner, a collaborator and a viewer loaded a real commit and its diff. The owner and collaborator still loaded them after revocation, and a removed member received not found.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/work-order-go.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/live-history-reads.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/work-order-go.log": "ec5a2ccea5ea537dda85752a6790da465adaee0e1e553382a265b2ca0df2705e",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/live-history-reads.log": "0157450ae9a2cbce4634c09cc3a1d000efbd8647c132a33bf3d28cefb8df2d50"
    },
    "verdict": "pass",
    "resolution": "Refreshed after the review fixes changed the package inputs."
  },
  {
    "id": "identity-unchanged",
    "attempt": 3,
    "revision": "dbc05cc348424ad845ecde89dab218ec8b086f9a+dirty (review fixes)",
    "digest": "5a2c049ac31657e9ba7210022aa478052cf84479e735888d1f0e8350a3c4328a",
    "observed": "All work-order Go commands passed, including revocation, deletion, transfer and synthetic identity cases. The existing desktop org-secret browser test passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/work-order-go.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/org-secrets-spec.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/work-order-go.log": "ec5a2ccea5ea537dda85752a6790da465adaee0e1e553382a265b2ca0df2705e",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-review/org-secrets-spec.log": "63ae3c15c52ef441bb0921059fc23d67b4c273b15b6e9ff7bb285db11220012b"
    },
    "verdict": "pass",
    "resolution": "Refreshed after the review fixes changed the package inputs."
  },
  {
    "id": "background-actor",
    "attempt": 5,
    "revision": "a487121c030d2a492af96a0400e4fc9c4afc1430+dirty",
    "digest": "b8cc841fc3462ec00aeed4588edf24c587ea500b9400f3fe116609eb33742270",
    "observed": "The recorded-actor and session-actor background admission regressions passed. The denied workflow auto-start prompt was not sent or claimed.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/background-actor-final.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/workflow-prompt-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/background-actor-final.log": "965566ce1a783dcb2dac199b8f6cfe14b659884cbea0cea631a9f00215325c42",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/workflow-prompt-final.log": "840fcebbfb775daf9ae40b2c0e12e00346fe165fd7d4f7c180d01e2864ac0312"
    },
    "verdict": "pass",
    "resolution": "Retested recorded-actor fallback, session actor precedence, and denied workflow prompt admission against the delivery worktree."
  },
  {
    "id": "history-read",
    "attempt": 5,
    "revision": "a487121c030d2a492af96a0400e4fc9c4afc1430+dirty",
    "digest": "b8cc841fc3462ec00aeed4588edf24c587ea500b9400f3fe116609eb33742270",
    "observed": "Live history reads passed for viewer and executor callers. Stopped-workspace recovery was admitted only for the exec-capable caller; concurrent viewer admission stayed isolated and infrastructure errors surfaced. The full lifecycle package passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/handlers-focused-final.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/lifecycle-package.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/handlers-focused-final.log": "89eed1696501b3d66b1a70ebdcb55ba003854f1aa7a373555d0d3a2f118db3ca",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/lifecycle-package.log": "b732739db9d4909dff8d8e7d0248913bb11a246514b495d08e87e16976ffa572"
    },
    "verdict": "pass",
    "resolution": "Kept recovery admission per caller and limited the shared singleflight bodies to existing live executions."
  },
  {
    "id": "identity-unchanged",
    "attempt": 4,
    "revision": "a487121c030d2a492af96a0400e4fc9c4afc1430+dirty",
    "digest": "b8cc841fc3462ec00aeed4588edf24c587ea500b9400f3fe116609eb33742270",
    "observed": "The org-secret revocation/deletion and transfer admission regressions passed.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/identity-unchanged-final.log"],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/identity-unchanged-final.log": "3bbc1aab7d1d056be3988da6dda9d2d82a7d790fee911de5c37a64d17df8b8fa"
    },
    "verdict": "pass",
    "resolution": "Retested the existing revocation, deletion, and transfer denials against the delivery worktree."
  },
  {
    "id": "background-actor",
    "attempt": 6,
    "revision": "d2645b40591af29c29b001a077b83a89411555b7+dirty (delivery CI fixup)",
    "digest": "84e737300482082956145e836802de5cc05a4ae6b0432f2f3e50c7cd63eb79e1",
    "observed": "All work-order Go groups passed after merging current main. Session-aware launch admission and the denied workflow auto-start regression stayed green.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-post-merge/work-order-tests.log"],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-post-merge/work-order-tests.log": "740f247380273b95b5401657163b196ae554db3a4e05cee0b1345e77ab17b94c"
    },
    "verdict": "pass",
    "resolution": "Refreshed the implementation proof after merging current main and adding the delivery CI fixture test to the input manifest."
  },
  {
    "id": "history-read",
    "attempt": 6,
    "revision": "d2645b40591af29c29b001a077b83a89411555b7+dirty (delivery CI fixup)",
    "digest": "84e737300482082956145e836802de5cc05a4ae6b0432f2f3e50c7cd63eb79e1",
    "observed": "All work-order Go groups passed after merging current main. Live history, caller-scoped recovery, concurrent admission isolation and infrastructure errors remained green.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-post-merge/work-order-tests.log"],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-post-merge/work-order-tests.log": "740f247380273b95b5401657163b196ae554db3a4e05cee0b1345e77ab17b94c"
    },
    "verdict": "pass",
    "resolution": "Refreshed the implementation proof after merging current main and adding the delivery CI fixture test to the input manifest."
  },
  {
    "id": "identity-unchanged",
    "attempt": 5,
    "revision": "d2645b40591af29c29b001a077b83a89411555b7+dirty (delivery CI fixup)",
    "digest": "84e737300482082956145e836802de5cc05a4ae6b0432f2f3e50c7cd63eb79e1",
    "observed": "The org-secret revocation/deletion and transfer cases passed. The delivery-only subscription checks fixture regression also passed with its session held in RUNNING.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-post-merge/work-order-tests.log"],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-post-merge/work-order-tests.log": "740f247380273b95b5401657163b196ae554db3a4e05cee0b1345e77ab17b94c"
    },
    "verdict": "pass",
    "resolution": "Refreshed the implementation proof after merging current main and adding the delivery CI fixture test to the input manifest."
  },
  {
    "id": "background-actor",
    "attempt": 7,
    "revision": "590c0b1ac81a877c9790cfba1848bad19a9dc9ce+current retained-history fix",
    "digest": "713578dc0dae0d1516673e61ef160838d04b8dbfee3a95879e902789230daae2",
    "observed": "The real-service recorded-actor and session-actor tests passed, and the denied workflow auto-start prompt remained unsent and unclaimed.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/workorder-background-history-final.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/workorder-orchestrator-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/workorder-background-history-final.log": "8a79d51f7ff7741181f7cc8df50188b259ffcf2826ef251f289b189ec7046b2b",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/workorder-orchestrator-final.log": "90d552b3fde4f262087ee0522c55adc8c0f73f955e3362adf76c8c21b610712b"
    },
    "verdict": "pass",
    "resolution": "Reran the background actor and workflow prompt checks with the retained-history fix in the package inputs."
  },
  {
    "id": "history-read",
    "attempt": 7,
    "revision": "590c0b1ac81a877c9790cfba1848bad19a9dc9ce+retained-history test overlay",
    "digest": "ceea48aebaef1cbea4bf301c9acac771ad6fb350769137b9bb30c3230a11bd9d",
    "observed": "The new real-Manager regression failed on the 590c0b1 lifecycle resolver for both history actions and both caller types: completed registered executions and sessions without an environment returned ready false.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/590c-red.log"],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/590c-red.log": "68815772700543af231465c1fe3198a5e8d2fd454b65342f18f0fd456881c899"
    },
    "verdict": "fail",
    "resolution": "Added retained registered-execution lookup through serialized cached-workspace admission; the shared bodies still do not recover compute."
  },
  {
    "id": "history-read",
    "attempt": 8,
    "revision": "590c0b1ac81a877c9790cfba1848bad19a9dc9ce+retained-history fix",
    "digest": "713578dc0dae0d1516673e61ef160838d04b8dbfee3a95879e902789230daae2",
    "observed": "Completed and no-environment registered executions served both history actions to viewers and exec-capable callers. A viewer with no registered execution received ready false and registered nothing. The focused history and lifecycle groups and changed-file lint passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/workorder-background-history-final.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/workorder-task-lifecycle-final.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/handlers-history-final.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/changed-go-lint.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/workorder-background-history-final.log": "8a79d51f7ff7741181f7cc8df50188b259ffcf2826ef251f289b189ec7046b2b",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/workorder-task-lifecycle-final.log": "75d3b9875bafed8f0126ef1419f26b2e9ab70bb91823f0aa1a0c0d98b2e92279",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/handlers-history-final.log": "f3df1af278a5f5e3a98b39dd545c39e8cca22dc417dc0a42ee666cdf3fd23307",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/changed-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Retained-history and no-recovery denial regressions passed on the updated manager path."
  },
  {
    "id": "identity-unchanged",
    "attempt": 6,
    "revision": "590c0b1ac81a877c9790cfba1848bad19a9dc9ce+retained-history fix",
    "digest": "713578dc0dae0d1516673e61ef160838d04b8dbfee3a95879e902789230daae2",
    "observed": "Org-secret revocation, deletion, transfer and synthetic identity cases passed with the subscription-check fixture test held in RUNNING.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/workorder-background-history-final.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/workorder-task-lifecycle-final.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/subscription-fixture-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/workorder-background-history-final.log": "8a79d51f7ff7741181f7cc8df50188b259ffcf2826ef251f289b189ec7046b2b",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/workorder-task-lifecycle-final.log": "75d3b9875bafed8f0126ef1419f26b2e9ab70bb91823f0aa1a0c0d98b2e92279",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-retained-history/subscription-fixture-final.log": "4da70fb6b05942cd0d98f1c91b5ec06448b6644434526301ba71eeb994fbc4c6"
    },
    "verdict": "pass",
    "resolution": "Reran the existing access cases and test-only subscription fixture stabilization on the retained-history candidate."
  },
  {
    "id": "background-actor",
    "attempt": 8,
    "revision": "43a6933c0de1fae30040e9344eb810f601909ed4+dirty (mobile E2E CI fixup)",
    "digest": "19471de040ac7159723f5ab42e61b7ba7d75b5bda1d8eb746763e60f6dedfe15",
    "observed": "The recorded-actor, session-actor precedence, and denied workflow auto-start checks passed. The denied prompt remained unsent and its queued handoff stayed available.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-background-history.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-orchestrator.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-background-history.log": "87f0f79b2f7cac5d4c7fc56b8d44ad5989577822666494f112d292139c4cbcdf",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-orchestrator.log": "99c7c17f17e1044cd2384107fdaf31874aec47e85f0ad2f15e9112241d8ea5c0"
    },
    "verdict": "pass",
    "resolution": "Refreshed session-actor and denied-prompt evidence after adding the mobile E2E test inputs."
  },
  {
    "id": "history-read",
    "attempt": 9,
    "revision": "43a6933c0de1fae30040e9344eb810f601909ed4+dirty (mobile E2E CI fixup)",
    "digest": "19471de040ac7159723f5ab42e61b7ba7d75b5bda1d8eb746763e60f6dedfe15",
    "observed": "Live and retained history passed for viewer and exec-capable callers. A viewer without a registered execution received ready false without starting recovery; exec recovery remained caller-scoped, concurrent admission was isolated, and infrastructure failures surfaced.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-background-history.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-task-lifecycle.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-history-handlers.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-background-history.log": "87f0f79b2f7cac5d4c7fc56b8d44ad5989577822666494f112d292139c4cbcdf",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-task-lifecycle.log": "6dd6a9e2fb103f968298464c7844be3dfaa4377f389bb3e79322329fb372773b",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-history-handlers.log": "f6dbe396dee0c3611e742226bf1014325040ae75b87ca1fbb3bd35b775480e97"
    },
    "verdict": "pass",
    "resolution": "Refreshed retained-history, no-recovery denial, and caller-scoped recovery evidence under the current input digest."
  },
  {
    "id": "identity-unchanged",
    "attempt": 7,
    "revision": "43a6933c0de1fae30040e9344eb810f601909ed4+dirty (mobile E2E CI fixup)",
    "digest": "19471de040ac7159723f5ab42e61b7ba7d75b5bda1d8eb746763e60f6dedfe15",
    "observed": "Org-secret revocation, deletion, transfer, synthetic identity and subscription-fixture checks passed. The affected mobile spec passed 7 tests with retries disabled, and the three repaired journeys passed 9 executions across three repeats. Prettier, ESLint, the E2E sleep lint, documentation validators, and diff check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-background-history.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-task-lifecycle.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-subscription-fixture.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/full-spec.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/repeated-focus.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/prettier.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/eslint.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/e2e-sleep-lint.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/docs-validate.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/spec-lint.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/diff-check.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-background-history.log": "87f0f79b2f7cac5d4c7fc56b8d44ad5989577822666494f112d292139c4cbcdf",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-task-lifecycle.log": "6dd6a9e2fb103f968298464c7844be3dfaa4377f389bb3e79322329fb372773b",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-subscription-fixture.log": "f06eb13a36e43375bdc10148868129a326e6bf461494ed7dd2d32bb8e12e3ab8",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/full-spec.log": "22724a4b708cf39c48a881ec3944b3876f1457f47d312c6f4120a77e971edb2c",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/repeated-focus.log": "bf8b6a640fee66b3e33201fd5811826f804a096c907b931353752ce070be92ec",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/eslint.log": "be870db9c534cf44c23c2f2d3dd8b28df7ea9734ae6eac396f6f38f457dc641c",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/e2e-sleep-lint.log": "d530c9bd1d0c7d5e4c5f87777a1cb88698146d3a94222bd89035f79437a45f54",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/docs-validate.log": "8e8065613d4d441df9cfed41db70a572489c907a14a0e3073f0c5fbc9a5732cf",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/diff-check.log": "aa5c1d33efafdf1ece15f053fffb5318d8d242f1463cf157be6bc1ef13dae3c9"
    },
    "verdict": "pass",
    "resolution": "Kept existing permission behavior intact while separating the timeout-prone mobile journey and waiting for subscriptions hydration before responsive assertions."
  },
  {
    "id": "background-actor",
    "attempt": 9,
    "revision": "cd13699ee3d2a57109d65cea8d48057a1cec26e6+dirty (mobile wait margin fix)",
    "digest": "38ff85765fe87505c0d40fc1b0f47bb34bcc81348a5f1d27fbb2b683d8351f9e",
    "observed": "The recorded-actor, session-actor precedence, and denied workflow auto-start cases remain covered by passing backend runs. This correction changes only web E2E tests and plan text; no backend inputs changed.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-background-history.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-orchestrator.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-background-history.log": "87f0f79b2f7cac5d4c7fc56b8d44ad5989577822666494f112d292139c4cbcdf",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-orchestrator.log": "99c7c17f17e1044cd2384107fdaf31874aec47e85f0ad2f15e9112241d8ea5c0"
    },
    "verdict": "pass",
    "resolution": "Carried forward unchanged backend evidence after the test-only timing correction; reran only affected E2E journeys."
  },
  {
    "id": "history-read",
    "attempt": 10,
    "revision": "cd13699ee3d2a57109d65cea8d48057a1cec26e6+dirty (mobile wait margin fix)",
    "digest": "38ff85765fe87505c0d40fc1b0f47bb34bcc81348a5f1d27fbb2b683d8351f9e",
    "observed": "Retained-history, no-recovery denial, caller-scoped recovery, concurrent admission isolation, and infrastructure-error cases remain covered by passing backend runs. This correction changes no backend inputs.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-background-history.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-task-lifecycle.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-history-handlers.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-background-history.log": "87f0f79b2f7cac5d4c7fc56b8d44ad5989577822666494f112d292139c4cbcdf",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-task-lifecycle.log": "6dd6a9e2fb103f968298464c7844be3dfaa4377f389bb3e79322329fb372773b",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-history-handlers.log": "f6dbe396dee0c3611e742226bf1014325040ae75b87ca1fbb3bd35b775480e97"
    },
    "verdict": "pass",
    "resolution": "Carried forward unchanged backend history evidence after the test-only timing correction."
  },
  {
    "id": "identity-unchanged",
    "attempt": 8,
    "revision": "cd13699ee3d2a57109d65cea8d48057a1cec26e6+dirty (mobile wait margin fix)",
    "digest": "38ff85765fe87505c0d40fc1b0f47bb34bcc81348a5f1d27fbb2b683d8351f9e",
    "observed": "The three affected mobile journeys passed 9 executions across three repeats with retries disabled. The reviewer also passed two 8x responsive runs and the streamlined retry-state journey at 8x in 41 seconds. Formatter, ESLint, E2E sleep lint, documentation validation, spec lint, and diff check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-subscription-fixture.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/mobile-wait-fix/repeated-focus.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/mobile-wait-fix/local-checks.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-approval/cd13699e/r8-proposed-11.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-approval/cd13699e/r8-proposed-14.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-approval/cd13699e/r8-proposed-17.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/fixup-mobile-e2e/workorder-subscription-fixture.log": "f06eb13a36e43375bdc10148868129a326e6bf461494ed7dd2d32bb8e12e3ab8",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/mobile-wait-fix/repeated-focus.log": "976f80aa0e9b7890d53154eae639684db0884f7bd5dbb87c65cb500411480d75",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-delivery/mobile-wait-fix/local-checks.log": "ebcbbd95b6a3412c51d2549416e1fbb1ee917d1b1430a670dd87a2a1afbd1604",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-approval/cd13699e/r8-proposed-11.log": "a261a4b4952a1fdb7ac859327970758c0ba5439170290ac2f899cde4d7282720",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-approval/cd13699e/r8-proposed-14.log": "022fa300edf2718c366b0876a83f84b13ab86692afa34350a0c85f7a54069ab0",
      "/home/worker/.kandev/tasks/https-github-com-kdl_799hsrng/.kandev-artifacts/runs/issue-6549-approval/cd13699e/r8-proposed-17.log": "49357fc7d4bc9343b1d684fd4addcd261e2fa62cf4622921a961a6d5355ea745"
    },
    "verdict": "pass",
    "resolution": "Added a larger chip-visibility margin after subscriptions hydration and removed the redundant first retry-state load."
  }
]
```
