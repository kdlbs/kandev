---
created: 2026-12-26
status: implemented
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

UI-01 Settings > Plugins > Installed, AC-PLUGINS-UI-ONLY-003.1 and .2.

```text
Desktop
Agenda  [Active]                    [Review update] (on) [...]
1.0.0 · UI only
One update, progress, or recovery message

Phone
Agenda  [Active]
1.0.0 · UI only
One update, progress, or recovery message
[Review update]                              (on) [...]

Review
Update Agenda to 2.0.0?
Trust disclosure
Source                Upload
Fingerprint (SHA-256)  Full digest, wrapped
[Cancel] [Trust and run]
```

The Installed list shares the managed row spacing, badge, switch and
uninstall confirmation. The phone groups actions below the identity and
message. Rollback and discard are menu actions. The switch reflects the
confirmed revision. The initial trigger or list heading retains focus after
dismissal or removal. Local loading and failure leave native controls usable.

## Tests

Use the exact commands and named cases in each order. All gates are local
at Implement. Broad CI suites do not replace these checks. Extend existing
tests first. For AC suffixes 001.1 and 001.2 use TestUIOnlyProfile,
TestUIOnlyArchive and TestUIOnlyLegacyMatrix in 01. For 002.1 through 002.3
use TestUIOnlyAdmission, TestUIOnlyPromotion, TestUIOnlyRecovery and
TestUIOnlyBoot in 02. For 003.1 and 003.2 exercise staged load and cleanup
in host-lifecycle.test.ts plus Settings in use-plugin-actions.test.tsx.

Use the tagged E2E binary with the mock runtime for injected UI-only policy.
For 02 and 03, repack the checked-in managed fixture as 0.1.0 and 0.1.1 with
the same plugin ID. Use a disposable pinned old reader with its own DB. Seed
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
- [x] [Task 02: Stage, promote and recover reviewed revisions](task-02-lifecycle.md)
- [x] [Task 03: Connect trusted trials and per-tab recovery](task-03-activation.md)

## Decisions

The requested additive direction preserves native defaults. Proposed for review
are the strict single JS profile, operator trust per digest, one-tab trial
before promotion, isolated record layout and startup marker. Pin H before
release. B can design against 01 now but actual Files mounting requires all
three orders plus its own read authorization and projection. Repack both
independent fixtures and record new hashes. Do not reuse prior receipts for
changed archives or mark Files parity complete. C consumes the installed
matrix and adds integrated recovery. Neither package is a start dependency here.

On December 30, 2026 the coordinator approved using two deterministic versions
of the in-tree managed fixture after the original private archives were lost.
This replaces the managed-archive prerequisite for restart and installed.
It verifies the managed lifecycle alongside UI-only trials. Compatibility
with shipped archives requires separate evidence. The coordinator also
approved aligning the Installed row, review dialog and mobile actions with
the existing plugin controls, keeping the reviewed digest and revision rules.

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
Orders 02 and 03 were still open for the managed readback and checked-in
installed journey at each width. Evidence and first failures are under
`/root/.cache/kdev-control/runs/6215-a-main.SAQfxA`.

### Managed fixture and Installed row verification

Verified `bdaf8df51adc5b3df9a48404dbdeaac99705dc05` against
`8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053`. The approved deterministic
in-tree fixture versions replaced the missing private managed archives.
Both versions pass registry verification and reproduce byte for byte. The
pinned old-reader journey and canonical browser journeys passed. This
evidence covers the generated fixtures. The earlier attempts record the
lost private archives and their unresolved shipped-archive coverage.

The five desktop, tablet and phone viewports passed in light and dark.
The 390px viewport passed the pseudo review. The Installed row uses the
standard badge, switch and uninstall surface. The English action group
stayed on one line and the phone review control measured at least 44px in
each dimension. Desktop and phone theme install, update and removal
passed. The local CI catalog assigned both checked-in specs and the
shard runner validated the build identity. The phone tap-target regression
measured 28px on the preceding build. The first failures remain in the
verification directories.

Proof, screenshots and the PR capture manifest are under `/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch`.

### Lifecycle and compatibility review verification

Verified `39436c0abdb41240df2d002e1746c572b13492bb` against `8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053`. Version cleanup keeps a
synced ownership marker until payload removal finishes and journals that
marker through removal of the final empty directory. Restart tests covered
missing, empty and truncated markers, interrupted cleanup and unrelated
file retention. The install API preserves size, conflict, actor denial and
read error status. Both pack modes preserved managed manifest symlinks
confined to the package and respected the caller's umask.

The ordinary binary and the E2E host have separate outputs. The ordinary
binary remained byte-identical after building the E2E host and kept UI-only
admission closed. Focused runner checks covered both host and container
build selection. The approved generated archives passed registry
verification and pinned v0.110.0 readback with a separate database.

Installed and identity cases passed at five viewports in light and dark.
Theme install, update and removal passed on desktop and phone. PR and
theme capture manifests, first failures and runnable proof are under
`/root/.cache/kdev-control/runs/6215-a-review.gM77tC`. The earlier verification sections retain the scope and limits of
the original evidence.

### Additive SDK metadata verification

Verified additive SDK version 0.13.0 against the previous shared tag
`pluginsdk/v0.12.0`. The npm and Go records match and leave both host
baseline fields null. The packed Go and npm consumer smoke, manifest
contract tests and frontend SDK checks passed.

This metadata change leaves the tested host and package implementations
unchanged. The activation receipts carry forward the browser proof from
`39436c0abdb4` and add the SDK checks from `/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg`.

### Quick CI consumer verification

Updated the host build fixture, SDK CI assertion and exact E2E workflow
blob pin to match the tagged backend. The SSO browser workflow builds the
same tagged backend and keeps its existing fixtures and selectors. The
host cache check detects changes to the E2E binary. Cleanup retains its
exact workflow identity requirement.

The application and plugin runtime sources match the previous verified
candidate. Existing lifecycle, identity, theme, historical reader and
packed SDK proof carries forward. The focused CI verification and original
failures are in `/root/.cache/kdev-control/runs/6215-a-quick.SBm9OB`.

### S5 presentation follow-up verification

Checked the localized trust source, paused notice and uninstall menu, and
Settings count on desktop and phone in light and dark. The pseudo locale
kept the trust controls in view. The Settings count test covered duplicate
IDs, permission loss, and list changes. Startup recovery leaves Uninstall
as the only row action.

This pass exercises the affected presentation states. The activation and
identity receipts retain earlier runtime and viewport proof for the other
journeys. The new captures and verification logs are under `/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu`.

### Recovery and runtime build verification

Focused backend checks reproduced three failures before the fix. Promotion
now retains verified ownership before it drops a rollback descriptor.
A failed record write keeps rollback data. Startup reaps interrupted
extraction and assembly only with an owned staging marker and the expected
private layout. Checksum digests allow uppercase hex while paths retain
their case. The focused archive, boot and lifecycle tests passed under
both `fts5` and `fts5,e2e_ui_only`.

The runtime-bundle and SDK CI contracts passed. The coordinator's
proof for `215e3bfab3e4` under `/root/.cache/kdev-control/runs/6215-runtime.mOELc6` records matching release commands on
main, the negative test for a leaked tag, Docker and SSO target checks,
and 63 passing action-pinning commands. The Docker verification is a build
command and contract check. This correction reuses the earlier browser
and historical managed-reader proof. New logs and retained failures are
under `/root/.cache/kdev-control/runs/6215-recovery.z72o8j`.
