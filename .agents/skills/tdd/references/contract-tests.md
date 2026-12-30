# Contract and failure-path tests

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
