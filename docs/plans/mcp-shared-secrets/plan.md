---
created: 2026-12-06
status: completed
requirements:
  - REQ-WORKSPACES-SHARED-SECRETS-002
  - REQ-WORKSPACES-SHARED-SECRETS-003
  - REQ-WORKSPACES-SHARED-SECRETS-004
  - REQ-WORKSPACES-SHARED-SECRETS-005
  - REQ-AGENTS-WORKSPACE-MCP-CONFIGURATION-001
  - REQ-AGENTS-WORKSPACE-MCP-CONFIGURATION-004
  - REQ-AGENTS-WORKSPACE-MCP-CONFIGURATION-006
system_design:
  - ../../specs/workspaces/system-design/shared-secrets.md
  - ../../specs/agents/system-design/workspace-mcp-resolution-delivery.md
  - ../../specs/agents/system-design/workspace-mcp-configuration.md
legacy_specs: []
---

# Implementation plan: Shared secrets for MCP

## Outcome and baseline

A workspace manager binds a Shared secret directly to an MCP input. An eligible colleague uses that MCP in an interactive task or automation without personal MCP credentials or an attached repository. Credentials for the agent and compute must already be independently usable; this step does not make shared agent profiles runnable for every colleague.

This is step 1 of [issue #5728](https://github.com/kdlbs/kandev/issues/5728), following the [maintainer's phased direction](https://github.com/kdlbs/kandev/issues/5728#issuecomment-7418025064). Fresh `origin/main` was fetched on December 6, 2026: `5d3549c4741860bcd9f3788fca5a2410d3056ccd`. That design-turn baseline was static evidence. The execution refresh and current results are recorded below; deployment remains outside this package.

The workspace system owns eligibility and historical credential use. Extend its [Shared-secret requirement](../../specs/workspaces/requirements/shared-secrets.md) and [design](../../specs/workspaces/system-design/shared-secrets.md#mcp-delivery-extension). Agents retain MCP catalog, selection, transport, and accepted-state ownership. Reconcile those existing contracts rather than creating a second feature specification.

## Decisions and scope

The maintainer has established direct MCP bindings, separation of management from use, and the three-phase boundary. The implementation adds two rules based on the existing owners: require workspace `secret.manage` for definition mutation, and fail the whole operation when a selected, transport-permitted bound credential cannot resolve. Both are implemented compatibility decisions to explain in upstream review; the reply did not explicitly settle the change to existing personal MCP failure behavior.

In scope: supported remote headers and local stdio environment bindings; task/session/profile/automation selections in their workspace; use attribution; current-role checks at delivery and later admission; automation preflight; management authorization; reference/deletion checks; localized settings and failure presentation; focused lifecycle and rendered evidence.

Deferred to steps 2 and 3: org ownership/access policy, central rotation across workspaces, shared profile credentials, and workspace-provided profile slots. Also excluded: a second assignment map, new MCP grants, credential conversion, process termination on revocation, new provider transports, shell environment forwarding changes, schedule activation, deployment, publishing, and real shared-dev experiments. The broader Search/Data example needs the later phases.

## Correctness claims and implementation shape

1. Only an eligible, attributable operation can obtain a bound value. The existing secrets service owns policy; the MCP callback receives trusted task/session/run/input context. No catalog-author or workspace-owner impersonation is allowed.
2. The existing selection snapshot remains authoritative. Exclusions, disabled state, transport policy, and name/collision checks run before credential delivery. Preflight shares this traversal in validation-only mode.
3. A released Shared value has a durable use record first. Existing task admission consumes that record, including after restart or selection removal. The record is conservative exposure evidence, not provider acceptance.
4. Credential failure prevents runtime/provider effects. Propagate through both `resolveDefinition` and `launchBuildExecutorRequest`; retain previous accepted state on failed live changes.
5. Management requires `secret.manage`; permission to select a tool or use its Shared credential does not authorize changing its destination. All catalog writers, including marketplace installation, use the same service boundary.
6. Restoring eligibility enables the next supported request to succeed when runtime/provider prerequisites hold. Role restoration alone neither schedules work nor advances accepted state.

`mcpconfig` owns composition and typed binding requests. `secrets.Service.ResolveWorkspaceValue` owns values and usage. Lifecycle owns admitted operation identity, retained execution metadata, delivery, and accepted setup. Task service owns prompt/terminal admission, including coordinator prompt actions whose scope is upgraded to `workspace.manage`. Backend composition wires the existing service after it is available. Automation validation restores its saved creator and passes the correct selection contribution. UI consumes existing metadata/decisions and native settings controls.

Keep `MCPSecretBinding` payloads, IDs, secret encryption, usage tables, and grants. Reuse `WorkspaceSecretUse.EnvKey` for an unambiguous namespaced MCP input. No schema, runtime, dependency, background worker, feature flag, or new settings panel is introduced. Verify the namespace remains distinguishable in usage display and never parse an untrusted input name as authorization.

### Complexity check

Changing only `RevealForWorkspace` to `ResolveWorkspaceValue` is smaller but cannot attribute task use, enforce later admission, stop the two current error-suppression paths, or protect owner-only destinations. Those gaps require the context and authorization changes. A separate MCP credential policy, use table, assignment entity, or per-automation grant system would duplicate existing owners and is unnecessary for this outcome. Share only the existing effective traversal for validation and delivery; defer any generalized credential framework.

## Reachable histories and evidence

The table records the original evidence targets. Current observations and limits are recorded in Verification results and work-order Results; planned rows alone are not executed evidence. Reuse existing harnesses; a test must reach the producer/writer/consumer boundary rather than fabricate the evidence it is proving.

| History and criterion | Expected observation; plausible wrong result | Verification boundary |
| --- | --- | --- |
| Owner binds Shared secret, then collaborator launches a repo-free selected MCP (`005.1-3`, `005.6`) | Receiver sees the synthetic header/env input; recorded actor is collaborator. Wrong: owner impersonation, personal-secret failure, or missing use row. | Real catalog save -> effective resolution -> real use insert -> mock-runtime/loopback MCP receiver; query durable rows and assert sanitized API/evidence. |
| Deliver, narrow policy, remove selection, restart services, then prompt/open terminal (`002.3-5`, `005.6`) | Collaborator denied and ordinary task read retained. Wrong: removing selection/restarting erases protection. | Deliver through production resolver; recreate services over the same fixture database; consume normal prompt and terminal authorizers without manually seeded use rows. Include coordinator prompt admission. |
| Owner-only secret on A's task; B requests supported idle reconfiguration (`005.3`, `005.5-6`) | Check B, deny before provider call, preserve accepted state. Wrong: cached A authority authorizes B. | Normal change notifier -> preparation -> provider spy. Exercise active-turn deferral and cancellation without bypassing lock ownership. |
| Eligible automation save, then creator loses access before run/retry (`005.7-8`) | Save writes no use; run rechecks creator and fails under existing failed-run rules. Wrong: save-time authority is cached, or grant/profile choice substitutes a credential. | Enabled-save/enable -> persisted automation -> native run/retry path -> delivery; include same-named profile input and valid control run. |
| Audit insert fails at launch, then storage recovers and caller retries (`005.5`, `005.12`) | First request creates no runtime/provider operation; second revalidates and can succeed. Wrong: logged warning, partial MCP set, or sticky failure despite restored prerequisites. | Inject only storage failure; normal launch must produce the row before receiver/provider observes a value. Clear fault; explicit retry exercises recovery. |
| Definition disabled/excluded/disallowed, then restored (`005.4`, `005.12`) | First request neither reveals nor audits its secret; next actual permitted delivery records use. Wrong: policy filter after secret release, or restoring selection never reaches delivery. | Existing selection snapshot and executor/provider policy; count resolver and runtime calls. No test-side invocation of a missing production transition. |
| Read-role user changes URL/command using a valid interlock (`AGENTS ...001.1`) | 403, unchanged definition revision, no secret reveal. Wrong: interlock or workspace reach treated as management. | Catalog and marketplace HTTP/service entry points with owner/collaborator/viewer identities; include definition created before this feature. |
| Manager rotates value, then next supported delivery occurs (`005.3`, `005.12`) | New delivery uses current value and authority. A process already holding a value is not claimed refreshed. | Normal secret update -> explicit supported new delivery; no restart/reload promise beyond provider capabilities. |
| Bind, force-delete, then resume; bind replacement and retry (`005.5-6`, `005.10-12`) | Deleted reference fails clearly; historical restrictions remain. Rebinding plus explicit retry uses replacement under current policy. | Normal reference/delete APIs and runtime path. Preserve the existing current-owner exception for admission after deletion. |

Expand table identifiers to their full IDs in test annotations when useful. Role matrix: owner/collaborator/viewer/removed member under both policies; also test ownership transfer and restoration, different workspace, absent actor under auth, and auth disabled. Lifecycle variants must include cold recovery, warm resume, reset, supported idle reconnect, and provider-deferred next-process application. Shared implementation is not proof that every entry path supplies identity.

## Compatibility matrix

| Shape | Intended behavior | Evidence and fallback |
| --- | --- | --- |
| Remote SSE/streamable HTTP header, permitted transport | Current-actor resolution and attribution | Resolver + lifecycle + loopback receiver. Unsupported transport remains filtered before reveal. |
| Existing executable/managed npm stdio env | Same policy via existing MCP materializer | Resolver/lifecycle tests plus existing materialization harness. Executable/package prerequisites remain unchanged. |
| ACP supported reconnect | Prepare as operation actor; advance accepted state only on success | Existing MCP reconfiguration harness, including cancellation and failure. |
| CLI project configuration or unsupported reconnect | Apply at actual next process start; preserve desired/deferred state | Existing project/reset/retained-execution tests. No invented live-reload support. |
| Automation, no repository | Compose profile/automation and actual target context; saved creator authority | Validator + native launch history; existing profile/compute admission still required. |
| Workspace-less probe/legacy profile | Cannot obtain catalog Shared binding | Explicit negative test; preserve existing personal legacy semantics without fallback to Shared values. |
| Auth disabled | No new Shared ownership or account requirement for existing personal flows | Existing synthetic identity behavior plus compatibility regression. |

## ASCII UI preview

`UI-01: MCP credential binding`, Settings > Workspace > MCP > definition, manager view. Applies to `AC-WORKSPACES-SHARED-SECRETS-005.9`. Desktop aligns the input, picker, and remove button in one row. Phones stack the fields in the scrolling form with 44px targets. Long selected names truncate inside the picker. The dropdown wraps full options and the ownership and policy text stays below the picker.

```text
Input name       Secret reference
[Authorization]  [portal-dev                          v]  [Remove]
                  Shared / Owner and collaborators
Bound credentials are available inside the task executor.
                                             [Save changes]
```

Phone stack:

```text
Input name
[Authorization                         ]
Secret reference
[portal-dev                          v]
 Shared / Owner and collaborators
[Save changes                          ]
```

`UI-02: MCP definition, non-manager`: retain readable definition metadata; replace editing/install/delete controls with localized read-only status. Existing authorized task/session selection remains available on its own surfaces.

```text
Portal MCP                         [Read only]
Shared / Owner and collaborators
```

`UI-03: credential unavailable`: show safe MCP/input context in the existing failure surface. Preserve missing-reference rows in editors. For a failed live update, do not imply the previous accepted setup was replaced.

```text
Portal MCP: Authorization is unavailable to this account.
MCP changes were not applied.
```

Control order and read-only/error distinctions are requirements; illustrative wording is localized during implementation. No new navigation or save mechanism is proposed. Secret deletion conflicts also name the MCP/input using the existing reference presentation.

## Tests and work orders

| Order | Work order | Result and principal tests |
| --- | --- | --- |
| 1 | [Protect catalog configuration](task-01-protect-catalog.md) | Management and reference boundaries; extend `catalog_test.go`, handler/marketplace and `secret_references_integration_test.go`. |
| 2 | [Deliver and admit Shared MCP use](task-02-runtime-delivery.md) | Runtime context, use writer, effects and admission; extend `resolve_effective_test.go`, lifecycle launch/reconfiguration/shared tests, and task admission tests. |
| 3 | [Validate automation MCP credentials](task-03-automation-validation.md) | Creator preflight and native runs; extend `automation_credential_validator_shared_test.go` and existing automation selection/credential launch harnesses. |
| 4 | [Expose policy and cover user journeys](task-04-ui-and-journeys.md) | Labels, permissions, failure presentation, public docs, auth desktop/mobile and repo-free MCP receiver journey. |

Current statuses and evidence live in each work order. The original [workspace Shared secrets](../workspace-shared-secrets/plan.md), [workspace MCP](../workspace-mcp-configuration/plan.md), and [automation MCP selection](../automation-mcp-selection/plan.md) packages remain historical evidence; do not copy their passing results into this package or reopen unrelated tasks.

## Execution and verification

Read the work order, linked contracts, scoped instructions, and representative tests first. Use focused regressions while iterating. Run stable integrated affected-package checks once in Task 04; repeat only when later changes invalidate evidence. Exact commands live in each work order.

Existing auth fixtures provide isolated users and backends. Extend their desktop `auth` and phone `mobile-chrome` projects; do not develop against shared-dev. For Kubernetes transport acceptance, add a targeted case to the existing disposable Kind/container harness when feasible; record it separately from generic runtime tests. Validation does not apply shared-dev configuration or trigger production/shared-dev automations. A later live pilot requires its own authorization and source-controlled configuration procedure.

Before runtime work relies on the old admission guard, establish the deliver -> real insert -> recreated service -> prompt/terminal denial history. If the guard's action/identity coverage is insufficient, repair that boundary in Task 02 before building automation work on it. Before writing the automation check, establish how target-mode selection context is produced; use the actual run target and preserve existing frozen contribution semantics. Revisit the request contract if preflight cannot represent it without inventing selections.

## Risks and decisions to retain

- An existing selected personal credential failure will now block launch instead of silently dropping an MCP; explain this explicit compatibility choice before landing.
- Existing read-role catalog writers will lose mutation access. All mutable fields need protection because URL/command changes can redirect a credential.
- The raw MCP resolver is built before Shared-aware service wiring. Incomplete wiring must not quietly restore personal/unscoped resolution.
- A use row proves release by Kandev, not successful server connection. Failed later operations can legitimately retain rows.
- Revocation does not terminate an active turn or recall a previously delivered credential. Re-granting permission requires a supported subsequent operation before new setup can be claimed applied.
- No schema change is expected. If implementation needs a migration or a second state owner, revisit this design before dependent work.

## Verification results

PR remediation implementation and local scoped verification are complete. Existing fixtures and work orders cover:

- Task 02: settle MCP preparation failures as known-unsent before the correlated failure callback; cover runtime- and caller-admitted initial delivery. Extend launch failure controls to non-secret resolver errors.
- Task 03: omit creation templates for existing normal-task targets and ignore stale continuation pointers under new-task policy.
- Task 04: reveal newly arriving credential errors despite existing attention state, preserve manual collapse during edits, await causal browser responses, and check denied-run detail after reload.
- Correct the existing design mapping table, Shared-only audit wording, and transport-before-secret sequence. Record the previously missing specification-linter test result.
- Retain the documented conservative audit boundary: a Shared value returned by the secrets resolver keeps its use row even if later preparation aborts. A use row is not evidence of provider acceptance. Do not add a staged delivery ledger or delete exposure history.

The original implementation results below remain historical evidence for unchanged paths.

### PR remediation results

The new target-selection, initial-settlement, and disclosure assertions first failed against the previous implementation. Focused race checks passed for lifecycle (13.822s), backendapp (4.156s), and orchestrator (3.924s):

```bash
GOCACHE=/private/tmp/kandev-shared-mcp-go-cache TMPDIR=/private/tmp GOMAXPROCS=2 mise exec -- go -C apps/backend test -p=2 -trimpath -tags fts5 -race ./internal/agent/runtime/lifecycle ./internal/backendapp ./internal/orchestrator -run '^TestUndeliveredInitialPrompt|^TestSharedMCP|^TestAutomationMCPCredential|^TestAutomationCredential|^TestCredentialValidator|^TestUndeliveredPromptDispatch$' -count=1 -timeout=3m
mise exec -- pnpm --dir apps/web exec vitest run components/automations/automation-agent-tools-section.test.tsx components/automations/automation-credentials.test.tsx
```

Both frontend files passed (16 tests). Full web lint and canonical typecheck passed. Changed-Go lint passed with zero issues. `python3 scripts/lint-spec-files.test.py` passed all 36 tests; specification validation and all-spec lint passed. The fresh managed desktop run passed all four cases (35.9s), and the freshness-checked phone run passed all four cases (36.9s), including denied-run detail after reload and causal settings waits; Task 04 records the commands. The disclosure change is shared state behavior with no viewport-specific layout or interaction change; its focused rendered regression proves reopening and manual collapse.

The contribution scope review found no unnecessary production, test, or document changes after trimming reviewer-provenance prose. No public-guide change is needed: remediation restores the existing continuation and failure contracts. Final-head combined-tree validation, hosted checks, and automated-review dispositions are tracked in PR #5773; local success does not establish merge readiness.

### CI fixup verification

All five failing browser cases reproduced on the CI merge revision with retries disabled. The taskless Office cases failed at prompt preparation because the run had no task-session ID. The settings tests matched two fields with the same label.

Prompt preparation reads MCP state only for executions with a task-session ID. The two settings tests select the named environment and secret binding groups. This restores the existing Office and settings behavior.

The lifecycle race check passed. All 13 browser cases passed with retries disabled, including the five CI regressions and eight authenticated Shared MCP cases.

```bash
GOMAXPROCS=2 go -C apps/backend test -p=2 -trimpath -tags fts5 -race \
  ./internal/agent/runtime/lifecycle \
  -run '^Test(PreparePromptMCP|UndeliveredInitialPrompt|SharedMCP|MCPSessionExclusion|NativeAsync)' \
  -count=1 -timeout=3m
CI=true KANDEV_E2E_STRICT_WS=1 scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:raw \
  --project=chromium --project=auth --project=mobile-chrome \
  e2e/tests/office/taskless-routine-session.spec.ts \
  e2e/tests/office/taskless-routine-permission.spec.ts \
  e2e/tests/settings/workspace-mcp-configuration.spec.ts \
  e2e/tests/settings/mobile-workspace-mcp-configuration.spec.ts \
  e2e/tests/auth/mcp-shared-secrets.spec.ts e2e/tests/auth/mobile-mcp-shared-secrets.spec.ts \
  --grep 'Office taskless routine|preserves arguments and configures values|Shared MCP (phone|desktop)' \
  --retries=0 --reporter=list
```

### QA follow-up verification

The desktop regression checks alignment after the Shared policy appears. The 320px phone regression checks that the long selected name fits inside the 44px picker and that the policy remains accessible. The full name remains available in the picker options.

The authenticated journeys verify manager save, collaborator read and selection, usage attribution, deletion conflicts, and a denied automation firing followed by a successful firing after access is restored. The failed run shows the credential error before and after reload. Desktop and phone checks verify both application timings in the deferred notice.

All 74 focused frontend tests and the 10 screenshot journeys passed. Web lint, type checking, locale parity, and specification validation passed. The browser runs used a fresh web build and the existing verified backend binaries. Locale generation updated the modification time of an identical backend file, so the browser runs skipped the timestamp check after confirming the backend source diff was empty.

The screenshots use disposable workspaces and synthetic credentials. The deferred and failed MCP application notices use fixture responses. Backend lifecycle tests cover prompt-time application separately.

### Original implementation results

Implementation and scoped verification are complete on local macOS arm64 with the pinned Go 1.26.0 toolchain and single-worker managed browser runs. Broader repository checks are not all green; the limits below are separate from the feature evidence.

| Check | Observed result |
| --- | --- |
| Full race-enabled package checks | `mcpconfig` 4.570s, `mcpconfig/registry` 1.630s, settings handlers 5.012s, settings store 3.163s, secrets 2.702s, task service 252.703s, orchestrator 366.289s, backendapp 497.817s, and automation 12.391s passed. These are completed package results across the aggregate and targeted reruns, not a clean single aggregate run. |
| Lifecycle credential and public recovery regressions | Final focused race command below passed (33.794s). New Shared MCP authority, effects, pending-prompt, actor restoration, automation preflight, and safe-context cases passed. |
| Desktop/phone | Final four new desktop cases passed after a fresh managed build; final eight phone cases passed using freshness-checked artifacts. Four original desktop Shared-secret cases passed earlier. See Task 04 for exact commands and evidence boundaries. |
| Frontend | Final 78 tests in eight files passed; full web lint, canonical `pnpm run typecheck`, localization/parity, and changed-file lint passed. Prettier checked all 36 touched/new frontend files without edits. |
| Static/docs | Changed-Go lint's nesting violation was flattened and the affected package rescan passed with zero issues; other analyzed packages were unchanged. All 52 changed Go files passed gofmt checks. Harness lint (207 files), architecture lint, specification validation (485 decisions/2238 specifications), all-spec lint, 57-page public-doc validation, and diff checks passed. The documentation-coverage preflight covered all four work orders. |
| Contribution scope | Removed optional historical-plan backlinks, session-specific process/internal-guidance prose, and superseded test proposals. Required requirements/design/plan/work orders and both public-guide changes remain. No unrelated production refactor, generated artifact, schema change, or dependency change is included. |

Final lifecycle command from `apps/backend`:

```bash
GOCACHE=/private/tmp/kandev-shared-mcp-go-cache TMPDIR=/private/tmp GOMAXPROCS=2 mise exec -- go test -p=2 -trimpath -tags fts5 -race ./internal/agent/runtime/lifecycle -run '^TestSharedMCP|^TestAutomationMCPCredential|^TestFailedSessionMCPCredential|^TestManager_(ResetAgentContext|RestartAgentProcess)' -count=1 -timeout=3m
```

Full-package race checks used `go test -p=2 -trimpath -tags fts5 -race -count=1` with the package groups above. Physical `TMPDIR=/private/tmp` resolved the macOS `/var` alias failures; a task-local cache isolated later checks after disk exhaustion and concurrent shared-cache eviction interrupted builds. Resource failures are not counted as passing checks.

Remaining broad-check limits:

- The full lifecycle package hit its cumulative ten-minute limit while `TestRemoteWorkspaceSCPLocators` had run for only one second. Its isolated control completed. The wider MCP/Shared subset reported SSH controller teardown `operation not permitted`; ten repeated exact-base controls reproduced it on `origin/main` `abcb68da6b6dbb427ee4148b3ede5e538691bb31` (7/40 subtests), as did the current branch (4/40), with no body assertion failures or race reports. A separate missing-checkout recovery failure (`cd: /dev/fd/3: Not a directory`) also reproduced on that exact base. No filesystem/process safeguards were weakened, and the full lifecycle suite is not claimed green.
- Classic root `make typecheck` exhausted the Node heap at default and 8 GiB limits. The canonical web typecheck (`tsrs`) passed; the root aggregate remains failed.
- The full web unit run was stopped after disk exhaustion. Isolated unchanged tooling suites reproduced two failures (`vitest-ci-sequencer.test.ts` runner integration and `native-catalog.test.ts` native IDs), with 29 passing tests. Their fixtures, implementations, configuration, and dependency lockfile are unchanged; no unrelated tooling repair is included.
- `make test-cli test-scripts` passed all five CLI tests, then the script target stopped at the unchanged `dev-prod-db-path.test.sh` Windows Make-variable-home expectation. The script target is not claimed green.
- Hosted CI, upstream acceptance, Kubernetes-specific transport, actual provider connection/tool invocation, release, and deployment remain unverified. PR #5773 includes commit-pinned HTTPS screenshots and discloses both compatibility changes; resolving issue #5728's later phases is outside this package.


## Execution refresh: December 7, 2026

Fast-forwarded the working branch from the original baseline to fresh `origin/main` `abcb68da` before production edits. PR #5754 (`17cba537`) adds inventory-verified, purpose-bound service runtime credentials (`runtime_secrets.go`, `runtime_launch_secrets.go`), resolved through a synthetic runtime context. That context is only for service-owned agentctl/bootstrap/control secrets; it must never flow into MCP binding resolution. Retain current admitted actor/creator authority for user credentials. Add an opposite-outcome regression: service runtime reconnection can succeed across authorized users while the same operation's owner-only Shared MCP input is denied. Keep those contexts independent, including cold recovery and retained environment paths.

PR #5751 routes plugin executor terminals through agentctl, and current main includes its follow-up terminal changes. Verify Shared admission at the task/environment boundary before the new terminal consumer; do not duplicate credential policy inside the remote transport. Release 0.107.0 and the Office project/worktree changes do not alter the Shared MCP binding model. No schema or ownership change is needed to adapt this plan.

Validation uses isolated local fixtures. Deployment and live shared-dev verification are outside this package.

### Integrated refinements

- Reset/restart restore only the persisted executor actor through existing admission. Service runtime recovery remains separate. Background MCP notifications defer credential delivery to the next admitted prompt/process operation rather than retaining an editor or launch-owner identity.
- Automation preflight uses the actual task **and session**, including exclusions, for continuation/reserved retry; an explicit empty target prevents stale saved pointers affecting a new task. Candidate edits validate their new or cleared contribution.
- Live credential failures persist safe structured MCP/input context in the existing summary field under the new failure code; localized UI consumes only those fields and retains the previous accepted-setup explanation.
- Native automation browser evidence uses saved automation, revoked policy, a real admitted failed run before task creation, restored policy, and a fresh explicit **Run now** firing. There is no separate manual retry API for that preflight failure. Reserved automatic retry selection context is checked independently; no new retry API is introduced.

### Evidence boundary refinement

The original receiver row is verified through complementary boundaries: real catalog/Shared-service resolution and durable use insertion; a loopback request using that output; native authenticated repo-free task/automation launch; existing ACP header/env conversion and downstream materialization checks. The transport implementations are unchanged. This is sufficient to verify credentials enter existing delivery formats without a new provider harness. It does not establish an actual provider connection or successful MCP tool invocation.

The reset/restart regression uses a test-owned executor-admission seam that reads the actual persisted session actor; it proves the public lifecycle entry invokes admission and propagates restored authority, while existing task-service tests cover production admission. It is not a complete process-restart experiment. The historical-admission fixture recreates the secrets service over SQLite, retaining the task service and DB handle; do not describe it as restarting the whole backend.

Docker is available, but the existing Kind fixture is auth-disabled and seeds through the unauthenticated API client. It does not represent Shared ownership or independent caller identities. Adding a combined authenticated Kubernetes fixture would be a separate harness change, so no Kubernetes-specific acceptance result is claimed. Local runtime/admission and unchanged transport checks remain the bounded evidence; a real Kubernetes/provider pilot is outside this execution.
