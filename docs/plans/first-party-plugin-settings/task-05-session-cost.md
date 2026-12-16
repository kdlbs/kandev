---
id: 05-session-cost
title: Put Session Cost thresholds first
status: done
wave: 2
depends_on:
  - 01-shared-plugin-setup
plan: plan.md
requirements:
  - REQ-PLUGINS-SETTINGS-006
acceptance_criteria:
  - AC-PLUGINS-SETTINGS-006.2
  - AC-PLUGINS-SETTINGS-006.3
system_design:
  - ../../specs/plugins/system-design/plugin-settings-experience.md
---

# Put Session Cost thresholds first

## Scope

In `kdlbs/kandev-plugin-session-cost`, add the presentation hint to
`manifest.yaml`. Keep both thresholds first, with their labels and units,
and place the command override under Advanced. Update the README settings
section. The chat action and cost lookup use their current code.

## ASCII UI preview

See [UI-05](plan.md#ui-05--session-cost-thresholds).

```text
Installation settings
  Warning threshold (USD)    [      ]
  High-cost threshold (USD)  [      ]
  > Advanced
```

Expanding shows the command field. On a phone stack labels over the fields.

## Implementation acceptance

1. The updated host shows the warning threshold, the high-cost threshold,
   then Advanced. The supported older host exposes each field in the flat form.
2. An administrator can expand the disclosure, edit a setting, save once,
   and reopen the saved value. Capture the collapsed and expanded states for
   the Session Cost PR.

## Verification

```bash
make test
make verify-package-host
```

From the Kandev follow-up worktree, point `KANDEV_E2E_SESSION_COST_PACKAGE`
to the built archive.

```bash
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/plugins/mobile-first-party-plugin-settings-packaged.spec.ts --grep 'Session Cost'
```

## Results

- `make test` passed the Go suite, 27 bundle cases, and the package and
  release verifier checks. Host package verification passed.
- The packaged phone scenario passed the field order and Advanced save.
  The pre-change host displayed every field in the new package's flat form.
- Captured before-and-after threshold settings on desktop and phone with
  the released 0.6.0 package and the verified local package.
