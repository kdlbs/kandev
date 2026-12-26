---
id: "02-lifecycle"
specification_version: 1
title: "Stage, promote and recover reviewed revisions"
status: done
wave: 2
depends_on:
  - 01-format
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-UI-ONLY-002
acceptance_criteria:
  - AC-PLUGINS-UI-ONLY-002.1
  - AC-PLUGINS-UI-ONLY-002.2
  - AC-PLUGINS-UI-ONLY-002.3
system_design:
  - ../../specs/plugins/system-design/ui-only.md
---

# Task 02: Stage, promote and recover reviewed revisions

## Summary

Deliver the service state machine, isolated store and guarded transport. Keep production trial and activation routes unwired until 03.

## In scope

Route verified inputs under the catalog and lifecycle locks. Implement every transition in the design including reverse collision checks, explicit sync, poller exclusion, tombstones, startup marker, authenticated inventory and digest-bound serving. Exercise handlers with test route wiring. Use injected faults and empty runtime counters. Register routes through one new ui_only_routes.go hook with a closed production implementation in this order. Exercise the real transport in tests. Order 03 enables the hook without editing the shared handler registration again.

## Out of scope

Browser code, domain persistence changes and global changes to binary retention.

## Acceptance

- Only a current admin trial can commit. Reopening storage after each interruption restores one authorized selection or disabled recovery. Cleanup cannot delete another installation.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/cmd/plugin-pack/pack.go",
    "apps/backend/cmd/plugin-pack/pack_test.go",
    "apps/backend/cmd/plugin-package-verify/main.go",
    "apps/backend/cmd/plugin-package-verify/main_test.go",
    "apps/backend/internal/plugins/manifest/manifest.go",
    "apps/backend/internal/plugins/manifest/validate.go",
    "apps/backend/internal/plugins/manifest/runtime.go",
    "apps/backend/internal/plugins/manifest/min_version_policy.go",
    "apps/backend/internal/plugins/manifest/manifest_test.go",
    "apps/backend/internal/plugins/manifest/themes_test.go",
    "apps/backend/internal/plugins/pkgtar/pkgtar.go",
    "apps/backend/internal/plugins/pkgtar/pkgtar_test.go",
    "apps/backend/cmd/plugin-pack/links_unix.go",
    "apps/backend/cmd/plugin-pack/links_windows.go",
    "apps/backend/cmd/plugin-pack/links_other.go",
    "apps/backend/internal/plugins/manifest/ui_only.go",
    "apps/backend/internal/plugins/manifest/ui_only_test.go",
    "apps/backend/internal/plugins/pkgtar/ui_only.go",
    "apps/backend/internal/plugins/pkgtar/ui_only_test.go",
    "apps/backend/internal/plugins/pkgtar/themes.go",
    "apps/backend/internal/plugins/pkgtar/theme_test.go",
    "apps/backend/internal/plugins/pkgtar/pkgtartest/pkgtartest.go",
    "apps/backend/internal/plugins/manifest/semver.go",
    "apps/backend/internal/plugins/service.go",
    "apps/backend/internal/plugins/service_install.go",
    "apps/backend/internal/plugins/service_lifecycle.go",
    "apps/backend/internal/plugins/service_sync.go",
    "apps/backend/internal/plugins/service_prune.go",
    "apps/backend/internal/plugins/autoupdate_poller.go",
    "apps/backend/internal/plugins/handlers.go",
    "apps/backend/internal/plugins/store/fs_store.go",
    "apps/backend/internal/plugins/service_ui_only.go",
    "apps/backend/internal/plugins/service_ui_only_test.go",
    "apps/backend/internal/plugins/handlers_ui_only.go",
    "apps/backend/internal/plugins/handlers_ui_only_test.go",
    "apps/backend/internal/plugins/service_sync_test.go",
    "apps/backend/internal/plugins/service_install_test.go",
    "apps/backend/internal/plugins/service_prune_test.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/plugins_test.go",
    "apps/backend/internal/plugins/registry.go",
    "apps/backend/internal/plugins/service_theme_updates.go",
    "apps/backend/internal/plugins/ui_only_recovery.go",
    "apps/backend/internal/plugins/ui_only_transition.go",
    "apps/backend/internal/plugins/pkgtar/inspect_profile.go",
    "apps/backend/internal/plugins/ui_only_routes.go",
    "apps/backend/internal/plugins/autoupdate.go"
  ],
  "scenarios": [
    {
      "id": "admission",
      "owner": "02-lifecycle",
      "ac": [
        "AC-PLUGINS-UI-ONLY-002.1"
      ],
      "setup": "Prepare upload, URL, catalog, drop, directory, direct registration and poller inputs with older, unknown and supported host versions.",
      "action": "Invoke as local operator, instance admin, org admin and member. Attempt binary to UI and reverse, stale digest, direct static fetch and revoked trial.",
      "expected": "Only supported authorized staging succeeds. Directory discovery stays inert, invalid routes deny, old records and process counts remain unchanged.",
      "check": "TestUIOnlyAdmission in handlers_ui_only_test.go. Compare status codes, registry, permission audit, dispatch and spawn counters before and after each request.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "promotion",
      "owner": "02-lifecycle",
      "ac": [
        "AC-PLUGINS-UI-ONLY-002.2"
      ],
      "setup": "Activate v1, stage v2, capture two trial attempts and prepare v3.",
      "action": "Inject save failure, crash, expired handle and concurrent disable. Lose a successful response, read back and replay. Promote v3 then roll back to v2.",
      "expected": "No stale commit, extra revision or prune on failure. Successful promotion retains one predecessor, rollback restores exact bytes and UUID.",
      "check": "TestUIOnlyPromotion in service_ui_only_test.go. Save reopened record, digest and confined tree comparisons including in-flight and symlink sentinels.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "restart",
      "owner": "02-lifecycle",
      "ac": [
        "AC-PLUGINS-UI-ONLY-002.3"
      ],
      "setup": "Seed populated plugin state for two users, ordinary tasks, historic legacy records, pending and current versions.",
      "action": "Restart twice, corrupt entry, remove files, use marker, disable, retry partial uninstall and reinstall. Open the same disposable plugin root with the pinned old reader then return with an ID collision.",
      "expected": "Only eligible code is served. Old reader cannot see UI-only records. Collision quarantines, cleanup retries safely and unrelated state survives.",
      "check": "TestUIOnlyRecovery in service_ui_only_test.go and TestUIOnlyBoot in backendapp/plugins_test.go. Compare boot lists, file hashes, UUID, row snapshots and runtime counts. Use an isolated prior host for the downgrade control.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run from the root with the [plan prerequisites](plan.md#tests).
A delayed acknowledgement could resurrect removed code. Pause before promotion, disable or reinstall, release the old request and inspect durable revision and serving denial.
Nonvisual. Retain verbose per-case results and independent readback.
Keep private evidence per attempt with fixture hashes, revision and verdict.

```bash
set -e
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/plugins ./internal/backendapp -run 'Test(UIOnly|ServiceSync_|ServiceInstall(Activates|OverActive|UpgradeSaveFailure|Prune|SpawnFailure)|ServiceUninstallDeletesPlugin)')
```

## Files likely touched

- `apps/backend/internal/plugins/service.go`
- `apps/backend/internal/plugins/service_install.go`
- `apps/backend/internal/plugins/service_lifecycle.go`
- `apps/backend/internal/plugins/service_sync.go`
- `apps/backend/internal/plugins/service_prune.go`
- `apps/backend/internal/plugins/autoupdate_poller.go`
- `apps/backend/internal/plugins/handlers.go`
- `apps/backend/internal/plugins/store/fs_store.go`
- `apps/backend/internal/plugins/service_ui_only.go`
- `apps/backend/internal/plugins/service_ui_only_test.go`
- `apps/backend/internal/plugins/handlers_ui_only.go`
- `apps/backend/internal/plugins/handlers_ui_only_test.go`
- `apps/backend/internal/plugins/service_sync_test.go`
- `apps/backend/internal/plugins/service_install_test.go`
- `apps/backend/internal/plugins/service_prune_test.go`
- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/backendapp/plugins_test.go`

## Dependencies

01-format

The future activation hook is a separate input in 03. Keep handler tests independent of its production enablement.

## Risks

A delayed acknowledgement could resurrect removed code. Pause before promotion, disable or reinstall, release the old request and inspect durable revision and serving denial.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/plugins/requirements/ui-only.md) and
[design](../../specs/plugins/system-design/ui-only.md) for the IDs above.
Include any additional wiring and fixtures in scenario inputs before proof.

## Results

Ran the verification command above. Focused test runs with the same Go
flags first exposed a reserved ID accepted as binary, rejection of staging,
missing HTTP inventory, an injected legacy boot entry, a collision on reopen
and an unattended update accepting UI code. The focused cases passed after
the lifecycle and registry changes. Storage fault and sentinel cases extend
that regression group. This order has no rendered surface.

Ran the private history.py against a disposable candidate with 9.0.0 injected
by Go overlay and build flags. The historical control is v0.110.0 at
a7cdfb9b4da941f5ae7008bbde3943a733da85f0. Both readers used the same plugin
root, one at a time. The old reader needs its own database because the newer
SSO schema version 3 prevents downgrade before plugin startup. This check
establishes plugin-root compatibility only. Candidate SQLite checks used a
copy of C's synthetic v0.110.0 backup with two additional private choices.
The recorded hashes compare three workspaces, 100 tasks including 99 archived,
100 sessions including one waiting for input, 1,000 messages and private
plugin state. Unchanged Changes by concern archives 0.1.0 and 0.1.1 exercised
install, update, restart, disable, enable and removal. Production stays closed.

```json
[
  {
    "id": "admission",
    "attempt": 1,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "99c994b72b96de1a4e4a4b7c2a1964bd56f34a966768c373e15545a27c01df93",
    "observed": "Closed policy refused upload and routes. Injected local and admin installs passed. A mapped org admin, wrong session, revoked actor, unknown or older host, static URL, poller and reverse kind install were denied. Boot left the drop in place. Explicit Sync staged it without a runtime.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/gate2",
      "~/.cache/kdev-control/runs/6215-round2-a/red",
      "~/.cache/kdev-control/runs/6215-round2-a/red2",
      "~/.cache/kdev-control/runs/6215-round2-a/red3",
      "~/.cache/kdev-control/runs/6215-round2-a/red4",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/gate2": "00f7517bdc1bf0676042b08ce31fe7c00acd6ac74ab67b4e810f68ae50629440",
      "~/.cache/kdev-control/runs/6215-round2-a/red": "21d49b5cea4d1c8e87073269134f57bd4cf2acef10360a7cfe22242f7ac74dc7",
      "~/.cache/kdev-control/runs/6215-round2-a/red2": "762bafe6ca533fa47e1c79e01a6c85e1cb001cdf356740c59f634ce1602c894a",
      "~/.cache/kdev-control/runs/6215-round2-a/red3": "31de381ad47d265c6d24185490b391605634fb8e20c3dbc018f997d285d90456",
      "~/.cache/kdev-control/runs/6215-round2-a/red4": "35290efa102bc54a6ce606805b73da71e59004357ec396c80270564a0f646bce",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5"
    },
    "verdict": "pass"
  },
  {
    "id": "promotion",
    "attempt": 1,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "99c994b72b96de1a4e4a4b7c2a1964bd56f34a966768c373e15545a27c01df93",
    "observed": "Expired, superseded and replayed requests failed. A closed storage root failed promotion without changing the prior record. Three reviewed versions retained one predecessor. Rollback preserved the UUID and exact v2 code. Disable fenced the outstanding trial. In-flight and external symlink sentinels survived.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/gate2",
      "~/.cache/kdev-control/runs/6215-round2-a/red",
      "~/.cache/kdev-control/runs/6215-round2-a/red2",
      "~/.cache/kdev-control/runs/6215-round2-a/red3",
      "~/.cache/kdev-control/runs/6215-round2-a/red4",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/gate2": "00f7517bdc1bf0676042b08ce31fe7c00acd6ac74ab67b4e810f68ae50629440",
      "~/.cache/kdev-control/runs/6215-round2-a/red": "21d49b5cea4d1c8e87073269134f57bd4cf2acef10360a7cfe22242f7ac74dc7",
      "~/.cache/kdev-control/runs/6215-round2-a/red2": "762bafe6ca533fa47e1c79e01a6c85e1cb001cdf356740c59f634ce1602c894a",
      "~/.cache/kdev-control/runs/6215-round2-a/red3": "31de381ad47d265c6d24185490b391605634fb8e20c3dbc018f997d285d90456",
      "~/.cache/kdev-control/runs/6215-round2-a/red4": "35290efa102bc54a6ce606805b73da71e59004357ec396c80270564a0f646bce",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5"
    },
    "verdict": "pass"
  },
  {
    "id": "restart",
    "attempt": 1,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "99c994b72b96de1a4e4a4b7c2a1964bd56f34a966768c373e15545a27c01df93",
    "observed": "Two reopens preserved eligibility. Corruption, missing entry, marker, collision and cleanup error suppressed serving. Retry and reinstall replaced identity. The pinned v0.110.0 reader omitted the staged archive and rejected its bundle and install. Historical SQLite row hashes and unchanged legacy fixture bytes survived the candidate restarts.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/gate2",
      "~/.cache/kdev-control/runs/6215-round2-a/red",
      "~/.cache/kdev-control/runs/6215-round2-a/red2",
      "~/.cache/kdev-control/runs/6215-round2-a/red3",
      "~/.cache/kdev-control/runs/6215-round2-a/red4",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go",
      "~/.cache/kdev-control/runs/6215-round2-a/history.py",
      "~/.cache/kdev-control/runs/6215-round2-a/history2",
      "~/.cache/kdev-control/runs/6215-round2-a/probe2",
      "~/.cache/kdev-control/runs/6215-round2-a/old/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/candidate/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/prior.db",
      "~/.cache/kdev-control/runs/6215-round2-a/kandev-plugin-changes-by-concern-0.1.1.tar.gz",
      "~/.cache/kdev-control/runs/6215-round2-a/kandev-plugin-changes-by-concern-0.1.0.tar.gz"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/gate2": "00f7517bdc1bf0676042b08ce31fe7c00acd6ac74ab67b4e810f68ae50629440",
      "~/.cache/kdev-control/runs/6215-round2-a/red": "21d49b5cea4d1c8e87073269134f57bd4cf2acef10360a7cfe22242f7ac74dc7",
      "~/.cache/kdev-control/runs/6215-round2-a/red2": "762bafe6ca533fa47e1c79e01a6c85e1cb001cdf356740c59f634ce1602c894a",
      "~/.cache/kdev-control/runs/6215-round2-a/red3": "31de381ad47d265c6d24185490b391605634fb8e20c3dbc018f997d285d90456",
      "~/.cache/kdev-control/runs/6215-round2-a/red4": "35290efa102bc54a6ce606805b73da71e59004357ec396c80270564a0f646bce",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5",
      "~/.cache/kdev-control/runs/6215-round2-a/history.py": "fa341f4a81829cb3e5aa603997365e4d03da35e5d28281af8e3a1e939f8eb1ff",
      "~/.cache/kdev-control/runs/6215-round2-a/history2": "5e92275fbe4633519b6e92ee668f21a3217bb0edf123084d41460cd868b840ae",
      "~/.cache/kdev-control/runs/6215-round2-a/probe2": "f3957b94048513cb42c4f20243e51ce995636f48de923715a612c055b5e07082",
      "~/.cache/kdev-control/runs/6215-round2-a/old/kandev": "a9ebe51ea30fe0c2dc8ec8a94b50e1696491b553e5f7e63644734434f7529252",
      "~/.cache/kdev-control/runs/6215-round2-a/candidate/kandev": "a2058beb854aa04a2a3f51227c4f065c71343ea875f05026cc3e93358e26434a",
      "~/.cache/kdev-control/runs/6215-round2-a/prior.db": "cd3399f963bd1226ed86a46d4f24fd8785603d1e589c18b8e20f1986a179ba22",
      "~/.cache/kdev-control/runs/6215-round2-a/kandev-plugin-changes-by-concern-0.1.1.tar.gz": "1a5a157cfeecd71c348098d8cd8ab44082468d95fd7e143c149af7d8de4f2afe",
      "~/.cache/kdev-control/runs/6215-round2-a/kandev-plugin-changes-by-concern-0.1.0.tar.gz": "a3ba1ea4e459701041fbbc12df11e2c0672d6e6e3f7adffa21f307385db1633d"
    },
    "verdict": "pass"
  },
  {
    "id": "admission",
    "attempt": 2,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "c74828a5338dba62016d96a11093cb17c84d930f381132de4d140160f03f2c78",
    "observed": "Closed policy refused upload and routes. Injected local and admin installs passed. A mapped org admin, wrong session, revoked actor, unknown or older host, static URL, poller and reverse kind install were denied. Boot left the drop in place. Explicit Sync staged it without a runtime.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/gate3",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/gate3": "6d3825331fa9163110e2607e332196f229b4e620c2d9d3f2837aaff06de4257b",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen": "c205275add13d38f38193172b92d763a5762f77923ad741920e5d375ab0b81d2"
    },
    "verdict": "pass",
    "resolution": "Refreshed after adding the inert receipt discriminator, JSON content check and content-free invalidation for activation."
  },
  {
    "id": "promotion",
    "attempt": 2,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "c74828a5338dba62016d96a11093cb17c84d930f381132de4d140160f03f2c78",
    "observed": "Expired, superseded and replayed requests failed. A closed storage root failed promotion without changing the prior record. Three reviewed versions retained one predecessor. Rollback preserved the UUID and exact v2 code. Disable fenced the outstanding trial. In-flight and external symlink sentinels survived.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/gate3",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/gate3": "6d3825331fa9163110e2607e332196f229b4e620c2d9d3f2837aaff06de4257b",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen": "c205275add13d38f38193172b92d763a5762f77923ad741920e5d375ab0b81d2"
    },
    "verdict": "pass",
    "resolution": "Refreshed after adding the inert receipt discriminator, JSON content check and content-free invalidation for activation."
  },
  {
    "id": "restart",
    "attempt": 2,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "c74828a5338dba62016d96a11093cb17c84d930f381132de4d140160f03f2c78",
    "observed": "Two reopens preserved eligibility. Corruption, missing entry, marker, collision and cleanup error suppressed serving. Retry and reinstall replaced identity. The pinned v0.110.0 reader omitted the staged archive and rejected its bundle and install. Historical SQLite row hashes and unchanged legacy fixture bytes survived the candidate restarts.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/gate3",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen",
      "~/.cache/kdev-control/runs/6215-round2-a/history3",
      "~/.cache/kdev-control/runs/6215-round2-a/run3.py",
      "~/.cache/kdev-control/runs/6215-round2-a/activation/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/A03.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/gate3": "6d3825331fa9163110e2607e332196f229b4e620c2d9d3f2837aaff06de4257b",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen": "c205275add13d38f38193172b92d763a5762f77923ad741920e5d375ab0b81d2",
      "~/.cache/kdev-control/runs/6215-round2-a/history3": "f4e54292a9d06d4e87b71d67d5d3f1428b77d08e8719cf4b1dbc6011691ed90b",
      "~/.cache/kdev-control/runs/6215-round2-a/run3.py": "e581212b6d5c23e2bcac8a235e56b7d0057298232efd9a5d99adbe50941b7880",
      "~/.cache/kdev-control/runs/6215-round2-a/activation/kandev": "6cf96ae7e335f7f359320c1d4ce43f2e3c53f9f603e0f18754245c2485c1e789",
      "~/.cache/kdev-control/runs/6215-round2-a/A03.sha256": "834daaf21c6a9b1f7b2283852b0a37daf12bac42238c2e7a74e8ac14f07fbc80",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5"
    },
    "verdict": "pass",
    "resolution": "Refreshed after adding the inert receipt discriminator, JSON content check and content-free invalidation for activation."
  },
  {
    "id": "admission",
    "attempt": 3,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "2efdd9c7ea309e95d740034e8657f16f422fe9f41f1ae050f4c65289a1599f73",
    "observed": "Closed policy refused upload and routes. Injected local and admin installs passed. A mapped org admin, wrong session, revoked actor, unknown or older host, static URL, poller and reverse kind install were denied. Boot left the drop in place. Explicit Sync staged it without a runtime.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A04.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated4",
      "~/.cache/kdev-control/runs/6215-round2-a/gate4",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen",
      "~/.cache/kdev-control/runs/6215-round2-a/reviewed/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A04.sha256": "b59fb1ea0b59f589f8926358753edd4481c9a630def7d05016506c94fe7f8522",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated4": "9e4520404331e10a4c9aa5c9a32b502abea50ed548428e6c1ac98edd5a1687f0",
      "~/.cache/kdev-control/runs/6215-round2-a/gate4": "550b9653c4e34ca73d52d4a625cbc9c35d706277c5e46d9d8ca8a03b47492fb2",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen": "c205275add13d38f38193172b92d763a5762f77923ad741920e5d375ab0b81d2",
      "~/.cache/kdev-control/runs/6215-round2-a/reviewed/kandev": "539b87d14775b99b269794817e94cde9caa3ce262ea28d4c637b48bec9c7855a",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a"
    },
    "verdict": "pass",
    "resolution": "Refreshed after correcting portable names, tar termination, legacy manifest links and archive replacement."
  },
  {
    "id": "promotion",
    "attempt": 3,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "2efdd9c7ea309e95d740034e8657f16f422fe9f41f1ae050f4c65289a1599f73",
    "observed": "Expired, superseded and replayed requests failed. A closed storage root failed promotion without changing the prior record. Three reviewed versions retained one predecessor. Rollback preserved the UUID and exact v2 code. Disable fenced the outstanding trial. In-flight and external symlink sentinels survived.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A04.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated4",
      "~/.cache/kdev-control/runs/6215-round2-a/gate4",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen",
      "~/.cache/kdev-control/runs/6215-round2-a/reviewed/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A04.sha256": "b59fb1ea0b59f589f8926358753edd4481c9a630def7d05016506c94fe7f8522",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated4": "9e4520404331e10a4c9aa5c9a32b502abea50ed548428e6c1ac98edd5a1687f0",
      "~/.cache/kdev-control/runs/6215-round2-a/gate4": "550b9653c4e34ca73d52d4a625cbc9c35d706277c5e46d9d8ca8a03b47492fb2",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen": "c205275add13d38f38193172b92d763a5762f77923ad741920e5d375ab0b81d2",
      "~/.cache/kdev-control/runs/6215-round2-a/reviewed/kandev": "539b87d14775b99b269794817e94cde9caa3ce262ea28d4c637b48bec9c7855a",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a"
    },
    "verdict": "pass",
    "resolution": "Refreshed after correcting portable names, tar termination, legacy manifest links and archive replacement."
  },
  {
    "id": "restart",
    "attempt": 3,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "2efdd9c7ea309e95d740034e8657f16f422fe9f41f1ae050f4c65289a1599f73",
    "observed": "Two reopens preserved eligibility. Corruption, missing entry, marker, collision and cleanup error suppressed serving. Retry and reinstall replaced identity. The pinned v0.110.0 reader omitted the staged archive and rejected its bundle and install. Historical SQLite row hashes and unchanged legacy fixture bytes survived the candidate restarts.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A04.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated4",
      "~/.cache/kdev-control/runs/6215-round2-a/gate4",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen",
      "~/.cache/kdev-control/runs/6215-round2-a/history4",
      "~/.cache/kdev-control/runs/6215-round2-a/run4.py",
      "~/.cache/kdev-control/runs/6215-round2-a/old/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/reviewed/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A04.sha256": "b59fb1ea0b59f589f8926358753edd4481c9a630def7d05016506c94fe7f8522",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated4": "9e4520404331e10a4c9aa5c9a32b502abea50ed548428e6c1ac98edd5a1687f0",
      "~/.cache/kdev-control/runs/6215-round2-a/gate4": "550b9653c4e34ca73d52d4a625cbc9c35d706277c5e46d9d8ca8a03b47492fb2",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen": "c205275add13d38f38193172b92d763a5762f77923ad741920e5d375ab0b81d2",
      "~/.cache/kdev-control/runs/6215-round2-a/history4": "e3e75bcf3f439f1cf0e6061c3ceb48a6a9eb94ead373dafc33df3d0ce89cee4e",
      "~/.cache/kdev-control/runs/6215-round2-a/run4.py": "e7b3d3440bcd78e33ddac7fb45a4d342ea65b4edb47661282e5d057280fcb55e",
      "~/.cache/kdev-control/runs/6215-round2-a/old/kandev": "a9ebe51ea30fe0c2dc8ec8a94b50e1696491b553e5f7e63644734434f7529252",
      "~/.cache/kdev-control/runs/6215-round2-a/reviewed/kandev": "539b87d14775b99b269794817e94cde9caa3ce262ea28d4c637b48bec9c7855a",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a"
    },
    "verdict": "pass",
    "resolution": "Refreshed after correcting portable names, tar termination, legacy manifest links and archive replacement."
  },
  {
    "id": "admission",
    "attempt": 4,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "648a0a4b29277c832b32c0f4deb066384eecf1d7d361ab80a56d4fa1c3eca3c4",
    "observed": "Closed policy refused upload and routes. Injected local and admin installs passed. A mapped org admin, wrong session, revoked actor, unknown or older host, static URL, poller and reverse kind install were denied. Boot left the drop in place. Explicit Sync staged it without a runtime.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A06.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated5",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated6",
      "~/.cache/kdev-control/runs/6215-round2-a/gate5",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen",
      "~/.cache/kdev-control/runs/6215-round2-a/final5/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/host-match6",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A06.sha256": "382b0476b6a1e374a3488b26c2e213c55f926fb055b2bba12303077cb285b1f2",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated5": "40c576767431f22dc60945bc4f1eeff8d1b3ffcc05f12f8797f7f5957a564b25",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated6": "e5f809ea9a15bd9725a2c994e25035d6fd405d2441321eb502c1a70454b88c84",
      "~/.cache/kdev-control/runs/6215-round2-a/gate5": "9e7848187d1e73825ee28d9265852c1673bb826b0bcbe162eb32ffb2095d9791",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen": "c205275add13d38f38193172b92d763a5762f77923ad741920e5d375ab0b81d2",
      "~/.cache/kdev-control/runs/6215-round2-a/final5/kandev": "744adbfd32f235934e25e5a1e51c9c7314b88e145f2af6554755dd203c6c22d9",
      "~/.cache/kdev-control/runs/6215-round2-a/host-match6": "d1e83ac5d79fc7ee03effb7abd09fb5c0c3a0f77d1fab638b99e161532c94136",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a"
    },
    "verdict": "pass",
    "resolution": "Refreshed after rejecting orphan tar metadata and correcting in-tree repacking and output permissions. Fresh installed trials use the host built after the tar correction."
  },
  {
    "id": "promotion",
    "attempt": 4,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "648a0a4b29277c832b32c0f4deb066384eecf1d7d361ab80a56d4fa1c3eca3c4",
    "observed": "Expired, superseded and replayed requests failed. A closed storage root failed promotion without changing the prior record. Three reviewed versions retained one predecessor. Rollback preserved the UUID and exact v2 code. Disable fenced the outstanding trial. In-flight and external symlink sentinels survived.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A06.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated5",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated6",
      "~/.cache/kdev-control/runs/6215-round2-a/gate5",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen",
      "~/.cache/kdev-control/runs/6215-round2-a/final5/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/host-match6",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A06.sha256": "382b0476b6a1e374a3488b26c2e213c55f926fb055b2bba12303077cb285b1f2",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated5": "40c576767431f22dc60945bc4f1eeff8d1b3ffcc05f12f8797f7f5957a564b25",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated6": "e5f809ea9a15bd9725a2c994e25035d6fd405d2441321eb502c1a70454b88c84",
      "~/.cache/kdev-control/runs/6215-round2-a/gate5": "9e7848187d1e73825ee28d9265852c1673bb826b0bcbe162eb32ffb2095d9791",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen": "c205275add13d38f38193172b92d763a5762f77923ad741920e5d375ab0b81d2",
      "~/.cache/kdev-control/runs/6215-round2-a/final5/kandev": "744adbfd32f235934e25e5a1e51c9c7314b88e145f2af6554755dd203c6c22d9",
      "~/.cache/kdev-control/runs/6215-round2-a/host-match6": "d1e83ac5d79fc7ee03effb7abd09fb5c0c3a0f77d1fab638b99e161532c94136",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a"
    },
    "verdict": "pass",
    "resolution": "Refreshed after rejecting orphan tar metadata and correcting in-tree repacking and output permissions. Fresh installed trials use the host built after the tar correction."
  },
  {
    "id": "restart",
    "attempt": 4,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "648a0a4b29277c832b32c0f4deb066384eecf1d7d361ab80a56d4fa1c3eca3c4",
    "observed": "Two reopens preserved eligibility. Corruption, missing entry, marker, collision and cleanup error suppressed serving. Retry and reinstall replaced identity. The pinned v0.110.0 reader omitted the staged archive and rejected its bundle and install. Historical SQLite row hashes and unchanged legacy fixture bytes survived the candidate restarts.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A06.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated5",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated6",
      "~/.cache/kdev-control/runs/6215-round2-a/gate5",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen",
      "~/.cache/kdev-control/runs/6215-round2-a/history5",
      "~/.cache/kdev-control/runs/6215-round2-a/run5.py",
      "~/.cache/kdev-control/runs/6215-round2-a/old/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/final5/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/host-match6",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A06.sha256": "382b0476b6a1e374a3488b26c2e213c55f926fb055b2bba12303077cb285b1f2",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated5": "40c576767431f22dc60945bc4f1eeff8d1b3ffcc05f12f8797f7f5957a564b25",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated6": "e5f809ea9a15bd9725a2c994e25035d6fd405d2441321eb502c1a70454b88c84",
      "~/.cache/kdev-control/runs/6215-round2-a/gate5": "9e7848187d1e73825ee28d9265852c1673bb826b0bcbe162eb32ffb2095d9791",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen": "c205275add13d38f38193172b92d763a5762f77923ad741920e5d375ab0b81d2",
      "~/.cache/kdev-control/runs/6215-round2-a/history5": "fc1104f4399378df5c456e23cf767e8cbbcb7c3fd35de478b08d4d907d2ae975",
      "~/.cache/kdev-control/runs/6215-round2-a/run5.py": "9199bf40d7decc3a52ec198354a2ba0f127a0db9a1ccb080830e37af2335d298",
      "~/.cache/kdev-control/runs/6215-round2-a/old/kandev": "a9ebe51ea30fe0c2dc8ec8a94b50e1696491b553e5f7e63644734434f7529252",
      "~/.cache/kdev-control/runs/6215-round2-a/final5/kandev": "744adbfd32f235934e25e5a1e51c9c7314b88e145f2af6554755dd203c6c22d9",
      "~/.cache/kdev-control/runs/6215-round2-a/host-match6": "d1e83ac5d79fc7ee03effb7abd09fb5c0c3a0f77d1fab638b99e161532c94136",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a"
    },
    "verdict": "pass",
    "resolution": "Refreshed after rejecting orphan tar metadata and correcting in-tree repacking and output permissions. Fresh installed trials use the host built after the tar correction."
  },
  {
    "id": "admission",
    "attempt": 5,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "1ab86eb84ad5a725231434b40f6bef381441e277e14b9fdbbb457217d09efce6",
    "observed": "Closed policy refused upload and routes. Injected local and admin installs passed. A mapped org admin, wrong session, revoked actor, unknown or older host, static URL, poller and reverse kind install were denied. Boot left the drop in place. Explicit Sync staged it without a runtime. Guarded zero-value Service calls in TestApprovalAPIExportsCurrentRowsAndDecision now pass without panicking.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A09.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins10-all",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-plugins",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-boot",
      "~/.cache/kdev-control/runs/6215-round2-a/lifecycle10",
      "~/.cache/kdev-control/runs/6215-round2-a/removal-baseline-red",
      "~/.cache/kdev-control/runs/6215-round2-a/removal-fixed-repro",
      "~/.cache/kdev-control/runs/6215-round2-a/approval-red",
      "~/.cache/kdev-control/runs/6215-round2-a/usage-toggle-branch",
      "~/.cache/kdev-control/runs/6215-round2-a/final10/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A09.sha256": "fca436b000fb59b59d50df85c875f666a8a0f6421bc5b94acbd42cd703868266",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins10-all": "f154c563c68bfb58855cc6eb5b4d87eeb65020438b5a7a761a4ef2403c104d46",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-plugins": "4f12a31c3aadc457220df1f329790f61ad16e0d4457263d1fc6d1a5d09f071f9",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-boot": "6153f2589ddea6b9f2ceaaa15e52788febe48c375841cffad2b1457396fd2bc2",
      "~/.cache/kdev-control/runs/6215-round2-a/lifecycle10": "8c12d324fccd631a9d579a031234f0224ffc482d9e09fe7ed257c5f2ac5d7e26",
      "~/.cache/kdev-control/runs/6215-round2-a/removal-baseline-red": "b321cba9c3b82493326ecca12c3a97273cd7fc0775ae7948dbfa458786bc5c84",
      "~/.cache/kdev-control/runs/6215-round2-a/removal-fixed-repro": "fd992f59aa4926523e98fd8a59bc5aea40da820d8b988a736160567297a869b0",
      "~/.cache/kdev-control/runs/6215-round2-a/approval-red": "db9fccd516430e08b81c3b982a211efa4679cda3a003b936f5e8e8b9ed361f3c",
      "~/.cache/kdev-control/runs/6215-round2-a/usage-toggle-branch": "9e7fd8d06a0e9f2fb4dd27d9f4c6e337bce055e9cfbc93dd2e456ff8192e366b",
      "~/.cache/kdev-control/runs/6215-round2-a/final10/kandev": "0bed6c0a44a53f720c289f95fa291e6190b53601b83ad65d041d51a8816e2a4e",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen": "c205275add13d38f38193172b92d763a5762f77923ad741920e5d375ab0b81d2"
    },
    "verdict": "pass",
    "resolution": "Refreshed against frozen A09 after preserving removal identity across failed final cleanup or interruption (verified via removal-baseline-red, removal-fixed-repro and TestUIOnlyFinalRemovalRetry) and fixing zero-value Service nil guards in prepareUIRoot/uiCollision (verified via TestApprovalAPIExportsCurrentRowsAndDecision and full internal/plugins suite). Note: unrelated TestUsageHistoryToggle* failures reproduce on the branch without main.json (usage-toggle-branch)."
  },
  {
    "id": "promotion",
    "attempt": 5,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "1ab86eb84ad5a725231434b40f6bef381441e277e14b9fdbbb457217d09efce6",
    "observed": "Expired, superseded and replayed requests failed. A closed storage root failed promotion without changing the prior record. Three reviewed versions retained one predecessor. Rollback preserved the UUID and exact v2 code. Disable fenced the outstanding trial. In-flight and external symlink sentinels survived.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A09.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins10-all",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-plugins",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-boot",
      "~/.cache/kdev-control/runs/6215-round2-a/lifecycle10",
      "~/.cache/kdev-control/runs/6215-round2-a/removal-baseline-red",
      "~/.cache/kdev-control/runs/6215-round2-a/removal-fixed-repro",
      "~/.cache/kdev-control/runs/6215-round2-a/approval-red",
      "~/.cache/kdev-control/runs/6215-round2-a/usage-toggle-branch",
      "~/.cache/kdev-control/runs/6215-round2-a/final10/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A09.sha256": "fca436b000fb59b59d50df85c875f666a8a0f6421bc5b94acbd42cd703868266",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins10-all": "f154c563c68bfb58855cc6eb5b4d87eeb65020438b5a7a761a4ef2403c104d46",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-plugins": "4f12a31c3aadc457220df1f329790f61ad16e0d4457263d1fc6d1a5d09f071f9",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-boot": "6153f2589ddea6b9f2ceaaa15e52788febe48c375841cffad2b1457396fd2bc2",
      "~/.cache/kdev-control/runs/6215-round2-a/lifecycle10": "8c12d324fccd631a9d579a031234f0224ffc482d9e09fe7ed257c5f2ac5d7e26",
      "~/.cache/kdev-control/runs/6215-round2-a/removal-baseline-red": "b321cba9c3b82493326ecca12c3a97273cd7fc0775ae7948dbfa458786bc5c84",
      "~/.cache/kdev-control/runs/6215-round2-a/removal-fixed-repro": "fd992f59aa4926523e98fd8a59bc5aea40da820d8b988a736160567297a869b0",
      "~/.cache/kdev-control/runs/6215-round2-a/approval-red": "db9fccd516430e08b81c3b982a211efa4679cda3a003b936f5e8e8b9ed361f3c",
      "~/.cache/kdev-control/runs/6215-round2-a/usage-toggle-branch": "9e7fd8d06a0e9f2fb4dd27d9f4c6e337bce055e9cfbc93dd2e456ff8192e366b",
      "~/.cache/kdev-control/runs/6215-round2-a/final10/kandev": "0bed6c0a44a53f720c289f95fa291e6190b53601b83ad65d041d51a8816e2a4e",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen": "c205275add13d38f38193172b92d763a5762f77923ad741920e5d375ab0b81d2"
    },
    "verdict": "pass",
    "resolution": "Refreshed against frozen A09 after preserving removal identity across failed final cleanup or interruption (verified via removal-baseline-red, removal-fixed-repro and TestUIOnlyFinalRemovalRetry) and fixing zero-value Service nil guards in prepareUIRoot/uiCollision (verified via TestApprovalAPIExportsCurrentRowsAndDecision and full internal/plugins suite). Note: unrelated TestUsageHistoryToggle* failures reproduce on the branch without main.json (usage-toggle-branch)."
  },
  {
    "id": "restart",
    "attempt": 5,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "1ab86eb84ad5a725231434b40f6bef381441e277e14b9fdbbb457217d09efce6",
    "observed": "Two reopens preserved eligibility. Corruption, missing entry, marker, collision and cleanup error suppressed serving. Failed final removal with an unknown file kept keep.txt and record.json intact; a simulated interruption with record.json moved to the confined sibling journal survived restart, exposed admin retry, rejected stale requests and reinstall, cleaned the journal on retry, and allowed reinstall with a new UUID. Baseline reproduction (removal-baseline-red) and fixed repro (removal-fixed-repro) confirm the lifecycle6.go defect is closed. The pinned v0.110.0 reader omitted the staged archive and rejected its bundle and install. Historical SQLite row hashes and unchanged legacy fixture bytes survived candidate restarts (history10).",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A09.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins10-all",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-plugins",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-boot",
      "~/.cache/kdev-control/runs/6215-round2-a/lifecycle10",
      "~/.cache/kdev-control/runs/6215-round2-a/removal-baseline-red",
      "~/.cache/kdev-control/runs/6215-round2-a/removal-fixed-repro",
      "~/.cache/kdev-control/runs/6215-round2-a/approval-red",
      "~/.cache/kdev-control/runs/6215-round2-a/usage-toggle-branch",
      "~/.cache/kdev-control/runs/6215-round2-a/final10/kandev",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen",
      "~/.cache/kdev-control/runs/6215-round2-a/history10",
      "~/.cache/kdev-control/runs/6215-round2-a/run10.py",
      "~/.cache/kdev-control/runs/6215-round2-a/old/kandev"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A09.sha256": "fca436b000fb59b59d50df85c875f666a8a0f6421bc5b94acbd42cd703868266",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins10-all": "f154c563c68bfb58855cc6eb5b4d87eeb65020438b5a7a761a4ef2403c104d46",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-plugins": "4f12a31c3aadc457220df1f329790f61ad16e0d4457263d1fc6d1a5d09f071f9",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-boot": "6153f2589ddea6b9f2ceaaa15e52788febe48c375841cffad2b1457396fd2bc2",
      "~/.cache/kdev-control/runs/6215-round2-a/lifecycle10": "8c12d324fccd631a9d579a031234f0224ffc482d9e09fe7ed257c5f2ac5d7e26",
      "~/.cache/kdev-control/runs/6215-round2-a/removal-baseline-red": "b321cba9c3b82493326ecca12c3a97273cd7fc0775ae7948dbfa458786bc5c84",
      "~/.cache/kdev-control/runs/6215-round2-a/removal-fixed-repro": "fd992f59aa4926523e98fd8a59bc5aea40da820d8b988a736160567297a869b0",
      "~/.cache/kdev-control/runs/6215-round2-a/approval-red": "db9fccd516430e08b81c3b982a211efa4679cda3a003b936f5e8e8b9ed361f3c",
      "~/.cache/kdev-control/runs/6215-round2-a/usage-toggle-branch": "9e7fd8d06a0e9f2fb4dd27d9f4c6e337bce055e9cfbc93dd2e456ff8192e366b",
      "~/.cache/kdev-control/runs/6215-round2-a/final10/kandev": "0bed6c0a44a53f720c289f95fa291e6190b53601b83ad65d041d51a8816e2a4e",
      "~/.cache/kdev-control/runs/6215-round2-a/testhost.go": "3cecaf167b69d7acf00980784fbf3387303a85f9cad7f167886a3ff9fc39e6c5",
      "~/.cache/kdev-control/runs/6215-round2-a/overlay.json": "e5dc3b25ff00b7baa06fa35638fc0a5d38e57075893d6251055c97250f61e35a",
      "~/.cache/kdev-control/runs/6215-round2-a/socketgreen": "c205275add13d38f38193172b92d763a5762f77923ad741920e5d375ab0b81d2",
      "~/.cache/kdev-control/runs/6215-round2-a/history10": "75f6f2065572613dfbf5164f2175d54177fb46ee4e4c43dbad57670a0efb299f",
      "~/.cache/kdev-control/runs/6215-round2-a/run10.py": "e2dc7f103d393997df3b40183a460d43d786693ca1a15a668f10a568460dd248",
      "~/.cache/kdev-control/runs/6215-round2-a/old/kandev": "a9ebe51ea30fe0c2dc8ec8a94b50e1696491b553e5f7e63644734434f7529252"
    },
    "verdict": "pass",
    "resolution": "Refreshed against frozen A09 after preserving removal identity across failed final cleanup or interruption (verified via removal-baseline-red, removal-fixed-repro and TestUIOnlyFinalRemovalRetry) and fixing zero-value Service nil guards in prepareUIRoot/uiCollision (verified via TestApprovalAPIExportsCurrentRowsAndDecision and full internal/plugins suite). Note: unrelated TestUsageHistoryToggle* failures reproduce on the branch without main.json (usage-toggle-branch)."
  }
]
```
