---
id: 04-github-status
title: Simplify GitHub Status notifications
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-PLUGINS-SETTINGS-008
acceptance_criteria:
  - AC-PLUGINS-SETTINGS-008.3
system_design:
  - ../../specs/plugins/system-design/plugin-settings-experience.md
---

# Simplify GitHub Status notifications

## Scope

In `kdlbs/kandev-plugin-github-status`, simplify the settings panel in
`ui/bundle.js`. Use the host section and row when available. Keep a labeled
fallback for the minimum supported host, and trim only settings-specific
styles in `ui/plugin.css` as needed. Extend the existing
`tests/ui-action.test.mjs` settings case or harness. The switch stays in the
admin slot and saves through the instance settings webhook.

## ASCII UI preview

See [UI-04](plan.md#ui-04--github-status-notifications).

```text
Notifications
  Notify on status changes                    [On]
  Show a toast when GitHub degrades or recovers.
```

The row keeps its accessible label and touch target as help wraps. Failure
feedback stays by the switch.

## Implementation acceptance

1. Both supported presentations expose one labeled switch. The updated host
   provides the standard touch row. The fallback stays usable on the
   minimum host.
2. The same saved instance setting drives the control and a save failure
   remains visible. Capture the affected phone and desktop panel for the PR.

## Verification

```bash
make test
make verify-package-host
```

From the Kandev follow-up worktree, point `KANDEV_E2E_GITHUB_STATUS_PACKAGE`
to the built archive.

```bash
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/plugins/mobile-first-party-plugin-settings-packaged.spec.ts --grep 'GitHub Status'
```

## Results

- `make test` passed the Go suite, 26 Node cases, and the verifier scripts.
  Host package verification passed.
- The packaged phone scenario passed the touch switch and persisted value
  checks. The Node cases exercised the fallback layouts and a failed save.
- Captured before-and-after notification settings on desktop and phone with
  the released 0.5.0 package and the verified local package.
