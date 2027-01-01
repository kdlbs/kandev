---
status: current
system: platform
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-001
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-002
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-003
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-004
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-005
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-006
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-007
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-008
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-009
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-010
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-011
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-012
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-013
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-014
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-015
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-016
---

# Verification workflows system design

## Purpose and boundaries

Extend the [existing platform verification design](agent-verification.md). Local controls own disposable resources and evidence. Keep orchestration in repository skills and scripts.

## Requirement mapping

- REQ-PLATFORM-VERIFICATION-WORKFLOWS-001 maps to [Record evidence and resume safely](#record-evidence-and-resume-safely).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-002 maps to [Compute eligibility consistently](#compute-eligibility-consistently).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-003 maps to [Operate disposable verification instances](#operate-disposable-verification-instances).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-004 maps to [Drive and inspect user actions](#drive-and-inspect-user-actions).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-005 maps to [Prove the three pilot journeys](#prove-the-three-pilot-journeys).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-006 maps to [Cover all supported user surfaces](#cover-all-supported-user-surfaces).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-007 maps to [Select risk probes and recover](#select-risk-probes-and-recover).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-008 maps to [Publish local evidence per criterion](#publish-local-evidence-per-criterion).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-009 maps to [Maintain coverage as the application changes](#maintain-coverage-as-the-application-changes).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-010 maps to [Continue authorized work](#continue-authorized-work).

- REQ-PLATFORM-VERIFICATION-WORKFLOWS-011 maps to [Check repository handoffs](#check-repository-handoffs).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-012 maps to [Verify independent review](#verify-independent-review).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-013 maps to [Phased verification scenarios](#phased-verification-scenarios).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-014 maps to [Phase-aware dependencies, diagnostics and split identity](#phase-aware-dependencies-diagnostics-and-split-identity).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-015 maps to [Blocker continuation and gate authority](#blocker-continuation-and-gate-authority).
- REQ-PLATFORM-VERIFICATION-WORKFLOWS-016 maps to [Capability discovery, contention recovery and proof provenance](#capability-discovery-contention-recovery-and-proof-provenance).

## Record evidence and resume safely

Align the CLI, skill template and trusted base-branch documentation validator before adopting any new fields. Accept only defined metadata with validated types. Use a bounded Markdown section for scenario data. Add a versioned scenario list to new work orders. Keep the existing Markdown scope, Verification, Results and replaceable Resume sections. A scenario has a stable local ID, AC IDs, owner, setup, action, expected effect, check and applicable surfaces. Results carry scenario ID, revision, digest of relevant tracked and untracked inputs, attempt IDs, observed effect, evidence references, verdict and exclusions. Exclude report files and status-only edits from the input digest. Uncertain impact invalidates evidence. Require every in-scope AC to have an owner and reject duplicate claims.

On pause store verified outcomes, changed files, blockers, next action and outstanding checks. Resume compares checkout and input digests before suggesting reuse. Accept separate simplicity and visual verdicts only with observations, consequences and matching captures. A review assesses hierarchy, focus, recovery and friction using the existing shared guide. A linter checks completeness. An agent or reviewer still has to inspect the actual flow.

## Compute eligibility consistently

Extend validate and next with a versioned JSON result carrying order identity, start and finish blockers, evidence gaps, pause reason and closure eligibility. Resolve references by canonical repository-relative path and local ID. Reject malformed, oversized, ambiguous, cyclic or escaping references, including symlinks. Validate linked packages transitively. Use the existing two-vertex graph. Only verified done satisfies prerequisites. Explicitly cancelled scope needs reconciliation. Legacy packages keep the current read-only path and report missing evidence as unknown. Do not silently upgrade them.

Use shared input and expected-output fixtures for validate and next. Report structural errors separately from a valid plan waiting for evidence. Recompute on demand and never execute a check string while parsing.

`main` in `scripts/plan.py` resolves a bare folder name under `docs/plans/` before inspection. `inspect` keeps its direct-child and symlink checks, and its error names the expected `docs/plans/<initiative>` form.

## Operate disposable verification instances

Keep the Node CLI and extend the existing launchers. Key private state by checkout, instance and random owner. Use platform-native process identity and creation time, group or job ownership and private endpoints. Refuse ambiguous ownership. Doctor reports host, browser, shell, active workspace, socket data, mock capability and supported operations. Build bounded startup, interrupt and teardown paths. Reset prints a dry run and requires explicit apply. Seed through existing fixture clients with deterministic IDs and verify initial state. Limit overrides to the instance and restore them on exit.

## Drive and inspect user actions

Keep a named, short-lived Playwright session per instance with a private control channel. Revalidate ownership on each call. Expose open, new-task, send, press, click, type, upload, wait-settle, snapshot, screenshot, record, trace, console, network, ws-events, backend-logs and perf-metrics through command help and JSON. Prefer roles and accessible names. Reject ambiguous targets, arbitrary evaluation and non-fixture uploads. Await a specific effect with deadlines. Correlate UI, API and socket events by operation and session. Capture on the actual user path. Return typed errors with recovery steps and close contexts on cleanup.

## Prove the three pilot journeys

Extend the existing managed Playwright cases and map. Read persisted task IDs separately, reload and count cards. Correlate user bubbles, ordered chunks, completion and history to one turn across reconnection. Stop a running turn with queued input, restart services against the same disposable database, replay prior delivery and assert one resumed response. Include desktop keyboard and phone touch paths. Keep negative controls for wrong session, duplication and missing test discovery.

## Cover all supported user surfaces

Use stable feature IDs and domain files under control-kandev/references/features. Each entry links source entry points, page objects, fixtures, projects, steps, exits, expected effects, risks and automation. Inventory workbench, Kanban, tasks, chat, plan, collaboration, terminal, files, Git, worktrees, review, workspaces, search, settings, agents, executors, authentication, integrations, automations, Office, canvas, plugins, desktop, CLI and mobile. Enumerate subfeatures from actual registrations including gated surfaces. Compare manifests, source inventories and discovered cases in both directions. Report unavailable prerequisites and newly discovered unknowns as coverage gaps.

## Select risk probes and recover

Use diff paths plus AC and feature dependencies to choose scenarios. Include shared dependencies, deletions and renames. Explain each match and exclusion. Map writes to readback, lifecycle to restart and stale delivery, input to focus and modality, layout to visual review and provider changes to permission and timeout cases. Require explicit review for unmapped impact.

Drive the agent through observe, verify harness, classify, correct within authority and recheck. Keep product, environment, harness, guidance and unresolved intermittency distinct. Allow one automatic correction cycle per cause. Further recurrence pauses with evidence. Never retry destructive actions or widen credentials. Preserve the existing opt-in broad audit.

## Publish local evidence per criterion

Create a private immutable run directory outside checkout cleanup. Write a versioned JSON index atomically, then derive Markdown and rich output from the same records. Partition by project, scenario and attempt. Record source identity, environment, applicable ACs, expected and actual effects, timings, evidence digest, relative media references and exclusions. Link approved screenshots and short video for success and failure, plus redacted logs, traces and socket summaries. Deny path traversal and raw credentials. Block uncertain captures before persistence. Verify references after cleanup and distinguish withheld, expired and absent.

Compare fixed-region screenshots for matched browser, theme, viewport and seed. Mask volatile data, wait for layout and review baseline updates explicitly. Keep visual deltas separate from UX judgments. Compare matched cold and warm runs with declared sample sizes and bounds. Record distributions, retries, failures and sample counts by scenario. Missing baselines or insufficient samples remain unverified.

## Maintain coverage as the application changes

Use the same maintenance command for manual, changed-scope and full runs. Reuse an explicitly configured scheduler on a trusted host with clean synthetic fixtures, least privilege and no secrets. Serialize runs per checkout and recover abandoned leases. Use a last successful revision cursor and periodic full inventory. Never advance the cursor past incomplete work. Compare source registration, map and actual reachability. Preserve prior classifications and report drift, regression, fixture failure and unreachable prerequisites independently. Re-run corrected controls live. Retain bounded summaries, expire media separately and honor disablement without creating new jobs.

## Continue authorized work

After the design handoff and explicit implementation request, have the SDD skill read next --json and intersect eligible IDs with authorized scope. Work sequentially in plan order. Check actual files against the checkpoint, run required checks, record evidence, then validate before selecting again. Recheck stale observations. Keep unresolved orders open and continue independent authorized work where safe. Stop at review boundaries or when no progress is possible. Summarize completed work, remaining blockers and the next safe action. Never infer permission from a ready status.

The prompt-precedence gate in the spec-driven-development skill owns what counts as authorization. It accepts a step prompt only when that prompt states the user's approval and the package exists. Root `AGENTS.md` and the feature-workflow skill link to the gate instead of restating a stricter rule. The implementation reference owns the end-of-turn rule.

## Check repository handoffs

Add opt-in planning and implementation checks to `scripts/plan.py`. Preserve existing validate and next behavior. Reuse package inspection, scenario parsing and fingerprinting. Return a nonzero exit with structured reasons for invalid or blocked handoffs. Never execute commands in Markdown. Skills run the check before reporting readiness or signaling completion. Agents must compare actual user goals with linked criteria because syntactically valid links can be irrelevant.

Compare the union of declared inputs against the merge-base diff, index, working tree and untracked files. Use Git's NUL-delimited paths, include deletions and both sides of renames, and explicitly account for deleted inputs without treating absent new files as deletions. Separate plan records and referenced proof from executable inputs. Report unclassified paths for reconciliation. Missing comparison data blocks verification. Bind review to the base, reviewed tree contents, selected orders and latest evidence hashes. Keep private proof outside the diff.

## Verify independent review

Use a read-only reviewer check that consumes the implementation check and a separate local JSON report. Reuse bounded parsing and safe evidence paths. Match exact scenario IDs and required states. Require command or interaction, expected and actual effects, artifact hashes and explicit verdicts. A reviewer probe must include a distinct input, action or observation. Validate reported facts and consistency. Authorship, actual inspection and aesthetic quality remain reviewer responsibilities.

Track viewport, keyboard mode and recovery state separately. Explicitly record obstruction, clipping and reachability. Reject contradictory passes, missing captures and unresolved failures. Carry findings forward until a correction and independent recheck supersede them. Continue other feasible checks and return a concrete blocker for the rest. No repository check can intercept a direct workflow tool call.

## Phased verification scenarios

Keep `specification_version: 1` backward-compatible by adding optional scenario fields inside `## Scenarios` whose omitted defaults preserve strict `implement`-gate behavior:

- `phase`: `"implement"` (default), `"review"`, or `"delivery"`.
- `prerequisites`: list of nonempty strings naming required resources or environments (default `[]`). External kinds (`hosted`, `staging`, `device`) must declare at least one prerequisite.
- `blocking_gate`: `"implement"` (default), `"review"`, or `"delivery"`, constrained so `gate_rank(blocking_gate) >= gate_rank(phase)`.
- `verification_kind`: `"local"` (default), `"simulated"`, `"independent_qa"`, `"hosted"`, `"staging"`, or `"device"`.
- `approval`: required object `{"approved_by": str, "rationale": str, "scope": str}` whenever `phase != "implement"` or `blocking_gate != "implement"`, with `scope == blocking_gate`. Omitting or leaving any field blank fails validation so no silent waiver can enter a plan.

Requirements and templates under `/spec`, `docs/specs/guide/requirements.md`, and `docs/specs/templates/` remain behavior-only; scenario phase, prerequisites, verification kind and approval belong strictly in `/plan` work orders and `docs/specs/guide/plans-and-work-orders.md`.

In `## Results`, attempts may record an optional `proof_kind` matching the same vocabulary as `verification_kind`. A passing attempt for a scenario whose `verification_kind` is `"hosted"`, `"staging"`, or `"device"` must declare `proof_kind == verification_kind`; `"local"` or `"simulated"` proof may be retained as interim or blocked evidence but never satisfies a hosted, staging or device gate.

## Phase-aware dependencies, diagnostics and split identity

### Phase-specific finish dependencies without carried-obligation deadlocks

Evaluate order readiness and dependency satisfaction per gate `G` in `("implement", "review", "delivery")` while keeping legacy and default `implement`-only plans unchanged:

- Partition each order's scenario gaps into `implement_gaps`, `review_gaps`, and `delivery_gaps`. An unresolved failure or stale latest passing digest on any scenario (including a carried scenario) enters `implement_gaps` until resolved, so failures can never be reinterpreted or skipped.
- Define per-gate satisfaction predicates over the validated acyclic graph:
  - `satisfies_implement(P)` requires zero `implement_gaps` and every start and finish prerequisite to satisfy the implementation gate. Require `done` with complete evidence unless P or a transitive prerequisite carries an approved later obligation. Only in that case accept `in_progress` with a valid Resume checkpoint and an unchecked manifest item. Exclude locally finished orders waiting solely on later gates from the next implementation selection. Reconsider them if inputs change. Keep final closure blocked until all obligations and dependencies pass.
  - `satisfies_review(P)`: `satisfies_implement(P)` with zero `review_gaps` and all prerequisites satisfying `satisfies_review`.
  - `review-handoff` validates the independent report, applies its review proof only to the selected package, recomputes that package's Review readiness, and approves only when `satisfies_review` is true. A report for a dependent package cannot satisfy a predecessor's review gaps, including when order and scenario IDs collide. A valid same-package report satisfies its review-only scenarios; delivery-only prerequisites remain eligible for Review.
  - `satisfies_delivery(P)`: strictly `P.status == "done"`, checked off in `plan.md`, zero `evidence_gaps` across all phases, and all prerequisites satisfying `satisfies_delivery`.
- A `depends_on` edge `(O -> P)` blocks `O` from starting until `satisfies_implement(P)` and remains a prerequisite at each phase-specific completion gate `G` using `satisfies_G(P)`. A `finishes_after` edge `(O -> P)` never blocks `O` from starting locally; it also gates `O` at each phase `G` using `satisfies_G(P)`. Delivery readiness therefore requires every predecessor's delivery gate to pass, regardless of dependency kind. A versioned order cannot use a legacy predecessor with unknown evidence as proof of completion; legacy-only graphs retain their status/checklist behavior. Consequently, an order whose `finishes_after` predecessor has passed all local implementation checks and carries only approved `delivery` obligations can advance cleanly into Review without deadlock, whereas an order waiting on an unapproved or `implement`-gated blocker (such as a credential-blocked transport check) can execute locally via `finishes_after` yet remains blocked from closing or entering Review until that blocker resolves.
- Emit separate `readiness` projections (`implementation`, `review`, `delivery`) alongside existing `eligible`, `action`, `next`, `orders`, and `errors` fields in `scripts/plan.py next --json`.

### Read-only graph and bottleneck diagnostics

Add a pure `diagnose_graph` pass in `scripts/plan.py` included under `diagnostics` in `validate`, `next --json`, and `handoff --phase plan --json`. It never modifies files and reports actionable codes:

- `unnecessary_start_dependency`: a `depends_on` edge blocks a `pending` order whose predecessor is paused/blocked on external prerequisites or shares no declared non-plan code inputs with the downstream order, advising the planner to evaluate `finishes_after`.
- `external_verification_bottleneck`: an order combines locally feasible scenarios with external-prerequisite scenarios at `blocking_gate == "implement"` while blocking downstream orders, advising splitting or explicitly assigning external verification to a later phase with approval.

### Split identity for review-safe delivery proof addition

Replace raw whole-file hashing of `plan.md` and `task-*.md` in `scripts/plan.py handoff` with a two-tier identity model so recording post-review delivery proof neither invalidates independent review of unchanged code nor allows silent review bypass:

- **`reviewed_identity` (exposed as `identity` by `handoff --phase implement`):** hashes `[merge_base, manifest_path]`, every order's `digest`, the canonical sorted `carried_obligations` list (IDs, `blocking_gate`, `verification_kind`, `prerequisites`, `approval`), and the **canonical reviewed-results prefix** (every attempt for `implement`/`review`-gated scenarios plus every pre-review attempt already recorded for `delivery`-gated scenarios, including their `sha256` maps). Each order digest binds its `Scenarios`, declared input files and executable bits, `deleted` paths, linked specs minus frontmatter `status`, and normalized contents of both its work order and package manifest, even when those documents are absent from `inputs`. Normalization excludes frontmatter `status` and `pause_reason`, work-order `## Results` and `## Resume`, manifest `## Results`, `## Verification results` and `## Resume`, and package checklist ticks; authored commands, scenarios, decisions and scope remain bound.
- **`delivery_identity` (computed by `handoff --phase delivery`):** hashes `reviewed_identity`, the validated review report's canonical JSON digest, and all post-review appended `delivery`-gated attempts and proof hashes.
- **Review carryover (`scripts/review-handoff.py`):** consumes `handoff --phase implement`, validates all `implement` and `review`-gated scenarios plus distinct probe, judgments and layouts, requires explicit `deferred_obligations` matching the exact carried `delivery` scenario IDs and approvals, rejects simulated proof claimed for `hosted`/`staging`/`device` scenarios, and returns `outstanding_delivery_obligations` alongside `identity` (`reviewed_identity`) and `reviewed_attempt_counts` (the locked pre-review attempt count per `delivery` scenario).
- Save the approved report including the reviewed identity and exact attempt counts for each (order, scenario) pair. Delivery must revalidate the full report and reject missing, extra, negative, out-of-range or altered counts. Bind all approved later-gate definitions even after proof arrives. Keep review-only evidence in the independent report and reference it at closure so final status updates need no edits to reviewed attempts.
- **Delivery gate (`scripts/plan.py handoff <folder> --phase delivery --base <ref> --report <review.json> --json`):** revalidates the checkout via `check_changes`, recomputes `reviewed_identity` using the locked `reviewed_attempt_counts` prefix from the review record, confirms `reviewed_identity` matches `report["identity"]` (so any edit to code, tests, specs, scenarios, approvals, `implement`/`review` results, or mutation/deletion of any pre-review attempt fails immediately), verifies every post-review appended attempt belongs strictly to an approved `delivery`-gated scenario with `digest == order["digest"]` and matching non-simulated `proof_kind`, verifies every order is `done` and checked `[x]` in `plan.md`, and blocks rollout if any obligation remains unproven or unapproved.

## Blocker continuation and gate authority

The context command projects the existing dependency and proof inspection
into order paths, gaps and next-order scenarios. It cannot authorize handoff.
Use the [package verification rules](../../guide/plans-and-work-orders.md#package-verification).
Integrated orders depend on explicit contributors and include their inputs
and deletions so the existing order digest invalidates shared proof. The
reviewer independently evaluates the complete experience on the final candidate.

Align `/planner-orchestration`, `/spec-driven-development`, and `/feature-workflow` references (`analysis.md`, `implementation.md`, `review.md`, `review-report.md`, `delivery.md`, `evidence-handoff.md`):

- On a blocker, persist a `Resume` JSON checkpoint, `pause_reason`, and observed proof attempt, recompute `scripts/plan.py next --json` across the entire authorized scope, continue all safe independent ready orders without prompting, and never re-select blocked or paused orders.
- When `diagnostics` identifies an unnecessary `depends_on` chain blocking local progress, request dependency reconsideration from the original planner through an authorized existing channel rather than silently rewriting the graph; reconcile updated dependencies across sessions before resuming.
- Never signal step completion when `handoff --phase implement` fails. Any correction from Review returns exclusively to the assigned reviewer for recheck and approval.

## Capability discovery, contention recovery and proof provenance

Extend `scripts/kdev-control.mjs`, `scripts/kdev-verification.mjs`, `/qa`, `ui-review.md`, and `/control-kandev`:

- **`doctor --capabilities --json`:** add read-only local capability probes (`go`, `node`, `pnpm`, `python3`, Playwright Chromium availability) and an explicit `environment` object (`proof_kind: "local_simulated"`, `simulated_provider: true`, `hosted: false`, `physical_device: false`) without reading credentials or contacting external providers.
- **Transient contention recovery:** add pure deterministic helpers (`classifyFailure` and `withContentionRecovery`) in `scripts/kdev-verification.mjs` and wire them into idempotent build/start steps in `scripts/kdev-control.mjs`. Retry only recognized transient build/runner contention (`EADDRINUSE`, lock/busy contention) up to a bounded cap while retaining the first failure diagnostic; never retry auth/credential errors, product assertion failures, or non-idempotent writes.
- **Provenance labeling:** stamp `proof_environment: "local_simulated"` and `simulated_provider: true` on local smoke/control summaries and require QA/UI reviews to preserve simplicity, visual quality, accessibility and independent adversarial probes while explicitly separating simulated checks from real hosted, staging or device proof.

## Local build and delivery checks

Use a single managed host run for compatible spec paths. The optional
`--reuse-build` path compares local receipts for the backend, web bundle
and packaged plugin separately. Bind receipts to source, selected environment
and toolchain inputs, and output contents. Recheck inputs after each build
before replacing a receipt. Keep receipts disposable and private to a trusted
checkout. Use fresh builds for CI, containers and external changes beyond
the recorded inputs. The disk preflight checks checkout and temporary
filesystems without deleting data or taking over host recovery.

Check changed workflow YAML in the commit hook. Parse supported shell and
Python snippets without executing them. Use actionlint when available and
retain separate contract tests for workflow behavior.

Carry publication limits across workflow steps. The GitHub closing snapshot
includes draft status. After promotion, the PR waiter accepts terminal proof
only with a confirming snapshot started after the registration window.
Use the same deadline and monitor for delayed CI and review changes. Check
comments and threads separately. An unavailable optional reviewer cannot
supply an approval. Keep retries bounded and preserve the original failure.

## Batched verification and publication

The [batch checkpoint](../../guide/plans-and-work-orders.md#batch-checkpoint)
changes selection among eligible orders only. Resume stays outside the proof
digest. Pending verification remains visible until fresh evidence clears it.
Linux host lock counts use device and inode matches in the kernel lock table.
Missing visibility means unknown. Counts cannot authorize retry or completion.

Verify affected builds on stable inputs. When authorized to publish before
review, open a ready PR unless draft constraints apply. Verify remote state
and run independent QA while hosted feedback arrives. Count the initial
collection window from publication. Send build blockers promptly and combine
other accepted findings. After a push recheck changed inputs, required jobs
and late feedback on the current revision. Preserve independent approval
and all delivery obligations.

## Focused execution

[Contributor defaults](../../../../VERIFICATION.md) apply independently of
workflow settings. `scripts/verify.py select` reads the merge-base diff and
untracked paths. Suggestions have no authority over phase gates. A local
run starts one isolated supervisor and sends output to a private temporary
directory. Wait accepts the private absolute handle across temporary directory
changes. An inherited lock identifies a live supervisor. The atomic exit
record takes precedence. Without either, report lost and verify the original
command stopped before retrying.

[Focused receipts](../../guide/plans-and-work-orders.md#focused-receipts)
bind scenario identity and declarations while excluding only other explicit
owners' private inputs. Full fingerprints, proof hashes and phase approval
still guard the candidate. A managed capture rotates the previous directory
into a private history entry before writing a fresh manifest. Routine Docker
cleanup leaves captures alone. Explicit cleanup removes both sets. Managed
capture and explicit cleanup share a nonblocking checkout lock through the
last writer so a competing rollover cannot separate images and manifest.

## Observability and recovery

Include correlation IDs, scenario counts, reason codes, durations and cleanup outcomes in bounded diagnostics. Exclude user content, credentials and absolute paths from telemetry. Preserve the last complete report on failure. Surface stale and unavailable state explicitly.

## Related decisions

- [Single-session execution](../../../decisions/2026-07-26-single-session-model-switching.md)
