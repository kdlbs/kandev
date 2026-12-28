---
id: "02-project-files"
specification_version: 1
title: "Preserve file identity in grouped projections"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-CHANGES-VIEWS-001
acceptance_criteria:
  - AC-PLUGINS-CHANGES-VIEWS-001.2
  - AC-PLUGINS-CHANGES-VIEWS-001.3
  - AC-PLUGINS-CHANGES-VIEWS-001.6
system_design:
  - ../../specs/plugins/system-design/changes-views.md
---

# Task 02: Preserve file identity in grouped projections

## Summary

Build a pure host-side projection over the existing ChangedFile records. Verify that regrouping cannot lose, duplicate or retarget working files.

## In scope

- Derive per-repository and per-stage buckets, readonly presentation copies, ordered IDs and a lookup to original file targets. Reuse changesFileSelectionKey and groupByRepositoryName.
- Validate unknown renderer output per bucket and reject the entire snapshot on invalid membership, exceptions or malformed labels. Return ordered originals for selection and heading metadata for the timeline. Keep native input untouched.
- Work only on host data helpers. Accept a synchronous callback parameter and use host structural data, leaving public SDK binding and all rendering to order 03.

## Out of scope

SDK declarations, a second public schema, registry code, React components and new Git operations.

## Acceptance

- Native mode retains input order and existing target identity.
- A valid grouped output exposes one ordered list of original targets shared by display and selection.
- A foreign or missing file, duplicate key or callback failure returns the whole native projection without mutating input.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/changes-view-projection.ts",
    "apps/web/components/task/changes-view-projection.test.ts",
    "apps/web/components/task/changes-panel-helpers.ts",
    "apps/web/components/task/changes-timeline-selection.ts",
    "apps/web/components/task/changes-timeline-selection.test.ts",
    "apps/web/lib/group-by-repo.ts"
  ],
  "scenarios": [
    {
      "id": "ordered-targets",
      "owner": "02-project-files",
      "ac": [
        "AC-PLUGINS-CHANGES-VIEWS-001.2",
        "AC-PLUGINS-CHANGES-VIEWS-001.3"
      ],
      "setup": "Use equal paths in different roots, sections and layers plus a filtered subset.",
      "action": "Project native, reordered groups and a subsequent Git update.",
      "expected": "The native order is unchanged and every grouped ID resolves to the current exact original in display order.",
      "check": "Run projection and selection Vitest cases below. Compare object targets and ordered keys.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "invalid-groups",
      "owner": "02-project-files",
      "ac": [
        "AC-PLUGINS-CHANGES-VIEWS-001.6"
      ],
      "setup": "Use a good first bucket and malformed second bucket.",
      "action": "Try missing, repeated and foreign IDs, empty groups, promise, thrown exception and input mutation.",
      "expected": "All files remain available in native order. No partial groups or original mutations survive.",
      "check": "Run invalid output cases in changes-view-projection.test.ts below. Inspect native fallback and unchanged input.",
      "surfaces": []
    }
  ]
}
```

## Verification

Exercise ordered-targets before integration. Use the current timeline selection helpers to decode the result independently. This is a nonvisual data boundary. Keep the fixture local to the unit test.

Run from the repository root. In a fresh checkout first run `(cd apps && pnpm install --frozen-lockfile)`. Retain the focused command logs and observed outcomes per scenario.

```bash
(cd apps/web && pnpm exec vitest run components/task/changes-view-projection.test.ts components/task/changes-timeline-selection.test.ts)
(cd apps/web && pnpm exec oxlint components/task/changes-view-projection{,.test}.ts)
git diff --check
```

## Files likely touched

- `apps/web/components/task/changes-view-projection.ts`
- `apps/web/components/task/changes-view-projection.test.ts`
- `apps/web/components/task/changes-panel-helpers.ts`
- `apps/web/components/task/changes-timeline-selection.ts`
- `apps/web/components/task/changes-timeline-selection.test.ts`
- `apps/web/lib/group-by-repo.ts`

## Dependencies

None.

## Risks

Path-only keys can stage another repository’s file. Repeated linear searches will amplify large updates. Keep validation linear in the supplied files.

## Parallelism

`parallel-safe`

## Inputs

[Requirement](../../specs/plugins/requirements/changes-views.md) and [design](../../specs/plugins/system-design/changes-views.md). The scenario manifest includes runtime and test references alongside edit targets.

## Results

The focused Vitest command above first showed 16 failures with a native-only projection, including zero of three expected calls. A malformed array-length regression failed separately before bounds checks. All 22 tests then passed. Formatting, Oxlint and diff checks passed. This order changes no UI.

```json
[
  {
    "id": "ordered-targets",
    "attempt": 1,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "3fc7419707721c7c75e8137615e9df0d9f39cc9fe42f1d1b7983c48a5c2a997f",
    "observed": "Reordered files retain original objects and exact decoded Git targets across repository, stage and layer boundaries. Empty selection keeps original arrays.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/02-red.log",
      "/root/.cache/kdev-control/runs/changes-views/02-green.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/02-red.log": "37d3af9c43589d4c892c056eb305ae5eb5cb00bb0cf2f6e323d7aa27d5fedc05",
      "/root/.cache/kdev-control/runs/changes-views/02-green.log": "c44d82485a587109c02595a615e1f92b3a2775485121a6f4038ba1b202a730f9"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "invalid-groups",
    "attempt": 1,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "3fc7419707721c7c75e8137615e9df0d9f39cc9fe42f1d1b7983c48a5c2a997f",
    "observed": "Malformed, foreign, async, throwing or mutating output restores the full native snapshot, including when a later bucket fails.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/02-red-array.log",
      "/root/.cache/kdev-control/runs/changes-views/02-green.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/02-red-array.log": "ed686041de2aa3d170cb1790f3fc8b0c0adf427acc666066069ceef53f25025a",
      "/root/.cache/kdev-control/runs/changes-views/02-green.log": "c44d82485a587109c02595a615e1f92b3a2775485121a6f4038ba1b202a730f9"
    },
    "verdict": "pass",
    "review": {}
  },
{"id": "ordered-targets", "attempt": 2, "revision": "eb82ad3ef021 merged with main fe528ad74e2b, working tree", "digest": "994517bbc6003733f80ff04ed1dd035bf9b75cddccb091227384f339f4240f25", "observed": "22 projection and selection tests passed, including equal paths across repository, stage and layer.", "evidence": ["~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/02-vitest.log"], "sha256": {"~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/02-vitest.log": "a0525d7332fe593c0a06b0f743b47a0db3a6a1578bf7c9099114d7c27ad8603d"}, "verdict": "pass", "review": {}, "resolution": "Synced main, including ignored files in Changes."},
{"id": "invalid-groups", "attempt": 2, "revision": "eb82ad3ef021 merged with main fe528ad74e2b, working tree", "digest": "994517bbc6003733f80ff04ed1dd035bf9b75cddccb091227384f339f4240f25", "observed": "22 projection and selection tests passed, including native fallback for invalid output.", "evidence": ["~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/02-vitest.log"], "sha256": {"~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/02-vitest.log": "a0525d7332fe593c0a06b0f743b47a0db3a6a1578bf7c9099114d7c27ad8603d"}, "verdict": "pass", "review": {}, "resolution": "Synced main, including ignored files in Changes."}
]
```
