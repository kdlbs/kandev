---
id: "04-archives"
specification_version: 1
title: "Build two external Files archives"
status: pending
wave: 2
depends_on: ["01-projection"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-FILES-004
acceptance_criteria:
  - AC-PLUGINS-FILES-004.1
  - AC-PLUGINS-FILES-004.2
system_design:
  - ../../specs/plugins/system-design/files-providers.md
---

# Task 04 — Build two external Files archives

## Summary

Produce two independently reproducible UI packages. Record external commit and lockfile hashes alongside host evidence.

## In scope

After repository authorization use kdlbs/kandev-plugin-files from the official template and an independently initialized custom project. Each owns manifest, src, tests, lockfile, README and npm scripts below. Test fixture snapshots, keyboard and touch intents, virtualization and unmount cleanup without a host checkout. Document grants, setup, rollback and supported versions.

## Out of scope

Creating repositories without authorization, marketplace publication or bundling host internals.

## Acceptance

  - Both original archives survive independent tests. Failed fork build leaves edits and last good bytes intact.


  - Both presentations emit identical intents and dispose cleanly.

## ASCII UI preview

UI-01 Desktop and UI-02 Phone excerpts for AC-PLUGINS-FILES-004.2.
Use the [combined preview](plan.md#ascii-ui-preview) for host context.

```text
UI-01 Desktop               UI-02 Phone
[Search] [+] [Collapse all] [Search] [+] ...
v api                       v api
  main.go         [...]       main.go    [...]
```

Keep controls fixed above scrolling rows. Preserve touch sizes and labels.
Review both fixture captures for clipping, focus and visual hierarchy.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/plugin-sdk/src/index.ts",
    "docs/public/plugins-authoring.md",
    "scripts/pluginsdk/pack-candidate.test.mjs"
  ],
  "scenarios": [
    {
      "id": "independent",
      "ac": [
        "AC-PLUGINS-FILES-004.1"
      ],
      "owner": "04-archives",
      "setup": "Two clean isolated source checkouts and identical pinned SDK",
      "action": "Build and package both, then edit an official fork and deliberately break its rebuild",
      "expected": "Both original archives survive independent tests. Failed fork build leaves edits and last good bytes intact.",
      "check": "Compare dependency trees, bundler module graphs, archive contents, SDK integrity and fork diff before and after failure.",
      "surfaces": []
    },
    {
      "id": "fixture-render",
      "owner": "04-archives",
      "ac": [
        "AC-PLUGINS-FILES-004.2"
      ],
      "setup": "Each clean build with public fixture props and multi-root data",
      "action": "Render both modes, expand rows and invoke a touch menu then unmount",
      "expected": "Both providers retain ordered labels and action IDs. Compact mode affects desktop only. No listener survives unmount.",
      "check": "npm test runs src/files.test.ts against fixture host React and UI controls. Inspect browser captures and emitted intents.",
      "surfaces": [
        "desktop/fixture",
        "phone/fixture"
      ]
    }
  ]
}
```

## Verification

Workspace resolution can hide forbidden imports. Run outside the monorepo with no parent dependencies. Reject aliases, private imports and bundled React. Set OFFICIAL and CUSTOM to absolute clean checkout paths. Record packed candidate integrity separately from released floor proof.

```bash
set -e
for repo in "${OFFICIAL:?}" "${CUSTOM:?}"; do
  (cd "$repo" && npm ci && npm ls @kdlbs/plugin-sdk && npm run typecheck && npm test && npm run build && npm run package && sha256sum package-lock.json dist/*.tar.gz)
done
node scripts/validate-public-docs.mjs
```

Retain commands, exact input revisions, assertions and observed outcomes
with hashes under the private run directory. Reconcile inputs with actual
files before evidence capture. Apply the [UI review](../../../.agents/skills/qa/references/ui-review.md) to the fixture and record simplicity and visual quality separately.

## Files likely touched

  - `apps/packages/plugin-sdk/src/index.ts`
  - `docs/public/plugins-authoring.md`
  - `scripts/pluginsdk/pack-candidate.test.mjs`

## Dependencies

01-projection. Apply the [entry gates](plan.md#decisions).

## Risks

Workspace resolution can hide forbidden imports.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/plugins/requirements/files-providers.md),
[design](../../specs/plugins/system-design/files-providers.md) and scenario inputs above.

## Results

Pending.
