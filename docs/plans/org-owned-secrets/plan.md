---
created: 2026-12-08
status: in_progress
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-001
  - REQ-WORKSPACES-ORG-SECRETS-002
  - REQ-WORKSPACES-ORG-SECRETS-003
  - REQ-WORKSPACES-ORG-SECRETS-004
  - REQ-WORKSPACES-ORG-SECRETS-005
  - REQ-WORKSPACES-ORG-SECRETS-006
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
legacy_specs: []
---

# Implementation plan: Org-owned secrets

## Outcome and baseline

Deliver step 2 of [#5728](https://github.com/kdlbs/kandev/issues/5728): centrally managed, tenant-aware org secrets usable through native profile/provider, MCP, and repository references. Direct defaults let eligible colleagues run repository-free tasks and automations. Workspace-provided slots remain step 3.

Baseline: fresh `origin/main`, `25b9bc1ad6f7a6bc0e97cebf90ee5926d3714b1c` (merged #5773). Requirements and design retain draft status for upstream review; local implementation and regression tests are complete. The requesting contributor accepted the policy clarifications; they are not additional maintainer statements. [Requirements](../../specs/workspaces/requirements/org-owned-secrets.md), [design](../../specs/workspaces/system-design/org-owned-secrets.md), [ADR](../../decisions/2026-12-08-org-owned-secret-authority.md).

### Design-phase progress

- [x] Reuse investigation, refresh upstream main, and settle remaining product decisions.
- [x] Define requirements and ownership boundary.
- [x] Define design, lifecycle invariants, and simpler alternatives.
- [x] Create work orders, PR-description draft, and step-1 lessons.
- [x] Complete tasks 01–05 under the December 8 explicit Ship request; retain full-suite failures and the intermittent plugin-form gap in the verification record.

## Scope and settled behavior

The requirement document owns the actor/policy matrix. `admins_only` is the creation default; `org` includes members/admins and excludes guests; `selected_workspaces` admits current owners/collaborators, including explicit guest collaborators. Normal task permissions still apply. Org administration grants no workspace reach. The existing org-configuration scope manages values/policy; workspace `secret.manage` binds eligible references.

Workspace-less direct defaults can use identity-evaluable org/admin policy; selected-workspace policy requires an authorized workspace without admin fallback. Taskless executions remain supported. Current org policy governs future delivery and prompt/exec admission; deleted org secrets deny all such admissions while independent read/stop rights remain. Historical exposure survives selection removal and restart. Personal override source-ID fencing remains intact; explicit repair remains supported for existing env override surfaces.

Exclude profile slots, per-workspace keys on one profile, OU policy, per-MCP grants, new transports, broader tenant isolation/DEK/profile scoping, new scheduled work, deployment, and live settings changes. Do not implement #5184's separate grant proposal. The original personal and Shared-secret contracts remain unchanged.

## Implementation shape and complexity check

`secrets.Service` remains the authority for metadata eligibility, org resolution, use recording, and later admission. `auth`/`authz` provide live identity, tenant, scopes, and workspace reach. Org initialization owns default-tenant assignment. Existing controllers/catalog/task services own native references. Lifecycle carries actual run context before resolving values. Automation keeps creator/choice/protected-run ownership; frontend settings/hooks present those contracts.

Extend existing storage with org ownership, tenant/access columns, a selected-workspace relation, and an ownership discriminator on the existing use ledger. Preserve personal SQL filters. Creation initializes new fields; read/replay preserve existing fields. Tenant migration must occur before org-secret serving; enabling then disabling Organizations must not erase a tenant assignment or turn an empty ID into a wildcard.

A change only to Global-secret visibility is smaller but cannot enforce consuming-workspace policy, tenant separation, conservative exposure tracking, or later admission. Copying each central credential into workspaces loses central rotation. A new assignment entity, secret broker service, ledger, or generalized credential framework duplicates existing owners. Extend the narrow runtime request and metadata checks; defer extraction beyond established common policy until representative consumers demonstrate a need. Use current encryption, transaction helpers, settings primitives, and fixtures; add no dependency, worker, or feature flag.

### Required ordering and boundary claims

1. Restore the admitted live actor/tenant, effective current or retained selections, and executor policy before credential resolution. Missing actor is not equivalent to a taskless supported run.
2. Apply existing effective-selection/transport/conflict rules before exposing any selected value. Configuration reference saves validate org metadata without decryption. Readability preflight preserves existing internal decryptability checks while returning no executable value or exposure row.
3. Resolve org values under current authority and persist task exposure before returning values. Keep records if later preparation fails; they prove conservative exposure, not provider acceptance.
4. Check subsequent prompt/exec access against delivered history and current org policy, including after source removal, replay, owner changes, and role removal/restoration. Keep Shared-specific exceptions isolated by ownership.
5. Fail before runtime/provider effects on credential rejection; settle known-unsent durable prompts and report initial failure through the established callback. Last accepted configuration advances only on provider acceptance.
6. Check admission authority at each supported operation boundary. Already admitted calls/processes may retain credentials; do not promise instantaneous interruption, cancellation of an in-flight provider call, or automatic retry after access restoration.

### Consumer compatibility matrix

| Consumer/context | Intended behavior and existing verification entry | Limit/fallback |
| --- | --- | --- |
| Agent/executor env; provider API key | Current actor + consuming workspace through lifecycle/remote-auth/proxy seams; actual create-request assertions | Existing auth-mode, compute, forwarding, and provider URL rules remain |
| Remote HTTP MCP header | Existing effective resolution and mock/loopback receiver with recorded org use | Filter denied transport before reveal; real provider acceptance needs separate evidence |
| Supported local/managed stdio MCP env | Existing materializer plus runtime launch tests | Preserve executable/package prerequisites; no new SSH forwarding |
| Repository env | Existing attached-repository definitions and task ledger | No repository means no repository delivery; profile/MCP still work |
| Warm resume/reset/reconfiguration | Current operation actor with retained selections; existing lifecycle suites | Preserve native deferred application; never promise unsupported reload |
| Cold recovery | Reconstructed identity/tenant + retained binding metadata before create/dispatch | Missing current authority blocks, internal compute recovery secrets stay separate |
| Automation new/reused task | Saved creator and actual target inputs; existing validator/orchestrator persistence harness | New task uses template; continuation ignores unused template refs; old choices remain source-fenced |
| Discovery/utility/standalone/taskless | Real actor/tenant; org/admin allowed by policy | Selected-workspace ref without context fails/skips clearly; no fabricated task/session |
| Organizations enabled/disabled | Exact tenant and default-org migration/replay tests | No new claim of full multi-tenant runtime isolation; shared profiles can reference unusable foreign defaults |
| Authentication off | Existing personal flows unchanged | No creation/use of new org ownership via synthetic bypass |

## Reachable histories and decisive evidence

These scenarios defined the regression targets; the work-order Results record executed checks and their limits. Use production producers and writers rather than manually populating the use ledger or saved-choice rows whose behavior is under test. The regression must fail against a missing/incorrect integration, then pass with the implementation.

| History | Expected observation; plausible wrong result | Evidence boundary / owner |
| --- | --- | --- |
| Create org secret with default policy; save selected allowlist/value; restart and reinitialize | New fields initialized; assigned fields survive. Wrong: default reset, partially committed value, duplicated ACL, empty-tenant wildcard | Native CRUD -> real schema/store -> replay readback in SQLite and PostgreSQL; task 01 |
| Create org secret with Organizations off; enable then replay/disable | Exactly unassigned org rows attach to default org once; previous assigned tenants/personal/Shared rows preserved. Wrong: all rows migrate or toggle grants foreign access | Existing default-org producer -> new assignment transaction -> real tenant lookup; task 01 |
| Admin can reach A but not private B; manager binds A; admin edits visible list; caller guesses B | No private metadata; hidden entries retained; no unauthorized bind/mutation. Wrong: admin implicit reach, list overwrite drops hidden eligibility | Real workspace decisions -> HTTP/WS CRUD/catalog/repo/profile write -> persisted readback; tasks 01/02 |
| Collaborator launches org-backed profile + MCP without repositories; same secret used in second workspace | Correct actor/workspace in delivered value/request and durable ledger. Wrong: configuring admin impersonation, global-only lookup failure, empty owning workspace recorded | Save through owners -> effective launch metadata -> real ledger -> executor create/loopback receiver; task 03 |
| Deliver, revoke eligibility, remove selection, restart services, then prompt/open terminal; restore and explicitly retry | Denied before dispatch; history persists; retry works after restoration and normal prerequisites. Wrong: current selections erase exposure or stale identity permits use | Real delivery -> persisted policy/membership mutation -> fresh services -> normal authorizers and dispatch spies; task 03 |
| Deliver, force-delete secret, then owner/admin/grant-holder tries prompt/exec and stop/read | No org admission exception; stop/read independent. Wrong: Shared deleted-owner or grant bypass authorizes org exposure | Native bind/delivery/delete -> ledger ownership -> real task/environment access; task 03 |
| Deliver in allowed A, transfer the same task through `task.Service.TransferTask` to compatible same-owner B outside the allowlist, then prompt/exec; allow B and retry | B is denied until currently allowed; ledger retains A for attribution. Wrong: using the recorded A workspace authorizes a task now in B, or rewriting history loses provenance | Normal transfer service/receipt -> canonical task workspace -> normal admission, including persisted replay; task 03 |
| Denied preparation with initial durable submission, then repair/retry | No agent prompt; durable known-unsent failed state plus correlated error; later retry succeeds. Wrong: unknown-outcome block, log-only failure, phantom accepted revision | Existing submission repository -> prepare -> settlement/callback -> next explicit dispatch; task 03 |
| Creator saves automation; template changes to inaccessible B while retained task uses A; new task and continued task run | Continued task validates A; new task validates B. Denying actual retained A blocks continuation. Wrong: template-only denial or retained binding omitted | Saved automation/task/session metadata -> validator + actual launch; task 04 |
| Save personal choice, replace profile default with org secret, run; creator repairs; rotate same ID | Source change blocks stale choice; repair applies only that env field; same-ID rotation preserves source identity. Wrong: silent stale override, new API-key override surface, MCP input replaced | Normal choice writer -> database readback -> actual resolver; task 04 |
| Invoke model discovery, utility, standalone gateway, run-owned prompt, and selected remote auth | Org/admin policy works with real context; selected policy denies missing workspace; taskless run avoids session-MCP lookup. Wrong: synthetic owner or incomplete tenant bypass | Each existing external entry -> policy -> provider/no-provider spy; task 03 |
| Save with a long org name at 320px; denied automation with Tools already collapsed; reload denial | Contained labeled controls; new error discoverable, then manual collapse retained; correct sessionless failure after reload. Wrong: hidden error, active-run warning on rejected launch, stale hydrated success | Causal save/run response -> actual UI/reload/geometry; tasks 02/05 |

Before dependent consumer work, execute the task-01 tenancy transition and task-03 first real launch histories. If current initialization or retained context cannot support them, revise the narrow design before building additional adapters; do not silently approximate tenant or operation authority.

## ASCII UI preview

Structure, labeled actions, privacy boundaries, and phone composition are requirements; exact copy/spacing is illustrative and must be localized. Extend current Settings secrets page/dialog and selectors. Do not add a second dashboard. Maps to `AC-WORKSPACES-ORG-SECRETS-005.1` through `.4`.

`UI-01: Org secret editor`, administrator, desktop; use the existing scrolling settings/dialog body and footer action pattern.

```text
Ownership         [Org                             v]
Name              [portal-development               ]
Value             [************************          ]
Access            [Selected workspaces             v]
Allowed workspaces
[Search reachable workspaces                        ]
[x] Search          [x] Data
Some selections are outside your current workspace access.
People who can use this credential can obtain its value.
[Cancel]                                      [Save]
```

`UI-01: phone`, field labels precede full-width controls in one scrolling column; action targets at least 44px, footer reachable and safe-area aware. Search results scroll inside the existing form; hidden selections have no names/IDs.

```text
Org secret
Ownership
[Org                              v]
Name
[portal-development                ]
Access
[Selected workspaces              v]
Allowed workspaces
[Search reachable workspaces       ]
[x] Search
[x] Data
Use can expose this credential.
[Cancel]                    [Save]
```

`UI-02: Binding row`, profile env/provider input, MCP header/env, or repository env. Desktop aligns labels/controls; policy text sits below the picker, not inside the aligned control row. Phones stack input and picker; selected names truncate, options expose full names.

```text
Input               Secret
[Authorization]     [portal-development       v] [Remove]
                     Org / Selected workspaces
```

`UI-03: Non-manager and failure states`, existing surfaces. Non-admin eligible workspace managers can edit bindings, not value/policy. Non-managers retain readable metadata and independently authorized task/tool selection. Missing references remain removable. Loading/denial never renders an empty successful picker.

```text
portal-development     Org / Selected workspaces [Read only]
Portal MCP: Authorization is unavailable to this account.
[Repair binding]       Last accepted setup retained
```

For a launch rejected before session creation, show a failed-run credential explanation without an active-run transcript/stop notice. For a live revoked run, retain existing permitted stop controls. A new credential error opens its existing attention section once; unrelated edits do not repeatedly reopen it.

## Work orders

Execute sequentially by default. Dependency waves describe prerequisites and do not authorize implementation subagents.

| Order | Work order | Dependency | Result |
| --- | --- | --- | --- |
| 1 | [Ownership, policy, and persistence](task-01-ownership-policy.md) | None | Native authority, tenant transition, atomic storage |
| 2 | [Management and native bindings](task-02-management-bindings.md) | 01 | Protected CRUD/pickers and native configuration roundtrips |
| 3 | [Runtime delivery and admission](task-03-runtime-admission.md) | 01, 02 | All supported consumers and lifecycle boundaries |
| 4 | [Automation authority and compatibility](task-04-automations.md) | 03 | Actual-target creator validation and override behavior |
| 5 | [Journeys, docs, and handoff evidence](task-05-acceptance-docs.md) | 01-04 | Integrated desktop/phone histories, public docs, truthful PR body |
| 6 | [AI review remediation](task-06-review-remediation.md) | 01-05 | Verified inline/grouped findings, additive PR update and current-head review evidence |
| 7 | [Recovery and tenant provisioning review fixes](task-07-review-edge-cases.md) | 06 | Dynamic candidate recovery, serialized first-admin provisioning and reproducible command records |
| 8 | [Current main integration](task-08-main-integration.md) | 07 | Additive catalog merge, current operator membership and integrated verification |
| 9 | [Git environment preflight](task-09-git-preflight.md) | 08 | Selected-reference proof without empty-value Git parsing |
| 10 | [Atomic authorization and write responses](task-10-atomic-review-boundaries.md) | 09 | Coherent policy decisions, atomic management results and preserved-reference fencing |

Implementation and local acceptance work for tasks 01–05 are complete under the explicit Ship request. Required broad commands were attempted; their failures, incomplete coverage, and affected-suite substitute evidence are recorded below and in task 05. The primary session owns integration and shared artifact updates.

## Verification strategy

Each task has exact targeted commands, proposed test names, and its results section. Work-order Results identify the implemented tests and their executed evidence. Extend existing harnesses rather than create a second test environment. Use `-trimpath`, affected race-enabled packages, and `KANDEV_TEST_POSTGRES_DSN` for real PostgreSQL coverage. Missing DSN means PostgreSQL is unverified, not passed. Keep fixtures/schedules isolated and disabled; provider mocks prove delivery plumbing, not external connection success.

Run cheap static checks and targeted regressions while iterating. On the stable integrated tree run the work-order-required package checks, frontend lint/typecheck/i18n, specification validators, and `make test-e2e` once. Rebuild production UI/backend artifacts before focused browser cases; use causal response waits and accessible selectors. Record command, source SHA/diff, result, and material gaps when evidence arrives; do not reconstruct unavailable logs or rerun broad suites solely for bookkeeping. No additional generic review, simplify, screenshot-only QA, or benchmark phase is required. Meaningful UI screenshots come from the required journeys and need HTTPS assets before a future UI PR is published.

### Planning guidance

[arc-07](https://service-signals.dev.int.stackoverflow.net/signals/arc-07.md) informs the ownership/revocation ADR; [sec-13](https://service-signals.dev.int.stackoverflow.net/signals/sec-13.md) informs the actor/policy/enforcement matrix; [doc-01](https://service-signals.dev.int.stackoverflow.net/signals/doc-01.md) informs enum/default/error/migration documentation; [sec-09](https://service-signals.dev.int.stackoverflow.net/signals/sec-09.md) informs separate value/eligibility/use-history retention; [qa-01](https://service-signals.dev.int.stackoverflow.net/signals/qa-01.md) informs loaded-content accessibility/keyboard checks. Preserve upstream contract and browser tooling; these inputs do not require Stack CITools/Aspire or infrastructure adoption.

## PR preparation

Proposed feature PR title: `feat: add org-owned secrets for shared profiles and workspaces`. The PR description preserves the accepted policy clarifications concisely; its staging draft and raw verification artifacts remain local-only. The draft describes implemented behavior; reconcile Validation with final completed evidence and retain material gaps before publication. Keep the template checklist unchanged. Reference #5728 without claiming it closed: step 3 remains. The later explicit Ship request authorizes implementation and local verification. The follow-up user request authorizes publication, five-minute AI-review monitoring, and planned/verified fixup commits. Merge, release, deployment and live credential checks remain out of scope.

## Verification results

Planning/source evidence: origin/main refreshed at the pinned SHA; relevant contracts and consumer seams inspected; [post-initial #5773 lessons](step1-lessons.md) reviewed, including maintainer-authored changes. Design-package checks completed on December 8, 2026:

- `python3 scripts/list-docs.py validate`: passed, 489 decisions and 2,252 specifications.
- `python3 scripts/lint-spec-files.py --all`: passed.
- `python3 scripts/lint-spec-files.test.py`: all 36 tests passed.
- Local package check: all relative links in 11 new Markdown files resolve; all 25 acceptance criteria are mapped by the five work orders; the PR draft preserves the template checklist byte-for-byte.
- `git diff --check`: passed. At the planning checkpoint, changes were uncommitted documentation only.

Initial implementation verification (December 8, 2026; subsequently committed as `2c05ba7f`, based on `25b9bc1ad6f7a6bc0e97cebf90ee5926d3714b1c`):

- Full `internal/persistence/storeconformance` with SQLite and isolated PostgreSQL 17: passed initially (215.344s) and after private ledger tenant attribution (192.415s), including catalog, owner behavior, replay and previous-stable upgrade checks.
- Focused integrated org tests under `-race` in lifecycle/backendapp/controller/task service: passed; native management/bindings, actual executor delivery, automation source fencing, transferred-task admission, proxy direct/backend-only boundaries, and current-actor recovery are covered.
- Real PostgreSQL lock interleavings, rollback and transferred-task privacy/cleanup: passed under `-race`. Native task transfer repository regressions with SQLite/PostgreSQL also passed (49.532s).
- Backend SQLguard: passed. Spec validation, 36 spec-linter tests, all-spec lint, 63 public-doc validator tests and 58 public pages passed; final documentation reconciliation is recorded in task 05.
- Frontend lint/typecheck/i18n and focused tests passed; focused desktop/phone org journeys passed. Selected Chromium: 69/71 initially, with both remaining cases passing after causal test-readiness fixes. Selected mobile: 71/72 passed; the plugin creation timeout passed unchanged in isolation and remains an intermittent verification gap. See task 05 for the failed/incomplete canonical run and exact evidence. Initial full backendapp/task-service/lifecycle race runs failed, with observed macOS `/var` versus `/private/var` temporary-path/symlink failures. The affected worktree regressions failed in isolation under the default path and all passed with task-owned physical `TMPDIR` (task service 4.415s, lifecycle 3.755s). The final physical-path run passed full secrets/authz/controller/remoteauth/proxy/MCP/automation/backendapp/task-service race suites. Full lifecycle still failed two tests: `TestMissingCheckoutRecoveryLifecycleRestoresAndProjectsSelectedWorkspace` (`cd: /dev/fd/3: Not a directory`) and `TestSSHPassthroughResetReplacesChangedWorkspaceMCP` (intermittent teardown `operation not permitted`). Both failures were reproduced on an unmodified temporary checkout of the pinned `origin/main`, including ten repetitions for the teardown case. These baseline/host failures remain outside this feature; full lifecycle is not green. Logs: `/tmp/org-secrets-final-backend-race.log`, `/tmp/org-secrets-origin-main-lifecycle-control.log`, `/tmp/org-secrets-origin-main-ssh-control.log`. Changed-Go lint passed after final repairs, including the late callback and message-admission packages.
- Independent correctness and conformance reviews produced boundary repairs; targeted followups and a fresh simplicity review are recorded in task Results. No hosted checks, source integration, deployment, live provider or live Kubernetes check is claimed.

Consequential implementation refinements retain the original outcome: org IDs remain classifiable after deletion; task transfer preserves historical exposure while current placement determines authority; workspace cleanup preserves org history and usage redacts deleted/private placement; recovery restores effective personal choices before considering org defaults. Already admitted operations may finish. These changes do not implement step 3 or broader tenant isolation.

Final handoff: implementation, independent correctness/conformance/simplicity review and affected acceptance checks are complete locally. Full lifecycle and canonical browser suites are not green; the mobile plugin-form intermittency remains unresolved. These gaps do not establish live-provider, hosted-check or deployment behavior. The initial Ship checkpoint was uncommitted and unpublished; the follow-up request authorizes PR delivery and review remediation.

## PR review remediation

The user authorized publication and planned/verified fixes after all AI reviews finished. [Task 06](task-06-review-remediation.md) records the scoped fix plan and complete inline/grouped feedback inventory. Initial implementation verification remains valid for unchanged paths; new evidence and thread dispositions are recorded in task 06.

Local review remediation and affected checks are complete in task 06, including full secrets/proxy race suites, SQLite/PostgreSQL conformance and actual child-process delivery on desktop/phone. This plan status describes local implementation scope. Delivery, thread disposition and new-head hosted reviews remain externally pending until verified; earlier full-suite gaps remain unchanged.

The second completed AI review is scoped in task 07. Local task 06 evidence remains valid for unchanged paths; its hosted review found two additional edge cases and command-record corrections, which are now locally implemented and verified in task 07. New-head delivery and hosted review remain external follow-through.

Current main advanced during review; task 08 records conflict resolution and compatibility verification against `6d1c5df7`. Earlier pinned-baseline results remain historical.

Task 08 locally reconciles current main and verifies the integrated owner/race, upgrade/conformance and typecheck paths. Plan status describes local implementation scope; exact-head hosted review and maintainer CI remain external follow-through.

[Task 01](task-01-ownership-policy.md#postgresql-ci-fixup) records the PostgreSQL
timestamp fix and the SQLite health test fix from hosted CI. Both affected
packages passed locally with the race detector.

Overall acceptance remains in progress: canonical integrated E2E and upstream draft acceptance are incomplete. Completed local remediation checks do not close those conditions.
