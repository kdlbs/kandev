---
id: 03-plugin-defaults
title: Save required defaults without a draft
status: done
wave: 3
depends_on:
  - 01-plugin-detail
plan: plan.md
requirements:
  - REQ-PLUGINS-SETTINGS-004
acceptance_criteria:
  - AC-PLUGINS-SETTINGS-004.1
  - AC-PLUGINS-SETTINGS-004.2
system_design:
  - ../../specs/plugins/system-design/plugin-settings-experience.md
---

# Save required defaults without a draft

## Scope

Keep the required-default check in `usePluginConfigForm`. Separate it from the route dirty contributor. Use the Installation settings action for an explicit valid **Save defaults**. Use the existing form update, validation, masked response, and restart flow. Keep the shared Save changes action for edits and preserve navigation protection for dirty drafts.

Own `use-plugin-config-form.ts`, the Installation settings action in `PluginDetail`, and its translations and tests. Use a fixture with a required enum and its default. This fixes Prompt History through the generic form and does not edit its package.

## ASCII UI preview

UI-03 excerpt from the [combined preview](plan.md#ui-03--required-defaults-on-first-open).

```text
Installation settings
  Numbers format                        [Inline v]
  Save the displayed defaults to finish setup.  [Save defaults]
```

The phone stacks the action beneath the explanation. If the user changes a setting, the usual Save changes and Reset actions appear.

## Implementation acceptance

1. The untouched fixture opens and leaves without a write or prompt. An admin can save the defaults once.
2. Save failure preserves retry. An actual edit uses the route coordinator. Tests cover a missing required field and a stored masked credential.

## Verification

```bash
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps --filter @kandev/web exec vitest run components/settings/plugins/use-plugin-config-form.test.ts components/settings/plugins/plugin-config-form.test.tsx
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/plugins/plugin-settings-defaults.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/plugins/mobile-plugin-settings-row.spec.ts
```

## Results

- Config-form unit tests cover an untouched required default, an actual edit, save failure retry, and a masked credential.
- `pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/plugins/plugin-settings-defaults.spec.ts` passed.
