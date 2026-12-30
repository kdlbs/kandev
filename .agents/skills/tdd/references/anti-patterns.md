# Testing anti-patterns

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
