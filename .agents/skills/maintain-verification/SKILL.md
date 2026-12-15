---
name: maintain-verification
description: Check the Kandev verification controls and journey map for drift, including a live smoke pass. Use on demand when the app or controls change.
---

# Maintain verification

1. Read [control-kandev](../control-kandev/SKILL.md) and its
   [feature map](../control-kandev/references/features/README.md).
   Compare the affected user routes, prerequisites and recently changed
   entry points with the owning specs and actual page objects. Check for
   missing or duplicated routes. Keep one map entry per user goal.
2. Run `node --test scripts/kdev-control.test.mjs`, then
   `node scripts/kdev-control.mjs smoke --journeys all --json` from root.
   The latter checks map links and runs both managed browser projects
   sequentially. A broken link stops the run. Correct stale links first.
   Check the returned report files after teardown. Run the interactive
   start, doctor and stop cycle when changing those controls.
3. Exercise any changed steps outside the automated assertions directly.
   For visual conclusions follow the [UI review](../qa/references/ui-review.md).
   Record the attempted route and exact missing prerequisite for unavailable
   cases. A skipped case cannot be reported as verified.
4. Distinguish stale instructions, tooling failures, unavailable infrastructure
   and product regressions. Confirm intended behavior against the owning
   requirement. Fix guidance or controls within scope and run the affected
   path again. Report product regressions with reproduction steps. Never
   change expected behavior simply to make a run green.
5. Present coverage, untested paths, attempts, limitations and cleanup status.
   Use Kandev rich output for structured results when available. Keep local
   raw captures private and out of Git. No scheduled runs or external uploads.
