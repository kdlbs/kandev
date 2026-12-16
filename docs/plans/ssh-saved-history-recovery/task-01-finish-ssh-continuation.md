---
id: "01-finish-ssh-continuation"
title: "Finish authorized SSH continuation once"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-HARNESS-SESSION-CONTINUITY-002
acceptance_criteria:
  - AC-AGENTS-HARNESS-SESSION-CONTINUITY-002.4
  - AC-AGENTS-HARNESS-SESSION-CONTINUITY-002.5
system_design:
  - ../../specs/agents/system-design/harness-session-continuity.md
---

# Finish authorized SSH continuation once

## Scope

Drive `RecoverSessionWithOptions` through the same options as
`session.recover`. Extend the SQLite fixture in `session_launch_test.go`
or add `session_history_continuation_test.go` beside it. Use a mocked SSH
lifecycle boundary with real generation, checkpoint, submission, and
block writes. Capture the effective runtime kind and the retained workspace
at launch. Use the durable submission callback and record the exact delivered
prompt, execution, and submission ID.

Check `session_launch.go` for current attempt selection, generation ownership,
and exact settlement. Check `task_operations.go` and
`agent_delivery_submission.go` for the one authorized admission. Revalidate
the saved task, incarnation, workspace, generation, and replacement execution
at the final admission boundary. Use the existing live execution fence to
prevent the prompt path from starting another runtime. Acquire continuation
ownership before launch. The generation CAS alone runs too late to prevent
two launch attempts. Reuse snapshot,
attempt, and delivery rows. Add a scoped read in
`task/repository/sqlite/session_continuity.go` only if existing readers cannot
identify the matching authorized checkpoint. Reuse existing repository write
locks and generation checks for durable settlement.

Preserve a failed native launch's existing rollback. After a successful
generation commit, reconcile the same attempt before allocating another
one. Treat a matching durable acceptance or terminal event as proof of
delivery. The original delivery reservation precedes the provider call,
so its dispatching state alone cannot establish acceptance. Resolve only
the carried blocks captured for the attempt. Check the block
identity, incarnation, generation, and original delivery binding at settlement.
A newer block, including one for the continuation itself, remains authoritative.
Keep this check in the manual continuation path. Preserve the Office scheduler
handoff.

For a legacy generation 2 partial attempt, reuse the exact replacement and
checkpoint only when the supported recovery path establishes ownership
and proves that no continuation could have reached the provider. On durable
transport, check submission metadata and the authenticated delivery inventory. Use the
existing lifecycle evidence readers where they cover the SSH replacement.
A missing payload can reflect retention, so check the retained identity too.
If the runtime is gone, retain all evidence unless a supported restore can
prove the same native and workspace identity. Do not silently rotate to
generation 3 to work around missing proof.

Update the existing **Continue from saved history** section in
`docs/public/sessions-and-review.md` to explain repeat and partial outcomes.
Keep the existing recovery action and error envelope. The
isolated service test covers the shared API path for desktop and phone.

## Acceptance

1. A retained generation 1 delivery block moves to generation 2. One authorized
   history prompt reaches the replacement on the same task, session, and SSH
   workspace. An ordinary prompt cannot cross the fence. Proven continuation
   delivery resolves the original block and preserves the prior unknown outcome.
2. A failed, stale, or concurrent recovery leaves uncertain work inspectable.
   It cannot resend the old prompt, create a second replacement for the same
   incident, settle an independent block, or inject a second history prompt.
3. Starting from the Ocean generation 2 fixture, a repeat uses the same durable
   attempt. Proven non-delivery permits one continuation. Proven delivery
   permits settlement only. Missing or conflicting evidence keeps recovery blocked.

## Evidence cases

| Test | Criterion | Check |
| --- | --- | --- |
| `TestRecoverSession_HistoryContinuationRetainedBlock` | 002.4 | Capture generation 2, the original SSH binding, the single history submission, and the original submission's unchanged outcome. Assert ordinary prompt fencing before delivery. |
| `TestRecoverSession_HistoryContinuationRepeat` | 002.5 | Repeat while the first call holds admission, after acceptance, and after ambiguous failure. Count replacement launches and prompt calls. Keep an independent block open. |
| `TestRecoverSession_HistoryContinuationPartialReplacement` | 002.4, 002.5 | Seed generation 2 with the carried block and saved checkpoint. Exercise proven non-delivery, persisted acceptance with incomplete settlement, and unavailable proof. Recreate the service to check persisted behavior. |

The focused service tests use isolated repositories and a fake SSH lifecycle.
They cover cancellation or replacement through stale ownership at admission.
Office and automation have separate admission owners. The existing Office
service check protects that boundary. Physical host reboot and deployment are
outside this work order.

## Verification

Run the new cases first against the current base and record which assertions
fail. The original admission success case may already pass due to
`1a1d0f4dd`. The duplicate or partial case must catch the remaining defect.

From the repository root:

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^TestRecoverSession_(HistoryContinuation|ContextContinuation|OfficeResolvesBlock)' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run 'Test.*(ContextContinuation|ContinuationCheckpoint|SessionRecoveryBlock)' -count=1)
git diff --check
```

Record the exact affected files and run changed Go lint after implementation
with `bash scripts/lint-go-changed` and those paths.

## Results

The baseline reproduced a second launch after success and after an ambiguous
dispatch. The partial fixture also launched again with an unreadable journal.

The implementation verifies the original task, session, generation, and SSH
workspace before provider admission. It uses the existing SSH attachment
path when the saved replacement is absent from memory. SQLite verifies the
consumed snapshot and the original block binding in the block update.
The recovery tests include a committed snapshot with incomplete settlement,
a retained terminal result, and an independent block.

The full orchestrator test build exceeded the 5 GB memory limit. A temporary
Go overlay kept the selected tests and their dependencies. The production
files and selected test bodies ran as written. From `apps/backend`, these
focused and race checks passed with `overlay` set to the temporary JSON file.

```bash
go test -p 1 -overlay="$overlay" -gcflags='github.com/kandev/kandev/internal/orchestrator=-N -l -c=1 -dwarf=false' -trimpath -tags fts5 ./internal/orchestrator ./internal/agent/runtime/lifecycle ./internal/task/repository/sqlite ./internal/backendapp -run 'Test.*(HistoryContinuation|ContextContinuation|OfficeResolvesBlock|ContinuationCheckpoint|SessionRecoveryBlock|LifecycleAdapter.*Delivery)' -count=1
go test -p 1 -overlay="$overlay" -gcflags='github.com/kandev/kandev/internal/orchestrator=-N -l -c=1 -dwarf=false' -race -trimpath -tags fts5 ./internal/orchestrator ./internal/agent/runtime/lifecycle -run '^Test(RecoverSession_HistoryContinuation|HistoryContinuationDelivery)' -count=1
go test -race -p 1 -trimpath -tags fts5 ./internal/persistence/storeconformance -count=1
```

The following command passed with `KANDEV_TEST_POSTGRES_DSN` set to an isolated
PostgreSQL 16 instance. It checked the exact block and checkpoint binding and
replayed the upgrade fixture. The instance was stopped after the run.

```bash
go test -race -p 1 -trimpath -tags fts5 ./internal/task/repository/sqlite ./internal/persistence/storeconformance -run 'TestHistoryContinuationGenerationCommit|TestPreviousStableUpgrade' -count=1
```

These commands passed from the repository root.

```bash
make -C apps/backend sqlguard
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The commit hook ran `bash scripts/lint-go-changed` with the staged Go paths.
The hook overlay excluded unrelated tests to stay within the same memory limit.

No live executor, production deployment, or direct database edits took part
in verification.

Review regression tests reproduced two additional restart gaps. The retry
now recognizes authenticated journal acceptance without sending the saved
prompt again. It also retries queue and notice settlement after the carried
block has resolved. Further regressions cover a failed snapshot write, a late
block, an abandoned attempt, and an authorized block-free recovery. The focused
service tests passed for those cases.
