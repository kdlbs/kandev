---
created: 2026-12-20
status: draft
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
  - REQ-TASKS-STEP-AUTHORITY-002
  - REQ-TASKS-STEP-AUTHORITY-003
  - REQ-TASKS-STEP-AUTHORITY-004
  - REQ-TASKS-STEP-AUTHORITY-005
  - REQ-TASKS-STEP-AUTHORITY-006
  - REQ-TASKS-STEP-AUTHORITY-007
  - REQ-TASKS-STEP-AUTHORITY-008
  - REQ-TASKS-STEP-AUTHORITY-009
  - REQ-TASKS-STEP-AUTHORITY-010
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
legacy_specs: []
---

# Implementation plan for workflow completion and recovery

## Overview

[Requirements](../../specs/tasks/requirements/workflow-completion.md) · [Design](../../specs/tasks/system-design/workflow-completion.md)

Planning baseline on 2026-12-20 is 094fe7eb06a286b64d2766059f86cd2fa2dbb707. HEAD, origin/main and live refs/heads/main agreed. The tasks system owns movement and recovery. Preserve Feature2's existing routing and independent review. The current direct user assignment authorizes implementation of this approved scope; publication and live settings changes remain outside this phase.

## Scope

P0 protects existing routed steps first. Ship 01 independently only after the installed-client reuse gate passes. Develop 02 and 03 against their own fixtures, enable conditions only with 04 and release the editor with 05. P1 can start wait infrastructure after 01. Enable waits for users after 08 handles steering, exposing process support only with 07. Renewal in 09 builds on 04 and completes after 06 discovery. P2 joins review and wait delivery in 10. Run 11 on the combined candidate before independent review. Waves show readiness only.

Exclude extra stages, named agents, language parsing, new provider integrations, autonomous external writes and accounting changes. Publication is deferred to the assigned PR step. Only a later authorized PR delivering every [#6024](https://github.com/kdlbs/kandev/issues/6024) row with passing evidence should say `Closes #6024`. Partial PRs should reference it without closure.

## Release and integration boundaries

02 tests save, migration, transfer, API, sync and portable v4 on an unreleased branch. Release it together with 04 enforcement. Existing v1–3 files retain their version rules. No feature toggle is needed. 05 exercises 04 recovery routes and the common status row. 06 can start after 01 and finishes after 04 supplies the projection. 08 verifies its removal during steering. 11 exercises both sources in rendered desktop and phone layouts.

See [source binding](../../specs/tasks/system-design/workflow-completion.md#source-correlation-and-late-delivery), [wire formats and transfer](../../specs/tasks/system-design/workflow-completion.md#workflow-configuration-round-trip), [recovery routes and status limits](../../specs/tasks/system-design/workflow-completion.md#task-status-and-recovery-wire-contract), [agent tools](../../specs/tasks/system-design/workflow-completion-continuity.md#agent-contracts) and [provider and local rollback boundaries](../../specs/tasks/system-design/workflow-completion.md#provider-and-executor-evidence-boundaries).

The [continuity design](../../specs/tasks/system-design/workflow-completion-continuity.md) defines public references, the managed process fixture and separate budgets. 04 works with ordinary messages and durable generations before 09. For the explicit two-hour wait, simulate 75 minutes of healthy pending CI, a burst and restart. Require zero interim model turns, at most 32 evaluations and 1024 feature HTTP calls, one eventual dispatch or zero if the gate moved. Record actual counts and expiry separately. A standalone gate gets up to 12 evaluations in 30 minutes.

## Technical approach

- Reuse the visit, route and signal guard in orchestrator/workflow_session_target.go, task/repository/sqlite/step_completion_entry.go and orchestrator/workflow_store.go. The current task_id comparison proves membership only. Preserve #4707 entry stamps, #5247 receipts, #5768 async settlement and #6037 conversation settings. Keep the existing handler and subscriber, add owner checks before claim and again under the transition lock. Carry a correction sequence from peer and user enqueue before implementing typed findings.
- Add completion_conditions through workflow/models, service and repository plus a read-only provider adapter. Keep required-check truth separate from display rollups. Persist evaluation state on the task. Reuse task/statussummary. Bind editable sentences to existing workflow actions per the [editor guide](editor-guide.md). Preserve adjacent [PR lifecycle events](../../specs/tasks/system-design/workflow-pr-lifecycle-events.md), [wait projections](../../specs/tasks/system-design/task-wait-reasons.md) and source-specific handoffs.
- Reuse durable messagequeue client receipts for wait delivery. Add indexed workflow_waits, candidate and finding records under task storage. Store no raw tool results in metrics. See the design for schema expansion, cancellation, trigger coverage, deadlines, rollback and visibility boundaries. Do not fork the workflow engine.
- Before writing recheck upstream and open work. On this baseline no open PR matched 6024 or 4481 in the body search. Related open work includes #5980 move overrides, #5812 deferred prompt replay and #5641/#5672 review surfaces. Reconcile overlapping changes before editing. [#4481](https://github.com/kdlbs/kandev/issues/4481) and its consumer experiment concern an explicit PASS policy. Preserve the independent reviewer and reuse compatible guards without adopting a universal verdict contract. #6024 had no comments at inspection.

| Surface | Trusted evidence | Positive check | Fallback |
| --- | --- | --- | --- |
| Native and session MCP | authenticated launch and committed destination | 01 exact receipt and closed turn | hold unprovable routed calls |
| GitHub including forks and enterprise | scoped API, base rules, head and ready epoch | 03 scripted transport, 04 transactional replay | unknown or denied blocks, no writes |
| GitLab or plugins | advertised equivalent predicates | 03 capability fake | unsupported selected fact blocks |
| Managed process or lock | instance and handle or ticket | 07 reconnect and exit | no PID guessing |
| SQLite and PostgreSQL | shared repository and transaction guards | 01, 02, 04, 06, 09, 10, 11 | pause automation before downgrade |

## Regression trace

Use synthetic aliases and a virtual clock for Dec 19–20 UTC. Seed two sessions with the same profile and arbitrary renamed steps. Exercise the registered handler, actual bus subscriber, engine and capacity store. Repeat legacy completion separately. Never touch the historical task.

1. Initial session owns review entry 11946. Four corrections at 20:47. At 23:18:20 the implementer replies, then signals at 23:18:36. Assert no move at 23:18:44 and no owner claim loss. Inject ready at 23:18:45 as an external observation, attribution unknown. At 23:29 two new blockers must still reach the implementer.
2. Resolve findings through a legitimate owner transition to the referenced implementer on delivery entry 11952. At 00:42:54 the initial reviewer sends approval for 76d41e4d with CI pending and tries completion. Assert no Done at 00:43:01, no move on the 01:21 pending observation, and no loss of review proof.
3. Replace with 9d1b3fbd then bebb2de5. At 06:31 interrupt the wait with a correction. Repeat its ID at 07:23 after repair. Assert one actionable delivery, no stale rerun, retained distinct findings and renewed proof. Inject a late A success, restart around enqueue, withhold a post-ready check, then supply current success and valid owner intent. Observe one final move before any simulated merge. Historical merge at 10:24 is context only.
4. Compare identical scripted sources with and without duplicates. Record wakes per session, zero model turns during unchanged waits, provider reads against budget, repeated shell starts (zero for managed observation), correction latency from enqueue to first safe dispatch, and time blocked on questions separately. Historical 190 mixed shell records came from incomplete usage on 1e7ccc199fa8 before #6030. #6030 improved harness verification and did not update that checkout. No billing estimate or current performance baseline follows.

## ASCII UI preview

UI-01 | Step editor | AC-TASKS-STEP-AUTHORITY-005.1, 005.3, 005.4, 005.5

[Implementation guide and 11 paired states](editor-guide.md) · [Desktop](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/overview-desktop.png) · [Phone](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/overview-phone.png)

```text
In Progress [pencil]  Start step                      [...]
Start [automatically v] with [the default agent v]
Instructions                                    Templates
[Implement the requested changes and run the relevant tests.]
When [PR is ready and checks pass v] move to [Review v]
+ Add rule
> Step settings                             Limit 3 tasks

Phone
In Progress [pencil] Start step [...]
Start [automatically v]
with [the default agent v]
Instructions                Templates
[Implement the requested changes ...]
When [PR is ready and checks pass v]
move to [Review v]
+ Add rule
> Step settings         Limit 3 tasks
```

UI-01a shows an example saved rule. Untouched steps keep their actual values. UI-01b–e cover agent, presets, Custom conditions and Add rule. Open a desktop popover or phone sheet from the selected phrase. Done closes Custom conditions. Reset clears only the PR policy. UI-01f–j expose five settings groups. UI-01k keeps a conflict visible and unsaved until repaired. Follow the PNGs and guide for copy, geometry and interaction.

UI-02 | Selected task, near conversation status | AC-TASKS-STEP-AUTHORITY-005.2

```text
Waiting for required checks   [PR #42]   [Check again]
Expected a ready PR. This PR is a draft. [View PR]
Cannot read checks. Ask a maintainer for access. [Retry]
Several PRs match. [Choose linked PR v]
Checking...   [Retry disabled]
Checks passed
```

UI-03 | Phone task recovery | AC-TASKS-STEP-AUTHORITY-005.2

```text
Waiting for required checks
[PR #42]   [Check again]
```

Wrap status above reachable actions. Announce each change once and preserve focus. Check both themes at 1250×910 and 390×844, plus a short phone viewport.

## Tests

Each row follows the issue's original order. Criterion suffixes below use the AC-TASKS-STEP-AUTHORITY prefix. Test names are planned. The table names each lead suite. The owning order lists additional package tests and exact selectors. Each named package must exercise its boundary and report actual cases. Use table subcases for every variant in Scenarios and the design.

| #6024 criterion | Design | Criteria | Orders and regression |
| --- | --- | --- | --- |
| 1 Defaults and distinct outcomes | Policy and projection | 002.1, 005.1 | 02 round-trip and disabled read counter, 05 reload, 11 default control |
| 2 Open request, draft state, CI, threads and human approval | Provider facts | 003.1, 005.2 | 03 predicate combinations, 04 enforcement, 05 recovery |
| 3 Delayed checks and optional failures | Provider facts | 003.2 | 03 promotion timeline, 11 delayed required registration |
| 4 Current session and head, duplicate signals | Routing and claims, Automatic exit | 001.1, 001.2, 004.1 | 01 peer replay, 04 last-read barrier, 11 head change |
| 5 Actionable bounded failures | Automatic exit, Waiting and settlement | 003.3, 004.2, 005.2 | 03 contributor/hold/API denials, 04 retry budget, 05 visible next action |
| 6 Automated regression coverage | All above | 001.1 through 005.5 | 01–05 focused cases plus 11 real routing, opt-out, fork, head replacement and draft-to-ready |

| AC suffix | Order | File and method |
| --- | --- | --- |
| 001.1 | 01 | `apps/backend/internal/orchestrator/workflow_owner_test.go` · `TestWorkflowOwner/owner-1` |
| 001.2 | 01 | `apps/backend/internal/orchestrator/workflow_owner_test.go` · `TestWorkflowOwner/owner-2` |
| 002.1 | 02 | `apps/backend/internal/workflow/repository/workflow_conditions_test.go` · `TestWorkflowConditions/conditions-1` |
| 003.1 | 03 | `apps/backend/internal/backendapp/workflow_provider_test.go` · `TestWorkflowProvider/provider-1` |
| 003.2 | 03 | `apps/backend/internal/backendapp/workflow_provider_test.go` · `TestWorkflowProvider/provider-2` |
| 003.3 | 03 | `apps/backend/internal/backendapp/workflow_provider_test.go` · `TestWorkflowProvider/provider-3` |
| 004.1 | 04 | `apps/backend/internal/orchestrator/workflow_commit_test.go` · `TestWorkflowCommit/commit-1` |
| 004.2 | 04 | `apps/backend/internal/orchestrator/workflow_commit_test.go` · `TestWorkflowCommit/commit-2` |
| 005.1 | 05 | `apps/web/components/settings/workflow-step-editor.test.tsx` · `editor-1` |
| 005.2 | 05 | `apps/web/components/task/workflow-completion-status.test.tsx` · `editor-2` |
| 005.3 | 05 | `apps/web/components/settings/workflow-step-editor.test.tsx` · `editor-routing` |
| 005.4 | 05 | `apps/web/components/settings/workflow-step-rules.test.ts` · `editor-rules` |
| 005.5 | 05 | `apps/web/components/settings/workflow-step-editor.test.tsx` · `editor-responsive` |
| 006.1 | 06 | `apps/backend/internal/orchestrator/workflow_wait_test.go` · `TestWorkflowWait/wait-1` |
| 007.1 | 07 | `apps/backend/internal/orchestrator/workflow_process_test.go` · `TestWorkflowProcess/process-1` |
| 008.1 | 08 | `apps/backend/internal/orchestrator/workflow_interrupt_test.go` · `TestWorkflowInterrupt/interrupt-1` |
| 009.1 | 09 | `apps/backend/internal/orchestrator/workflow_revision_test.go` · `TestWorkflowRevision/revision-1` |
| 010.1 | 10 | `apps/backend/internal/orchestrator/workflow_dedup_test.go` · `TestWorkflowDedup/dedup-1` |
| 001.1, 001.2, 002.1, 003.1, 003.2, 003.3, 004.1, 004.2, 005.1, 005.2, 005.3, 005.4, 005.5, 006.1, 007.1, 008.1, 009.1, 010.1 | 11 | `apps/backend/internal/orchestrator/workflow_journey_test.go` · `TestWorkflowJourney/journey-1` |

Additional named checks are TestWorkflowOwnerClients (01), TestWorkflowTriggerEvidence (03), TestWorkflowWaitBudget (06) and TestWorkflowPublicJourney (11). The workflow YAML inputs in 03 are read-only fixtures. Both required ready-only and push jobs are synthetic. No change to repository CI is proposed. All six #6024 rows remain mandatory.

## E2E tests

Replay UI-01a–k on both projects using the [reference fixtures](editor-guide.md#reproducible-states). Capture the real editor and verify persistence independently of screenshots. 11 owns all criteria on Chromium and mobile-chrome in apps/web/e2e/tests/workflow/workflow-completion.spec.ts and mobile-workflow-completion.spec.ts. Extend workflow-session-targeting patterns with mock conversations, fake provider and persisted task readback. Cover setup, saved selection, read-only and validation, both recipient changes, wait interruption, held fork, selected-link recovery, changed head, late checks and final reload. Include a local-only companion workflow. Verify the focused session, status text, reachable recovery, one history entry per real move and absence of duplicate prompts. Keep race injection and exact call counts in the companion Go journey. 05 owns early rendered editing and recovery checks. Independent Review repeats the combined high-risk journey on the final candidate and records its own judgment separately.

## Work orders

- [x] [Task 01 — Enforce the routed completion owner](task-01-owner.md)
- [x] [Task 02 — Persist optional completion outcomes](task-02-conditions.md)
- [x] [Task 03 — Read authoritative candidate evidence](task-03-provider.md)
- [x] [Task 04 — Guard automatic movement with fresh proof](task-04-commit.md)
- [x] [Task 05 — Build the natural-language step editor and explain blocked steps](task-05-editor.md)
- [x] [Task 06 — Resume durable subscriptions](task-06-wait.md)
- [x] [Task 07 — Recover owned job waits](task-07-process.md)
- [x] [Task 08 — Prioritize corrections during waits](task-08-interrupt.md)
- [x] [Task 09 — Renew review on changed inputs](task-09-revision.md)
- [x] [Task 10 — Coalesce repeated requests and measure recovery](task-10-dedup.md)
- [x] [Task 11 — Replay routed review through verified delivery](task-11-journey.md)

## Evidence and resume

Use the [execution contract](../../specs/guide/plans-and-work-orders.md#execution-and-evidence) and [receipt format](../../../.agents/skills/planner-orchestration/SKILL.md#continue-an-authorized-package). Start only after explicit implementation authorization. Reconcile current instructions, scoped guidance, Decisions, diff and Resume first. Start one eligible order, apply the TDD value gate and demonstrate a focused failing test before the fix. For each new or edited file update affected inputs including 11. Recheck stale predecessors after shared edits. Keep every attempt with command, revision and dirty fingerprint, scenario, actual count, observed effect, conclusion, private artifacts and SHA-256 for each log and capture. Record skips as gaps. Preserve previous attempts. On interruption save completed work, proof, blockers, remaining checks and next action under Resume. Run next across the package and continue safe ready work only. Never weaken a failed criterion.

Use one Go job at a time with repository limits, trimpath and shared cache. At two minutes of lock contention switch to independent work. At five prefer verified CI coverage for broad checks. Keep one handle, use blocking waits and collect exit status. No parallel suite copies. Check backend-tests.yml shards, filters, permissions, DSN, skip guards and uploaded case evidence before relying on broad CI. No local mandatory check is deferred here. Run focused race cases with isolated PostgreSQL where specified. Apply transaction-scoped PostgreSQL advisory locking before read-modify-write, test multi-connection contention, update rebuild copies, explicit upgrade fixtures and store conformance for schema changes. Run changed Go lint with actual changed paths and format before proof. Use managed E2E once per project and reuse only validated builds.

After all current local scenarios pass require the full implement handoff before review. Corrections return to the same reviewer. Keep review-only evidence private. Delivery requires the approved report and original base. Promote specs and mark implemented only with complete matching evidence.

## Resume

### Resume checkpoint — 2026-12-21

- 01's exact managed-client, five-package owner race and PostgreSQL owner/receipt selectors pass against digest `0bef7b33d1f546ed1f30157af39da0e476149203e349d8f751bc5f388fb25131`; order 01 is done by scenario evidence. Its current 86-input lint reports seven issues only in order 04 completion-proof files. Log `/root/.cache/kdev-control/runs/workflow-completion/lint-owner-current-final6-20261221.log`, SHA-256 `0dab8bb37b8218883d76798f76a22b9fef18ffce38c1c0f0d4eac6b095288a51`.
- 02's current eight-package PostgreSQL race suite and separate stepevents race suite pass against digest `214cc4e0b6779cb481e1f5f0599d227aeead73030431ffc253137fa0ec2b9c8f`; order 02 is done by scenario evidence. Its package lint reports five issues in the same order 04 SQLite completion file. Log `/root/.cache/kdev-control/runs/workflow-completion/lint-conditions-current-final6-20261221.log`, SHA-256 `702c3a09d7952662a05e97b6e7a0312fac0d6e76e70bd88d4dca0f7cbd12e001`. Rerun both lint groups after resolving order 04's diagnostics.
- 03 is done against digest `abc5c211245b4f338cea390490d9dafbc4cf5603baef980063c949b48e77df60`. The provider/trigger race suite, explicit candidate-selection red/green probe, and changed-package lint all pass.
- Public docs now describe routed completion ownership and portable workflow version 4. The 63 public-doc validator tests and live validation of 61 published pages passed; log: `/root/.cache/kdev-control/runs/workflow-completion/public-docs-final-20261221.log`, SHA-256 `9e273f6e2044363c7b12d70d9c2385bae2939b29bb7f7c3d4a469e6d5ea3b7d2`.
- Orders 04–11 remain blocked by incomplete predecessors and have no passing implementation receipts. Earlier web checks passed: seven changed workflow test files (112 tests), `pnpm run typecheck`, and `pnpm run lint`. No completion editor/status UI or rendered desktop/phone journey exists yet.
- Next safe action: order 04 is now eligible from scenario evidence. Refactor its completion-proof paths, add the missing statussummary race test, run its exact isolated-PostgreSQL race selector, then rerun the order 01/02 changed-package lint groups. Plan validation, the 513-decision/2,392-spec catalog check, full spec lint, and `git diff --check` pass. Orders 05–11 remain blocked by their prerequisites and missing inputs.

```bash
package=docs/plans/workflow-completion
python3 scripts/plan.py validate "$package"
python3 scripts/plan.py next "$package" --json
python3 scripts/plan.py handoff "$package" --phase plan --json
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
git status --short --untracked-files=all
```

### Resume checkpoint — 2026-12-21 (current)

- Order 04 is done. Both commit scenarios passed with isolated PostgreSQL on input digest `1e95dda0a553d0c973eedbb094e33ca5fff955000b9411fa31c2a913bb534f36`. Final race log: `/root/.cache/kdev-control/runs/workflow-completion/commit-order04-race-20261221-attempt5.log`, SHA-256 `a96458c9e5714388de24149c53ad044c2dab187e7b85468dc5d9dd6b408ba962`.
- The four-package lint for order 04 passed with 0 issues. Order 01's 19-package lint and order 02's 13-package lint also passed with 0 issues. Logs are `/root/.cache/kdev-control/runs/workflow-completion/lint-order04-four-packages-20261221.log`, `lint-order01-current-final4-20261221.log` and `lint-order02-current-final4-20261221.log`; each has SHA-256 `e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47`. The broader 18-package order 04 lint was terminated by the runner with exit 143 before diagnostics; the four-package run covered every file that had reported findings.
- `verification_format.py` checked all 54 order 04 Go inputs, and `git diff --check` passed.
- Order 01 owner-1 and owner-2 receipts were refreshed to digest `6b62a52a3f8ced49eafe3a7ea199d20fcfb6e60ff66b920fcbb5383055992eb2`. The managed Codex ACP/OpenCode ACP gate, five-package race gate, and PostgreSQL receipt/handler gate all passed. `plan.py validate` now passes all 11 work orders.
- `plan.py context --phase implement` lists 05-editor, 06-wait and 09-revision as ready; 05-editor is next. The completion editor, recovery status UI and their rendered desktop/phone checks remain to be implemented. Orders 05–11 have no passing receipts yet.

### Resume checkpoint — 2026-12-22

- Order 06 remains done at digest `d9a934dab029c5e7469db0f8d218ac4adc05987cc502e58f2ab3e0eac7516f1d`. Order 05 is paused for the user-directed agent handoff, with current digest `f1f537b27c5b28463b746486d740fb66426f0e79268c52bbebc4d0a0de88af95`; its Results and Resume contain the current receipts.
- The mobile editor E2E selectors now open the relevant settings accordion and use the step-actions menu. Final managed E2E passed 22 desktop tests and 11 phone tests. Focused web checks passed 17 Vitest files/117 tests, i18n checks, typecheck, lint, formatting and `git diff --check`. Logs: `/root/.cache/kdev-control/runs/workflow-completion/editor-desktop-e2e-final-20261222-attempt1.log` (SHA-256 `3903989407be7343675cb3b8206c1a475c837e7058f1dc288f2f8d1d5f6f0dcc`), `/root/.cache/kdev-control/runs/workflow-completion/editor-mobile-e2e-final-20261222-attempt4.log` (`d4657071e19c3300cff471edfac2f7d49d179c215c8d67f1f985fc0e700f7883`), and `/root/.cache/kdev-control/runs/workflow-completion/editor-verify-final-20261222-attempt2.log` (`cdca656f49fdb04b2f924bc521d7a7801809ca6f80d84b4ac24220202eb1f928`). Representative light/dark desktop and phone captures, including the short phone view and recovery status, were inspected and hashed in Task 05 Results.
- Task 05 still needs 40 exact-state capture and review receipts across editor-1, editor-2, editor-routing, editor-rules and editor-responsive. `plan.py next` reports those 40 review gaps; keep the order paused until a new implementer reconciles the checkout and resumes it.
- After resuming 05, capture and review its remaining surface states. Eligible independent orders are 07-process, 08-interrupt and 09-revision; 10-dedup waits for 08/09 and 11-journey waits for 05 and 07–10. Continue eligible work while a surface capture is blocked, and do not signal the Implement handoff until the full package gate passes.

### Resume checkpoint — 2026-12-22 (final implementation)

- Orders 01–11 all have current passing scenario receipts and the manifest checklist is complete. Current digests: 01 `3475e1db92e318cbd75a05296aaa8e6b2ef71a82858dd2be96bbf8b2b13951b9`, 02 `d839a722c67ae6d0a958389be219ef8b677b91a8a65d1ef10ea876956d796bd8`, 03 `abc5c211245b4f338cea390490d9dafbc4cf5603baef980063c949b48e77df60`, 04 `319d51d47acc05d26ba248b2cd712e724b10b8f5df872ba1218f94e89f04978b`, 05 `e99035e261b88e058dbb2065ebbead7ccdf5afc14489c8255c8e814d0d700ae3`, 06 `f0bf087a718fe7350fea25d6ffaeee57e18bc1fdb6fbf3865bfa90692a96338b`, 07 `7aa8c3d0efb41738ffc7167cc953851a37fc1b8970076f23084b0dc5ac781093`, 08 `5888b04ca079f377089b4818ba3cd86f1fc397973a5ef42a72e461edbd4119ee`, 09 `529db09692e3cb1da34eab215c5141e4d31addcbfb1d2e659f5ab1c517d1ab33`, 10 `212fb63e6a7324ad7e7a5e7bd372e6c89fe6239fe10dad6764cdb971c584c650`, 11 `8dc1552d757dd2a050b81454a3fb9a39c51f585bffc4027dfe90474c03317723`.
- After lint-only refactors to shared Go workflow code, the affected backend selectors, SQL guard, and full race store conformance were rerun against the current inputs with isolated PostgreSQL. New logs are under `/root/.cache/kdev-control/runs/workflow-completion/lintfix-order*.log` with SHA-256 hashes recorded in each work order attempt. Frontend code was unchanged, so the Chromium/mobile workflow E2E logs and all 72 surface review captures remain valid.
- All declared surfaces in orders 05 and 11 were captured at desktop 1250×910 and phone 390×844, inspected in contact sheets, and given separate simplicity and visual pass receipts. Captures live under `/root/.cache/kdev-control/runs/workflow-completion/journey-captures/`.
- Exact final verification logs live under `/root/.cache/kdev-control/runs/workflow-completion/order*-final.log` and `lintfix-order*.log`, with SHA-256 hashes recorded in each work order attempt. PostgreSQL 18.6 was exercised through an isolated local container DSN for every order that requires it; no required selector skipped. Final Chromium workflow suites passed 45 tests, mobile-chrome suites passed 20 tests, full race store conformance passed, SQL guard passed, and order 05 web checks passed 17 files/118 tests plus i18n, typecheck and lint.
- `plan.py validate` passes all 11 work orders; `plan.py next --json` reports no blockers; the full `plan.py handoff --phase implement --base 094fe7eb06a286b64d2766059f86cd2fa2dbb707 --check-format --json` gate returns `complete`. Publication and independent Review remain later phases.

### Resume checkpoint — 2026-12-22 (PR #6088 review corrections)

- Corrected the six review findings on the current branch without reconciling `main` or advancing Review. Fresh logs and captures live under `/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/` and are hashed in each updated scenario attempt; the full pre-compaction Results histories are archived there as `archived-results-task-05-editor.json` and `archived-results-task-11-journey.json` because the Results section size limit required compacting superseded attempt details.
- Focused verification passed for all orders: managed Codex ACP 2.14.1 and OpenCode ACP 2.6.6 completion/owner journeys, PostgreSQL race selectors, review/guard and recovery regressions, SQL guard, store conformance, 19 web test files (152 tests) plus i18n/typecheck/lint, and full Chromium (41 tests) and mobile-chrome (20 tests) workflow E2E suites. Fresh desktop/phone captures cover all 72 journey surfaces.
- Fresh implement handoff identity: `4cfc4071e87ede1944746196b675d50f4968f2965590297d2a0bdafd1e25124b`; the reviewer reply and independent Review remain pending.

### Resume checkpoint — 2026-12-23 (PR #6088 review corrections, round 2)

- Corrected all six review findings again on the current branch without rebasing or reconciling `main`: Codex ACP 2.14.1 now resumes on a fresh isolated transport after stopping the idle process and proves a real second model tool call; durable review input generations fence provider/local A-B-A writes on SQLite and PostgreSQL while keeping evidence-only updates valid; acknowledged background autosave advances the persisted baseline while retaining dirty UI until Save and making revert, discard and reload/execution flows reliable on desktop and phone; checking/ready completion intents carry a bounded lease with CAS recovery and late-result rejection; authenticated verification waits are trusted discoverable sources with unsupported fallback and public tool coverage; and the phone header keeps long titles readable with the start badge, actions and completion phrase contained.
- Fresh logs and captures live under `/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/`; pre-compaction Results histories are archived there as `archived-results-task-05-editor-r2.json` and `archived-results-task-11-journey-r2.json`. Current digests: 01 `83047c81e22f3bc79056204475d8617b342ea8b71289bf8374359559af33dbe1`, 02 `9801906e3b8255eb66e0fda3ed5b16c6f9d9a2366139ac90f6b46924cd516f38`, 03 `106d7400a18e7321dcd23a61ac0b4ccfcef6b91b1fa7950f3f3298d7136cf0f9`, 04 `1b18b285651bba836bda0a479bf44cf8e3ff4eeba0ee8c332ccb7b2f96bacb28`, 05 `af40de4e901309c85b0f81b21e1558401ce631a0b4d46b2ba52097829ea880f4`, 06 `781ef5b1e4860d136af2428a68ffa301731e6d935835719c22b3aa2e29408cc4`, 07 `1c829bdcbc55d39c2ef9b4ee77a81da474cfadab28e9afd485972b5a52dfb6d4`, 08 `53c6f85d4b409e16f3b9b36c869ed94da9a2dc905faf9153e0f668a89feb6bd3`, 09 `3db95887be622dfea7a67b5a4cf08f266270c6a851a017e77729e4e2d77dd339`, 10 `a93f8c25b018b38763887144c6e7ba44b78b7c7fbfff737af2e4d8a5a8888f07`, 11 `c5f3e8f325ebeeba2be63bbc84d822507f6fba5b55465654e00a92f0d02a04ad`.
- Focused verification passed for all orders: managed Codex ACP 2.14.1 and OpenCode ACP 2.6.6 owner journeys, fresh-transport lifecycle resume, PostgreSQL race selectors, review input generation A-B-A on SQLite/PostgreSQL, completion lease recovery and late-result rejection, verification wait discovery/registration/wake/burst/restart, public process start/reconnect/exit and review reply/verdict tools, SQL guard, full race store conformance, 23 web test files (180 tests) plus i18n/typecheck/lint, and full Chromium (42 tests) and mobile-chrome (22 tests) workflow E2E suites with fresh desktop/phone captures inspected for all declared surfaces. Lint-feedback cyclop helper refactors were rerun through the affected Go selectors, SQL guard, store conformance and Go lint with 0 issues; unchanged frontend E2E logs and captures remain valid.
- Fresh implement handoff identity: `b9080cc545dc77c247a86c7deb9453f0a2dc6cab6ee9bedb32f192863e80987b`; the reviewer reply and independent Review remain pending.

### Resume checkpoint — 2026-12-23 (PR #6088 review corrections, round 3)

- Corrected all three review regressions on the current branch without rebasing or reconciling `main`: background autosave now invalidates the acknowledged baseline whenever an intervening write is in flight, keeps navigation guarded and re-evaluates both true→false and false→true reversions until the final draft is persisted; scheduled process and verification recovery uses fallback observations without consuming the five-minute event-refresh slot, preserves short-deadline terminal changes during the window and wakes once with the actual result including in-flight collisions; and wait listing now has independent expiry, kind filtering before `LIMIT`, bounded fair pages, task-scoped event lookup, event evaluations that advance `next_attempt_at`, and a >128 mixed-wait no-duplicate-wake regression.
- Fresh logs, captures and archived pre-compaction Results histories live under `/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/`; the full Chromium (42 tests) and mobile-chrome (22 tests) workflow E2E suites passed with fresh captures for all 76 desktop/phone surfaces, and the focused 24-file web suite passed 182 tests plus i18n/typecheck/lint. Backend race selectors, PostgreSQL coverage, SQL guard, full race store conformance and changed-Go lint all passed; builds are logged there as `build-backend.log` and `build-web.log`. Current digests: 01 `2e2f70d0063bccae7b06b802ec76cf32df8fcb820b77431fe3860c17cba28757`, 02 `de238ea644443af09e465f9eebcddf967cc9a82b146199ce174f30b79dbc31f7`, 03 `106d7400a18e7321dcd23a61ac0b4ccfcef6b91b1fa7950f3f3298d7136cf0f9`, 04 `d6f42803555320f9d2c7a3bcb51dfd6fe44e09fc3599af69a11361486f380d26`, 05 `24ca9d3a94c957fba4bc42bab2990008d9f41d837c6cb367103449ce73feb1f7`, 06 `d6ad2fa81e6817e5b321e1b5c733353472114b1e3173865c05a3d1fb1b1c97f5`, 07 `3591dae21a3de0d826a17705f560b58e64e519f87c04bef53ff565dc72703966`, 08 `c2a9f54df87c55e700366d1f137ee3f22f4f3a18461a05f8c51a0e574366a4f0`, 09 `7677d31163f07116c167224c52dc8c495a58d25416c1e452831e79ee09835089`, 10 `76e66026e3dfb16ea8e10f1baa4e8f8ab8eb87e809df932c278470f90cc807a8`, 11 `0b06d0861ed85a5a0fb6f88bb3caad3422ba7fdcf5743d99f87156c31f231ddd`.
- Fresh implement handoff identity: 29af601832531fb086cd9701fbb2461e69e55bd8f9bb2b1408691a75870c4170; the reviewer reply and independent Review remain pending.

### Resume checkpoint — 2026-12-23 (PR #6088 review corrections, round 4)

- Corrected the two follow-up regressions on the current branch without rebasing or reconciling `main`: the workflow contributor now treats outstanding background writes as dirty and withholds `autoSaved` while a write can overwrite the visible draft, keeping beforeunload and SPA navigation protection active through the first PUT in both directions and through the corrective write until acknowledged; and restart reconciliation now records a bounded `restart_evaluations` counter via a mirrored schema migration so startup reads reserve the event-refresh slot, while an event hint that collides with an evaluation lease records a pending recheck that re-reads authority and wakes once with the actual terminal result. The existing periodic recovery, >128 mixed-wait fairness and post-acknowledgement reversion results remain passing.
- Fresh logs, captures and archived pre-compaction Results histories live under `/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/`; the full Chromium (42 tests) and mobile-chrome (22 tests) workflow E2E suites passed with fresh captures for all 76 desktop/phone surfaces, and the focused 24-file web suite passed 184 tests plus i18n/typecheck/lint. Backend race selectors, PostgreSQL coverage, SQL guard, full race store conformance (including the upgrade column), changed-Go lint and build logs are recorded there. Current digests: 01 `c0cc2c5f277d6b9e7a90942094de2d8970898c9e2745db87681d1e3891133109`, 02 `927e792e6f06c5f925e69e55f4a8c0eb2f7f996799f050468dfe4d652f196c90`, 03 `106d7400a18e7321dcd23a61ac0b4ccfcef6b91b1fa7950f3f3298d7136cf0f9`, 04 `7a2b06945e631e5d08a23618084a924b080288c879172c3a5441ec3117f70586`, 05 `b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58`, 06 `5c618e9e9235f8e3ab39faef75e02550f697addf5dc86671ed65273ed44d39d9`, 07 `a724686902be512d1fde0fa5d516bef341096b3466a7b83a48c8f8017264cb07`, 08 `27317ef81d42b497e817dc724c3765d054b08937679356119be6af2adf91da36`, 09 `8547e3f4e27ea5fb5a48853cd8f7e01a9639b57a99dbd0d986621bc83de4a78b`, 10 `9580ed854c0abf2e305c35933ff4e331de7d6cfcd5089a15069d3101a977f539`, 11 `f38fa8859fb57e50f47811d2a14df155abbec3d7aa12ce6ccee2c612f6d5e3ce`.
- Fresh implement handoff identity: 33d1e4ee3924fc6b8872ab3ccd541a88f6cb94dfefd917e164ae969f3bc6e7cd; the reviewer reply and independent Review remain pending.

### Resume checkpoint — 2026-12-23 (PR #6088 review corrections, round 5)

- Corrected the two round-5 review findings on the current branch without rebasing or reconciling `main`: a final evaluation is reserved for terminal event refreshes while nonterminal running hints, nonterminal event reads and unchanged verification events release the event slot; stale-instance and replayed process hints are filtered or re-read against the exact authoritative process instance without duplicate wakes; repeated startup/restart claims and process probes coalesce through persisted `last_probe_at` while keeping one bounded fresh terminal read after registration is charged; and pending terminal hints survive registration lease release and competing lease-release races for both process and verification. CI evaluation bounds (`1 + 2 * intervals`, capped at 578) remain unchanged.
- Fresh logs and the pre-compaction archived Results history live under `/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/`. Backend race selectors, PostgreSQL coverage, SQL guard, full race store conformance (including the `last_probe_at` upgrade column), changed-Go lint and backend build are recorded there. Unchanged UI evidence from round 4 was reused because no web source changed in round 5: Chromium (42) and mobile-chrome (22) workflow E2E suites, the focused 24-file web suite (184 tests including first-PUT navigation), and all 76 declared desktop/phone captures remain valid and reviewed. Current digests: 01 `158ac674663196e79d42df4325e6a0f8c80a0d35b2f072d85f287bb4c0057d5b`, 02 `c98e30d5c5ad89d475cda813a6361fe6ca772773571829f6d1e53ebd11de58f7`, 03 `106d7400a18e7321dcd23a61ac0b4ccfcef6b91b1fa7950f3f3298d7136cf0f9`, 04 `2ab1e65d6d54795e27eb4401cf3b7ac832e18bce343c4bb9739a95625ef61571`, 05 `b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58`, 06 `7c6e313cf8b6dbb6b65c270b35859c21a8d446183d484a850b87bba1032f0c7f`, 07 `6c259ee79adec6055a45b76a6cfb29f85f9bd0e7a5aa9276837d911ac2b3f23d`, 08 `eab081fb83687c3e8c0b05f32edb82a6eed6fdb22cbdf6866c622d9b543005dd`, 09 `7a2439ff13d0ef700b4c668c4a3404684d2914df97ec3ad1637c77837697549b`, 10 `34d3ce931d547ae48369ca2835371fc820e8d626c01b36fb1b2f57c0d615ad41`, 11 `c8ac81e223a8fd121b44341995037af5e89c91093e7157342bfcd64d3413ce15`.
- Fresh implement handoff: `python3 scripts/plan.py handoff docs/plans/workflow-completion --phase implement --base 094fe7eb06a286b64d2766059f86cd2fa2dbb707 --check-format --json` returned `action=complete`, base `094fe7eb06a286b64d2766059f86cd2fa2dbb707`, identity `d4ff4c39dd930e2701d02ea5c43e2a37895206f6976eda4e80cf1ef6392a3a58`; `plan.py validate` passes. The reviewer reply and independent Review remain pending.

### Resume checkpoint — 2026-12-23 (PR #6088 review corrections, round 6)

- Corrected the round-6 terminal read-budget finding on the current branch without rebasing or reconciling `main`: verification and process event hints now authoritatively precheck the source before claiming terminal evaluation capacity and coalesce stale/duplicate observations against the durable source revision/identity pinned on the wait. Unchanged verification replays (including registration-charged continuous/restarted bursts) and process running plus replayed stale terminal hints consume no evaluations and produce no wake; genuine verified/exit changes still spend the terminal read and dispatch once with the actual result. Versioned completion-gate events carry durable criterion cursors so duplicate bursts coalesce before source reads while changed cursors still revalidate. Pending MCP retries now check budget exhaustion before acquired and settle `observation_budget_exhausted` consistently instead of hiding exhaustion behind `!acquired`.
- Fresh backend logs and the pre-compaction archived Results history live under `/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/`. Affected backend race selectors with PostgreSQL, SQL guard, full race store conformance, changed-Go lint and backend build pass. Unchanged UI evidence from round 4/R5 was reused because no web source changed: Chromium (42) and mobile-chrome (22) workflow E2E suites, the focused 24-file web suite (184 tests including first-PUT navigation), and all 76 declared desktop/phone captures remain identical and reviewed. Current digests: 01 `158ac674663196e79d42df4325e6a0f8c80a0d35b2f072d85f287bb4c0057d5b`, 02 `c98e30d5c5ad89d475cda813a6361fe6ca772773571829f6d1e53ebd11de58f7`, 03 `106d7400a18e7321dcd23a61ac0b4ccfcef6b91b1fa7950f3f3298d7136cf0f9`, 04 `2ab1e65d6d54795e27eb4401cf3b7ac832e18bce343c4bb9739a95625ef61571`, 05 `b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58`, 06 `30705fb54dc4111b1b68d428e6a410be55c21c0f0e53b0d7f8caafb126334591`, 07 `021af5f9c71e10457066d8690f2129025f8f64b6dd86108b3ecaa4f048af791f`, 08 `0b0a4771ae1a259884c9cb8a263df33abffb7f02667d141a0d13537a36db4d83`, 09 `e87e654ade0f3f23379440aced5dfacb03c718c51da17e3314f86a908ebce7b7`, 10 `1faa25c047c4314f798aed6c891b09ca1ed2faca7fecddc870d568ab19f5cea2`, 11 `85712feb7a64673dedad4c26ea63de5e3da16aaa4ee0de0cc486eb1ab6ba8541`.
- Fresh implement handoff: `python3 scripts/plan.py handoff docs/plans/workflow-completion --phase implement --base 094fe7eb06a286b64d2766059f86cd2fa2dbb707 --check-format --json` returned `action=complete`, base `094fe7eb06a286b64d2766059f86cd2fa2dbb707`, identity `6851017d72b318254eff2a006465e5c0aaf339213a9b8110b566ed967261c332`; `plan.py validate` passes. The reviewer reply and independent Review remain pending.

### Resume checkpoint — 2026-12-23 (PR #6088 review corrections, round 7)

- Corrected the round-7 bounded-precheck finding on the current branch without rebasing or reconciling `main`: added durable `hint_key`, `hint_attempts` and `hint_at` wait fields plus `ClaimWorkflowWaitHintObservation`, so verification and process hint prechecks acquire a durable observation lease, coalesce replayed/duplicate/stable-identity hints before I/O, cap actual prechecks per hint/interval/budget, and turn transient failures or coalesced hints into a pending authoritative refresh via `next_attempt_at` without a fall-through second read. Continuous healthy/transient 32-replay process bursts perform one actual observer `Get` and keep persisted evaluations at registration only; concurrent bursts share one observation lease; durable replay coalesces across service restart; genuine stable-ID changes and real terminal events deliver actual results once with bounded observer calls; unversioned fresh-object fallback is bounded by budget and recovery delivers the real terminal result once. Unversioned verification bursts are bounded by actual gate-call counters and recover to verified once; versioned criterion-cursor duplicates still coalesce before reads.
- Fresh backend logs and the pre-compaction archived Results history live under `/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/`. Affected backend race selectors with PostgreSQL (01, 02, 04, 06, 07, 08, 09, 10, 11), SQL guard, full race store conformance including the durable hint upgrade columns, changed-Go lint and backend build pass. Unchanged UI evidence from round 4/R6 was reused because no web source changed: Chromium (42) and mobile-chrome (22) workflow E2E suites, the focused 24-file web suite (184 tests including first-PUT navigation), and all 76 declared desktop/phone captures remain identical and reviewed. Current digests: 01 `c57e397f9ce31cf1a96101309e6fafbaf7844b61e01a26cb435c222ba08b8474`, 02 `df96f43fe777d35bbd939605d972b819e115a36f60df7f26b66a0d0b624826d2`, 03 `106d7400a18e7321dcd23a61ac0b4ccfcef6b91b1fa7950f3f3298d7136cf0f9`, 04 `229f77682ef56ad5e7c35e14e4440af4cf1097840520fa069fa08adaca547c5d`, 05 `b4d41f8fda0e3ce1026ff8e5fe62f2111458cbe3f19bcd327907f67b10a7de58`, 06 `0ad3952f80cfdcfa7ee7d60b62ac191859d78df988dbb5d6cf2ffccb587fa5e0`, 07 `559b94d541ef3713c012f4c40773ccb5a0f926a56c0eeeb3a3e6cf82b62c0200`, 08 `2e77d59ccf54233b76e5bfafef7f8406f238ce47492f29755fbc9bc80b80ac07`, 09 `35ced58a96b5b22165df6b6872a380fcf07ff45757938a04abfafc3b4a0e112a`, 10 `147a80eb84edc7bb7e9b158a371e223ddebe9b231208f45a0b25144c8cc0a658`, 11 `4f5f9db426058ddaad13ab9ce11bd2273ef9fa6ac193e68929cf0ec086e54b3f`.
- Fresh implement handoff: `python3 scripts/plan.py handoff docs/plans/workflow-completion --phase implement --base 094fe7eb06a286b64d2766059f86cd2fa2dbb707 --check-format --json` returned `action=complete`, base `094fe7eb06a286b64d2766059f86cd2fa2dbb707`, identity `b76349753dc50c2386d7ae5fd5b62eb1ed9d1218e770fe34d667d47863c91ae7`; `plan.py validate` passes. The reviewer reply and independent Review remain pending.


### Resume checkpoint — 2026-12-23 (PR #6088 merge and review fixup, round 8)

- Reconciled live `origin/main` through `b886ff5c18aede844692d173d028bb2bff3595dc` and then `3c582b481a72c84502e2ed7492572f2dbe52df18` with merge commits `622f625a8d7f` and `005a473f0636`, preserving both sides of the seven conflicting backend files and the final main-branch task_operations update: built-in MCP server entries now retain both provider headers and workflow invocation tokens, GitHub models retain both review evidence fields and author IDs, MCP HTTP context preserves attachment/generation context plus workflow invocation binding, executor startup keeps Office wake binding alongside initial-delivery/prompt/workflow-invocation error propagation, recovery startup keeps workflow wait/completion and native usage retries, and schema initialization keeps both workflow-wait and built-in MCP application tables.
- Retained the pending terminal refresh and stable hint identity corrections committed as `872e945cebe4` and the review-finding corrections committed as `e62570d7d924`: durable `pending_terminal_refresh` promotes charged startup/registration+probe/replay/no-new-hint waits to the reserved terminal read while ordinary fallback preserves capacity; legacy hint identities use stable/synthetic IDs with bounded durable fallback instead of persisted process addresses; expired process and verification waits report deadline expiry without implying a process exit or submitted evidence; GitHub branch-protection and ruleset required checks normalize the negative unrestricted `app_id` sentinel to zero so both ordinary check runs and status contexts match; review renewal publishes queue status and runs admission readiness so an idle reviewer receives the revised-candidate prompt; completion, wait and review tables have transfer ownership classifications and workspace rebinding with preservation counts so evaluated tasks transfer; full synced definitions treat omitted `completion_conditions` as explicit removal without repeated drift; opening Custom conditions no longer writes the default PR policy before a field edit; and the already-fixed autosave revert/discard baseline reconciliation was revalidated by its existing regression.
- Fresh logs and refreshed captures live under `/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/`; the pre-compaction Results histories are archived there as `archived-results-task-01-owner-r8-merge.json`, `archived-results-task-05-editor-r8.json`, and `archived-results-task-11-journey-r8-merge.json`. Affected backend race selectors with PostgreSQL (01, 02, 03, 04, 06, 07, 08, 09, 10, 11), transfer/sync regressions, agentctl API merge selectors, SQL guard, full race store conformance, backend build and changed-Go lint pass. Because the merge and fixup changed web source, the focused 24-file web suite (184 tests plus i18n/typecheck/lint), fresh Chromium (42) and mobile-chrome (22) workflow E2E suites, and all 76 refreshed desktop/phone captures pass. Current digests: 01 `a7103395f255361e6edf5b509f21f782dbdbd0b48f655dec95fa30e0bb68bbf0`, 02 `56463a40cf42c5ed963d9cdb46abe45f8d74c565d09679c82e9743c058aa69ea`, 03 `06acf932459ed82258b735e2851c22fc42415d3bfad34aac5ec17d2f5d2a3280`, 04 `9abbea5fa62ef04ce7f2879f3ef0867fd47316d2ecf03b72482c18610ee23ca6`, 05 `c71a36635af643cbe976c52291ba72ac7000f38af0e03867340d7cdf6bade8b8`, 06 `521176209d615a9c373921a10eb464e3297b7713fa0d238a4aaf0a7b2618e6fe`, 07 `8e908d14b12cf0595875f98e7c19c274bf49788a416005f7ea8378ede33eda76`, 08 `baa80860324f8232cf3d9f2f1e32376c450f149ab7973344f3ecc5c34a7a61a2`, 09 `17be7270f53b32223f2184e32b603b4ee3bb373b229a615f2db28e1c6cac16dd`, 10 `112be256555a2c7b766f2075c32cc82d6494f46e95e878fe77214b23e1f7e8f0`, 11 `ecebf309f0634f63f4f2074f2d31c69c3f32c0d121686fcc91ef8a0954e02a51`.
- Fresh implement handoff: `python3 scripts/plan.py handoff docs/plans/workflow-completion --phase implement --base 3c582b481a72c84502e2ed7492572f2dbe52df18 --check-format --json` returned `action=complete`, base `3c582b481a72c84502e2ed7492572f2dbe52df18`, identity `8d190823c50840724a631f40fca1ffdf74d1427b58cacbc255ca9fb5e34255a8`; `plan.py validate` passes. The reviewer replies/thread resolutions and independent Review remain pending.

### Resume checkpoint — 2026-12-23 (PR #6088 interleaved duplicate-tick fix)

- Corrected the interleaved two-minute replay failure on the current head without changing base or thread state: duplicate same-key hints for an already checked unchanged wait now coalesce without calling `markWorkflowWaitHintPendingTx`, so they do not set `pending_terminal_refresh` or make an ordinary scheduler tick spend the reserved final evaluation. Failed/transient and in-flight observations still mark a pending retry, and bounded fallback exhaustion still requests recovery. After an ordinary tick before authority changes, a distinct fresh process event or verification cursor now delivers the actual exit/verified result with bounded actual reads in continuous and restarted cases for both sources. Prechecked concrete results also settle directly if the event claim would otherwise report budget exhaustion, and the shared settlement helper preserves the prior transient restart retry, no-new-hint recovery, charged recovery, and duplicate wake bounds.
- Fresh backend logs and refreshed Results live under `/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/`; pre-compaction Results histories are archived there as `archived-results-task-11-journey-r8-interleave.json`. Affected backend race selectors with PostgreSQL (orders 01, 02, 04, 06, 07, 08, 09, 10 and 11), SQL guard, full race store conformance, backend build and changed-file lint pass. UI source is unchanged in this correction, so fresh Chromium (42), mobile-chrome (22) and all 76 refreshed capture evidence remain valid and are reused. Current digests: 01 `d741aab3f8cd2751d8852d486c3499f493f666858f58f06180d4effb7d096cc7`, 02 `5b769d5d28c4fa2ad4da8acefb63431397e4f1c09d4a738b29e68b9c16e40053`, 03 `06acf932459ed82258b735e2851c22fc42415d3bfad34aac5ec17d2f5d2a3280`, 04 `42ac4fdcf1a404c40308e385ba526a0a8699e2e8b0ecfbb032e08ce1150992e0`, 05 `c71a36635af643cbe976c52291ba72ac7000f38af0e03867340d7cdf6bade8b8`, 06 `90f7dca3f1e0791354336d1a46c728687c646bcfd867e0d0f3fcf4dc60df6e30`, 07 `ee88ef9763a9eb0089d077f755113086b2d723cb972a8a603c080a9bc3497605`, 08 `e3aec1cc96a6758097cf19860e1ceb28d2d99c275c1f96c15070b9fae3727ce4`, 09 `5fe928022dab152d58776c001ae9eee78b49f2a530ba9747c4b452b2b5123ef0`, 10 `ddae60df91fb63e850146dacb4e0844fb6adb29c4820be6ee71694ca3416910e`, 11 `a472941547d552b28186311cd2447d81d7970d718dc41ca0d88714df9770a111`.
- Fresh implement handoff: `python3 scripts/plan.py handoff docs/plans/workflow-completion --phase implement --base 3c582b481a72c84502e2ed7492572f2dbe52df18 --check-format --json` returned `action=complete`, base `3c582b481a72c84502e2ed7492572f2dbe52df18`, identity `3cda9cd217774741d46b523ea93cb67830827c7478db730abde2558efa78a6b0`; `plan.py validate` passes. Reviewer reply and independent Review remain pending.

### Resume checkpoint — 2026-12-23 (R9)

- Refreshed current implementation receipts for Task 01 owner-1/owner-2, provider-1/2/3, commit-1/2, wait, process, interrupt, revision, deduplication and the integrated journey. Task 01 is done by current owner, receipt, handler and re-entry evidence.
- R9 backend race selectors passed with isolated PostgreSQL; managed owner clients and fresh-transport resume passed; SQL guard and full race store conformance passed; focused settings contract Vitest passed (9 tests); desktop Chromium E2E passed (42) and mobile E2E passed (22); changed-Go lint reported 0 issues. Logs are in `/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/`.
- The 72 visually reviewed R8 captures remain present and hash-valid. No UI component or layout source changed in R9; the desktop and mobile E2E interactions were rerun. The earlier PostgreSQL credential mismatch was corrected using the local isolated container configuration and the full receipt/handler gate passed.
- Candidate is HEAD `6aa008cf68f6` plus the current dirty worktree. Hosted CI has not been started; keep CI pending for the next gate. Publication and PR creation were not performed. The implement handoff passed against current main merge base `a34b856bc55b204a008644da85d359c4195caf2f` with identity `53c70f11621fad9b4eab45c0686666b09e1dc351c21ef2092a9395b61972a132`; the older `3c582b4` base was rejected because it included unrelated changes merged since that checkpoint.

### Rebase verification

The candidate now includes main through `4efb6ccd6a16`. The R9 implementation handoff above records the candidate before this rebase. Unchecked work orders retain their earlier receipts and await verification on the new inputs or a verified dependency. The focused remediation covers retained-session prompt delivery, stale completion endpoints and the natural-language editor's cycle and profile controls. Independent approval and hosted CI are still pending.

Code revision `135bcdae76e7ada616600f7cc9a94ff63d3a1b41` fixes PTY turn admission and false dirty state on workflow hydration. The editor and journey work orders also carry fresh implementation receipts for the 72 reviewed desktop and phone states on `028f86dd8ff9`. Historical full UI result records are available in Git revision `66c67180c024` and the run directory. Independent Review remains open. Current evidence is in `/root/.cache/kdev-control/runs/pr6088-rebase`, including the PostgreSQL race selectors, managed clients, 185 frontend tests, real desktop/phone editor captures, direct PTY cascades and ACP restart. Hosted checks follow the PR head.

### Resume checkpoint — 2026-12-24 (PR #6088 rebase)

Rebased onto main `1b4e00dfac3a`. The lifecycle test fixture retains both catalog event delivery from main and workflow invocation support from the PR. The editor gallery links to the same 22 approved images at an immutable revision to comply with the new plan artifact check.

Current verification evidence lives in `/root/.cache/kdev-control/runs/pr6088-fixup3/`. Use the latest work-order receipts for this base. Hosted checks follow the rebased PR head, and independent review remains open.

## Verification results

On 2026-12-20 the catalog validated 513 decisions and 2,392 specifications, including all three new paths. All 36 linter tests and full spec lint passed. Package validate and next reported no errors or diagnostics. Plan handoff returned ready with 01, 02 and 03 eligible. The local pr-docs.cjs validateCoverage check classified the documentation diff as exempt and covered all 11 orders with a representative backend path added in memory. No product tests or rendered checks have run. Implementation and independent review remain pending.

## Decisions

2026-12-20 — User requested planning only with six outcomes and independent review. Keep all original scenarios. Record later authorized changes with source, affected IDs, previous and new expectations, rationale and reruns.

2026-12-20 — Analysis review clarified source correlation, policy transfer, cache freshness, API boundaries and supported executors. The original criteria remain in force. The revised 01–11 scenario inputs and focused checks supersede the first planning draft. No implementation evidence exists to reuse.

2026-12-20 — Parent review requested concrete adapter, provider registration, trigger, reference and liveness evidence. Keep all six #6024 rows. Recheck the amended scenarios in 01–11. The extended draft separates wait and review continuity from entry admission to keep both designs within repository size limits.

2026-12-20 — The user selected the natural-language proposal to reduce visible options. Replace the separate completion row with structured phrase controls across the selected step. Keep task recovery unchanged. Updated 005.1 and added 005.3–005.5. Run all revised 05 and 11 scenarios with fresh evidence. The 22 [reference images](editor-guide.md#reference-gallery) are design inputs only.

## Risks and open questions

- Proposed conservative policy requires positive success even for skipped or neutral required jobs. Confirm whether teams want provider-equivalent exceptions later. Unknown registration or inaccessible rules block. Verify actual scoped GitHub capability early in 03 using representative sanitized responses.
- Confirm transport correlation coverage and observable job handles in 01 and 07. Until proven, ambiguous calls and lost observations require recovery. External changes after the last provider read cannot be atomically excluded.
- Proposed single-link selection and separate automatic and explicit wait budgets are review choices. Multiple deliverables would need a separate all-links contract. Keep manual retry and human moves available. No assumption of authority to change provider state.

### Resume checkpoint — 2026-12-24 (starter workflows)

The approved editor follow-up consolidates transition editing in the sentence list. Orders 02 and 05 cover starter refresh and the saved graph. Existing workflows keep their configuration. The [starter guide](../../public/workflow-tips.md#built-in-kanban-templates) documents the manual approval points and automatic moves.
