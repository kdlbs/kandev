---
name: tdd
description: Use red-green-refactor for code needing coverage or audit test value on request.
---

# TDD

## Execution Context

Use this procedure directly in the primary conversation for every code change,
regardless of size. The user may switch that conversation to the lower-cost
implementation model before beginning the Red-Green-Refactor cycle.

Group expensive regressions that share compilation or setup. Run one
failing baseline for the group, implement the related changes, then run
one focused green check on stable inputs. Keep early risk checks and
individual outcomes. Follow [batch guidance](../../../VERIFICATION.md#batch-related-work).
Establish a failing test before changing production behavior. Use existing
coverage to verify behavior-preserving changes.

## Related skills

- **`/e2e`** — Follow this procedure when the current task needs Playwright E2E coverage.
- **`/pr-fixup`** — After the task-defined checks pass and the PR opens, use it
  only for CI or actionable reviewer findings.

## When to use

- Bug fixes that need a failing test to reproduce the regression
- New functions, methods, or utilities
- Refactoring existing logic that lacks tests

**Skip** for: pure UI components (we don't test React components), config files, generated code.

For scheduling, background delivery, or task/session lifecycle changes, use the
single [lifecycle evidence checklist](references/lifecycle-evidence.md) to map
applicable scenarios to their acceptance criteria and focused proof.

For UI rendering bugs, prefer extracting or using a pure helper and testing that helper. Add Playwright only when the behavior is truly visual or integration-level. Avoid adding React component tests just to assert DOM output; that does not match this project's testing convention.

## Test-value gate

Before adding a test case, search the owning suite and relevant coverage at
other layers. For each new or changed assertion, answer these questions:

1. What observable behavior, invariant, or independent contract does it protect?
2. What specific regression would fail this assertion while existing tests pass?
3. Can an existing case cover that regression with a small extension?
4. Does it require a production export, flag, or injection hook that only tests use?

Run the existing case when it already catches the regression. Extend it when
the new assertion fits the same scenario. Add a separate case only when it
covers a distinct behavior or failure mode the current suite would otherwise
miss. Choose the least expensive layer that can expose the failure. Use
additional layers for distinct transport, lifecycle, platform, or input-handler
risks. Put a new case in the owning module's existing test file unless a lint
size limit or a different environment requires another file. Each test file
adds its own startup cost in CI.

For test-only seams, first look for proof through an existing production boundary.
Keep necessary performance instrumentation only with a named invariant and no simpler proof.

For a requested test audit or consolidation, load [test-audit.md](references/test-audit.md).
Do not start a broad cleanup as part of ordinary TDD.

## Determine test scope

When implementing a UI work order, read its UI mocks section and look at the
images before changing the surface. Use the structural requirements to guide the
existing rendered checks; do not treat a mock as exact pixel geometry. Render
missing images from `mocks.html`. Older packages can have ASCII previews instead.
Keep design revisions synchronized through `docs/specs/guide/ui-mocks.md`.

- **Go unit** (`apps/backend/`): test file next to source as `*_test.go`. Run:
  ```bash
  cd apps/backend && go test -v -run TestName ./internal/path/to/package/...
  ```
- **TypeScript unit** (`apps/web/lib/`): test file next to source as `*.test.ts`. Run:
  ```bash
  cd apps && pnpm --filter @kandev/web test -- --run path/to/file.test.ts
  ```
- **Web E2E** (`apps/web/e2e/`): follow `/e2e` when the current task needs Playwright tests.

For Go test fixtures, load [backend-tests.md](references/backend-tests.md).

Choose the right level:
- **Unit:** pure logic or isolated service behavior.
- **Integration:** handler/service/repository boundaries, SQLite-backed flows, filesystem behavior, or process boundaries.
- **E2E:** critical user-facing browser flows; keep these focused and use `/e2e`.

Prefer state/output assertions over interaction assertions. Mock only slow, nondeterministic, or external boundaries; use real implementations or fakes when they keep the test deterministic.

When a work order names an `AC-*` acceptance criterion, keep the mapping visible
in the test name or a nearby `@covers AC-...` comment. Do not copy the complete
requirement into the test.

## Situational guidance

Load only the references that match the change. Skip the rest.

- [contract-tests.md](references/contract-tests.md): shared helpers or
  predicates, multiple input handlers, failure paths, side-effect absence,
  parsers or sanitizers, cross-layer fields, MCP/API catalogs, feature flags,
  optional interfaces and content canonicalization.
- [async-tests.md](references/async-tests.md): concurrency, event ordering,
  cancellation, timers, snapshots versus partial events, hydration, shared
  caches and reactive updates.
- [anti-patterns.md](references/anti-patterns.md): before adding or changing
  mocks, fakes or test-only hooks.

## Steps

### 1. RED — Establish a failing test

1. Identify the behavior to implement or the bug to reproduce.
2. Reuse or extend the smallest suitable test. Add a case only when the
   test-value gate identifies a distinct gap.
3. Run the case and confirm it fails on the expected assertion. Fix compile
   or import errors before evaluating the failure.
   For a brand-new Go package, create the package directory and minimal test package first, then run the focused package test so RED fails on behavior rather than package-selection or import errors.
4. If the case passes, check that the fixture reaches the affected path and
   that the assertion exposes the intended regression.
   Exception: requested test-only contract coverage or an audit assertion repair
   can pass on the current head. Make no permanent production change.
   For an assertion repair, demonstrate RED with a deliberate mutation through
   [test-audit.md](references/test-audit.md), then restore the source.

For bug fixes, use the Prove-It Pattern: reproduce the bug with a failing test before changing production code. A fix without a regression test is not complete unless the change is explicitly untestable and you say why.

### 2. GREEN — Minimal code to pass

1. Write the **minimum production code** to make the failing test pass
2. Do not add extra logic, handle other edge cases, or refactor yet
3. Run the test again and confirm it **passes**
4. If it fails, fix the production code (not the test)

For feature work, keep the command, case, expected failure and observed
failure before the edit, then the passing result for the same case after it.
Include this in the work order's Results prose or the implementation handoff.
For an exemption, explain why it applies and what checks replace it. If the
edit came first, disclose that gap. A later mutation can demonstrate test
sensitivity but cannot establish test-first execution.

### 3. REFACTOR — Clean up

1. Improve production code: extract helpers, rename, simplify — without changing behavior
2. Improve tests: table-driven tests (Go) or `describe`/`it` blocks (TS), remove duplication
3. Run cheap tests after each change. Group expensive reruns by affected inputs.

In tests, prefer DAMP over DRY: each test should read like a small specification. Shared helpers are fine when they remove noise, but not when they hide the scenario.
For fixture setup that needs a canonicalized identifier, use the production helper
instead of copying its algorithm. Keep expected values literal and independent;
if a test needs an independent oracle, keep it local and explain why.

### 4. Repeat

Return to step 1 for the next behavior or edge case. Continue until the feature or fix is complete.

### 5. Final verification

Follow [focused verification](../../../VERIFICATION.md). Report exact commands
and results for the current phase. After a change rerun affected regressions,
including shared dependencies. Reuse valid results for unaffected behavior.
Keep required later gates visible when publishing an authorized PR.

## Red flags

- Writing production code before a failing test exists — delete and start over
- Test passes on first run — revise it, except for requested test-only
  contract coverage or an audit assertion repair with mutation proof
- Fixing a test to make it pass instead of fixing the production code
- Large jumps — multiple behaviors implemented between test runs
- Skipping the refactor step
- Mock setup longer than test logic — consider integration test
- Asserting on mock elements instead of real behavior
- "All tests pass" but no relevant test was actually run
