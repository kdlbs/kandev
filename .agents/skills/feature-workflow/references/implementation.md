# Implementation

Confirm authorization for the reviewed scope. Read the work orders, current
diff and any Resume checkpoint. Follow [spec-driven development](../../spec-driven-development/SKILL.md)
and [TDD](../../tdd/SKILL.md) in dependency order. Before editing production
code, apply the test-value gate and run the applicable failing case. Preserve
the first failure while it is observable.

1. Run each order's exact checks. For nonvisual changes, prove behavior
   at the affected boundary. For CLI changes check command output, exit
   status and side effects in isolation. For rendered outcomes use
   [E2E](../../e2e/SKILL.md) and [isolated controls](../../control-kandev/SKILL.md)
   to prove the outcome in the running app. Check persistence or recovery
   where applicable. Stop disposable instances after use.
2. Apply the [UI guide](../../qa/references/ui-review.md) to affected desktop
   and phone views. Record simplicity and visual quality separately or explain
   why neither applies.
3. Keep the first failure. Fix authorized issues and repeat the failing
   and adjacent checks. Follow the guide's retry limits. Record blocked
   checks and pause when evidence or authority is missing.
4. Update Results and the manifest. Validate the [evidence handoff](evidence-handoff.md)
   before submitting work for review or signaling completion. Include new
   test helpers and fixtures. Use `done` and check the matching manifest item.

When correcting a review finding, reproduce it first. Add regression
coverage when appropriate, refresh the affected evidence and return it
to the reviewer. Leave Review open. The implementer cannot approve the fix.
