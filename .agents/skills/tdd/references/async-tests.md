# Concurrent and event-driven behavior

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
