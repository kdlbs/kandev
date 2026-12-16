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
3. Keep the first failure. Fix authorized issues and repeat failed and
   adjacent checks. Follow [recovery and retry limits](../../qa/references/ui-review.md#select-and-recheck).
   Finish independent checks even if one outcome remains blocked.
4. Include new helpers and fixtures in the inputs. Update Results and the
   manifest. Mark only verified orders `done` and check their manifest items.
   For incomplete work, leave the item unchecked, record the blocker and
   next safe action in Resume, and stop without a completion signal.
5. Immediately before handing off the versioned package, run the full
   [implementation check](evidence-handoff.md#implementation-check).
   Require exit zero and `action=complete`. Neither `validate` nor `next`
   proves completion. If the check fails, keep Implement open. Include
   the command, action, base and identity in a successful handoff.

When correcting a review finding, reproduce it first. Add regression
coverage when appropriate, refresh the affected evidence and return it
to the reviewer. Leave Review open. The implementer cannot approve the fix.
