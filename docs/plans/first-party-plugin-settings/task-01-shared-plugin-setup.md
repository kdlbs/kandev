---
id: 01-shared-plugin-setup
title: Shared plugin form and connection links
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-PLUGINS-SETTINGS-006
  - REQ-PLUGINS-SETTINGS-007
acceptance_criteria:
  - AC-PLUGINS-SETTINGS-006.1
  - AC-PLUGINS-SETTINGS-006.2
  - AC-PLUGINS-SETTINGS-006.4
  - AC-PLUGINS-SETTINGS-007.1
  - AC-PLUGINS-SETTINGS-007.2
system_design:
  - ../../specs/plugins/system-design/plugin-settings-experience.md
---

# Shared plugin form and connection links

## Scope

Allow administrators to configure installation fields alongside the relevant
personal preferences. Keep one host-owned form and verify that the packaged
Voice plugin displays it under OpenAI without duplicating the standard card.

Implement optional form order and Advanced presentation in
`apps/web/lib/plugins/config-schema.ts` and `components/settings/plugins/plugin-config-form.tsx`.
Use the existing form draft for both groups. Add the owner-scoped connection
entry point to `components/settings/plugins/plugin-detail.tsx`. Reuse the
registered integration settings alias in `src/settings-routes.tsx`.
Localize any new host copy and update `docs/public/plugins-manifest.md` and
`docs/public/plugins.md`. This work order owns the host fixture and the
packaged mobile cases. Provider logic and plugin configuration writes use
their current code.

## ASCII UI preview

See [UI-01](plan.md#ui-01--bitbucket-connection) and the form in
[UI-05](plan.md#ui-05--session-cost-thresholds).

```text
Bitbucket                         Installation settings
[Open workspace connection]        Required and ordinary fields
Repository transport                > Advanced (optional fields)
> Details
```

Use direct navigation and one settings scroll pane. Phone labels wrap above
fields when needed. The connection link and disclosure each have a 44px
touch target.

## Implementation acceptance

1. A fixture proves declared order, visible required fields, advanced field
   access, and retention of drafts and validation across disclosure changes.
   Plain and malformed schemas keep all fields reachable.
2. The active plugin shows its own integration links and reaches the active
   workspace with existing permission checks. An unrelated or unloaded
   contribution has no link on that page.
3. The shared mobile scenario verifies hit areas, the workspace destination,
   an advanced edit, and no document overflow. Capture the host states for
   the Kandev PR.

## Verification

Extend the config schema and integration route unit cases and the existing
plugin defaults and mobile plugin row scenarios with focused assertions.
Create the opt-in packaged phone spec described in the plan. Run its
Bitbucket case with the existing release package to confirm the same route
is used without a Bitbucket code change.

```bash
pnpm --dir apps --filter @kandev/web exec vitest run lib/plugins/config-schema.test.ts src/plugin-integration-settings-route.test.tsx
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/plugins/plugin-settings-defaults.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/plugins/mobile-plugin-settings-row.spec.ts
KANDEV_E2E_BITBUCKET_PACKAGE="$KANDEV_BITBUCKET_PACKAGE" pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/plugins/mobile-first-party-plugin-settings-packaged.spec.ts --grep Bitbucket
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

`KANDEV_BITBUCKET_PACKAGE` points to the existing catalog release downloaded
for disposable testing.

## Results

- Both focused Vitest suites passed with 14 tests. The new parser case first
  reproduced the missing field order.
- The desktop Save defaults and Advanced draft scenario passed. The
  combined phone run passed the fixture route and all five packaged cases.
- The frontend typecheck, changed-file Oxlint, i18n checks, public docs
  validators, and specification validation passed.
- Captured before-and-after desktop and phone views with the same
  Bitbucket 0.6.0 package.
