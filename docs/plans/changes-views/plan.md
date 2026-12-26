---
created: 2026-12-25
status: implemented
requirements:
  - REQ-PLUGINS-CHANGES-VIEWS-001
system_design:
  - ../../specs/plugins/system-design/changes-views.md
legacy_specs: []
---

# Implementation plan for replaceable Changes views

## Overview

Prove that a separately built plugin can replace how the existing Changes
panel presents working files while agents continue running. Start the SDK
registration and host file projection independently. Integrate their results
in one selectable, reversible experience.

## Decisions

- The user wants both official bases that people can customize and independent
  applications they can host and share from their repositories. This first
  [experiment](https://github.com/kdlbs/kandev/issues/6215) uses the existing
  package route and a test-only provider. See the [ADR](../../decisions/2026-12-25-replaceable-changes-views.md).
- Planning choices are a declarative grouped layout and browser-local selection
  per user and workspace. Keep existing tree and flat preferences intact.
- The next checkpoint is whether the example can be authored against the
  packed SDK, survive an update and preserve correct Git targets. Record gaps
  before broadening to whole-panel replacement, source previews, versioned
  app templates, or composing standalone canvases and portable workflows.

## Scope

Include registration, grouped and native rendering, persistence, recovery,
author example and desktop/phone behavior. Exclude new plugin managers, remote
code loading, agent activation, production repositories, collaboration,
Git transport changes and CI infrastructure. Publication is deferred to the
assigned PR step.

## Technical approach

See the [requirements](../../specs/plugins/requirements/changes-views.md)
and [design](../../specs/plugins/system-design/changes-views.md). At checkout
`295305842679`, `host.ts` stages the owner-bound registry, and both layouts
use `ChangesPanelBody`. Extend those paths. Keep the existing timeline's
repository and staging partition, selection keys and viewport. Preserve the
existing panel identity. The third order connects the contributions and
the host model, adds the chooser, and exercises the real fixture package.

| Source | Transport and identity | Expected result | Proof |
| --- | --- | --- | --- |
| Official | Embedded, reserved Default | Existing flat/tree path offline | Native timeline and filter tests |
| Trusted installed plugin | Staged UI bundle, owner + local ID, v1 | Selected groups only | Packed SDK and fixture install |
| Older host or plugin | Missing optional method | Feature detection leaves other contributions active | Consumer and lifecycle tests |
| Invalid output or unavailable selection | Exact saved owner only | Native files and restore | Projection and browser recovery |
| Failed candidate | Existing loader generation | Previous registration stays active | Host lifecycle test |

## Work orders

- [x] [Task 01: Register versioned Changes views](task-01-register-views.md)
- [x] [Task 02: Preserve file identity in grouped projections](task-02-project-files.md)
- [x] [Task 03: Select and recover working file views](task-03-select-views.md)

Orders 01 and 02 have disjoint files. Order 03 needs both contracts.
On interruption save Resume with evidence and run
`python3 scripts/plan.py next docs/plans/changes-views --json`.
A time limit never converts missing proof to a pass.

## ASCII UI preview

UI-01 Desktop, task > Changes, with an enabled alternative. The fixed
chooser opens a radio menu. The list below scrolls in the existing viewport.

```text
Changes                     [Search] [...]
Working files             [By layer v]
                          ( ) Default
                          (*) By layer / Example
v Unstaged (3)
  Frontend
    app.tsx                         +2
  Tests
    app.test.ts                     +4
  Other
    README.md                       +1
v Commits
```

UI-02 Phone, task Views > Changes. Tap the fixed chooser to open a single
inset sheet. Choosing a row closes it and returns to the grouped list.

```text
Changes           [Search]
Working files [By layer v]
v Unstaged (3)
  Frontend
    app.tsx             +2
+------------------------+
| Working files      [x] |
|   Default              |
| * By layer             |
|   Example              |
+------------------------+
```

UI-03 Both layouts, selected provider unavailable or invalid. Host controls
remain outside the provider and precede the usable native list.

```text
Working files   [Default v]
View unavailable. [Restore default]
v Unstaged (3)
```

Require this hierarchy, selected indicator, readable owner, status and
recovery. Text and spacing are illustrative. With no choices or override,
omit the row entirely. Loading uses the native list or last good provider,
with no destructive preference reset. Announce failed saves in the same
status area. Use a 28px desktop trigger, 44px phone/coarse targets, focus
return, keyboard dismissal, safe-area clearance and one internally scrolling
option list like `mobile/plugin-panel-picker.tsx`. Test UI-01 and UI-02
against AC-PLUGINS-CHANGES-VIEWS-001.2 through .5 and UI-03 against .6 in
the desktop and phone journeys.

## Tests

Paths below are relative to `apps/web` unless specified. Case names identify
the intended assertions for new or extended tests.

- .1 in `lib/plugins/host-lifecycle.test.ts`, “keeps the previous Changes
  view on invalid replacement”, and `lib/plugins/sdk-contract.test.ts`,
  “detects optional Changes view support”. Compile the packed example in
  repo-root `scripts/pluginsdk/pack-candidate.test.mjs`.
- .2 and .3 in `components/task/changes-timeline-model.test.ts` and
  `components/task/changes-view-projection.test.ts`, “keeps native order”
  and “partitions equal paths by repository, stage and layer”.
- .3 and .5 in `components/task/changes-timeline-working-tree.test.tsx`,
  “targets the displayed range after replacement”.
- .4 and .6 in `components/task/changes-view-choice.test.tsx`,
  “scopes preferences and reports failed writes” and “restores after a
  provider disappears”. Check malformed output in the projection test.

## E2E tests

Order 03 owns .2 through .6 in `e2e/tests/plugins/changes-views.spec.ts`
(chromium) and `e2e/tests/plugins/mobile-changes-views.spec.ts`
(mobile-chrome). Use the existing managed build and fixture, plus the
unchanged filter and selection regressions. Collect comparable default
filter run timings before and after the integration on the same host,
including large lists. Record tool versions, build reuse, and separate setup
from test time. This is a local baseline only. No CI speedup is assumed.
Keep broader web lint, type and E2E coverage in normal CI and confirm its
actual triggers at publication. No local acceptance proof is deferred.

## Verification results

All three orders passed locally on 2026-12-25. The optional contract compiled
in a packed SDK consumer. A failed replacement retained its predecessor.
The registry, projection and integration suites passed 58, 22 and 69 Vitest
tests respectively. See each order for focused commands and private evidence.

The managed runs used Node 24.19.0, pnpm 9.15.9 and Playwright 1.61.1 on
the same host with one worker. The pre-integration filter suite used a fresh
build and took 17.4 s in Playwright and 46.9 s including setup. The integrated
desktop run reused backend and plugin artifacts, rebuilt the web assets and
passed seven tests in 50.9 s, or 68.9 s including setup. The three individual
filter journeys took 4.7, 3.8 and 5.4 s before integration and 4.6, 4.0 and
5.5 s afterward. The last exercise used 50,000 files. These are single-run
observations with different surrounding suites.

The phone run reused all three artifacts and passed both tests in 31.4 s,
or 35.1 s including setup. Both layouts continued the same mock agent turn,
kept the saved choice across reloads and restored native rows after invalid
output. The desktop index contained only the two selected paths. Review of
the ten captures found readable choices, clear recovery and intact host
controls. The in-tree example remains a test fixture. A separate local plugin
repository demonstrated installation, upgrade, failure recovery and removal
using the public extension point. Follow-up mobile checks covered keyboard
focus and rotation with 18 contributed options. Publication is deferred.

## Risks

A mismatched displayed order can stage the wrong file. Rendering in the
same origin still requires trusted code. The packed consumer depends on
the repository's pinned toolchain and local package availability. No timing
or production distribution claim follows from a working fixture.
