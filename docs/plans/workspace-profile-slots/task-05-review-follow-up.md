---
id: "05-review-follow-up"
title: "Address exact-head AI review feedback"
status: done
wave: 5
depends_on: ["01-slot-contract", "02-environment-delivery", "03-provider-delivery", "04-settings-journey"]
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-PROFILE-SLOTS-001
  - REQ-WORKSPACES-PROFILE-SLOTS-002
  - REQ-WORKSPACES-PROFILE-SLOTS-003
  - REQ-WORKSPACES-PROFILE-SLOTS-004
acceptance_criteria:
  - AC-WORKSPACES-PROFILE-SLOTS-001.1
  - AC-WORKSPACES-PROFILE-SLOTS-001.3
  - AC-WORKSPACES-PROFILE-SLOTS-002.2
  - AC-WORKSPACES-PROFILE-SLOTS-002.4
  - AC-WORKSPACES-PROFILE-SLOTS-002.5
  - AC-WORKSPACES-PROFILE-SLOTS-003.3
  - AC-WORKSPACES-PROFILE-SLOTS-004.1
  - AC-WORKSPACES-PROFILE-SLOTS-004.3
system_design:
  - ../../specs/workspaces/system-design/workspace-profile-slots.md
---

# Task 05: Address exact-head AI review feedback

## Summary

CodeRabbit completed its full review of PR #5796 at `2268de6daccbb54b8b2bd4884e8fa1a10259e80f` on December 9, 2026. Capture includes the aggregate review, eleven inline threads, and overflow comments; duplicate reports share one correction. Claude and OpenCode workflows were skipped, not completed reviews. Required-status policy remains unavailable to this contributor. The user authorized planning, implementation, additive commits/push, and PR updates once available AI reviews finish.

## In scope

1. **Profile declaration writes:** add `removed_workspace_secret_slot_ids` update intent for saved env-slot rows omitted from a replacement. Existing literal omission remains unchanged. Native Agent and Executor update owners capture their expected credential-source snapshot and compare it with committed source fields under existing profile locks. A stale source snapshot is rejected; unrelated field changes do not require a broad timestamp fence. Copies/recreation still mint identities. Browser request builders and save-response reconciliation must carry removal/conversion intent and invalidate retired IDs without overwriting later edits.
2. **Binding writes and projections:** identify an authorized failing slot using a safe `slot_id` error, without secret IDs/names or policy internals. Preserve 400 validation, 403 denial, 404 missing workspace, 409 revision conflict, and 5xx unexpected failures. PATCH returns committed acknowledgements for changed slots; the UI merges them and refreshes the view/catalog separately. A failed refresh cannot turn a committed write into a rejection. Compute bound/unavailable state for every authorized reader while keeping credential identity manager-only. Exclude soft-deleted Executor parents from active secret references. Serialize first Executor binding with both guarded and plain profile deletion using the existing parent ownership lock before workspace binding admission; keep lock ordering deterministic and retain historical exposure.
3. **Runtime boundaries:** apply native effective provider filtering in automation and resume before looking up unused inputs. Fresh fill-missing launch validates required slot availability before honoring an existing caller value, preserving the established bound-input precedence and avoiding false delivery records for discarded values. Shared validation-only resolution rejects unusable values before terminal teardown, without value release/exposure writes. Local and remote Docker workspace promotion replaces only its owned session helper and preserves sibling helpers and the shared container; ordinary stale-container cleanup retains its contract.
4. **Kubernetes recovery:** healthy reattachment uses recorded exposure/admission and does not resolve or record the current binding. Resolve current definitions only when reconstructing a missing session-Pod auth volume. A task-owned controller rebuilds only control credentials: skip session-input lookups and exposure because those values are not sent to this file. Record nonsecret original required-slot provenance in native inventory solely to refuse unsafe legacy fallback when its profile disappears; current authorized declarations remain the binding authority. If reconstruction first adds required keys to older inventory, persist their union before auth-file release through the existing checkpoint or a narrow exact-row metadata CAS on the native ExecutorRunning owner; failed persistence prevents delivery, and same-execution completion retains the union. Deleted legacy no-slot inventory retains its recovery behavior. Explicit source conversion/removal must not restore a retired credential through a legacy reference.
5. **Settings and evidence:** eliminate reverted draft entries; preserve draft identity through conflicts and source/recipient save races; clear manager metadata on denial; allow removal-only saves after transient catalog failure; enforce the existing 200-change atomic batch limit; identify/focus the affected row; register shared save/navigation/discard ownership; use native settings routing and compatible grouping; distinguish unbound/unavailable/metadata-loading states; show redacted read-only automation conflicts. Strengthen receiver/exposure and E2E oracles, isolate the automation fixture, and always release intercepted requests. Correct work-order selectors, literal-command result records, and the combined admission-checker design reference.

## Approach and sequence

Keep the native profile, secret, binding, executor, and settings owners. Explicit removal IDs and source snapshots close demonstrated intent/race gaps; a second source registry, generalized merge framework, distributed transaction, or broad updated-at fence is unnecessary. A small nonsecret recovery provenance marker closes the missing-profile ambiguity without persisting secret choices.

First establish behavioral failures at the owning boundary. Implement profile intent/persistence and UI acknowledgements together, runtime changes independently, and binding service/HTTP/reference changes in the primary session. Integrate on stable inputs before two independent Ship correctness/evidence reviews; assess complexity as part of those changes and add a focused simplicity review if needed. Preserve the existing predecessor lessons and all historical exposure/CAS/ownership invariants.

## Verification

Use focused Go race regressions for profile omission/concurrent source changes, Shared validation-only content, fresh caller-env launch, actual promotion child receipt and sibling isolation, effective auth-mode filtering, healthy versus reconstructed Kubernetes recovery, safe atomic binding field errors, HTTP status/JSON behavior, and exposure after background resume. Use independent PostgreSQL connections/barriers for first-binding versus profile-delete winner orders; include the existing binding persistence and authorization-after-wait methods in selectors.

Run affected frontend hook/profile-reconciliation/automation tests, native typecheck/localization/lint, and the maintained desktop/phone slot journeys. Run the automation journey alone on a fresh fixture. Rebuild native managed-browser artifacts after backend/UI changes. Capture fresh affected UI screenshots if the rendered result changes. Repeat a bounded managed-PVC local Kind acceptance for changed recovery behavior when the integrated source is stable; keep legacy emptyDir limits separate.

Run changed-Go lint, SQL guard when persistence code changes, spec/document validation, whitespace checks, and normal commit hooks. Do not repeat the unrelated 50-minute failed full backend run merely to renew its known failures. The previous root typecheck failure, twenty-nine failed Go packages, unreached root web/CLI/script stages, incomplete broad browser run, and unavailable hosted workflows remain explicit unless new evidence changes them.

## Results

Implementation and focused regressions are present. Independent review identified an in-flight Reload ownership race and background full-profile writers missing source expectations; both have additional failing/passing regressions and completed targeted reassessment. Independent correctness, evidence, and simplicity reviews have no remaining findings in their reviewed scopes. Changed-Go lint (79 files), SQL guard, public docs/spec validation, and native/web builds passed. The final control-only auth correction then passed its focused race selection, changed-file lint, and a fresh native backend build. The local documentation coverage evaluator accepts all five work orders with their complete referenced documents. The managed desktop and 320px phone journeys passed 3/3 each; the automation journey passed alone on fresh fixtures on both viewports. Fresh shared-save screenshots were inspected, compressed, and anonymously verified after publication to the dedicated fork media branch. The final bounded Kind check passed the separate healthy, control-only reconstruction, and fresh-session delivery histories below. Existing repository-wide failures and unavailable hosted evidence remain explicit; this completes the collected fix batch, not merge readiness.

### Feedback disposition

The December 9 contributor fixup addressed the two remaining Greptile threads and three related lifecycle/settings findings. Focused Go regressions passed for Docker promotion, workspace-slot delivery, and prepared-session start; the two affected web suites passed 22 tests. These fixes preserve the current requirements and system-design contract, so no spec change was needed.

The [CodeRabbit review](https://github.com/kdlbs/kandev/pull/5796#pullrequestreview-6259911264), its inline threads, and its overflow comment are the collected batch. Duplicate reports are addressed by the same owning repair.

| Feedback | Implemented disposition |
| --- | --- |
| Omitted-slot replacement; stale provider/environment source snapshots | Explicit removed IDs plus native source-only fencing. Native read/create/update producers retain expectations for background writers and reused models. |
| Executor validation classification; HTTP handler coverage and status mapping | Existing invalid-config category; registered native route tests; safe 400/403/404/409/500 responses. |
| Conflicting/unavailable input identification; committed save versus catalog error | Safe authorized slot ID and atomic rejection; changed-only committed acknowledgements, with separate client refresh. |
| Non-manager unavailable projection; references under deleted Executors | Availability checked independently from metadata visibility; live-parent reference index. |
| PostgreSQL first binding versus hard profile deletion | Shared parent ownership lock, both plain and guarded deletion, both winner orders and unrelated-row preservation. |
| Automation provider selection; resume suppression | One native auth/proxy selection; early slot filtering and final filtering after defaults; unrelated required-input controls remain. |
| Fresh caller-env bypass; unusable Shared preflight | Validate required slots before fill-missing precedence; reject blank/NUL during validation without exposure/value release. |
| Docker sibling teardown | Exact owned helper deletion for workspace promotion; ordinary stale-container stop retains its contract. |
| Remote Docker promotion stops sibling commands | Use the remote session's forwarded control endpoint to delete the owned agentctl instance; reconnect through its recorded target when needed, while preserving the shared container. |
| Workspace provider key is lost when creating a profile | Send workspace-source intent so the backend creates a fresh slot for the new profile; omit a copied slot ID. |
| Unbound provider slot is checked after environment delivery | Validate the selected provider slot before resolving environment credentials; regression confirms no credential-use record or runtime instance on rejection. |
| Command-less prepared helper resolves executor credentials | Select full launch promotion before configuring the helper; regression confirms no profile-env resolution or staging on this path. |
| Binding endpoint hides workspace denial as 404 | Treat the binding endpoint's 404 as permission loss and clear cached manager choices and metadata. |
| Healthy Kubernetes reattach; deleted legacy profiles; false current-binding exposure | Resolve only for missing-auth reconstruction; historical admission on healthy attach; no session-input resolution/exposure for control-only auth rebuilds; nonsecret required-key provenance with durable pre-write fence and stale-snapshot retention. |
| Reverted/denied/oversized/removal-only drafts; missing catalog metadata | Reverted choices removed, denial clears manager projection, atomic limit enforced, transient-catalog unbind allowed, server state owns availability. |
| Shared save/navigation; settings link; older Map support; read-only states | Native shared contributor and routing; insertion-ordered compatible grouping; explicit unbound/unavailable states. |
| Env/provider response races; redacted automation conflict | Preserve later conversion intent and clear retired IDs; display persisted redacted conflicts read-only. |
| E2E false-positive identity checks, interception cleanup, fixture dependence | Require assigned IDs, release/unroute in finally, independently seed automation Shared credential. |
| Receiver/exposure false-positive checks | Distinct readable legacy decoy; count every executor attempt; require a new attributed background-resume exposure record. |
| Work-order selectors/results and combined admission name | Real test paths/selectors; literal-command capture gaps explicit; design names AuthorizeTaskSecretUse. |

### Executed focused evidence

The CI follow-up limits helper replacement to current or previously delivered workspace slots. Prepared launches retain their description before promotion. Kubernetes task controllers restore their auth volume without rewriting the task environment inventory. The Settings catalog snapshots and the distinct Profile Credentials icon match the Settings contract.

- The failing Kubernetes restart and reconnect cases and the prepared session promotion cases passed with the Go race detector. The cold provider-slot rejection test also passed with zero credential-use records.
- `GOFLAGS=-trimpath node --test scripts/settings-contract-ci.test.mjs` passed (3 tests).
- `pnpm --filter @kandev/web exec vitest run components/app-sidebar/sections/settings/settings-menu-branches.test.ts lib/settings/workspace-settings-tabs.test.ts` passed (39 tests). Web lint and type checking passed.
- Playwright passed with retries disabled for the two local workspace source cases, tokenless Remote Docker recovery, the phone workspace move retry, and the three workspace slot journeys on each viewport.

The next CI run also exposed a Claude Monitor test fixture issue. A worker restart cleared its one-time mock provider settings. The desktop and phone specs now keep those settings for the lifetime of the suite. A forced restart reproduced the profile creation error before the change and passed after it. The fixture environment unit suites passed 15 tests.

Browser QA opened Profile credentials from Workspace Settings and checked binding, explicit removal, conflict recovery, read-only access, profile sources, and the automation choice warning. The shared searchable popover and phone bottom drawer retain one scrollable list. Full credential names wrap inside that list, the trigger announces its current choice, and selecting it again leaves the saved binding intact. The optional key guidance appears only with a direct provider secret.

- Playwright passed all three workspace slot journeys on desktop and at 320px with retries disabled. The binding journey also checked keyboard and touch selection, focus return, complete option names, and the critical accessibility scan.
- Vitest passed 27 focused settings, binding, and provider payload tests. Web lint, type checking, and the E2E web build passed.

The contributor-fixup checks passed:

- `GOFLAGS=-trimpath go test -v -run '^Test(DockerWorkspacePromotion|RemoteDockerWorkspacePromotion|WorkspaceProfileProviderSlot|WorkspaceProfileSlot)' ./internal/agent/runtime/lifecycle`
- `GOFLAGS=-trimpath go test -v -run '^Test(ExistingWorkspaceStart_|WorkspaceProfileSlot)' ./internal/orchestrator/executor`
- `pnpm --filter @kandev/web test -- --run 'app/settings/agents/[agentId]/agent-save-helpers-provider.test.ts' 'hooks/domains/settings/use-workspace-profile-bindings.test.tsx'` (22 tests)

- HTTP/service/backend wiring race tests passed: 2.809s / 2.896s / 5.374s, including atomic field failures, eligibility storage errors, committed acknowledgements, reader safety, active references, and a new resume exposure ID.
- SQLite/PostgreSQL binding persistence, authorization-after-wait and deletion-order race selection passed: 7.941s.
- Native Agent background resolver/reconciler/model-reuse regressions first failed, then passed with the existing compatibility controls (lifecycle 3.768s / controller 2.108s / store 2.000s). Final independent-connection Agent/Executor source-fence PostgreSQL checks passed (1.797s / 2.853s).
- Final six-suite frontend integration passed 78 tests. The subsequent conflict/reload/retry rendered regression passed with the 19-case hook/rendered suite. Six earlier focused frontend suites passed 52 tests; four native editor suites passed 62 tests. The later stale-Reload/write repair passed 18 hook/rendered cases after two intentional behavioral failures. Native frontend typecheck, lint and localization checks passed.
- The corrected grouped provider recipe passed on review source (lifecycle 3.471s, backendapp 3.888s, hostutility 1.727s; controller/orchestrator had no selected tests). Full adjacent remoteauth/llmproxy race suites passed (1.950s / 10.544s). Relevant runtime race selection, final Managed/Executor/proxy/resume selection, full secrets race tests, and SQLite/PostgreSQL required-key CAS/union/stale-writer controls passed. Native child delivery, Docker control ownership, healthy worker history, reconstructed auth-file writes, and failure-before-write are distinct checks; the reconstruction fixture intentionally ends without adopting a running Kubernetes child.

Raw current-run receipts are under /tmp/kandev-pr-publication and /tmp/kandev-runtime-*. Initial Agent/Executor PostgreSQL runs were reported from tool outputs without saved files; those are a capture gap. The final source-changing producer repair required and has separately saved current PostgreSQL receipts. Intermediate build failures during parallel source edits are not passing evidence.

### Final browser acceptance

Managed-host capture runs passed all three maintained journeys on desktop (19.8s) and a 320px phone (24.9s), including loaded-route critical-Axe assertions. The automation conversion/removal journey also passed alone on fresh desktop (10.0s) and phone (10.4s) fixtures. New row-level conflict errors required selecting the containing alert explicitly, and shared save recovery correctly uses **Retry save** after a rejection; selectors now accept either native save action. The rendered regression proves Reload retains the pending choice and retry submits the refreshed revision. No production change was needed for those selector failures.

### Final local Kubernetes acceptance

The final backend build was frozen into `/private/tmp/kandev-slots-review-ikofnph2/bin` (kandev SHA256 `463ce80fd1497cf4c0280856b7c2edd33535b9983cba34d3cf96df4c36e23a38`; combined backend diff against `2268de6d` SHA256 `cd46e855b6e7e2e24701c70e58b7494e31189d412f7ebcdb48287b55a7f020e6`). The disposable ARM64 Kind 0.33.0/Kubernetes 1.36.1 managed-PVC fixture used native authenticated API/WS operations, isolated backend storage/ports, and matching helpers; no runtime database rows or recovery gates were injected.

- Fresh repository-free Search and Data tasks received their distinct A values in actual mock-agent process environments and native PTY children; correct-value status was 0, wrong-value control 41.
- After Search bindings changed to B and the backend restarted over the same database, healthy sessions retained A, with zero B use records and unchanged agent/container/Pod/PVC identities.
- Removing only Search auth.env and restarting its owned main container established the native missing-auth marker. The rebuilt backend recreated control auth and removed the marker; both B session-secret use sets remained zero. This is control-file reconstruction, not session credential delivery.
- A distinct native fresh Search session on the same task/environment received B in both the actual mock-agent environment and PTY; wrong-value status remained 41. Each B secret gained exactly one use attributed to that new session. Search retained Pod/PVC UIDs; Data retained A and all process/container/Pod/PVC identities.

Original-session recovery after loss of the helper instance remains guarded. Source inspection confirms the pre-existing Kubernetes rule that NoMatchingInstance is not proof of a stopped owner; no broader automatic recovery, StateLayout correction, or guard bypass was introduced. The initial pre-fix run conservatively recorded an Executor B use for a control-only write; the focused regression failed before correction, and the fresh final fixture proves zero B uses at that boundary. The native auth-writer regression separately proves current credential bytes/exposure for legacy session Pods, including the opposite control-only case (race selection 3.929s).

Native archive acceptance and cleanup are separate observations: in the diagnostic phase both archive requests were accepted, but the guarded Search resources required exact-UID fixture cleanup while Data cleaned up natively. Disposable infrastructure teardown is operational cleanup, not evidence that guarded native archive cleanup succeeded. Raw final receipts use `*-final.log` under the fixture root; prior-phase evidence is preserved separately.
