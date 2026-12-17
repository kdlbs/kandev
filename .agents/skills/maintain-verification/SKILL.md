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
   raw captures private and out of Git. No external uploads.

## Repeatable maintenance

Run `node scripts/kdev-control.mjs map audit --json` for static drift.
Review changed registrations against the domain recipes. Inspect dynamic
commands and feature-gated routes live. Update inventory.txt only after
confirming a change. Static coverage cannot establish reachability.

Use `node scripts/kdev-control.mjs maintain --full --json` for a complete
pilot sweep. Without --full the last clean successful revision determines
impact. Check manual domains separately. Investigate unknown files before
accepting coverage. A failed or dirty run leaves the cursor unchanged.
Run only one sweep per checkout. A trusted external scheduler can invoke
the same command with --scheduled and KDEV_MAINTAIN=1 on a clean disposable
checkout with synthetic fixtures and no credentials. Unset the variable to
disable it. No schedule is installed. Preserve the first failure and review
the private history under ~/.cache/kdev-control before correcting drift.
