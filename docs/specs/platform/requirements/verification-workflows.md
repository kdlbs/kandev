---
status: active
system: platform
created: 2026-12-15
owners:
  - kandev
---

# Verification workflows requirements

## Overview

Platform owns shared validation across contributors and execution hosts. This extends [agent verification](agent-verification.md) with enforceable evidence, wider journey coverage and repeatable maintenance.

## Terminology

A work order describes one outcome in a repository plan. A journey exercises a user goal. A run records attempts to demonstrate one or more criteria against a specific checkout.

## Requirements

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-001: Record evidence and resume safely

**Intent:** Let a new session distinguish proven work from assumptions and safely continue an interrupted check.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-001.1:** Each mandatory scenario shall name its acceptance criterion, prerequisites, action, observable effect, verification method and owner. Pausing shall preserve progress, evidence, remaining work and next action.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-001.2:** Completion shall reject absent, duplicate, stale, blocked or failed required results and unresolved retries. Visible changes require distinct, justified simplicity and visual judgments with actual viewport evidence.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-002: Compute eligibility consistently

**Intent:** Give contributors and agents the same answer about what can start and what still prevents completion.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-002.1:** The plan reader shall explain readiness and closure for local and cross-package dependencies, including pauses, cancelled prerequisites and finish-only waits.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-002.2:** Malformed or ambiguous inputs, missing required evidence on completed prerequisites, cycles and out-of-scope paths shall prevent affected execution. A status query shall never change files.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-002.3:** The plan reader shall accept an initiative's folder name or its repository-relative path. When neither identifies one initiative, the error shall state the expected path form.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-003: Operate disposable verification instances

**Intent:** Reproduce failures on each supported host without disturbing the operator’s running instance.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-003.1:** A contributor shall be able to start, inspect, reset and stop a named isolated instance on Linux, macOS and Windows. Each operation shall identify supported capabilities and refuse unrelated instances.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-003.2:** The operator shall be able to seed basic, active-session and multi-workspace states, set session-scoped feature flags and diagnose missing prerequisites. Cancellation shall remove owned state and preserve approved diagnostics.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-004: Drive and inspect user actions

**Intent:** Make repeated interaction and diagnosis possible from a clean session without one-off browser scripts.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-004.1:** A scripted user shall be able to navigate, create a task, send a message, operate controls by accessible name or keyboard, upload a fixture and await a specific settled state across calls.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-004.2:** An operator shall be able to inspect redacted console, network, socket and backend activity and collect screenshots, recordings, traces and performance measures correlated to one operation.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-005: Prove the three pilot journeys

**Intent:** Establish that task creation, conversation and recovery preserve user intent across interruptions.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-005.1:** The harness shall verify that creating a task produces one persisted record and matching Kanban card after reload. Conversation tests shall check for ordered streaming, focus and exactly one correlated response across disconnect and reload.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-005.2:** Recovery tests shall verify that paused sessions recover the same history and queued work across service restart, ignore replayed and stale events and continue only after the intended resume action on desktop and phone.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-006: Cover all supported user surfaces

**Intent:** Help a contributor reach any supported feature and discover which paths still lack verification.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-006.1:** The searchable map shall enumerate every supported user entry point with prerequisites, navigation, expected effects, risks, reset steps and executable verification or an explicit capability limitation.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-006.2:** An audit shall reconcile the map against registered routes, commands, panels and test projects. Unmapped, duplicate, broken or inaccessible paths shall appear with reasons and shall never count as passes.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-007: Select risk probes and recover

**Intent:** Concentrate checks on the behavior most likely to fail and keep the original failure visible throughout remediation.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-007.1:** For a changed file set the verifier shall explain scenario selection, including relevant failure modes, dependent journeys and explicit exclusions. Unknown impact shall require review.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-007.2:** After failure the agent shall preserve the first observation, recheck readiness, classify the cause, apply authorized remediation and rerun affected and adjacent probes. Repeated failures or missing authority shall stop with a resumable report.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-008: Publish local evidence per criterion

**Intent:** Let another reviewer assess each conclusion from private, reproducible evidence.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-008.1:** Every run shall produce a private, navigable record of expected and observed behavior, attempts and applicable sanitized artifacts for successful and failed journeys. Each criterion shall link to its evidence.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-008.2:** The reviewer shall see matching human and machine summaries, including missing or expired media, independent UX verdicts, visual differences, performance baselines and reliability trends. Unmeasured thresholds shall remain unverified.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-009: Maintain coverage as the application changes

**Intent:** Detect changes to navigation or prerequisites before they undermine future verification.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-009.1:** On demand and on an opt-in schedule the same maintenance procedure shall discover new or changed features, compare sources with the map and exercise impacted routes. A complete sweep shall cover every mapped journey.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-009.2:** Maintenance shall distinguish documentation drift, tooling defects, product regressions and unreachable prerequisites, retain historical outcomes and recheck corrections without silently changing product expectations.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-010: Continue authorized work

**Intent:** Let an agent finish an approved scope in the current session without repeated prompts.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-010.1:** After implementation authorization the agent shall select a ready in-scope order, verify its criteria, record results and recompute readiness before continuing. On resume it shall reconcile the checkpoint and skip work with valid proof.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-010.2:** The agent shall respect review and permission boundaries, report stale proof or exhausted retries, and stop with a reason and next action when no authorized progress remains. It shall never launch another session or delegate based on readiness.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-010.3:** A workflow step prompt that states the user approved the task's existing design package shall count as implementation authorization, and draft or pending status shall not be read as missing approval. A generic phase label or implementation prompt, or a missing package, shall still not authorize implementation.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-010.4:** Guidance shall tell the agent to continue through every authorized order in the same turn and to end it only after completion, while waiting for a reply or event, or on a named blocker.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-011: Check repository handoffs

**Intent:** A contributor can distinguish a usable plan from a verified implementation.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-011.1:** After an explicit planning request, the planning check shall require an on-disk manifest, versioned orders, linked requirements and designs, mapped criteria, runnable checks and a ready starting order. It shall allow missing future implementation files and report invalid inputs with corrective guidance. Discussion alone shall create no package.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-011.2:** The implementation check shall reject incomplete or invalid scope, stale proof and changed source, test or helper files missing from the package inputs. It shall identify each gap and require fresh proof before handoff.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-012: Verify independent review

**Intent:** A reviewer can demonstrate which outcomes were independently checked and why a result is still blocked.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-012.1:** The reviewer shall continue feasible authorized checks when another is blocked. Approval shall require current implementation proof, a separate reviewer record, a reviewer-designed adversarial probe and supported verdicts for correctness, acceptance coverage, regression protection and evidence.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-012.2:** Each required rendered layout and state shall have inspected evidence and separate simplicity and visual judgments. A failed or unverified required state shall prevent approval even when another layout or simulation passes. The reviewer shall distinguish simulation from actual device testing.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-013: Separate behavior from phased verification evidence

**Intent:** Keep product requirements focused on observable behavior while making every verification obligation, its prerequisites, and its blocking gate explicit in the plan.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-013.1:** Requirements shall define observable behavior, including unavailable-resource and failure outcomes, while each mandatory work-order scenario shall record its execution phase, required prerequisites, owner, verification kind and latest blocking gate, separating local implementation, independent QA and hosted, staging or device verification.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-013.2:** Unavailable external prerequisites shall be identified early. Deferring an external check past Implement shall require explicit approval recording the approver, rationale and target gate; silent waivers, reinterpreting failures as passes and introducing or requesting new credentials shall be rejected.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-014: Enforce phased gates, dependency diagnostics and review-safe proof addition

**Intent:** Allow all safe local work and independent review to proceed without deadlocking on approved later-phase checks, while guaranteeing delivery cannot lose an obligation or bypass review.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-014.1:** Work orders shall model start prerequisites with `depends_on` and completion-only prerequisites with `finishes_after`, preferring `finishes_after` when local work can proceed. The plan reader shall diagnose unnecessary start chains and external verification bottlenecks with actionable advice without modifying files, while keeping existing plans strict by default.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-014.2:** The plan and review checks shall compute separate implementation, review and delivery readiness and evaluate phase-specific finish dependencies without deadlocking on explicitly approved carried obligations. Carried obligations shall be bound into handoff identity and enforced at their assigned gates so delivery cannot lose an obligation or authorize an unapproved rollout.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-014.3:** Appending fresh proof for an explicitly approved delivery-gated obligation after independent review shall not invalidate review of unchanged code, specifications, scenario definitions or reviewed attempts, while any change to those reviewed inputs or alteration of prior attempts shall invalidate review and block delivery. Missing, stale, failed, blocked, simulated-for-hosted/device or unassigned mandatory evidence shall block its assigned gate.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-015: Exhaust safe independent work and preserve gate authority

**Intent:** Prevent premature pauses on isolated blockers while preserving planner ownership of dependencies, strict implementation gates and reviewer-only approval.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-015.1:** On a blocker, an agent shall record a Resume checkpoint and observed proof, recompute readiness across the entire authorized scope, continue every safe independent order without prompting and avoid repeatedly selecting blocked work. When diagnostics flag an unnecessary start dependency, the agent shall request dependency reconsideration from the original planner through an authorized existing channel and reconcile decisions across sessions.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-015.2:** A failed implementation gate shall never permit signaling step completion. Any correction requested during Review shall return exclusively to the assigned reviewer, who retains sole authority to approve Review.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-015.3:** Compact context shall expose eligible orders and evidence gaps without replaying logs or granting approval. High-risk checkpoints shall gate dependent work early. A shared journey shall run once per unchanged input set after its contributors pass, with independent package QA and renewed evidence for affected inputs.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-015.4:** For authorized GitHub delivery, agents shall verify the requested publication state and current revision, allow newly triggered checks to register after promotion and address actionable feedback before signaling completion.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-015.5:** An explicit coding checkpoint shall prioritize independent coding over unattempted non-early verification without satisfying dependencies or changing phase gates. Host contention hints shall be advisory.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-015.6:** Authorized ready publication shall require proof of the affected build or equivalent outcome. Independent QA and external feedback may overlap. Implementers shall repair blockers immediately and group other corrections while preserving final approval, fork permissions and explicit draft constraints.

### REQ-PLATFORM-VERIFICATION-WORKFLOWS-016: Discover capabilities safely, recover from transient contention and label proof provenance

**Intent:** Keep local QA and disposable controls reliable under transient build or runner contention without widening credentials or misrepresenting simulated checks as hosted or device proof.

#### Acceptance criteria

- **AC-PLATFORM-VERIFICATION-WORKFLOWS-016.1:** Verification helpers and QA guidance shall discover host, tool, browser and isolation capabilities safely without reading user credentials or calling external providers, exhaust local alternatives before pausing and apply bounded recovery to transient build or runner contention while preserving the first failure observation.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-016.2:** Verification outputs and QA records shall distinguish local or simulated proof from real hosted, staging or physical device proof while preserving rendered UI simplicity, visual quality, accessibility and independent adversarial probes.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-016.3:** Managed E2E builds shall check disk headroom before building. Checked local reuse shall reject missing, modified or incompatible artifacts and keep test execution separate from build reuse.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-016.4:** The repository shall reject malformed workflow YAML and syntax errors in supported embedded scripts before publication without executing workflow steps.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-016.5:** Contributors in any workflow shall receive focused local check guidance, identify candidate CI coverage without treating it as proof and resume a bounded wait without launching another command.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-016.6:** Independent local checks may retain valid proof across another check's private input correction. Shared edits shall invalidate affected proof and full candidate approval.
- **AC-PLATFORM-VERIFICATION-WORKFLOWS-016.7:** Successive managed captures shall preserve earlier assets separately until explicit cleanup and stop safely when archiving fails.

## Out of scope

Product UI or backend changes, changes to provider behavior, blanket historical plan migration, enabling schedules by default or automatic external publication.
