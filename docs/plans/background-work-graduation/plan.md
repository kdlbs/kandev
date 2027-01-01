---
status: implemented
created: 2026-12-15
requirements:
  - REQ-PLATFORM-BG-GRADUATION-001
system_design:
  - ../../specs/platform/system-design/background-work-graduation.md
---

# Graduate background work inspection

One follow-up PR on main after #5924. Follow the [requirements](../../specs/platform/requirements/background-work-graduation.md)
and [design](../../specs/platform/system-design/background-work-graduation.md).
Target 18 visible feature controls and 21 registered feature identities from
19 and 22 at be4b7e352d4f. Debug mode is counted separately.

## Delivery order

- [x] [01 Verify provider and upgrade readiness](task-01-readiness.md)
- [x] [02 Retire the shared switch and verify the user journeys](task-02-graduation.md)

Do not remove the switch while live evidence is missing or a known operator
dependency is unresolved. The most consequential regression would be sending
an action to a different job after reconnection. Exercise two concurrent jobs
and compare both provider and viewer state. Explicit false installations
will gain inspection and supported actions. Document this breaking change in
the PR and release highlight. No SSH or canvas graduation.

## Verification

Run the commands in order from the repository root. Start with
`(cd apps && pnpm install --frozen-lockfile)`. Use isolated runtime data,
record versions and distinguish live, simulated and skipped scenarios.
Repeat live checks against the final implementation before delivery.
The prior convergence checks verified an effective opt-out. They cannot
establish that removing it is safe.

## ASCII UI preview

UI-01 covers AC-PLATFORM-BG-GRADUATION-001.1 and .2. Settings > System >
Feature Toggles loses the Agent background work row on both layouts.
Existing order, scroll behavior and all other controls stay intact.
Inspect these existing task entries after upgrade.

```text
Desktop task > Add panel > Background Work
[Active] [History]    No active background work.

Phone task > Panels
[Background Work]
[Active] [History]
No active background work.
```

The navigation and empty-state behavior are required. Wording and spacing
are illustrative. Preserve localized labels, keyboard and touch access, and
existing compact layouts. No new UI or replacement preference.
