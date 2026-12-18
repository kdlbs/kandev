# Implementation

Confirm authorization for the reviewed scope. Read the work orders, current
diff and any Resume checkpoint. Follow [spec-driven development](../../spec-driven-development/SKILL.md)
and [TDD](../../tdd/SKILL.md) in dependency order. Before editing production
code, apply the test-value gate and run the applicable failing case. Preserve
the first failure while it is observable.

Use `python3 scripts/plan.py context <package> --json` for navigation.
Keep logs in private artifacts. Read the summary first and expand failures.
Wait for running builds and reuse matching outputs after checking their inputs.
Avoid repeating package validation or broad audits after every local edit.

1. Run each order's exact checks. Keep scoped regression, build, lint and
   high-risk prerequisites early. Run shared journeys once at their integrated
   order on unchanged inputs. For nonvisual changes, prove behavior
   at the affected boundary. For CLI changes check command output, exit
   status and side effects in isolation. For rendered outcomes use
   [E2E](../../e2e/SKILL.md) and [isolated controls](../../control-kandev/SKILL.md)
   to prove the outcome in the running app. Check persistence or recovery
   where applicable. Stop disposable instances after use.
2. Capture functional proof and check obvious usability defects at the
   rendered journey. The initial reviewer owns full design QA. Apply the [UI guide](../../qa/references/ui-review.md) to affected desktop
   and phone views. Record simplicity and visual quality separately or explain
   why neither applies.
3. Keep the first failure. Fix authorized issues and repeat failed and
   adjacent checks. Follow [recovery and retry limits](../../qa/references/ui-review.md#select-and-recheck).
   On a blocker, record observed proof and a Resume checkpoint, recompute
   `plan.py next <package> --json` across the authorized scope, and continue
   every safe independent ready order without prompting. Do not reselect
   blocked work or rewrite dependencies. Ask the original planner through an
   authorized existing channel when diagnostics identify an unnecessary
   start dependency. Finish independent checks even if one remains blocked.
4. Include new helpers and fixtures in the inputs. Update Results and the
   manifest. Mark only verified orders `done` and check their manifest items.
   For incomplete work, leave its item unchecked, record the blocker and next
   safe action in Resume, and stop that order without signaling completion.
   Continue other safe authorized ready orders.
5. Immediately before handing off the versioned package, run the full
   [implementation check](evidence-handoff.md#implementation-check).
   Require exit zero and `action=complete`. Neither `validate` nor `next`
   proves completion. If the check fails, keep Implement open. Include
   the command, action, base and identity in a successful handoff.

When correcting a review finding, reproduce it first. Add regression
coverage when appropriate, refresh the affected evidence and return it
to the reviewer. Leave Review open. The implementer cannot approve the fix.
