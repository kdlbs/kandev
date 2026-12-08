---
id: 03-provider-usage
title: Make provider discovery the empty-state action
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-PLUGINS-SETTINGS-008
acceptance_criteria:
  - AC-PLUGINS-SETTINGS-008.2
system_design:
  - ../../specs/plugins/system-design/plugin-settings-experience.md
---

# Make provider discovery the empty-state action

## Scope

In `kdlbs/kandev-plugin-provider-usage`, update the settings action area
and empty state in `ui/bundle.js`. Shorten the introduction in
`manifest.yaml`. Extend the existing settings UI tests under `test/`.
Reuse the current discovery and refresh functions and data.
Provider connections, per-provider editors, and schema fallback use their
existing paths.

## ASCII UI preview

See [UI-03](plan.md#ui-03--provider-usage-actions).

```text
Detected providers
No providers detected
[Rescan providers]
```

With providers present, **Refresh usage** is primary and **Rescan providers**
is secondary. On a phone place wrapping actions below the provider state.

## Implementation acceptance

1. A completed empty scan shows one primary rescan action. The button invokes
   discovery and shows progress. An error allows retry.
2. A populated list shows both actions and refresh hits the existing usage
   path. Package evidence covers the phone action target, the empty state,
   and a populated state.

## Verification

```bash
make test
make verify-package-host
```

From the Kandev follow-up worktree, point `KANDEV_E2E_PROVIDER_USAGE_PACKAGE`
to the built archive. Use fixture responses for discovery and usage.

```bash
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/plugins/mobile-first-party-plugin-settings-packaged.spec.ts --grep 'Provider Usage'
```

## Results

- `make test` passed the Go suite, 106 Node cases, and package and release
  verification fixtures. `make check-format vet` and host package
  verification passed.
- The packaged phone scenario passed from empty discovery through a
  successful rescan and usage refresh.
- Captured before-and-after empty states on desktop and phone with the
  released 0.18.0 package and the verified local package.
