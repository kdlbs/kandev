---
id: 08-reconcile
specification_version: 1
title: Recheck covered sources on schedule
status: done
wave: 4
depends_on:
  - 07-backfill
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-USAGE-IMPORT-006
acceptance_criteria:
  - AC-COSTS-USAGE-IMPORT-006.5
  - AC-COSTS-USAGE-IMPORT-006.6
system_design:
  - ../../specs/costs/system-design/usage-history-import.md
---

# Task 08. Recheck covered sources on schedule

## Summary

Repair missed changes without extending coverage or parsing unchanged transcripts.

## In scope

Persist due times and retry ranges. Combine daily, weekly and manual work per binding. Support explicit rebuild of existing coverage only. Keep erasure and revocation authoritative. Use bounded batches and prioritize live work.

## Out of scope

Changing core attribution, production imports, automatic historical rebuilds and release publication.

## Acceptance

- Recent check covers seven source dates within scope, weekly adds only imported history, no historical pass before import and no idle revisions.
- Only changed authorized sources reprocessed automatically, no false zero or coverage expansion and no stale grant reuse.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/service/usage_history_ownership.go",
    "apps/backend/internal/plugins/host_usage_history.go",
    "apps/backend/internal/plugins/host_usage_ownership.go",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt",
    "docs/plans/plugins/GRPC-CONTRACT.md",
    "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
    "pluginsdk/host_usage_history.go",
    "pluginsdk/host_usage_ownership.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "pluginsdk/usage_history.go",
    "pluginsdk/usage_ownership.go",
    "pluginsdk/usage_ownership_identity.go",
    "pluginsdk/usage_ownership_proto.go",
    "pluginsdk/usage_ownership_validation.go"
  ],
  "scenarios": [
    {
      "id": "schedule",
      "ac": [
        "AC-COSTS-USAGE-IMPORT-006.5",
        "AC-COSTS-USAGE-IMPORT-006.6"
      ],
      "owner": "08-reconcile",
      "setup": "Fake clock, no import, disabled gap, partial imported workspace, DST transition",
      "action": "Advance 24 hours, seven days and multiple missed deadlines across restart",
      "expected": "Recent check covers seven source dates within scope, weekly adds only imported history, no historical pass before import and no idle revisions",
      "check": "Assert exact coverage sets, single catch-up and zero unchanged parses",
      "surfaces": []
    },
    {
      "id": "repair",
      "ac": [
        "AC-COSTS-USAGE-IMPORT-006.5",
        "AC-COSTS-USAGE-IMPORT-006.6"
      ],
      "owner": "08-reconcile",
      "setup": "Appended, replaced, truncated, missing and revoked sources",
      "action": "Run scheduled and manual checks, restore missing data and request explicit rebuild",
      "expected": "Only changed authorized sources reprocessed automatically, no false zero or coverage expansion and no stale grant reuse",
      "check": "Inspect reader counts, pending retries, revisions, erasure and final totals",
      "surfaces": []
    }
  ]
}
```

## Verification

Use the [isolated setup](plan.md#verification). Exercise every scenario with the plugin files below. Record the plugin SHA, diff and source version alongside the core contract digest.

```bash
(cd "$PLUGIN_ROOT" && go test -count=1 ./server/... && make sdk-check test vet)
```

## Files likely touched

In the Session Cost checkout, including new test fixtures where needed

- `server/collector.go`
- `server/reconcile.go`
- `server/reconcile_test.go`
- `server/usage_state_privacy.go`

## Dependencies

07-backfill

## Risks

Metadata can miss silent edits. Only confirmed rebuild bypasses fingerprints.

## Parallelism

sequential

## Inputs

Use the linked design, the Host contract in Scenarios and the separate plugin paths above. Record exact external files and test results in Results.

## Results

```json
[
  {
    "id": "schedule",
    "attempt": 1,
    "observed": "Source-calendar windows handle the Lisbon DST transition. Daily checks use the recent seven dates within collected or imported coverage, weekly checks add older imported dates only, and pre-import weekly checks do not expand history. Missed deadlines coalesce into one catch-up, and unchanged metadata checks avoid parsing and observation revisions.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; combined scoped diff sha256 ec3547a624d906db0ddbb9b9e84d158f32ce04261fa7aa034bc14978ed093a27; Tokscale 4.23.0 source 5569a0397b52c6c445e346814747a772fc3c0a11; core a238eeaed126cea5fa21d28a21683375e23d9893",
    "digest": "038479a75bad63b7725a6cc677a19b1b6694f40da2b1ab0f650417831f53844e",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/schedule-check.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/task08-go-test.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/task08-make-checks.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/plugin-diff.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/schedule-check.txt": "7309fab79bd069f530e3d1d8f8442fdf3c1cb6c7793ed6b6cf805639d87cee4c",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/task08-go-test.txt": "5bd2cabecf65146c9b21ae9540b3ae7c2a6c7a76231d0bc88230f5dc248c24f7",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/task08-make-checks.txt": "9cc1f8ebff46c2bc40c6432b16dea36bfb83b88ecf331731b5579644e58e14a8",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/plugin-diff.txt": "06a1bec998bdaf85c054da8670516f0d948f66041c074392e1eba0e741fb68f7"
    }
  },
  {
    "id": "repair",
    "attempt": 1,
    "observed": "Changed authorized sources replace the observations for covered dates. A recent-pass fingerprint cannot hide a later weekly change to older imported history. Missing sources retain accepted coverage and queue retry ranges, revoked bindings are removed, and explicit rebuild bypasses fingerprints while remaining inside accepted coverage. Manual reconciliation is available for collected coverage before import and completes without parsing unchanged sources.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; combined scoped diff sha256 ec3547a624d906db0ddbb9b9e84d158f32ce04261fa7aa034bc14978ed093a27; Tokscale 4.23.0 source 5569a0397b52c6c445e346814747a772fc3c0a11; core a238eeaed126cea5fa21d28a21683375e23d9893",
    "digest": "038479a75bad63b7725a6cc677a19b1b6694f40da2b1ab0f650417831f53844e",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/repair-check.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/task08-go-test.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/task08-make-checks.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/plugin-diff.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/repair-check.txt": "709261b7d21527f040082a450f935435ceae3fe670572789e51488a226b44e54",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/task08-go-test.txt": "5bd2cabecf65146c9b21ae9540b3ae7c2a6c7a76231d0bc88230f5dc248c24f7",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/task08-make-checks.txt": "9cc1f8ebff46c2bc40c6432b16dea36bfb83b88ecf331731b5579644e58e14a8",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/08-reconcile/plugin-diff.txt": "06a1bec998bdaf85c054da8670516f0d948f66041c074392e1eba0e741fb68f7"
    }
  },
  {
    "id": "schedule",
    "attempt": 2,
    "observed": "Rechecked scheduled windows, imported coverage, restart catch-up, and unchanged-source behavior against the paired SDK. The full Go server suite, 11 pinned Rust tests, 85 Node tests, and `go vet` passed.",
    "resolution": "Refreshed scenario inputs with the paired Host SDK and plugin reader hashes, then reran the shared full plugin/reader verification matrix. The updated SDK integration tests pass; installed scale import remains covered separately by Task 04.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin contract file digest e268a79825b472f5c32162e4e070f640b88eb8829431a2da146009d49ae4226a; core base a238eeaed126cea5fa21d28a21683375e23d9893; core SDK/Host file digest 3b09af87b682b04631abca7347a3e1650e7b4095184e17ebb78dbceb603a7058",
    "digest": "65af6aa425429d8142bb3f2b1582acbb796aae4688a8dd026b72ce50766d76ca",
    "verdict": "pass",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev GOFLAGS=-modfile=/tmp/session-cost-ownership.mod go test -count=1 ./server/... && make sdk-check test vet"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json"
    ],
    "sha256": {
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "585f26267132c4340477bbaf92c265fdd047931607c1ac29b536e1334eb49435",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "85fa301463c6632d2f283ac73cd1f5bc06305122f714edc7d16b2d6bc9dbf957"
    }
  },
  {
    "id": "repair",
    "attempt": 2,
    "observed": "Rechecked changed/missing/revoked source handling and explicit rebuild after SDK wiring. The full Go server suite, 11 pinned Rust tests, 85 Node tests, and `go vet` passed.",
    "resolution": "Refreshed scenario inputs with the paired Host SDK and plugin reader hashes, then reran the shared full plugin/reader verification matrix. The updated SDK integration tests pass; installed scale import remains covered separately by Task 04.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin contract file digest e268a79825b472f5c32162e4e070f640b88eb8829431a2da146009d49ae4226a; core base a238eeaed126cea5fa21d28a21683375e23d9893; core SDK/Host file digest 3b09af87b682b04631abca7347a3e1650e7b4095184e17ebb78dbceb603a7058",
    "digest": "65af6aa425429d8142bb3f2b1582acbb796aae4688a8dd026b72ce50766d76ca",
    "verdict": "pass",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev GOFLAGS=-modfile=/tmp/session-cost-ownership.mod go test -count=1 ./server/... && make sdk-check test vet"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json"
    ],
    "sha256": {
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "585f26267132c4340477bbaf92c265fdd047931607c1ac29b536e1334eb49435",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "85fa301463c6632d2f283ac73cd1f5bc06305122f714edc7d16b2d6bc9dbf957"
    }
  },
  {
    "id": "schedule",
    "attempt": 3,
    "observed": "Rechecked source-calendar windows and timezone-bound daily coverage against Tokscale's configured or local calendar. The Go server suite, 12 pinned Rust tests, 85 Node tests, and `go vet` passed; the 8-source direct adapter probe had zero timezone mismatches and package checksum verification passed.",
    "resolution": "Refreshed the paired plugin and Host file hashes, then reran the shared full plugin/reader verification matrix. The public SDK and manifest pins remain unchanged; installed scale behavior is verified separately by Task 04.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin contract file digest e04b35cddbd613e669f29989034706e26adb8a8ad9ebda15300df86e800a88d4; core base a238eeaed126cea5fa21d28a21683375e23d9893; core SDK/Host file digest 26c8805c10dac2f0545517048b208ab029ddf467bfb854df918890937938e079; package d9e196b8bd5b9c4be9f645bd8ef5a28747c269d5bd85d0f6248c120bfff56932; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c",
    "digest": "5fe54a6fafc0cf02e4296b05e85057acfb116bf59ea159312398b82c0b6e0f95",
    "verdict": "pass",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev GOFLAGS=-modfile=/tmp/session-cost-ownership.mod go test -count=1 ./server/... && make sdk-check test vet",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "df9390457c56e3d295c9a1e384788ca3fd07579498c830ea50e0006e3d1a4459",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "f86bb82ec7453b37a365929ebf521c790a3b805a2094a5ca531b0e0f0b1e6036"
    }
  },
  {
    "id": "repair",
    "attempt": 3,
    "observed": "Rechecked changed, missing, revoked, and explicitly rebuilt source handling after SDK integration. The Go server suite, 12 pinned Rust tests, 85 Node tests, and `go vet` passed; package checksum verification passed.",
    "resolution": "Refreshed the paired plugin and Host file hashes, then reran the shared full plugin/reader verification matrix. The public SDK and manifest pins remain unchanged; installed scale behavior is verified separately by Task 04.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin contract file digest e04b35cddbd613e669f29989034706e26adb8a8ad9ebda15300df86e800a88d4; core base a238eeaed126cea5fa21d28a21683375e23d9893; core SDK/Host file digest 26c8805c10dac2f0545517048b208ab029ddf467bfb854df918890937938e079; package d9e196b8bd5b9c4be9f645bd8ef5a28747c269d5bd85d0f6248c120bfff56932; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c",
    "digest": "5fe54a6fafc0cf02e4296b05e85057acfb116bf59ea159312398b82c0b6e0f95",
    "verdict": "pass",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev GOFLAGS=-modfile=/tmp/session-cost-ownership.mod go test -count=1 ./server/... && make sdk-check test vet",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "df9390457c56e3d295c9a1e384788ca3fd07579498c830ea50e0006e3d1a4459",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "f86bb82ec7453b37a365929ebf521c790a3b805a2094a5ca531b0e0f0b1e6036"
    }
  },
  {
    "id": "schedule",
    "attempt": 4,
    "observed": "Rechecked source-calendar windows and timezone-bound daily coverage against Tokscale’s configured or local calendar. Full Go, reader, Node, package and vet checks passed; DST coverage and 1,725 dated claim zones matched.",
    "resolution": "Refreshed paired plugin, reader, Host SDK and snapshot-validation inputs, then reran the full plugin/reader verification matrix. The private SDK override is validation-only; release pins remain unchanged and installed scale behavior is tracked separately.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin file digest 45fc49026907d65a6229730313f6e6fafacfc9b70b726653d1d77326b1f92f54; core base a238eeaed126cea5fa21d28a21683375e23d9893; core SDK/Host file digest ce84912239c402dda753b3d288a0971c2376bc6b4eede0b1398cc4115befa6ed; package 51b998403717dc098daab86eef2b2634de06595806501dca30c67c551bc1d0a5; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c",
    "digest": "bf90031f0d00bd264c4edd9166a768fcf17cdb560f031507b90d98579f2074a1",
    "verdict": "pass",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev GOFLAGS=-modfile=/tmp/session-cost-ownership.mod go test -count=1 ./server/... && make sdk-check test vet",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "e8eeb7293d20f0060b1199b8d85afd0371e6464f51b4393be2b561991e4e0f8f",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "febb3c73a26fd517c14d6628eb4a4051c9a227da37faada7b9ecf6076ede7144",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json": "42279a6a967194ba3a229f7ee02a8d9188eb45e6554c464255bb4fa96dbebfe4"
    }
  },
  {
    "id": "repair",
    "attempt": 4,
    "observed": "Rechecked changed, missing, revoked, and explicitly rebuilt source handling after SDK integration. Full Go, reader, Node, package and vet checks passed; generation success requires a matching committed receipt.",
    "resolution": "Refreshed paired plugin, reader, Host SDK and snapshot-validation inputs, then reran the full plugin/reader verification matrix. The private SDK override is validation-only; release pins remain unchanged and installed scale behavior is tracked separately.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin file digest 45fc49026907d65a6229730313f6e6fafacfc9b70b726653d1d77326b1f92f54; core base a238eeaed126cea5fa21d28a21683375e23d9893; core SDK/Host file digest ce84912239c402dda753b3d288a0971c2376bc6b4eede0b1398cc4115befa6ed; package 51b998403717dc098daab86eef2b2634de06595806501dca30c67c551bc1d0a5; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c",
    "digest": "bf90031f0d00bd264c4edd9166a768fcf17cdb560f031507b90d98579f2074a1",
    "verdict": "pass",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev GOFLAGS=-modfile=/tmp/session-cost-ownership.mod go test -count=1 ./server/... && make sdk-check test vet",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "e8eeb7293d20f0060b1199b8d85afd0371e6464f51b4393be2b561991e4e0f8f",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "febb3c73a26fd517c14d6628eb4a4051c9a227da37faada7b9ecf6076ede7144"
    }
  },
  {
    "id": "schedule",
    "attempt": 5,
    "observed": "Rechecked scheduled daily and weekly windows against the paired source-calendar claims. The 8-source adapter had zero dated-timezone mismatches; unchanged files remain unopened and revisions do not advance without a source change.",
    "resolution": "Refreshed the paired contract and implementation hashes and reran the shared full plugin/reader verification matrix. The public SDK and manifest pins remain unchanged; the matched installed control also confirms committed publication and visible unavailable-cost state.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; core files cda6b2f36db9d6fdeedc1656ddef8954b5578545d75df1b95d957fff208c109f; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin files 0176941d8afb51d783c90f274caa6b34f9019ebb9cec51e94cdd4db9597cf207; package 975cc269221f9a1ac31450d02be82766087b507edab6a77c0dada9fd0f2e8088; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 6b33811d4a6913b6bf1025c5da0446205bf12b253fcb4c393e4b60ef2d0d1eb9",
    "digest": "78e20aa1ce6016538706ede546641d92a233a56310890954f1f3ae297dabcf89",
    "verdict": "pass",
    "commands": [
      "GOFLAGS=-modfile=/tmp/session-cost-ownership.mod go test -count=1 ./server/... && make sdk-check test vet",
      "go test -trimpath ./... (from core pluginsdk/; no override)",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev",
      "matched installed control-only E2E"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-final.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/package-host.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-final.json": "76898dcbf0743f16ea12745af752bb7c090c6d3ce7c60333a96154831d4631de",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "31eaec371655378ca84eb517b040752f78853389933c131365feefbc7f5963ec",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "dca868a5d7114718adcbb5e2143a005b14ef0bfe79f05f487f173fd0ac22b3d0",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/package-host.txt": "ae7e74d88925a7444b224705ff663f6364e07342b9728442a2956d3affb62c21",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "c6c9dcc957a896dff866127ac45123905f66035c4e7e16b2025025af8495ab27",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json": "42279a6a967194ba3a229f7ee02a8d9188eb45e6554c464255bb4fa96dbebfe4"
    }
  },
  {
    "id": "repair",
    "attempt": 5,
    "observed": "Rechecked changed, missing, revoked, and explicitly rebuilt sources. Routine work remains limited to admitted or due bindings, preserves all previously covered membership, and never expands rebuild coverage beyond persisted proof.",
    "resolution": "Refreshed the paired contract and implementation hashes and reran the shared full plugin/reader verification matrix. The public SDK and manifest pins remain unchanged; the matched installed control also confirms committed publication and visible unavailable-cost state.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; core files cda6b2f36db9d6fdeedc1656ddef8954b5578545d75df1b95d957fff208c109f; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin files 0176941d8afb51d783c90f274caa6b34f9019ebb9cec51e94cdd4db9597cf207; package 975cc269221f9a1ac31450d02be82766087b507edab6a77c0dada9fd0f2e8088; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 6b33811d4a6913b6bf1025c5da0446205bf12b253fcb4c393e4b60ef2d0d1eb9",
    "digest": "78e20aa1ce6016538706ede546641d92a233a56310890954f1f3ae297dabcf89",
    "verdict": "pass",
    "commands": [
      "GOFLAGS=-modfile=/tmp/session-cost-ownership.mod go test -count=1 ./server/... && make sdk-check test vet",
      "go test -trimpath ./... (from core pluginsdk/; no override)",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev",
      "matched installed control-only E2E"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/package-host.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/cost-availability.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "31eaec371655378ca84eb517b040752f78853389933c131365feefbc7f5963ec",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "dca868a5d7114718adcbb5e2143a005b14ef0bfe79f05f487f173fd0ac22b3d0",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/package-host.txt": "ae7e74d88925a7444b224705ff663f6364e07342b9728442a2956d3affb62c21",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "c6c9dcc957a896dff866127ac45123905f66035c4e7e16b2025025af8495ab27",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt": "05d689366042c1a603f016d4b5de713cae8cc2d8ace20403d34bfc7f87336d78",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/cost-availability.txt": "ee17501d7af2b5bcbc649f9eadbeab2acf4f3330d4b3f71be78b6f45cb4b8b8a"
    }
  },
  {
    "id": "schedule",
    "attempt": 6,
    "observed": "Rechecked source-calendar windows and timezone-bound daily coverage against Tokscale. The 8-source adapter had zero timezone mismatches; the installed control’s forced daily reconciliation completed after restart without reopening unchanged payloads.",
    "resolution": "Refreshed the paired contract, SDK retention, plugin reader, and Host input hashes, then reran the shared full verification matrix. The private SDK override is validation-only; public SDK and manifest pins remain unchanged.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; core files dcf53ce20e5b49da6ab620584de3e6833aebbc7a837b775fa291fd3a7bbd858e; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin files 8a601afca58235c3f7fb11c045afe52247ab01f0e0071e56834d1b2fdd9fd8c8; package c874a42b923b4cdd526e84a60694c8e56d08dcdea6bc53c727184468b81dc6cd; plugin binary 36f938ba9470c80e5d538cee03a6e54d4f02111b94572cfb682dc97cafe62701; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 2342271d7037172cca23aba46a032232f0f2ab9bd0613cc373a85f38e745463a",
    "digest": "aab49afe77e3d61f2d63b69f2af762f2b37a611038219460304169d8b6abaae2",
    "verdict": "pass",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target GOFLAGS=\"-trimpath -modfile=/tmp/session-cost-ownership.mod\" make test vet check-format",
      "go test ./... (from core pluginsdk/, without a module override)",
      "node ../scripts/pluginsdk/check-proto-generation.mjs (from core pluginsdk/)",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev (from paired plugin checkout)"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-reconciliation.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "9a9b1ca75a404d36ae405d68f767f9651f48fe200c1895dc3dbe85b782c9ee15",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "858bd8f90f5a84f0a396234bc019c693f7b1b8acd86d32608a60d049c0bb5e51",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "dd7c066322772c0e8816c317d4ddd76f156e6460ed88edd9bb1c02fc93d040ae",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-reconciliation.json": "60daac52a9f394f94e53255f65107e013128f568378fc304a4c72c0379494656",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json": "42279a6a967194ba3a229f7ee02a8d9188eb45e6554c464255bb4fa96dbebfe4"
    }
  },
  {
    "id": "repair",
    "attempt": 6,
    "observed": "Rechecked changed, missing, revoked, and explicitly rebuilt source handling. Routine work remains limited to admitted or due bindings, preserves previously covered membership, and never expands rebuild coverage beyond persisted proof.",
    "resolution": "Refreshed the paired contract, SDK retention, plugin reader, and Host input hashes, then reran the shared full verification matrix. The private SDK override is validation-only; public SDK and manifest pins remain unchanged.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; core files dcf53ce20e5b49da6ab620584de3e6833aebbc7a837b775fa291fd3a7bbd858e; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin files 8a601afca58235c3f7fb11c045afe52247ab01f0e0071e56834d1b2fdd9fd8c8; package c874a42b923b4cdd526e84a60694c8e56d08dcdea6bc53c727184468b81dc6cd; plugin binary 36f938ba9470c80e5d538cee03a6e54d4f02111b94572cfb682dc97cafe62701; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 2342271d7037172cca23aba46a032232f0f2ab9bd0613cc373a85f38e745463a",
    "digest": "aab49afe77e3d61f2d63b69f2af762f2b37a611038219460304169d8b6abaae2",
    "verdict": "pass",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target GOFLAGS=\"-trimpath -modfile=/tmp/session-cost-ownership.mod\" make test vet check-format",
      "go test ./... (from core pluginsdk/, without a module override)",
      "node ../scripts/pluginsdk/check-proto-generation.mjs (from core pluginsdk/)",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev (from paired plugin checkout)"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-reconciliation.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/cost-availability.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "9a9b1ca75a404d36ae405d68f767f9651f48fe200c1895dc3dbe85b782c9ee15",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "858bd8f90f5a84f0a396234bc019c693f7b1b8acd86d32608a60d049c0bb5e51",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "dd7c066322772c0e8816c317d4ddd76f156e6460ed88edd9bb1c02fc93d040ae",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-reconciliation.json": "60daac52a9f394f94e53255f65107e013128f568378fc304a4c72c0379494656",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt": "05d689366042c1a603f016d4b5de713cae8cc2d8ace20403d34bfc7f87336d78",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/cost-availability.txt": "ee17501d7af2b5bcbc649f9eadbeab2acf4f3330d4b3f71be78b6f45cb4b8b8a"
    }
  },
  {
    "id": "schedule",
    "attempt": 7,
    "observed": "The current reader/server/plugin suites and paired package checks passed after the accounting update. The earlier installed forced-daily check completed after restart; the latest desktop and phone review also passed on the current paired Host/package.",
    "resolution": "Reconciliation uses the same admitted-target rules and source-calendar ranges. This recheck preserves the existing forced-daily evidence and does not treat the separately tracked full scale run as a completed result.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; package 9be5f8567d3f01b01ae68866369c467ffff46499f789961eeb02d74c7d19c58d; plugin binary 07331b8d6fd24a7597dfe72039064b6846789fa40d4c75ccf5013ba13395eb30; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39",
    "digest": "ad4ca797e9b7f5067b29d52d2768cbedacf735cdd22134884df85417237b475a",
    "verdict": "pass",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' make sdk-check test vet",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev",
      "paired installed desktop/phone smoke review on the package/Host pair"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/resumed-import-accounting.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt42-scale-api-parity.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt43-pricing-preflight.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-smoke-recheck.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/package-host.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "ad27b1338193fa63d98a920bebd56c9dd0d12835fe147fc80ffa68c0e6ed7b29",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "3cbb16046f7e26f82c781cfd0eb3078547041c9761b223f36a0f51efbc554740",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/resumed-import-accounting.txt": "b0e7b7829858a128156d8695c69d5ed61b932f918deed04f8d0b07361961c67a",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt42-scale-api-parity.json": "284e71588ad8d6736ea88d52fcbebf2763602abb45e49c7d3ea7da37debb4c3e",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt43-pricing-preflight.json": "04b38a035de1ec9bceffff61fdfae539323d9e5a2eafcc986787ad0b88f4b569",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-smoke-recheck.json": "e28a3e25892ea919476720f929787363659db275e1982c7dccece6a9a56a5eff",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/package-host.txt": "90f019786a16be1573229ff273f502d654a859b6998b6c2587abac5d3b27deb3",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "1aa1f56c892c79f500ba5572a0a025fa44eda27c32830e3815e3d6ac2a0a5f2b"
    }
  },
  {
    "id": "repair",
    "attempt": 7,
    "observed": "Changed, missing, revoked, and explicitly reconstructed-source behavior remained green in the full server suite; paired package compatibility and desktop/phone review passed. The resumed import counters now reflect final source outcomes.",
    "resolution": "The current Host keeps the known subtotal with partial coverage and leaves unpriced amounts absent. The attempt with a missing custom price file stays recorded as a fixture/setup failure, not a successful scale cost comparison.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; package 9be5f8567d3f01b01ae68866369c467ffff46499f789961eeb02d74c7d19c58d; plugin binary 07331b8d6fd24a7597dfe72039064b6846789fa40d4c75ccf5013ba13395eb30; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39",
    "digest": "ad4ca797e9b7f5067b29d52d2768cbedacf735cdd22134884df85417237b475a",
    "verdict": "pass",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' make sdk-check test vet",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev",
      "GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' go test ./server -run '^TestHistoricalUsageHistoryResumeRebuildsTheRetainedIndex$' -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/resumed-import-accounting.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt42-scale-api-parity.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt43-pricing-preflight.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-smoke-recheck.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/package-host.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "ad27b1338193fa63d98a920bebd56c9dd0d12835fe147fc80ffa68c0e6ed7b29",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "3cbb16046f7e26f82c781cfd0eb3078547041c9761b223f36a0f51efbc554740",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/resumed-import-accounting.txt": "b0e7b7829858a128156d8695c69d5ed61b932f918deed04f8d0b07361961c67a",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt42-scale-api-parity.json": "284e71588ad8d6736ea88d52fcbebf2763602abb45e49c7d3ea7da37debb4c3e",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt43-pricing-preflight.json": "04b38a035de1ec9bceffff61fdfae539323d9e5a2eafcc986787ad0b88f4b569",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-smoke-recheck.json": "e28a3e25892ea919476720f929787363659db275e1982c7dccece6a9a56a5eff",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/package-host.txt": "90f019786a16be1573229ff273f502d654a859b6998b6c2587abac5d3b27deb3",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "1aa1f56c892c79f500ba5572a0a025fa44eda27c32830e3815e3d6ac2a0a5f2b"
    }
  },
  {
    "id": "schedule",
    "attempt": 8,
    "observed": "The current reconciliation suite and Go vet passed. Attempt50 restart/resume completed the 162-day import, repeat import, and all five weekly reconciliation checkpoints; no reader claim events followed the durable seal. The later changed-API CLI comparison did not run because the offline CLI executable was unavailable.",
    "resolution": "Reconciliation and restart recovery retain exact snapshot/generation identity; no source re-read or coverage expansion occurs after seal. Full-scale CLI parity remains tracked under Task 04-scale.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; Host 76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; contract JSON digest 7f280383554684f7f4eea45654e402859133d09cb817c96419f369722310ad7b; package a8cd26a14b77fc45d584acfd01aa89fe43e481bad3e8777803e4cd175c891dda; plugin 8d0c8b47d7ca74c7a7a9ea0ccdab5f4661b452068abd5d898d127c8bfb0112f8; reader 0d3dbf5910ab1f6752de79b7dd7bd2b9662f952e84033b1d20bcbc2b71ebed21",
    "digest": "d7431140483d7916ad0a441ba07f1ef7bae37fcd7bd66d612047a40a3fb535ef",
    "verdict": "pass",
    "commands": [
      "GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' make sdk-check test vet (plugin checkout)",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev"
    ],
    "evidence": [
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/plugin-gates.txt",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/verify-package-host.summary.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/pending-seal-recovery.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/scale-api-parity.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/cancellation-teardown.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/restart-readiness.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/import-progress.jsonl",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/smoke-new.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/final-smoke.log"
    ],
    "sha256": {
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "a8805076d58cb948b598317f859c6a814f3da243dfc9ab3266749717ecffed16",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/plugin-gates.txt": "baa3198e2c9768be33ffc7e32959d6b5ff50aa421bf41be9483a58acd66d3534",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/verify-package-host.summary.json": "189e60a7aef61614e52064198dd00f00e1ed451ce098c51691ef24c8d0dcf2d1",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/pending-seal-recovery.json": "aa7b68ba2d749d764e591e9962f99ab004e60e40c5734577350e07819dcebcd3",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/scale-api-parity.json": "9f23815ce9875431ff1baeef04d3caa025be5651007a1261f09313f3463dabe4",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/cancellation-teardown.json": "b4b62ce6a4df683946e966b215a1f76b845b1925c690adca8e4a5563977b3020",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/restart-readiness.json": "f819c6b0050cf7312a3c8a9dfcaeea986f1df327c43d24224346d4e2dcaa81c8",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/import-progress.jsonl": "b8b4ea7819eaaff14c2fc60167d099f8aeeb551adbea68a9be9fb25011a37ab6",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt": "711e17efa5826ad6ea8c151f383e2c5355600950ac4ea207e42f2f3f90537879",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json": "719569fda84f36dfc0a40119f7c47841be5516d9b6bfadacf20517fa697f160c",
      "~/.cache/kdev-control/runs/ownership-3ff2/smoke-new.txt": "a91ae433e08574737161fe0d1dcd89d4385ed8b123f8128d80b5353bcf02676c",
      "~/.cache/kdev-control/runs/ownership-3ff2/final-smoke.log": "e3502daf46c87dfbe3ec46a95ac165de63e9bff56416ead764cda3b964e9c8c5"
    }
  },
  {
    "id": "repair",
    "attempt": 8,
    "observed": "Rechecked retry/cancel boundaries with the current plugin tests and installed run. Cancellation removed unsealed staging without receipt or publication; after restart, the sealed generation committed on the same receipt and repeat import did not stage a second claim-reader pass. The UI/API partial-cost projection retained its amount and unavailable rate.",
    "resolution": "A pre-seal pending checkpoint is aborted before cancellation returns. Only an exact sealed or committed receipt can enter recovery.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; Host 76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; contract JSON digest 7f280383554684f7f4eea45654e402859133d09cb817c96419f369722310ad7b; package a8cd26a14b77fc45d584acfd01aa89fe43e481bad3e8777803e4cd175c891dda; plugin 8d0c8b47d7ca74c7a7a9ea0ccdab5f4661b452068abd5d898d127c8bfb0112f8; reader 0d3dbf5910ab1f6752de79b7dd7bd2b9662f952e84033b1d20bcbc2b71ebed21",
    "digest": "d7431140483d7916ad0a441ba07f1ef7bae37fcd7bd66d612047a40a3fb535ef",
    "verdict": "pass",
    "commands": [
      "GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' make sdk-check test vet (plugin checkout)",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev"
    ],
    "evidence": [
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/plugin-gates.txt",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/verify-package-host.summary.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/pending-seal-recovery.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/scale-api-parity.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/cancellation-teardown.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/restart-readiness.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/import-progress.jsonl",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/smoke-new.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/final-smoke.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/partial-ui-state.json"
    ],
    "sha256": {
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "a8805076d58cb948b598317f859c6a814f3da243dfc9ab3266749717ecffed16",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/plugin-gates.txt": "baa3198e2c9768be33ffc7e32959d6b5ff50aa421bf41be9483a58acd66d3534",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/verify-package-host.summary.json": "189e60a7aef61614e52064198dd00f00e1ed451ce098c51691ef24c8d0dcf2d1",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/pending-seal-recovery.json": "aa7b68ba2d749d764e591e9962f99ab004e60e40c5734577350e07819dcebcd3",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/scale-api-parity.json": "9f23815ce9875431ff1baeef04d3caa025be5651007a1261f09313f3463dabe4",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/cancellation-teardown.json": "b4b62ce6a4df683946e966b215a1f76b845b1925c690adca8e4a5563977b3020",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/restart-readiness.json": "f819c6b0050cf7312a3c8a9dfcaeea986f1df327c43d24224346d4e2dcaa81c8",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/import-progress.jsonl": "b8b4ea7819eaaff14c2fc60167d099f8aeeb551adbea68a9be9fb25011a37ab6",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt": "711e17efa5826ad6ea8c151f383e2c5355600950ac4ea207e42f2f3f90537879",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json": "719569fda84f36dfc0a40119f7c47841be5516d9b6bfadacf20517fa697f160c",
      "~/.cache/kdev-control/runs/ownership-3ff2/smoke-new.txt": "a91ae433e08574737161fe0d1dcd89d4385ed8b123f8128d80b5353bcf02676c",
      "~/.cache/kdev-control/runs/ownership-3ff2/final-smoke.log": "e3502daf46c87dfbe3ec46a95ac165de63e9bff56416ead764cda3b964e9c8c5",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/partial-ui-state.json": "954e0cc8b388e044d094e490f24c37dce84b55948b08b88f1762e4143254e7c4"
    }
  },
  {
    "id": "schedule",
    "attempt": 9,
    "observed": "Merged SDK race tests and vet, focused Host tests, 12 reader tests, plugin Go tests, 87 Node tests and plugin vet passed. The previous installed scenario and visual checks remain applicable.",
    "resolution": "Regenerated the merged protobuf and checked the additive SDK, required store catalog and public contract changes. The usage implementation and tested UI paths are unchanged.",
    "revision": "Core integration on 5c7be37b6617 and plugin integration on d5e0f77, using a local SDK module override. Earlier installed run revisions are retained above.",
    "digest": "6796a89e4f68465680f64d4f5ed7132bd267bd3742e0fc49110316b9e93cb8ee",
    "verdict": "pass",
    "commands": [
      "make -C pluginsdk proto test vet",
      "cd apps/backend && go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite ./internal/plugins/... ./internal/persistence/requiredstores ./internal/persistence/storeconformance -run \"UsageHistory|UsageReport|UsageOwnership|UsageCollection|RequiredStores|TestCatalog|TestUpgrade\"",
      "make sdk-check test vet (plugin with paired SDK override)"
    ],
    "evidence": [
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/plugin-gates.txt",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/verify-package-host.summary.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/pending-seal-recovery.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/scale-api-parity.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/cancellation-teardown.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/restart-readiness.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/import-progress.jsonl",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/smoke-new.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/final-smoke.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/sdk-recheck.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/combined-host.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/paired-tests.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/later-tests.log"
    ],
    "sha256": {
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "a8805076d58cb948b598317f859c6a814f3da243dfc9ab3266749717ecffed16",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/plugin-gates.txt": "baa3198e2c9768be33ffc7e32959d6b5ff50aa421bf41be9483a58acd66d3534",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/verify-package-host.summary.json": "189e60a7aef61614e52064198dd00f00e1ed451ce098c51691ef24c8d0dcf2d1",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/pending-seal-recovery.json": "aa7b68ba2d749d764e591e9962f99ab004e60e40c5734577350e07819dcebcd3",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/scale-api-parity.json": "9f23815ce9875431ff1baeef04d3caa025be5651007a1261f09313f3463dabe4",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/cancellation-teardown.json": "b4b62ce6a4df683946e966b215a1f76b845b1925c690adca8e4a5563977b3020",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/restart-readiness.json": "f819c6b0050cf7312a3c8a9dfcaeea986f1df327c43d24224346d4e2dcaa81c8",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/import-progress.jsonl": "b8b4ea7819eaaff14c2fc60167d099f8aeeb551adbea68a9be9fb25011a37ab6",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt": "711e17efa5826ad6ea8c151f383e2c5355600950ac4ea207e42f2f3f90537879",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json": "719569fda84f36dfc0a40119f7c47841be5516d9b6bfadacf20517fa697f160c",
      "~/.cache/kdev-control/runs/ownership-3ff2/smoke-new.txt": "a91ae433e08574737161fe0d1dcd89d4385ed8b123f8128d80b5353bcf02676c",
      "~/.cache/kdev-control/runs/ownership-3ff2/final-smoke.log": "e3502daf46c87dfbe3ec46a95ac165de63e9bff56416ead764cda3b964e9c8c5",
      "~/.cache/kdev-control/runs/ownership-3ff2/sdk-recheck.log": "72719f6f8041678d3d15b62235d3c1298ddb3353a46a9e790cdfd36195849ac9",
      "~/.cache/kdev-control/runs/ownership-3ff2/combined-host.log": "2d3d0b20f0e68cd7321712a3144256b11f8448f89a2053c1f2096b65b59f266f",
      "~/.cache/kdev-control/runs/ownership-3ff2/paired-tests.log": "4291faf21126ca73fb84b8540321d6b4a580f676e99adf02498124e1213186d6",
      "~/.cache/kdev-control/runs/ownership-3ff2/later-tests.log": "1f9bde2b9c45e04c48309724c147853396ae0f529623af95f9ee8c9a5f26277b"
    }
  },
  {
    "id": "repair",
    "attempt": 9,
    "observed": "Merged SDK race tests and vet, focused Host tests, 12 reader tests, plugin Go tests, 87 Node tests and plugin vet passed. The previous installed scenario and visual checks remain applicable.",
    "resolution": "Regenerated the merged protobuf and checked the additive SDK, required store catalog and public contract changes. The usage implementation and tested UI paths are unchanged.",
    "revision": "Core integration on 5c7be37b6617 and plugin integration on d5e0f77, using a local SDK module override. Earlier installed run revisions are retained above.",
    "digest": "6796a89e4f68465680f64d4f5ed7132bd267bd3742e0fc49110316b9e93cb8ee",
    "verdict": "pass",
    "commands": [
      "make -C pluginsdk proto test vet",
      "cd apps/backend && go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite ./internal/plugins/... ./internal/persistence/requiredstores ./internal/persistence/storeconformance -run \"UsageHistory|UsageReport|UsageOwnership|UsageCollection|RequiredStores|TestCatalog|TestUpgrade\"",
      "make sdk-check test vet (plugin with paired SDK override)"
    ],
    "evidence": [
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/plugin-gates.txt",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/verify-package-host.summary.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/pending-seal-recovery.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/scale-api-parity.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/cancellation-teardown.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/restart-readiness.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/import-progress.jsonl",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/smoke-new.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/final-smoke.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/partial-ui-state.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/sdk-recheck.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/combined-host.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/paired-tests.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/later-tests.log"
    ],
    "sha256": {
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "a8805076d58cb948b598317f859c6a814f3da243dfc9ab3266749717ecffed16",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/plugin-gates.txt": "baa3198e2c9768be33ffc7e32959d6b5ff50aa421bf41be9483a58acd66d3534",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/verify-package-host.summary.json": "189e60a7aef61614e52064198dd00f00e1ed451ce098c51691ef24c8d0dcf2d1",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/pending-seal-recovery.json": "aa7b68ba2d749d764e591e9962f99ab004e60e40c5734577350e07819dcebcd3",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/scale-api-parity.json": "9f23815ce9875431ff1baeef04d3caa025be5651007a1261f09313f3463dabe4",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/cancellation-teardown.json": "b4b62ce6a4df683946e966b215a1f76b845b1925c690adca8e4a5563977b3020",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/restart-readiness.json": "f819c6b0050cf7312a3c8a9dfcaeea986f1df327c43d24224346d4e2dcaa81c8",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/import-progress.jsonl": "b8b4ea7819eaaff14c2fc60167d099f8aeeb551adbea68a9be9fb25011a37ab6",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt": "711e17efa5826ad6ea8c151f383e2c5355600950ac4ea207e42f2f3f90537879",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json": "719569fda84f36dfc0a40119f7c47841be5516d9b6bfadacf20517fa697f160c",
      "~/.cache/kdev-control/runs/ownership-3ff2/smoke-new.txt": "a91ae433e08574737161fe0d1dcd89d4385ed8b123f8128d80b5353bcf02676c",
      "~/.cache/kdev-control/runs/ownership-3ff2/final-smoke.log": "e3502daf46c87dfbe3ec46a95ac165de63e9bff56416ead764cda3b964e9c8c5",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/partial-ui-state.json": "954e0cc8b388e044d094e490f24c37dce84b55948b08b88f1762e4143254e7c4",
      "~/.cache/kdev-control/runs/ownership-3ff2/sdk-recheck.log": "72719f6f8041678d3d15b62235d3c1298ddb3353a46a9e790cdfd36195849ac9",
      "~/.cache/kdev-control/runs/ownership-3ff2/combined-host.log": "2d3d0b20f0e68cd7321712a3144256b11f8448f89a2053c1f2096b65b59f266f",
      "~/.cache/kdev-control/runs/ownership-3ff2/paired-tests.log": "4291faf21126ca73fb84b8540321d6b4a580f676e99adf02498124e1213186d6",
      "~/.cache/kdev-control/runs/ownership-3ff2/later-tests.log": "1f9bde2b9c45e04c48309724c147853396ae0f529623af95f9ee8c9a5f26277b"
    }
  },
  {
    "id": "schedule",
    "attempt": 10,
    "observed": "18 repository tests passed on SQLite and PostgreSQL 18.6, including a same-currency summary with one missing amount. The plugin recovered both final states and aborted unsealed staging. The SDK race suite and vet passed. The earlier installed and browser evidence predates this focused recheck.",
    "resolution": "Reviewed collector isolation, trusted aggregate repair, partial costs and the sealed and committed cancellation responses. SDK validator helpers preserve the wire format.",
    "revision": "Core ffc2ebbf1b0c7116167d9e125f9645039f265031 with Session Cost 9d7b825b91e7251b8e8ff29e57f4b1139898b047 and a private SDK override.",
    "digest": "4b693d39afcaa9c903ed8e7cd1f9b91613b662da58ff04dc48582799006af572",
    "verdict": "pass",
    "commands": [
      "go test -trimpath -tags fts5 -count=1 -v ./internal/analytics/repository/sqlite -run \"TestUsageHistoryMetricApplicabilityForNativeAndReportedCost|TestUsageOwnership(Postgres)?(Generation|SealRevalidates|PreserveUses|AggregateRepair|ReportTotals)|TestUsage(Postgres)?ReportTotals\" with disposable PostgreSQL 18.6",
      "make -C pluginsdk test vet",
      "go test -count=1 -v ./server -run \"Test(Cancel|ImportScopeChange|ImportRetriesDurable|GenericCollectionRetries|ReviewOnlyRequestedFreshSource|PendingOwnershipSeal)\" with paired SDK in isolated review checkout"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/postgres-review-final.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-plugin.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-sdk.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/postgres-review-final.log": "d85d430d14eb2da95b0b5cb395ab8607ff1f9825db8461c31457cd72048d6a0a",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-plugin.log": "3119965550245bd732dbf1d67d2a732285ea559d53c22e2cf9979cb6c86d55a1",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-sdk.log": "9c72c59ab7b1415763eaa88b8be00d0ae01c86d63ab49137e085a4634ce54086"
    }
  },
  {
    "id": "repair",
    "attempt": 10,
    "observed": "18 repository tests passed on SQLite and PostgreSQL 18.6, including a same-currency summary with one missing amount. The plugin recovered both final states and aborted unsealed staging. The SDK race suite and vet passed. The earlier installed and browser evidence predates this focused recheck.",
    "resolution": "Reviewed collector isolation, trusted aggregate repair, partial costs and the sealed and committed cancellation responses. SDK validator helpers preserve the wire format.",
    "revision": "Core ffc2ebbf1b0c7116167d9e125f9645039f265031 with Session Cost 9d7b825b91e7251b8e8ff29e57f4b1139898b047 and a private SDK override.",
    "digest": "4b693d39afcaa9c903ed8e7cd1f9b91613b662da58ff04dc48582799006af572",
    "verdict": "pass",
    "commands": [
      "go test -trimpath -tags fts5 -count=1 -v ./internal/analytics/repository/sqlite -run \"TestUsageHistoryMetricApplicabilityForNativeAndReportedCost|TestUsageOwnership(Postgres)?(Generation|SealRevalidates|PreserveUses|AggregateRepair|ReportTotals)|TestUsage(Postgres)?ReportTotals\" with disposable PostgreSQL 18.6",
      "make -C pluginsdk test vet",
      "go test -count=1 -v ./server -run \"Test(Cancel|ImportScopeChange|ImportRetriesDurable|GenericCollectionRetries|ReviewOnlyRequestedFreshSource|PendingOwnershipSeal)\" with paired SDK in isolated review checkout"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/postgres-review-final.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-plugin.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-sdk.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/postgres-review-final.log": "d85d430d14eb2da95b0b5cb395ab8607ff1f9825db8461c31457cd72048d6a0a",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-plugin.log": "3119965550245bd732dbf1d67d2a732285ea559d53c22e2cf9979cb6c86d55a1",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-sdk.log": "9c72c59ab7b1415763eaa88b8be00d0ae01c86d63ab49137e085a4634ce54086"
    }
  }
]
```
