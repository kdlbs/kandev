---
created: 2026-12-25
status: implemented
requirements:
  - REQ-PLUGINS-UI-KIT-001
system_design:
  - ../../specs/plugins/system-design/ui-kit.md
legacy_specs: []
---

# Shared plugin UI kit

## Overview

R02 of [the workbench epic](https://github.com/kdlbs/kandev/issues/6215)
builds a single action menu and tests its portability. See the
[requirements](../../specs/plugins/requirements/ui-kit.md) and
[design and export inventory](../../specs/plugins/system-design/ui-kit.md).

## Scope

Include one typed control, a runnable starter fixture, author documentation
and an independently built local consumer. Exclude R04 audit, general SDK locks,
new grants, core screen changes, release automation and view replacement.
Publication is deferred to the assigned PR step.

## Decisions

2026-12-26. The user delegated the R02 scope choice in primary session
999fdde6-f56f-4c1c-9394-b4866e55216e (question r02_implementation).
The coordinator selected the host PR above #6240 and local independent
verification. AC-PLUGINS-UI-KIT-001.4 and external-preview previously required
hosted source at Implement. Require a separate local Git checkout, locked
candidate and both installed browser journeys now. This lets host review
proceed without publishing an unauthorized repository. No prior attempts.
Original order archived at ~/.cache/kdev-control/runs/r02/original.md
(SHA256 49df70d586ff2c527e886d78094c49026909f3e6dd2601bdb12683ad1ec6ca13).

**Open follow-up before hosted acceptance**. Once a repository is authorized,
publish the forkable example, verify the immutable remote revision and SDK
floor, then repeat the isolated install and both external-preview projects.
Retain hosted proof separately. Local checks do not establish release.

The menu is a planning choice. Existing slot Action throws outside its provider.
The shared DropdownMenu already handles the phone presentation. Use it from
an ordinary plugin route so authors need neither slot context nor two layouts.
Keep the external plugin in an authorized dedicated repository. No repository
creation or SDK release follows from this plan.

## Technical approach

Extend PluginUIApi first, then wire PLUGIN_UI and the starter. A clean checkout
of the external source repeats the interaction against the same candidate.
On 2026-12-30 the coordinator moved the UI kit off the original stack.
Target main directly. The menu uses the base SDK and host primitives without
the Changes view extension from #6217. The lifecycle audit ADR belongs to
the separate documentation work in #6399. This change in branch structure
does not alter acceptance criteria or authorize publishing either sample.

| Consumer | Transport and identity | Behavior and check |
| --- | --- | --- |
| Existing plugin | Installed UI bundle, unchanged owner | Existing Button and slot Action tests |
| Starter | Local archive, unique plugin ID | Route and menu via managed browser tests |
| Independent | Separate Git revision, distinct ID, exact packed SDK | Clean build and repeat both browser journeys |
| Missing adapter | Older compatible host object | Feature check, readable fallback, navigation survives |
| Invalid menu | Duplicate IDs or empty list | Disabled trigger, no callback in component test |

## ASCII UI preview

UI-01 Desktop, sidebar > Gallery, results visible with the menu open.

```text
Gallery                         [Preview v]
-------------------------------------------
Sample results                  | Results |
  Item 1                        | Loading |
  Item 2                        | Empty   |
  ...                           | Error   |
                                | Save (disabled) |
```

UI-02 Phone, navigation sheet > Gallery, same state.

```text
[Menu] Gallery
---------------------
Sample     [Preview v]
  Item 1
  ...
+--------------------+
| Results            |
| Loading            |
| Empty              |
| Error              |
| Save (disabled)    |
+--------------------+
```

UI-03 Both layouts, mutually exclusive body states.

```text
(o) Loading sample
    No results
(!) Preview failed    [Preview v] -> Retry
    Sample results > Item 1
    Menu unavailable
```

AC-PLUGINS-UI-KIT-001.2 through .4 use these views in both plugins.
Keep host navigation fixed. Put the trigger first in the scrolling body
on both layouts. The error annotation refers to the same trigger with
Retry added first. Keep one menu scroller, clear the safe area and restore
keyboard focus. Follow the shared menu's inset treatment below 640px and
anchor above it. Labels, sample rows and spacing are illustrative.

## Tests

AC-PLUGINS-UI-KIT-001.1 uses checkPackedConsumer in packed-consumer.node.mjs,
sdk-contract.test.ts (optional ActionMenu props) and plugin-action-menu.test.tsx
(reject ambiguous items). Verify inventory against the actual host map.

## E2E tests

Under apps/web/e2e/tests/plugins run ui-kit.spec.ts (chromium, keyboard preview)
and mobile-ui-kit.spec.ts (mobile-chrome, rotate and retry) for .2 and .3.
Repeat with external input for .4, including install and removal.
Retain private captures and separate visual quality and simplicity assessments.

## Work orders

- [x] [Task 01 Publish the menu contract to the SDK candidate](task-01-menu-contract.md)
- [x] [Task 02 Render an opt-in gallery through the host menu](task-02-gallery.md)
- [x] [Task 03 Prove the independent example against the same host](task-03-independent-example.md)

## Verification results

The additive ActionMenu contract advances the SDK candidate to 0.13.0.
The candidate is unreleased and its host floor is unassigned. The archive
hashes and browser checks below describe earlier candidates.

On 2026-12-30 the independent candidate at `d113f531924e` passed against
main `8c3c89b04dd7`. All 13 new JavaScript input cases reproduced the
bug or an enabled invalid trigger before the fix. All 74 focused web tests,
three SDK tests, five pack tests, web and SDK typechecks, gallery compilation,
lint, Prettier, locale checks and documentation validation passed.

Both managed projects passed for the gallery and the local Reports plugin.
Reviewed the desktop and phone captures for all required states.
That build used the version and release metadata inherited from main and
included the proposed menu types. ActionMenu is absent from the published
0.12.0 package.

- Local SDK archive SHA-256 `a641931d73e2078bc30364137dede043aa1aa381af2db07ec4bcbe75605cf800`
- Reports revision `334520dfa0908fe584330167d3ce06723075ce21`
- Reports lockfile SHA-256 `0974593351de9ae55ffb962d313dfd74d162cc929ceb0b0e401358ad73937229`
- Reports archive SHA-256 `faed6a84a2acca8d25a6bace7863743e1e1642a1fd210ad93577059ba329a07a`

### Earlier verification

On 2026-12-28 the local sync with #6217 at `e1cc9cd94c50` brought in the
SDK 0.12.0 candidate with its host minimum unset at the time. The earlier
0.11.0 archive hashes and browser results below describe prior builds.
The web and SDK typechecks, 61 plugin tests, 27 Changes tests,
three SDK tests, five packed consumer tests, focused lint, Prettier and
locale checks passed. Browser verification was still open for both the
gallery and an independent Reports archive built with SDK 0.12.0.

On 2026-12-26 all three work orders passed their local checks. SDK type
checking, 3 SDK tests, 5 package tests, 7 contract tests, 12 component tests,
focused lint, gallery compilation, locale checks and public docs checks passed.
The locale check retained an existing orphan warning.

Managed Chromium and emulated Pixel 5 journeys passed for both the gallery
and the independent Reports archive. Five adjacent navigation tests passed.
Initial failures exposed invalid fixture metadata, overly broad selectors,
an incorrect older-host intercept and touch offsets measured from padding.
Corrected these and reviewed the resulting desktop and phone captures.

A clean clone of local Reports revision `8335aed6ba9b4bb6670b9b66de1310d53f2bb7f8`
used the locked SDK candidate. Package verification passed. SHA-256 values follow.

- SDK 0.11.0 candidate `042e6ac276929ba03e86ebee773a116a1e6c69eb56f5b9eb5592408f75d040c5`
- Reports lockfile `c9e2ef85b52e46f54282555f52afb0b51f8f270c6438c62c7c747e4b9bb8ecc0`
- Reports archive `f05ed3942c54d4ed88525c6ffa4893ff2a9c088d87521138aa3c9d560f3c372d`

The desktop regression first reproduced a blocked click on a neighboring
field. After the menu fix, both installed plugins accepted typing on the
first click. Escape and keyboard selection returned focus to the trigger.
The same managed Chromium and mobile-chrome commands in orders 02 and 03
passed again, including rotation and touch selection. The rebuilt local
archive matched the digest above.

Hosted source verification and release compatibility remain open.

After syncing the published #6240 base at `bda9c49e033167eeee31048204d73d6e1c563344`, all three work-order receipts were refreshed against merge commit `18d634fa8f5cfd9cce0d309194949c32a18fa346`. The SDK 0.11.0 local candidate archive SHA-256 is `4f99b77feddaa893e8a27a375685773248eb44f13a437fdc6b77d35796c9e071`; the local Reports archive is `082526d703f1b7429141f4e54e1c172b10dde147aa76d0b5e926500afb1bce39`. The Reports source and lockfile hashes are retained in the task 03 proof log. The rendered Reports bundle matched its previously reviewed bytes. Hosted example and public SDK release verification remain open.

## Risks

A locally compiled fixture can hide dependency leakage. Require the independent
revision, lockfile, candidate hash, artifact hash and installed plugin identity.
Hosted verification remains open. A pending SDK floor cannot
support a public release claim. Keep all scenarios at Implement. Broader CI
and independent review remain separate gates.
