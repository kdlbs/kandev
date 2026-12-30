---
created: 2026-12-26
status: building
requirements:
  - REQ-PLUGINS-UI-ONLY-001
  - REQ-PLUGINS-UI-ONLY-002
  - REQ-PLUGINS-UI-ONLY-003
system_design:
  - ../../specs/plugins/system-design/ui-only.md
legacy_specs: []
---

# Implementation Plan: Native UI-only plugins

## Overview

Deliver the [package contract](../../specs/plugins/requirements/ui-only.md)
through [three boundaries](../../specs/plugins/system-design/ui-only.md).
Prove portable validation before storing candidates and prove recovery before
connecting browser activation. Local design only for epic #6215 at
`541bf02107880d4de5260bfc8061e718392d781d`. Implementation uses injected test versions only.

## Scope

- Include pack, verify, install, trusted trial, retirement, recovery and Settings.
- Exclude provider selection, Files authorization, domain migrations, plugin
  publication, unrelated fixes and changes to existing runtime requirements.

## Technical approach

Extend manifest.Parse, plugin-pack and pkgtar with a positive allowlist.
Service.Install branches before installRuntimePackage. Reuse lifecycle locks
and filesystem persistence with isolated records for old readers. Add a v1
inventory alongside bootActivePlugins. Hold host.ts registrations until
promotion. Keep release exposure closed through the installed journey.
No new database schema or SDK dependency.

| Profile | Transport and identity | Result and fallback | Evidence |
| --- | --- | --- | --- |
| UI-only | verified archive, v1 HTTP, UUID/revision/digest | reviewed JS or native on mismatch | portable, promotion, installed |
| Managed | existing platform binary and RPC | unchanged host executable check and runtime | legacy, installed |
| Remote | registered endpoint | unchanged endpoint validation | legacy |
| Theme or isolated app | existing distribution or web_apps | own renderer and validation, reject mixtures | legacy |
| Older host or client | absent v1 inventory | native, no import | restart, installed |

## ASCII UI preview

UI-01 Settings > Plugins > Detail, AC-PLUGINS-UI-ONLY-003.1 and .2
(see installed and identities). Required order and states below, wording
illustrative. Use existing dialog tokens and scroll the body vertically.

```text
Desktop / wide tablet
Outline    Active v1 | This tab loaded       [Disable] [Remove]
Pending v2    Source     SHA-256 (full)
Runs in all users' pages with session access.
[Cancel] [Trust and try v2]
Trying v2... [Cancel]    -> Failed. v1 retained. [Retry]
Active v2 | This tab failed. Native in use. [Retry] [Review rollback]
Disabled [Review and enable]   Remove for all users? [Cancel] [Remove]

Phone / narrow tablet
< Plugins   Outline
Active v1 | Loaded here
Pending v2
Source
SHA-256 (wrap in full)
Runs in all users' pages
with session access.
[Cancel] [Trust and try v2]
Trying... [Cancel]
Failed. v1 retained. [Retry]
Active v2 | Local failure
Native in use. [Retry]
[Review rollback]
[Disable] [Remove]
Disabled
[Review and enable]
Remove for all users?
[Cancel] [Remove]
```

Wrap actions, keep focus visible, announce progress and restore focus after
cancel or removal. Hide management from members. With no packages keep the
existing empty state. A blocked startup explains why activation is unavailable.

## Tests

Use the exact commands and named cases in each order. All gates are local
at Implement. Broad CI suites do not replace these checks. Extend existing
tests first. For AC suffixes 001.1 and 001.2 use TestUIOnlyProfile,
TestUIOnlyArchive and TestUIOnlyLegacyMatrix in 01. For 002.1 through 002.3
use TestUIOnlyAdmission, TestUIOnlyPromotion, TestUIOnlyRecovery and
TestUIOnlyBoot in 02. For 003.1 and 003.2 exercise staged load and cleanup
in host-lifecycle.test.ts plus Settings in use-plugin-actions.test.tsx.

Before starting, confirm the release floor with the host owner or use injected
versions for isolated tests only. Require a disposable pinned old host and two
unchanged compatible prior binary archives with known hashes for 02/03.
Use a trusted local fixture source, no rebuild to mask incompatibility. Seed
disposable prior SQLite data with two workspaces, users, archived history,
running and completed sessions and private preferences. Compare stable IDs,
relationships, messages and effect counts before and after two opens.
Keep failures and missing prerequisites visible. C owns broader populated
SQLite/PostgreSQL and integrated migration coverage before promotion.

## E2E tests

03 owns installed (001.2, 002.1–3, 003.1) and identities (003.2) in
`apps/web/e2e/tests/plugins/ui-only.spec.ts` (chromium including tablet)
and `mobile-ui-only.spec.ts` (mobile-chrome). Use the same real archived JS
and observable registration across projects. Count binary starts independently.
Retain redacted per-role network and disk readback alongside UI captures.

## Work orders

- [x] [Task 01: Validate portable browser archives](task-01-format.md)
- [ ] [Task 02: Stage, promote and recover reviewed revisions](task-02-lifecycle.md)
- [ ] [Task 03: Connect trusted trials and per-tab recovery](task-03-activation.md)

## Decisions

The requested additive direction preserves native defaults. Proposed for review
are the strict single JS profile, operator trust per digest, one-tab trial
before promotion, isolated record layout and startup marker. Pin H before
release. B can design against 01 now but actual Files mounting requires all
three orders plus its own read authorization and projection. Repack both
independent fixtures and record new hashes. Do not reuse prior receipts for
changed archives or mark Files parity complete. C consumes the installed
matrix and adds integrated recovery. Neither package is a start dependency here.

## Risks

An old reader could import an active record or a stale tab could approve
changed bytes. Keep isolation and stale-revision tests early. Recheck shared
Settings, plugin loader, authorization and localization edits on base movement.
Preserve unrelated contributors' fixes and rerun affected scenarios only.
A hung trusted script requires operator recovery outside that tab.

## Verification results

Historical snapshot A12 (`634b1e16ce60b4dc4d4842a92f645e06944bf329ecafd53337325e712488513f`) passed all three work orders locally and passed `scripts/lint-go-changed` with `0 issues` (`lint-go-changed13.log`). Test host `final12/kandev` (`89d47584220369155a7073d70ad7226750f28203c515c836306038470d6eb169`) was built from A11; A12 only replaces four repeated action string literals with identical constants (verified by `lint-go-changed13.log` and `plugins13-const`). See [Task 01](task-01-format.md#results), [Task 02](task-02-lifecycle.md#results), and [Task 03](task-03-activation.md#results). Limitations: native case-insensitive storage runtime testing is unavailable on Linux; Windows coverage is compile-only; a failed removal may already have cleared owned data before an unrelated file blocks completion, though retry identity and unrelated bytes survive. Both unrelated `TestUsageHistoryToggle*` failures also reproduce on the clean published base `541bf0210788` (`OffStopsWrites` fails earlier at retained binding creation on clean base; `Reenable` fails at the same off-period session adoption assertion). The old `v0.110.0` reader used the shared plugin root with a separate compatible database. Delta review of A12, production floor, admission, and merge remain pending.

### Main integration on December 30, 2026

Merged `8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053` with the reviewed UI-only package.
The candidate `88ec23e560248051db2f33c2754e68ea8caf1e94` adds archive metadata validation, refreshes the
exact WebSocket subscription count and wraps long installer filenames.
Production admission remains closed. The SDK, composer shortcuts and
installed-version stylesheet behavior match main. The delta contains the
original 65 paths and two additional files for the subscription assertion
and installer layout.

Focused Go and web checks, both theme journeys on desktop and phone, and
all three checked-in identity cases passed. The pinned v0.110.0 reader
retained its own database. The candidate kept the populated SQLite rows
across two restarts. Supplemental activation captures use the same test
host and cover light and dark at desktop, tablet and phone widths.

The two original managed archives are missing from the prior run directory.
Orders 02 and 03 remain open for the managed readback and checked-in
installed journey at each width. Evidence and first failures are under
`/root/.cache/kdev-control/runs/6215-a-main.SAQfxA`.
