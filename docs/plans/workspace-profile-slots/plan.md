---
created: 2026-12-09
status: in_progress
requirements:
  - REQ-WORKSPACES-PROFILE-SLOTS-001
  - REQ-WORKSPACES-PROFILE-SLOTS-002
  - REQ-WORKSPACES-PROFILE-SLOTS-003
  - REQ-WORKSPACES-PROFILE-SLOTS-004
system_design:
  - ../../specs/workspaces/system-design/workspace-profile-slots.md
legacy_specs: []
---

# Implementation plan: Workspace profile slots

## Outcome and baseline

One concrete Agent/Executor profile can use different credentials in Search and Data, including repository-free tasks and automations. Workspace managers bind eligible Org or local Shared secrets in Workspace Settings. MCP definitions retain direct bindings.

Research uses upstream `main` at `5c18330381830036a14a210ee56fe023c228f400`. Both predecessor PRs are merged. Source investigation and predecessor review-history analysis are complete. The user authorized implementation with `$ship`; implementation and local verification are in progress in the isolated `codex/workspace-profile-slots-plan` worktree. The user subsequently authorized a disposable local Kubernetes cluster and draft PR publication; the acceptance run is recorded below. No cloud/shared-cluster deployment or persistent instance setting change is included.

- [Requirements](../../specs/workspaces/requirements/workspace-profile-slots.md)
- [System design](../../specs/workspaces/system-design/workspace-profile-slots.md)
- [Proposed identity decision](../../decisions/2026-12-09-workspace-profile-slot-identity.md)
- [Issue and all three replies](https://github.com/kdlbs/kandev/issues/5728)
- [Maintainer's phased architecture](https://github.com/kdlbs/kandev/issues/5728#issuecomment-7418025064)

The original issue proposed central-only assignment management. The reply explicitly delegates binding to `secret.manage`; the author accepted that direction and the maintainer invited PRs. Do not reintroduce central-only bindings or a second MCP assignment layer.

## Scope and proposed defaults

Support native Agent env entries, Agent OpenAI-compatible provider key, and Executor env entries. Preserve direct literal/secret sources. Slots are required when selected; a missing binding fails without fallback. Bindings permit local workspace-owned Shared or eligible Org ownership, never a user's personal secret. Existing personal automation choices conflict with a newly workspace-provided input until explicitly removed.

Generic executor Config credentials (including `remote_auth_secrets`, proxy bindings, plugin vault/provider fields), provisioning credentials, and controller-only grants keep their existing formats. These are separate credential contracts; the acceptance example can use native env/provider inputs. Expanding that set requires a specific requirement before dependent implementation, rather than adding placeholders to arbitrary Config strings.

No deployment, persistent instance configuration, schedule/trigger activation, new grants, generic input DSL, external dependency, background synchronizer, or live-secret copy. A bounded Kubernetes acceptance test is proposed verification requiring a suitable isolated target; it is not authorized as a live change in this design turn.

## Technical approach and order

1. **Persist explicit declarations and workspace binding metadata.** Extend `task/models.ProfileEnvVar`, Agent settings DTO/model/store/provider contracts, and native task/workspace repository/handlers. Use a server-owned slot ID and binding revision, with atomic per-entry patch semantics and existing authorization owners. Native profile owners mint IDs; copies and remove/recreate receive fresh IDs. Binding-revision conflicts and known-stale declarations roll back the batch; a concurrent cross-store declaration replacement may leave only inert old-ID rows, never authority on the replacement. Schema and contract tests form a real prerequisite boundary; do not expose incomplete slot execution as a successful launch.
2. **Deliver env slots through native execution.** Carry typed slot intent through `appendProfileDefinitions`, automation choice matching, and native auth/transport filters. Resolve and validate binding references only for effective selected inputs before value delivery. Integrate strict launch, restart, terminal, utility, dynamic profile, Executor preparation, and Kubernetes recovery paths. Preserve slot-backed fail-closed provenance through helpers which currently drop empty entries or tolerate unavailable personal refs. Reuse runtimeenv selection and `ResolveWorkspaceValue`; no new precedence or exposure owner.
3. **Deliver provider slots through native gateway/inference paths.** Extend `AgentProfileInfo` and provider settings/discovery contracts. Validate credentialed destination when a slot is configured, resolve with actual workspace/actor, retain backend-only vs child-exposure distinctions, and exercise the same automation/known-unsent guarantees. Provider code currently treats a nonempty direct key ID as the credentialed-URL predicate: this must include slot intent.
4. **Expose settings and document the contract.** Extend profile source controls, Workspace Settings navigation/section, domain state/hooks/API clients, safe errors, all locales, public API/team/profile/automation docs, and desktop/phone journeys. Keep source choices and binding availability distinct. Run the canonical repository UI check once inputs stabilize; record failures separately from focused acceptance.

These are sequential work orders. The persistence boundary is split because it owns schema upgrades, transaction semantics, and immutable identity across two existing stores. Runtime then consumes a verified contract; UI consumes the resulting native API. A work order is not a separate release promise, and intermediate code must reject unsupported required sources safely.

### Why this shape

A boolean plus `(profile ID, field key)` is smaller but lets remove/recreate revive old bindings. A semantic hash repeats that problem when configuration returns to its previous value. Native opaque slot identity avoids cross-store atomic cleanup. One binding relation and existing services suffice; defer any shared registry/extraction until the three native consumers demonstrate actual duplication. See the ADR for the simpler alternatives and their behavior gaps.

### Consumer coverage

| Consumer/path | Identity/context | Intended behavior | Verification/fallback |
| --- | --- | --- | --- |
| Agent env, ACP and supported passthrough | Actual concrete profile; admitted actor; task workspace | Resolve slot before native composition; required failure never enters partial personal fallback | Lifecycle child receiver, restart, wrong-value control |
| Executor env and shell | Session profile first; canonical task workspace/run; existing executor permission | Same binding/value as supported launch; no repository dependency | Lifecycle + terminal tests; isolated Kubernetes acceptance |
| Provider key and inference | Supported provider spec; actual operation actor/workspace | Credentialed URL check; native exposure rules; Config proxy remains separate | Gateway receiver, denied-before-network control |
| Automation new/reused/recovered | Fixed creator; actual target/profile; stored run association | Slot vs personal choice conflict explicit; grants unchanged | Producer/store/restart/consumer tests |
| Logical/dynamic profile | Persisted concrete execution candidate | Resolve its slot, never logical template/future candidate | Focused lifecycle regression; missing candidate denies |
| Host discovery, no workspace | No fabricated workspace/task | Skip optional probe; executable required slot unavailable | Controller and taskless utility regressions |
| Supported taskless utility with workspace | Existing authorized context, actual actor | Resolve without inventing task/session; existing exposure convention | Taskless utility/gateway fixture |
| SSH/remote/plugin executor transport | Existing forwarding/capability restrictions | Slots add only supported native env delivery | Preserve restriction tests; no new Config placeholder support |

## ASCII UI preview

Proposed copy is illustrative and localized during implementation. Structure, source exclusivity, input identity, visible failure, and action reachability are required.

**UI-01: Profile source, existing Agent/Executor editor.** Desktop source control replaces the current value/secret choice for that row. Provider key uses the same explicit workspace source.

```text
Environment
OPENAI_API_KEY   Source [Workspace-provided v]
                Each workspace selects this credential.
                                    [Save changes]
```

**UI-02: Workspace Settings > Profile credentials, desktop.** One heading and grouped settings rows; profile names qualify repeated keys. Use the existing Workspace Settings shell/navigation.

```text
Search > Profile credentials
+-------------------------------------------------------------+
| Agent: Shared Codex                                         |
| OPENAI_API_KEY     [openai-search (Org) v]        [Remove]    |
| Provider API key   [Not configured v]                        |
| Executor: Shared Dev Pods                                   |
| TEAM_TOKEN         [search-token (Shared) v]     [Remove]    |
+-------------------------------------------------------------+
Shared settings bar: [Reset] [Save changes]
```

Provider-key and env examples illustrate different supported inputs, not a recommendation to configure duplicate competing auth inputs. Display the fields actually declared by the selected profiles.

**UI-03: Same phone entry point.** Use stacked inline rows and a single temporary picker drawer, rather than a wide table. Same draft/actions as desktop.

```text
< Search
Profile credentials
Agent: Shared Codex
OPENAI_API_KEY
[openai-search (Org)      v]
[Remove]
Executor: Shared Dev Pods
TEAM_TOKEN
[search-token (Shared)   v]
Shared settings bar: [Reset] [Save changes]

      Choose credential       [x]
+--------------------------------+
| [Search credentials]           |
| openai-search        Org       |
| search-token         Shared    |
+--------------------------------+
```

The page owns vertical scroll; the open drawer owns its bounded scroll body and safe-area inset. Controls are 28px on fine-pointer desktop and at least 44px on phone/coarse pointer. Use native responsive primitives, labels, focus/return, no horizontal page overflow, and 320px long-name coverage. The nearest shipped exemplar is the automation credential picker plus `mobile-menu-sheet.tsx` geometry.

**UI-04: Changed states, both viewports.** Pending changes use the shared Settings save/discard bar and navigation guard. Loading disables save with loading status. Denied shows permission status rather than an empty list. No eligible secret points managers to existing Secrets settings. An existing unavailable selection remains visible. Conflict preserves draft and offers reload/reselect; errors focus/announce the affected input. A non-manager sees a safe read-only configured/unavailable summary, without picker/removal or hidden secret metadata.

These previews map to AC-WORKSPACES-PROFILE-SLOTS-004.1/004.2 and the Task 04 desktop/phone journeys.

## Failure histories and verification

The matrix below records the planned discriminating evidence. Names are illustrative; executed checks and material gaps are recorded under Verification results and the work orders. Existing examples include `TestOrgSecretRepoFreeProfileLaunchAttribution`, `TestOrgSecretKubernetesRecoveryRestoresAttributedEnvironment`, `TestOrgSecretTransferUsesCurrentWorkspaceWithoutRewritingExposure`, and `org-secrets.spec.ts` / `mobile-org-secrets.spec.ts`.

| History and expected observation | Plausible wrong result | Proposed discriminating evidence |
| --- | --- | --- |
| Manager declares slot -> commits Search=A/Data=B bindings -> ordinary colleague launches repository-free task -> child verifies expected workspace value | Profile/default/host credential used or missing env silently dropped | `workspace_profile_slots_test.go`: `TestWorkspaceProfileSlotsRepoFreeReceiver`, wrong-value control; exposure readback |
| Delete slot -> recreate same key -> submit known-stale binding save; separately race replacement against commit | Old credential silently reactivated | `TestWorkspaceProfileSlotIdentityReplacement`; known-stale save denies, race leaves at most inert old-ID row; profile clone gets fresh IDs and rejects supplied source IDs |
| Read binding revision -> another manager removes/rebinds -> stale save including another change | Removal undone, revision reset ABA, partial batch commit | SQLite + independent PostgreSQL connection: `TestWorkspaceProfileBindingConcurrentPatch`; assert committed pairs and accompanying edit rollback |
| Begin binding save -> manager demoted while waiting -> writer resumes | Old permission commits after lock wait | Deterministic writer barrier and current-account check: `TestWorkspaceProfileBindingManagerDemotion` |
| Save/enable automation -> direct input becomes slot while personal choice persists -> attempt run | Personal override wins or slot silently replaces creator's choice | `TestWorkspaceProfileSlotAutomationChoiceConflict`; stored choice round-trip, explicit creator removal, actual dispatch receiver |
| Configure wrong future automation template but continue existing task -> restart -> recover actual concrete candidate and run | Wrong template/logical profile validated; creator/run attribution lost | `TestWorkspaceProfileSlotActualTargetRecovery`; persist actual selections/run first, recreate services over same DB, invoke normal recovery/terminal API |
| Deliver A -> rebind B/remove binding -> restart -> revoke A or transfer task workspace -> prompt/shell | Rebind clears old exposure or old workspace authorizes current operation | `TestWorkspaceProfileSlotExposureSurvivesRebind`; one ledger snapshot, native admission denial; restore authority and explicit retry |
| Suppressed provider env slot is unbound/revoked; active unrelated slot is valid; launch or Kubernetes recovery uses Executor/proxy auth | Eager slot lookup blocks an unused input or exposes it | `TestWorkspaceProfileSlotSuppressedInputs`; native launch/recovery filtering, dynamic concrete candidate; active receiver succeeds and suppressed use count stays zero |
| Auth-disabled installation binds local Shared slot and attempts personal/foreign Shared choice | Synthetic identity breaks compatible Shared use or ownership filter widens | `TestWorkspaceProfileSlotAuthDisabled`; native no-auth service + child receiver, rejected ownership cases |
| Preflight slot-backed indexed Git config -> launch with real value | Empty/fake validation value rejects valid config or records unused exposure | `TestWorkspaceProfileSlotPreflightNoDelivery`; zero use rows during validation; runtime real Git parse; invalid resolved value prevents dispatch while preserving any conservative exposure |
| Provider slot bound -> remote HTTP destination -> start | Empty direct key ID bypasses credentialed URL restriction | `TestWorkspaceProfileProviderSlotURLPolicy`; deny before reveal/network; loopback/HTTPS positive receiver |
| Provider denies slot before executor creation -> restore eligibility -> explicit fresh launch | Consumer invoked despite denial or wrong native launch-error contract | `TestWorkspaceProfileProviderSlotRuntimeReceiverAndRetry`; native misconfiguration error, unchanged consumer request count, later fresh launch succeeds. Existing durable-submission settlement tests protect the separate post-reservation boundary. |
| Host discovery without workspace; genuine taskless utility with/without authorized workspace | Fallback to personal/another workspace or invented task/session | `TestWorkspaceProfileSlotsTaskless`; skip optional probe, required-input error, supported workspace-context success |
| Settings list A is delayed -> save B -> list completes; workspace switched during request | Existing A or saved B lost; wrong workspace updated | Task 04 hook and rendered async tests with nonempty data and causal completion waits |

Value receipt is established by a synthetic child/provider failing if the received value is wrong, not by asserting API configuration or printing secrets. Use isolated DBs and disabled live triggers. Existing operations supply lifecycle progression; tests may not call a repair helper that performs implementation-owned recovery.

## Work orders

- [x] [Task 01: Declare and bind workspace profile inputs](task-01-slot-contract.md)
- [ ] [Task 02: Deliver workspace environment inputs](task-02-environment-delivery.md)
- [x] [Task 03: Resolve workspace provider keys](task-03-provider-delivery.md)
- [ ] [Task 04: Configure credentials on desktop and phone](task-04-settings-journey.md)

## AI review follow-up

- [x] [Task 05: Address exact-head AI review feedback](task-05-review-follow-up.md)

The user authorized a single collected review-fix batch after all available AI reviewers finish. CodeRabbit completed review of `2268de6d`; skipped Claude/OpenCode and unavailable required-policy evidence are not treated as completed reviews or merge readiness. The follow-up preserves the original step-3 scope and records material contract refinements in task 05. The collected batch is implemented with focused regression, browser, and current-source local Kind evidence. Healthy workers retain A without new B exposure; control-only auth reconstruction records no session-secret delivery; a fresh session receives B. The pre-existing missing-instance reconciliation guard and repository-wide verification gaps remain explicit. The user requested a pause after the third PR commit; no subsequent review-fix loop is included.

## Verification results

Implementation is prepared for draft PR review. Local implementation and focused consumer acceptance include the completed real local Kubernetes managed-PVC run below. Overall verification remains failed/incomplete because of the documented global browser failures and the existing empty-directory native-resume limitation; no production deployment is claimed.

- Native declarations, opaque slot identity, workspace binding CAS/tombstones, manager authorization, local Shared/Org ownership filtering, typed environment/provider delivery, recovery, secret reference checks, and desktop/phone settings are implemented. MCP and executor provisioning inputs retain their existing contracts.
- Full race suites passed for runtime environment, secrets, remote auth, and LLM proxy. Focused native controller/store/service, lifecycle, coordinator, Git-host selection, and backend integration suites passed. Native child/provider receivers reject the wrong value; configuration-only assertions are not counted as delivery.
- SQLite and independent-connection PostgreSQL binding tests passed, including writer-lock authority recheck, stale batch rollback, tombstones, immutable cleanup owner, and unchanged writes. Full required-store and upgrade/conformance race suites passed with PostgreSQL enabled. The final lock-helper relocation was followed by focused PostgreSQL lock/transfer tests. `go run ./cmd/sqlguard ./internal` passed.
- Changed-Go lint, frontend lint/typecheck/localization, affected frontend unit suites, public-documentation tests/validation, spec cross-references, and whitespace checks passed. Final integrated changed-Go lint passed for all 88 changed Go files (zero issues). The repository documentation coverage evaluator also validates all four work orders against the actual changed paths, without publishing a status. Final integrated race regression passed for lifecycle, backend wiring, orchestrator, and executor (7.461s / 11.108s / 5.397s / 2.362s), including all slot and promotion histories. Final browser results and baseline comparisons are recorded below.
- Native authenticated desktop and 320px phone browser journeys each passed all three tests: Executor declaration/binding/conflict/removal/permission, Agent env/provider rename and save races, and automation personal-choice removal. Screenshots inspected for workspace credentials. Canonical `make test-e2e` passed routing (9 tests), then an existing auth automation no-secret control failed waiting for Succeeded. The run was interrupted for a separately reproduced promotion defect. On stable repaired source, the same existing no-secret control failed again. A clean git archive of exact upstream baseline `5c18330381830036a14a210ee56fe023c228f400`, with native backend/SPA/plugin/fixtures built from that source and strict freshness checks, reproduced the same unchanged assertion after 41.7s. The expected mock response was present but the no-secret run remained Running. This establishes a pre-existing failure; its underlying completion/status cause is not established. Baseline evidence is preserved in `/tmp/kandev-slot-baseline-evidence/README.md`. Final canonical outcomes: routing 9 passed; auth 72 passed, 4 failed, 2 skipped (7.0m). The three new desktop slot tests passed, including the loaded-route native critical-Axe scan. Chromium scheduled 3,572 cases and reported 14 passed/2 failed before the already-failed broad run was stopped; the remaining desktop, full mobile, and container suites were not completed. Focused phone slot tests then passed 3/3 (22.5s), including Axe. This is failed/incomplete repository-wide evidence, not a green suite.
- Independent correctness/integration and plan/evidence reviews found preparation/filtering, containment, Git-host selection, env rename, provider save-race, and legacy provisioning compatibility defects; fixes have focused passing regressions. The simplicity review removed an unused normalization parameter. Targeted final evidence reassessment confirmed that workspace-only terminal promotion bypassed current typed definitions. A failing native prepare A -> rebind B/unbind -> public Launch -> configure regression demonstrated stale A/success. An initial configure-only repair was insufficient: agentctl overlays ordinary environment keys on its instance base, so request omission does not remove an old credential. Native authoritative first-agent launch now must recreate the agentctl instance through the existing stale-cleanup/full-creation path, including coalesced terminal preparation. This supplies current complete environment and provider authentication without a new transport or credential-removal ledger. Verified native stop ownership preserves workspace files and remote compute; terminal connections stop/reconnect once. Legacy unflagged promotion retains its contract, and adopted peers must not be replaced. Native process `Configure` plus actual `StartPipedProcess` child regressions passed under the race detector (6.579s): removed input is unset, legacy overlay retains A (sensitivity control), rebind/conversion deliver B/C, ordinary literal works, provider gateway/child receive B, and coalesced Ensure takes the same owner. Unbound/denied-direct no-teardown controls passed separately (2.918s). The assigned correctness reviewer reassessed source and evidence with no remaining necessary findings.
- Native background `FireTrigger(context.Background())` dispatch, reconstructed-service `RecoverSession(context.Background())` using actual persisted selections despite an unbound future creation template, revocation-before-receiver, and authorized taskless/no-workspace controls passed under the race detector (5.651s). The provider receiver proves the production launch builder and consumer credential, URL denial, revoke-before-send, and explicit retry. Review confirmed Config broker credentials and post-reservation MCP preparation are separate mechanisms; introducing slot routes there would expand scope. Existing native proxy and durable-settlement checks protect those unchanged boundaries, and provider receiver evidence is limited to pre-executor launch resolution.
- The worktree cleanup failure was isolated to a two-test MCP pair and reproduced on the exact clean upstream baseline: normal-task MCP delivery passed, then the next test's reset failed with the same directory-pinning `path_ownership (repository_context_unavailable)` error (baseline 1 passed/1 failed, 36.1s; current 1 passed/1 failed, 22.4s). Its underlying filesystem cause is unproven. Evidence: `/tmp/kandev-slot-baseline-evidence/mcp-cleanup/README.md`.
- Other observed global failures: coordinator fixture omits `task_agent_profile_id`, required by the unchanged baseline service; plugin fixture attempts to install an existing version; a plugin shortcut assertion expects Windows notation on macOS; repository-picker alignment differs by 1.0676px against a 1px tolerance. These additional cases were not independently run on a clean baseline; do not describe them as baseline-reproduced or repaired. No in-scope source defect is established by their evidence.
- Final changed-file whitespace, public docs (59 pages), spec cross-references (493 decisions/2,258 specs), and all-work-order coverage validation passed. The disposable PostgreSQL container and both baseline comparison checkouts were removed; comparison logs and screenshots remain under `/tmp/kandev-slot-baseline-evidence`. No owned test runner/backend processes remain after final cleanup.
- **Real local Kubernetes acceptance passed with managed PVCs.** The user authorized a disposable ARM64 Kind cluster. Native profile declarations, binding, repository-free task launch, real agent/PTY value receipt, wrong-value controls, Search rebinding, backend restart/native resume, retained Pod/PVC identities and native archive cleanup passed. The initial empty-directory fixture delivered values but exposed an existing nil-journal native-resume failure; it is retained as a separate limitation. See [local Kubernetes acceptance](#local-kubernetes-acceptance).
- Hosted checks and external AI reviews are separate from local validation. Draft publication is authorized; subsequent review fixes will use additive commits. No deployment, vendor-provider integration, or production behavior is claimed. Consequential local results are preserved here; raw evidence remains under `/tmp/kandev-slot-*`.

### Publication integration validation

Before draft publication, the feature branch was fast-forwarded to upstream `d6979a0f88675ecd023520dbdc904e74a6cd0c3f` (two commits after the research baseline, with no overlapping feature paths). `make fmt` passed. Classic `make typecheck` initially exhausted the default Node heap; using the same pinned Node/pnpm binaries with an effective 8 GiB heap reached only `diagnostic-issues.tsx:103` TS2345 (`string | undefined` versus `SSHHop | undefined`). The same diagnostic was reproduced on clean `d6979a0f`, including a cold run with matching generated JSON inputs. This is a failed repository typecheck, not a passing result. The web package native `pnpm --filter @kandev/web typecheck` (`rich-output:check` and `tsrs --noEmit --fast`) subsequently passed on the integrated source.

Seven representative lifecycle failures from the publication-time full Go test were reproduced on untouched `d6979a0f` with matching diagnostics: manual recovery preflight, missing-checkout recovery, main-checkout restore, workspace source roots, Kubernetes read-file, retained worker preparation, and multi-repository retained-checkout rollback. The apparent manual-recovery deadlock case fails immediately on path validation; no Go timeout was observed for lifecycle. Four representative backend wiring failures were also reproduced on the same untouched base: same-session multi-attachment retry, startup conflict, local source entry, and established primary repository preservation. Three orchestration cases also reproduced: continuation admission-release fails at checkout before startup assertions, recovery-capacity deferral fails in its checkout fixture, and GitHub origin credential policy has the same SSH-versus-HTTPS mismatch. This brings the representative baseline comparison to fourteen test names across lifecycle, backend wiring, and orchestration/executor. These are selected comparisons, not proof that every broad failure is baseline-only. Other failures involve platform expectations, filesystem cleanup, and network-dependent checks; those cases are not all independently baseline-reproduced. The unchanged agentctl process package also reached its ten-minute timeout.

Focused race checks on the integrated source passed for lifecycle (5.089s), backend wiring (7.897s), and the orchestrator executor (1.982s). Separate binding regressions passed for SQLite (2.881s), task service (2.612s), and the Agent settings legacy rebuild (1.972s). These include native slot delivery and promotion receivers plus SQLite bindings; the independent PostgreSQL evidence above predates the upstream integration.

Full publication-time `make lint` passed in 148.8 seconds: backend zero issues, web, all 207 harness files, specifications, and architecture. The initial source commit passed every applicable pre-commit and commit-message hook; the final validation record is additive.

The required publication-time `make test` completed with exit 2 after 3,001 seconds. Its backend stage reported 29 failing packages, including the representative failures above and an unchanged agentctl process test timeout. The full task SQLite package passed (454.078s); no workspace-profile-slot or profile-secret-binding test was reported failing. The worktree package completed with failures in 551.182s, rather than timing out. Because Make stopped at the backend failure, this invocation did not reach the web, CLI, or script test targets. Prior focused frontend/script evidence remains separately scoped above; these broad failures are not all proven baseline-only.

Fresh managed-host browser runs on the integrated source passed all three desktop journeys (21.8s) and all three 320px phone journeys (23.0s), including native route-loaded critical-Axe checks. Both viewport screenshots were inspected and compressed for the PR; temporary capture wrappers were removed. The prior broad browser result remains failed/incomplete, and the earlier managed-PVC Kubernetes run was not repeated on this integrated base.

### Local Kubernetes acceptance

Executed on 2026-12-09 against the uncommitted implementation based on `5c18330381830036a14a210ee56fe023c228f400`, before the publication-time integration of upstream `d6979a0f88675ecd023520dbdc904e74a6cd0c3f`. The two upstream commits did not overlap feature paths; this Kubernetes run was not repeated after that integration. Scope was an explicitly authorized disposable local Kind cluster (`kind` 0.33.0, Kubernetes 1.36.1, Linux ARM64 worker on Docker Desktop), with a separate backend home/database/ports and kubeconfig. The checked-in full Kubernetes harness requires Linux/x64; this run reused its native API/WS contracts with the matching ARM64 helpers and a temporary Node 24 worker image containing the current mock-agent. No cloud/shared deployment or real-provider authentication was exercised.

An authenticated synthetic administrator created native Shared secrets and bindings. Native settings mutations used the supported session cookie plus per-boot settings interlock; task/session WebSockets used a local PAT. No database rows or runtime recovery state were injected. Pod command and restart policy remained Kandev-owned. Both task readbacks reported zero repositories and zero workspace folders.

The managed-PVC run used the same concrete Agent profile `2a68fffc-12e1-416c-95fc-02b811dd6c8b` and Executor profile `89943ad3-b19f-4c6a-a079-461cbebdf88d` for Search and Data. `TEAM_AGENT_TOKEN` and `TEAM_EXECUTOR_TOKEN` were declared workspace-provided and bound through the native revision-checked API to distinct synthetic values in each workspace.

| Check | Result |
| --- | --- |
| Initial actual mock-agent `/proc/PID/environ` and native PTY child receipt | Both keys matched each workspace; hashes/status markers only were reported |
| Deliberately wrong Agent expected value | Both child commands returned failure status 41, rather than success status 0 |
| Search rebinding | Same two slot identities advanced to binding revision 2 with new B secret references; Data stayed on A |
| Backend restart and explicit native resume | Same database, original session/environment/profile/workspace identities; canonical `session.recover` action `resume` succeeded |
| Post-resume actual process/PTY receipt | Search received B; Data retained A; both wrong-value controls still failed |
| Runtime identity | Search agent PID 106 -> 194; Data 105 -> 188; both Pod UIDs, PVC UIDs and bound volumes unchanged; container restart counts remained zero |
| Native exposure readback | Current Search B, historical Search A and Data A rows remained, with matching key/secret/task and authenticated actor attribution |
| Cleanup | Native task archive removed both Pods/PVCs; then the owned backend, Kind cluster, test image, credentials and temporary DB were removed. The unrelated pre-existing Kind cluster remained |

Commands used the temporary driver via `pnpm exec tsx /private/tmp/kandev-slots-kind-db_syqvd/acceptance.ts` (`selfcheck`, native `seed`/`resume-seed`, `rebind`, `recover`, `cleanup`) with `SLOTS_K8S_WORKSPACE_MODE=managed_pvc`, explicit localhost backend and task-specific kubeconfig. The receipt came from real `/bin/sh` execution through `user_shell.create` and the terminal WebSocket, including the initial binary resize that starts the deferred process. Mock-provider shell text and `kubectl exec env` were not used as environment-delivery evidence.

Evidence remains under `/private/tmp/kandev-slots-kind-db_syqvd/`: `seed-pvc.log`, `rebind-pvc.log`, `recover-pvc.log`, `cleanup-pvc.log`, `pods-before.json`, `pods-after.json`, `artifact-hashes.json`, `native-cleanup.json`, `infrastructure-cleanup.json`, raw PTY receipts and the temporary driver. Credentials/kubeconfig and the disposable database/home were removed after cleanup.

**Empty-directory limitation:** the earlier `empty_dir` phase passed initial real-process/PTY receipt and wrong-value controls, but native resume after backend restart returned `500 DURABLE_DELIVERY_ERROR`. `applyKubernetesDurableJournalPath` clears the journal for workloads without a PVC; agentctl then has no journal, while native resume queries successor streams before checking non-durable compatibility. The responsible resume/agentctl source is unchanged from the baseline; this is not evidence of a slot-specific regression. No baseline binary rerun or fix of that separate compatibility path was performed. Initial/failure/cleanup evidence is retained in `phase-empty-dir/`. Persistent-mode success does not establish empty-directory resume, Pod replacement, idle suspension, vendor authentication or the full Linux/x64 Kubernetes CI matrix.

### Predecessor evidence that changed this plan

- [Actual target continuation](https://github.com/kdlbs/kandev/pull/5773#discussion_r4824580868), [restart context](https://github.com/kdlbs/kandev/pull/5781#discussion_r4839624648), and [dynamic recovery](https://github.com/kdlbs/kandev/pull/5781#discussion_r4840986295) led to actual-profile/run recovery histories rather than template-only tests.
- [Non-executable Git preflight](https://github.com/kdlbs/kandev/pull/5781#discussion_r4841471747) and [conservative exposure discussion](https://github.com/kdlbs/kandev/pull/5773#discussion_r4825088214) led to separate structural and resolved-value validation boundaries.
- [Maintainer's late atomicity/destination fixes](https://github.com/kdlbs/kandev/commit/6511c9b6ce753d9f8128b75c10e3d6c9a214ecdc) led to semantic slot identity, patch-only writes, tombstone revisions, and coherent authority tests.
- [Known-unsent feedback](https://github.com/kdlbs/kandev/pull/5773#discussion_r4824848804), [correlated callbacks](https://github.com/kdlbs/kandev/pull/5773#discussion_r4824848811), and [taskless Office correction](https://github.com/kdlbs/kandev/commit/4ac73ec5f9eb63c080fde099d4050aa9973af0ae) led to explicit submission and taskless recovery checks.
- [Catalog-race finding](https://github.com/kdlbs/kandev/pull/5781#discussion_r4839958876) led to nonempty delayed-list tests with existing A and saved B, plus workspace-switch fencing.

## Risks and decision checkpoints

- **Native input coverage is a recommendation.** Resolve a requirement for Config/remote-auth/plugin slots before extending the format; do not silently claim every executor credential field is supported.
- **One producer-to-consumer path first.** Before building dependent provider/UI work, prove env slot intent survives native DTO/store/profile reconstruction, metadata translation, runtimeenv, and actual child delivery. If this fails, revisit the seam rather than add per-caller fallbacks.
- **Binding concurrency.** Prove monotonic revisions after unbind, writer-lock demotion, and independent PostgreSQL connections before relying on persistence. If existing locks cannot cover declaration coherence, retain inert old-ID rows and fail closed; do not introduce cross-process lock machinery without evidence.
- **Retained values.** Rebinding is not credential revocation. Existing exposure rules may keep a task restricted by its old secret after rebind/deletion. Explain recovery and stop controls in docs.
- **Kubernetes evidence.** Local/mock and browser acceptance do not establish actual remote env delivery. The isolated native Kubernetes command/receipt, no-repository, wrong-value, backend restart/native resume and cleanup checks passed on local ARM64 Kind with managed PVCs; keep the empty-directory resume limitation and exact platform scope above. Credentials remained synthetic and disposable.
- **Upgrade/downgrade.** New readers support legacy profiles; old readers cannot safely interpret slots. Check backup/copy/import and schema owner registrations. No production rollback is performed here.
- **Broad tests.** Previous PRs reported broad-suite gaps. Record exact new-head outcomes and distinguish reproduced baseline failures from feature regressions; do not carry previous success or failure forward as current evidence.

## Signal application

[dev-02](https://service-signals.dev.int.stackoverflow.net/signals/dev-02.md) and [dev-06](https://service-signals.dev.int.stackoverflow.net/signals/dev-06.md) support the repository-owned lint/typecheck commands in work orders. [qa-01](https://service-signals.dev.int.stackoverflow.net/signals/qa-01.md) informs labeled route-loaded UI/accessibility verification. The workspace route journey uses the repository's existing Axe helper after the loaded content and enabled control are visible, with its native no-critical-violations convention, on desktop and phone; the final desktop and phone journeys passed this scan. This intentionally retains the upstream convention rather than adopting qa-01's full Axe/APCA contrast adapter: the existing helper and owning accessibility test enforce critical WCAG violations and have no APCA integration. A feature-specific second contrast framework would add a new testing owner. Keyboard/focus, route readiness, touch targets and native Axe checks provide bounded evidence; full APCA and WCAG conformance are not claimed. [arc-05](https://service-signals.dev.int.stackoverflow.net/signals/arc-05.md) was inspected: keep this upstream repository's native internal DTO/client and public API documentation convention, rather than introduce a second API runtime solely for Stack scoring. The repository owns generated external-agent OpenAPI separately in `internal/externalagent/apiv1/`; these new native Settings routes follow existing DTO/client plus public API documentation, rather than adding a parallel OpenAPI representation solely for this feature. This is a repo-local deviation from arc-05's generated/static OpenAPI implementation pattern for these native routes, verified by native API/service tests, browser consumers, documentation validation, and the existing separate external contract. No new external management route is proposed; if that changes, update its existing OpenAPI contract and check target.
