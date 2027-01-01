---
status: draft
system: platform
created: 2026-12-19
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-012
---

# Verification efficiency

Platform owns shared validation cost and its failure semantics. The [CI performance requirements](../requirements/ci-performance.md) apply across application features. The [capacity decision](../../../decisions/2026-10-08-capacity-aware-ci-verification.md) and [completion budget](../../../decisions/2026-10-14-complete-ci-latency-budget.md) govern measurement. Individual feature specifications still own application behavior.

## Requirement mapping

| Requirement | Criteria | Boundary |
| --- | --- | --- |
| REQ-PLATFORM-CI-PERFORMANCE-012 | .1 | Browser isolation |
| Same | .2–.4 | Case ownership and scheduling |
| Same | .5 | Backend execution evidence |
| Same | .6–.7 | Host controls and measurement |

## Browser isolation

In `apps/web/e2e/fixtures/test-base.ts`, the shared beforeEach establishes a workspace for API-only tests. Keep that independent hook and the reset after profile cleanup in testPage. Within testPage, the existing settings read supplies the latest revision to one combined PATCH including an explicit null layout. Remove the adjacent standalone restoreSidebarLayout call. Keep the helper for independent callers and leave navigation reset fields present exactly once.

The scoped patch uses the seeded workspace ID. The Go service's applySidebarLayoutPatch checks expected_revision, chooses the default layout and increments revision. One fewer successful write means one fewer increment and notification. Assert relative revision and default state, never a fixed starting number. Preserve stale-write rejection. Existing transport recovery may retry the whole setup after a backend restart and must reread the revision. No state is shared between cases to save calls. See [sidebar customization](../../ui/requirements/sidebar-customization.md).

## Case ownership and scheduling

Case consolidation changes the source inventory only after a behavior comparison. For each candidate compare inputs, hooks, user state, project, failure and surviving assertions. Restore any unproved candidate. Record renames and moved acceptance tags. Vitest project discovery and both shards still enforce exactly one execution of each current identity. Evaluate moving pure suites to Node separately against an unchanged post-consolidation inventory. Keep default locale coverage for unknown files and preserve isolation.

In the desktop clarification journey, arm a request-specific hold before submission. Observe the [expanded header](../../ui/system-design/clarification-submit-feedback.md), then release the original request once to the real backend. A finally path releases the hold and removes interception even if an assertion fails. In the mobile queue, preserve the original ten-row geometry before editing, removing and clearing. Keep concurrent delivery and session switching isolated. Use the existing per-turn mockTurnGate for queue cases whose only timing requirement is an active predecessor. Each test owns its release marker. Release after the named intermediate observation and on failure. Preserve elapsed time where time itself is the stimulus, including the language-server lease reaper.

The E2E planner groups a project and file together. Split session removal by journey with independent settings restoration and no file-order dependency. Keep the workflow mode matrix, desktop and phone projects, wait guards, retry policy and fixture boundaries. Record old to new file and title mappings. New files use the existing fallback until measured. Compare discovery and report identities after applying only those mappings. Detect omissions, unexpected skips and duplicates before interpreting timing.

## Backend execution evidence

Keep the native Go race command, atomic coverage and its original exit status. The ordinary shard selecting storeconformance must emit passing JSON events for the four catalog, fixture, conformance and upgrade tests plus required SQLite children. Check the owning package and test names, including the manifest's historical tag. A passing parent cannot establish a skipped child. Prove selection exactly once across the existing shards and fail closed on missing or malformed evidence. Keep independent PostgreSQL gates and deliberate PostgreSQL skips without a DSN in SQLite jobs. Preserve the separate static run until its uninstrumented execution is shown to have no independent contract.

The poisoned GitLab environment checks continue to cover the process package by default. Only the exact durable retention stress case is eligible for exclusion there after proving independence and required normal execution. Never narrow selection to a positive list of today's provider tests. Keep the previous invocation if evidence is ambiguous. No permissions, artifacts containing secrets, new runners or trust changes are required.

## Host controls and measurement

Allow the Go tool to read its configured GOFLAGS during recursive runtime packaging. Avoid forwarding a Make-only verbosity default as an environment override. Preserve caller flags and existing version, tags and binary targets. Keep local compiler admission and the existing Vitest and Playwright limits. Never change host configuration to benchmark a candidate.

Measure the same selection and environment before and after each independent optimization. Record fixture calls, retries, cancellations, setup, elapsed execution, aggregate runner time, ready-to-start waiting and end-to-end delay. Distinguish the existing 60-job account limit from local workers. Use the [CI measurement rules](ci-performance.md) for adoption. Neither fewer test names nor lower queue delay proves reduced execution. Revert an unproven scheduling or environment change independently. No application migration, persistent telemetry or rendered product change is involved.
