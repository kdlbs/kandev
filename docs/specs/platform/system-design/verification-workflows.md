---
status: draft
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

## Record evidence and resume safely

Align the CLI, skill template and trusted base-branch documentation validator before adopting any new fields. Accept only defined metadata with validated types. Use a bounded Markdown section for scenario data. Add a versioned scenario list to new work orders. Keep the existing Markdown scope, Verification, Results and replaceable Resume sections. A scenario has a stable local ID, AC IDs, owner, setup, action, expected effect, check and applicable surfaces. Results carry scenario ID, revision, digest of relevant tracked and untracked inputs, attempt IDs, observed effect, evidence references, verdict and exclusions. Exclude report files and status-only edits from the input digest. Uncertain impact invalidates evidence. Require every in-scope AC to have an owner and reject duplicate claims.

On pause store verified outcomes, changed files, blockers, next action and outstanding checks. Resume compares checkout and input digests before suggesting reuse. Accept separate simplicity and visual verdicts only with observations, consequences and matching captures. A review assesses hierarchy, focus, recovery and friction using the existing shared guide. A linter checks completeness. An agent or reviewer still has to inspect the actual flow.

## Compute eligibility consistently

Extend validate and next with a versioned JSON result carrying order identity, start and finish blockers, evidence gaps, pause reason and closure eligibility. Resolve references by canonical repository-relative path and local ID. Reject malformed, oversized, ambiguous, cyclic or escaping references, including symlinks. Validate linked packages transitively. Use the existing two-vertex graph. Only verified done satisfies prerequisites. Explicitly cancelled scope needs reconciliation. Legacy packages keep the current read-only path and report missing evidence as unknown. Do not silently upgrade them.

Use shared input and expected-output fixtures for validate and next. Report structural errors separately from a valid plan waiting for evidence. Recompute on demand and never execute a check string while parsing.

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

## Check repository handoffs

Add opt-in planning and implementation checks to `scripts/plan.py`. Preserve existing validate and next behavior. Reuse package inspection, scenario parsing and fingerprinting. Return a nonzero exit with structured reasons for invalid or blocked handoffs. Never execute commands in Markdown. Skills run the check before reporting readiness or signaling completion. Agents must compare actual user goals with linked criteria because syntactically valid links can be irrelevant.

Compare the union of declared inputs against the merge-base diff, index, working tree and untracked files. Use Git's NUL-delimited paths, include deletions and both sides of renames, and explicitly account for deleted inputs without treating absent new files as deletions. Separate plan records and referenced proof from executable inputs. Report unclassified paths for reconciliation. Missing comparison data blocks verification. Bind review to the base, reviewed tree contents, selected orders and latest evidence hashes. Keep private proof outside the diff.

## Verify independent review

Use a read-only reviewer check that consumes the implementation check and a separate local JSON report. Reuse bounded parsing and safe evidence paths. Match exact scenario IDs and required states. Require command or interaction, expected and actual effects, artifact hashes and explicit verdicts. A reviewer probe must include a distinct input, action or observation. Validate reported facts and consistency. Authorship, actual inspection and aesthetic quality remain reviewer responsibilities.

Track viewport, keyboard mode and recovery state separately. Explicitly record obstruction, clipping and reachability. Reject contradictory passes, missing captures and unresolved failures. Carry findings forward until a correction and independent recheck supersede them. Continue other feasible checks and return a concrete blocker for the rest. No repository check can intercept a direct workflow tool call.

## Observability and recovery

Include correlation IDs, scenario counts, reason codes, durations and cleanup outcomes in bounded diagnostics. Exclude user content, credentials and absolute paths from telemetry. Preserve the last complete report on failure. Surface stale and unavailable state explicitly.

## Related decisions

- [Single-session execution](../../../decisions/2026-07-26-single-session-model-switching.md)
