---
created: 2026-12-27
status: implemented
requirements:
  - REQ-PLATFORM-BOUNDED-SESSION-HISTORY-002
  - REQ-PLUGINS-SDK-DISTRIBUTION-001
  - REQ-PLUGINS-SDK-DISTRIBUTION-002
  - REQ-DESKTOP-DESKTOP-TAURI-APP-001
system_design:
  - ../../specs/platform/system-design/delivery-stream-storage.md
  - ../../specs/plugins/system-design/sdk-distribution.md
  - ../../specs/desktop/system-design/desktop-dbus-dependencies.md
legacy_specs: []
---

# Repair failing main CI checks

## Overview

Repair both failed jobs in Backend Tests at `479299fbc793` and the dependency
failure still present in main from the latest Cargo Audit. The three changes
have independent inputs and can be verified separately. Start with the short
ACP reproduction and SDK metadata checks. Start desktop dependency resolution
early enough to expose compatibility risks before the native build.

## Failure evidence

- [Backend Tests shard 3/4](https://github.com/kdlbs/kandev/actions/runs/52157026886/job/161281279876)
  timed out in `TestShellSnapshotShutdown`. The shard artifact and the local
  8-second run show `Close` waiting on `updateEmitMu` while the shell timer
  holds that lock and waits for space in `updatesCh`. The close signal is
  behind the same lock.
- [Plugin SDK packed consumer](https://github.com/kdlbs/kandev/actions/runs/52157026886/job/161281279716)
  rejected the additions to the SDK contract since `pluginsdk/v0.11.0`.
  The tag points to host 0.111.0 at `0a73c8bf962e`. Commit `5ba3f78f34`
  adds the optional installation form to `PluginPersonalSettingsSlotProps`.
  The existing version guard failed with the same error locally and
  passed with 0.12.0 draft metadata in an isolated checkout.
- [Cargo Audit](https://github.com/kdlbs/kandev/actions/runs/52111151929/job/161134232758)
  reported RustSec advisory `RUSTSEC-2026-0724`. Main still resolves
  `zbus` 5.13.2 through notifications, opener, and single-instance activation.
  A disposable Cargo 1.90 dependency resolution replaced all three paths
  and produced a graph with one `zbus` 6.9.0. Cargo Audit 0.22.2 failed
  against main and passed against that trial graph. The trial used a
  manifest-level single-instance edit. Compilation of the Linux port is pending.
- The [E2E run](https://github.com/kdlbs/kandev/actions/runs/52157026865)
  and [Frontend Tests](https://github.com/kdlbs/kandev/actions/runs/52157026978)
  passed on this main SHA. No completed Full CI Gate run failed on it.

## Scope

- Restore ACP shutdown progress while preserving live emission order and
  durable output.
- Prepare SDK 0.12.0 as an additive change. Stable release preparation will
  fill the unpublished compatibility record.
- Update the desktop dependency graph and verify native behavior through
  the existing shell, notification, and activation paths.

### Out of scope

CI filters, audit policy, release publication, and rendered layouts.

## Work orders

- [x] [Task 01 ACP adapter shutdown](task-01-acp-adapter-shutdown.md)
- [x] [Task 02 Plugin SDK metadata](task-02-plugin-sdk-metadata.md)
- [x] [Task 03 Desktop D-Bus dependencies](task-03-desktop-dbus-dependencies.md)

## Verification

Each work order includes exact local commands and a regression scenario.
After publication, verify the Backend Tests shard and packed consumer jobs
on the candidate, including the shard test report. Under review-first CI,
these are full-suite jobs. Cargo Audit runs when the desktop Cargo files change.
The Desktop E2E Smoke job provides Linux runtime coverage on full E2E runs.

## Risks

- An early stream close can panic if a sender is still registered. A blocking
  final output flush can recreate the same wait even after sender cancellation.
- Using the previous SDK host minimum would advertise an API before its
  first Stable host release.
- The single-instance plugin needs Linux API changes for `zbus` 6. Dependency
  resolution and an audit pass alone give no evidence that the first process
  receives the second launch or releases its name on quit.

## Results

The ACP race regressions and agentctl build passed. SDK 0.12.0 passed the
version guard, byte-for-byte metadata check, and packed consumer smoke.
Cargo Audit passed on a graph with one zbus 6.9.0. Rust 1.90 built the desktop
runtime and passed the desktop tests. Isolated Linux smoke verified focus on
second launch, launch after quit, and the native notification and external-link
paths. Installer bundling and hosted CI are tracked on the PR.
