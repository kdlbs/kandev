---
name: tdd
description: Implement changes using Test-Driven Development (Red-Green-Refactor). Use for code changes that need coverage or requested test-value audits.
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
risks.

For test-only seams, first look for proof through an existing production boundary.
Keep necessary performance instrumentation only with a named invariant and no simpler proof.

For a requested test audit or consolidation, load [test-audit.md](references/test-audit.md).
Do not start a broad cleanup as part of ordinary TDD.

## Determine test scope

When implementing a UI work order, read its ASCII UI preview and linked plan
before changing the surface. Use the structural requirements to guide the
existing rendered checks; do not test ASCII whitespace or treat it as exact
pixel geometry. Keep any design revisions synchronized through
`docs/specs/guide/plans-and-work-orders.md#ascii-ui-previews`.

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

When a change targets one path but edits a helper or predicate shared by other
paths, scope the change at the call site or add a regression for every unchanged
path. Shared-helper coverage alone does not prove those paths stayed unchanged.

When one behavior has separate wheel, keyboard, touch, or pointer handlers,
inventory and test every handler with distinct branching. For input at a hard
boundary where the underlying position cannot change, dispatch the input event
or gesture directly. Cover the eligible direction at the boundary, the wrong
direction or off-boundary no-op, one physical gesture firing at most once, and
listener cleanup when the change adds subscriptions. An E2E case for one input
modality does not cover the other handler paths.

When a work order names an `AC-*` acceptance criterion, keep the mapping visible
in the test name or a nearby `@covers AC-...` comment. Do not copy the complete
requirement into the test.

For failure-path tests, inject the error at the boundary the production code claims to handle and exercise the real downstream call chain; do not short-circuit by mocking the handler under test.
When production code has a defensive nil/fallback branch or sanitizes an internal error into a public error, inject that alternate return at the interface boundary and assert the public result plus absence of internal details or sensitive content.
For a test asserting that a side effect does not occur, enable every prerequisite
that would otherwise cause it and add a positive control with the same setup to
prove the side effect is reachable. Observe the actual side effect, not a proxy
that can remain unchanged.

For parser, canonicalization, or sanitization tests, build fixtures from the
producer's exact serialized shape. Include boundary cases such as optional
whitespace, adjacent records, terminators without a newline, and malformed or
unclosed input; assert that untrusted content is removed or fails closed while
independent following content is preserved. A test-only normalized fixture can
pass while the real wire framing still fails.

### Cross-layer contracts

When adding or renaming a field that crosses backend, WebSocket, and frontend
boundaries, use `rg` to trace every producer, DTO, store upsert or partial
merge, reconnect/readiness handler, and consumer before editing. Add focused
coverage at the affected boundaries, including refresh/reconnect and an update
that omits the field, so a partial payload cannot silently discard an existing
value.
For MCP/API tool registration or mode-gated catalogs, add positive tests for
intended modes and negative tests asserting tool absence in every excluded mode.
For opt-in or feature-flagged implementations, exercise both the explicit
enabled path and the disabled/default path; default-path coverage alone does
not prove that the opt-in implementation is wired.

When production behavior depends on an optional interface or type assertion, a
pass-through fake that omits that capability is invalid coverage. Use the real
implementation or a capability-complete fake, and assert the exact accepted
content and trusted context at persistence and dispatch, including empty
expansions and delayed or created-session paths.

When content passes through multiple canonicalizers or a delayed/created-session
path, test each handoff with distinct sentinels and assert exact equality at
persistence and dispatch. Carry the exact value produced at acceptance through
later stages instead of re-deriving it from mutable source data at launch.

### Concurrent and event-driven behavior

Test ordering-sensitive behavior with channels, barriers, or controllable fakes;
do not use sleeps to create a race, except for a bounded, named delay that
models a known poll-loop schedule when synchronization would alter that
relationship. Pause at the ownership boundary, start the
competing operation, then release. Exercise the real delivery path where
practical, and prove the old interleaving fails before the fix. Assert both the
winner state and the untouched replacement state, including relevant buffers,
signals, or queue ownership. Cover stale events acting after a replacement
operation begins, stale-owner handoffs plus same-owner invalidation/no-replay,
cancellation/retry ownership, and at-most-once delivery when they apply. Run
affected Go packages with `-race`.

When a source can deliver either a complete snapshot or a partial event, define
the omission semantics and test both forms. Capture a request-start revision or
epoch before every asynchronous request, inventory all callers, and use
deferred response/event tests to prove ordering. React loading state does not
serialize same-tick callbacks; use an immediate ref or shared in-flight promise
when request identity must be single-flight.

For fetch effects that depend on live store values such as message count, a
dependency rerender is not lifecycle invalidation. Do not let an effect-local
cleanup boolean be the only ownership guard: capture a session, connection, or
attempt generation for response writes and loading finalization, and invalidate
that generation only on the corresponding session/connection change or unmount.
Add a red test that defers the response, triggers a same-session live-row
rerender, and proves the pending state settles without overwriting newer UI.

For hooks writing shared workspace or global caches, test the ownership matrix:
a second consumer preserves valid cached data; an initiator unmount before a
deferred response still reaches terminal state; the latest same-key response
wins over stale completion; and workspace/key switches remain isolated.

During cancellation or recovery, do not broadly suppress stream frames. Suppress
only allowlisted cancellation acknowledgements with immutable operation identity;
same-identity message, thinking, and tool frames remain authoritative activity.
Add a negative regression for each activity class and a transport-boundary test
when ordering depends on subscriber processing.

When delayed state has a lifecycle owner, pair the boundary tests: disposal
before the threshold must cancel timers and emit nothing later; disposal or
replacement after publication must immediately clear externally observable
state; and stale callbacks must not mutate the replacement.

When setup can finish before hydration or restoration, test both readiness
states. Cover state that is ready at setup and state that becomes ready after
listener registration. Drive the readiness transition explicitly and dispose
each added subscription.

When logic rejects ambiguous candidates, filter invalid candidates before the
cardinality check. Cover zero valid candidates, one valid candidate mixed with
invalid candidates, and multiple valid candidates.

For behavior described as remaining reactive, updating, or responding after
initialization, test both the initial state and a deterministic post-initialization
transition. An initial snapshot test cannot prove that a subscription, watcher,
or reconciliation path remains active; trigger a state, event, or input change
and assert the updated outcome. If no public API exposes publication or render
counts, a controlled boundary fake may instrument those events, but retain an
observable state assertion as the proof of behavior.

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

## Testing anti-patterns

**Don't test implementation details:**
- Assert behavior, state, API response, DB row, emitted event, or UI outcome. Avoid assertions that only prove a helper was called or an internal query string happened to be built a certain way.
- Custom hooks and async controller helpers are behavior-bearing logic, not pure React markup: add focused tests for success, failure, cancellation/no-op, and busy/loading-state cleanup.
- When a change adds a bulk or action entry point, test that entry point directly,
  including its empty, partial, and success paths; coverage of a shared helper or
  neighboring single-item flow does not prove the new dispatch path works.
- When an opt-in mode replaces a shared implementation, exercise the real
  component with that mode enabled and production-shaped callbacks, while
  keeping separate assertions for the default path. Conversion tests alone do
  not prove mounted editor reconciliation, selection, undo, or insert-then-submit
  behavior.

**Don't test mock behavior:**
- If your assertion checks a mock element (`*-mock` test ID, mock return value), you're testing the mock, not the code. Test real behavior or don't mock it.

**Don't add test-only methods to production code:**
- `destroy()`, `reset()`, `_testHelper()` that only tests call — put these in test utilities, not production classes.

**Mock minimally and understand dependencies:**
- Before mocking, ask: what side effects does the real method have? Does the test depend on any of them?
- Mock the slow/external part (network, disk), not the method the test depends on.
- If mock setup is longer than test logic, consider an integration test instead.

**Don't use incomplete mocks:**
- Mock the complete data structure as it exists in reality, not just fields your test uses. Partial mocks hide bugs when downstream code accesses omitted fields.
- When adding a named export to a shared module, search for full-module
  `vi.mock()` factories and add the export to each factory. Focused tests can
  pass while a full suite fails on an out-of-date module shape.
- For hook, store-selector, action, or data return-shape changes, use `rg` to
  find every affected `vi.mock()` factory and stubbed consumer, update each
  mock for every consumed field, then run the full owning package test command
  and the nearest real component or consumer test; typecheck alone does not
  catch an omitted runtime field.

**Never swallow errors in tests:**
- `try/catch` that silently ignores failures in test helpers or setup — these hide real failures.

**Don't repeat unchanged passing commands for reassurance:**
- After a clean targeted run, re-run only after code or test inputs change. Move to the next required verification step instead.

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
