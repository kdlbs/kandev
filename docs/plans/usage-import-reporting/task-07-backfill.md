---
id: 07-backfill
specification_version: 1
title: Backfill days while live collection continues
status: done
wave: 3
depends_on:
  - 02-repeat
  - 06-collect
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-USAGE-IMPORT-002
  - REQ-COSTS-USAGE-IMPORT-004
  - REQ-COSTS-USAGE-IMPORT-006
acceptance_criteria:
  - AC-COSTS-USAGE-IMPORT-002.1
  - AC-COSTS-USAGE-IMPORT-002.3
  - AC-COSTS-USAGE-IMPORT-002.4
  - AC-COSTS-USAGE-IMPORT-002.7
  - AC-COSTS-USAGE-IMPORT-004.1
  - AC-COSTS-USAGE-IMPORT-004.4
  - AC-COSTS-USAGE-IMPORT-006.4
system_design:
  - ../../specs/costs/system-design/usage-history-import.md
---

# Task 07. Backfill days while live collection continues

## Summary

Publish lifetime results first and apply dated rows from the same authorized snapshot.

## In scope

Replace per-day CLI launches and sleeps. Set a measured finite import budget through the coordinator and subprocess. Track accepted ranges and gaps separately from the transient cursor, preserving released v3 checkpoints and queue order.

## Out of scope

Changing core attribution, production imports, automatic historical rebuilds and release publication.

## Acceptance

- One source pass, lifetime visible first, late revision wins and no double count.
- Interactive deadline unchanged, cancellation responsive, failed step resumable and replay idempotent.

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
      "id": "overlap",
      "ac": [
        "AC-COSTS-USAGE-IMPORT-002.1",
        "AC-COSTS-USAGE-IMPORT-002.3",
        "AC-COSTS-USAGE-IMPORT-002.4",
        "AC-COSTS-USAGE-IMPORT-002.7",
        "AC-COSTS-USAGE-IMPORT-004.1",
        "AC-COSTS-USAGE-IMPORT-004.4",
        "AC-COSTS-USAGE-IMPORT-006.4"
      ],
      "owner": "07-backfill",
      "setup": "Live totals already saved and several dates shared by sessions",
      "action": "Import while a newer live revision arrives, then repeat",
      "expected": "One source pass, lifetime visible first, late revision wins and no double count",
      "check": "Compare independent Host totals, revisions, coverage, progress and reader calls",
      "surfaces": []
    },
    {
      "id": "recovery",
      "ac": [
        "AC-COSTS-USAGE-IMPORT-002.1",
        "AC-COSTS-USAGE-IMPORT-002.3",
        "AC-COSTS-USAGE-IMPORT-002.4",
        "AC-COSTS-USAGE-IMPORT-002.7",
        "AC-COSTS-USAGE-IMPORT-004.1",
        "AC-COSTS-USAGE-IMPORT-004.4",
        "AC-COSTS-USAGE-IMPORT-006.4"
      ],
      "owner": "07-backfill",
      "setup": "Released checkpoint and cold source exceeding 120 simulated seconds",
      "action": "Poll, cancel, restart and interrupt at an acknowledgement boundary. Inject three consecutive failures then resume",
      "expected": "Interactive deadline unchanged, cancellation responsive, failed step resumable and replay idempotent",
      "check": "Fake clock and subprocess lifecycle assertions plus checkpoint readback",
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

- `server/import.go`
- `server/report.go`
- `server/import_engine_test.go`
- `server/import_lifecycle_test.go`
- `server/usage_history.go`

## Dependencies

02-repeat, 06-collect

## Risks

Temporary aggregates disappear on shutdown. Revalidate the snapshot before resuming persisted work.

## Parallelism

sequential

## Inputs

Use the linked design, the Host contract in Scenarios and the separate plugin paths above. Record exact external files and test results in Results.

## Results

```json
[
  {
    "id": "overlap",
    "attempt": 1,
    "observed": "Import reads lifetime and daily rows in one scoped pass, persists lifetime before daily rows, and refreshes only the exact target after a late Host conflict. Repeating the import leaves Host revisions unchanged; coverage and gaps remain separate from the transient cursor.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; scoped plugin diff sha256 c82b18088529fd236518f95abf38ad7a243694d45775180a170e6bd3e308ce8a; Tokscale 4.23.0 source 5569a0397b52c6c445e346814747a772fc3c0a11; core 004d2389ba9e29b4b8e6b513d14779b7526fb8a7",
    "digest": "a2d1a67a368e222b41c1f80fc68088431113bd28ca7bf3616f9e1ac2b3f4efdf",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/overlap-check.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/task07-go-test.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/task07-make-checks.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/overlap-check.txt": "464a6728ff813717c599dd8ee41eb80108678c04773e27573af337db217d3913",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/task07-go-test.txt": "7904ca74f64ffa1ab41ef6bdb3ff848d4fb0573e0987ef651dbb755f0911b71f",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/task07-make-checks.txt": "e8b3523ba2b55b8e8377bc9f04b7efe9c43e5476abccebc5e45bf2d5782ed5ef"
    }
  },
  {
    "id": "recovery",
    "attempt": 1,
    "observed": "Priority scheduling admits interactive work between bounded import batches and applies independent interactive/import deadlines. Cancellation, restart recovery, repeated read failures, resumable cursor state, and idempotent acknowledgement replay passed.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; scoped plugin diff sha256 c82b18088529fd236518f95abf38ad7a243694d45775180a170e6bd3e308ce8a; Tokscale 4.23.0 source 5569a0397b52c6c445e346814747a772fc3c0a11; core 004d2389ba9e29b4b8e6b513d14779b7526fb8a7",
    "digest": "a2d1a67a368e222b41c1f80fc68088431113bd28ca7bf3616f9e1ac2b3f4efdf",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/recovery-check.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/priority-green.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/task07-go-test.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/task07-make-checks.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/recovery-check.txt": "26b48eb151538f133f0e3d063e4dc412b80e9b8d93e717a1bfdcd1953a7dd371",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/priority-green.txt": "88ad6a16b4db5fce688686db0154c4d10ac30705b5173d84940d7ba80d00a658",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/task07-go-test.txt": "7904ca74f64ffa1ab41ef6bdb3ff848d4fb0573e0987ef651dbb755f0911b71f",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/07-backfill/task07-make-checks.txt": "e8b3523ba2b55b8e8377bc9f04b7efe9c43e5476abccebc5e45bf2d5782ed5ef"
    }
  },
  {
    "id": "overlap",
    "attempt": 2,
    "observed": "Rechecked lifetime/daily overlap, late Host revisions, and ownership-generation replacement against the paired SDK. The full Go server suite, 11 pinned Rust tests, 85 Node tests, and `go vet` passed.",
    "resolution": "Refreshed scenario inputs with the paired Host SDK and plugin reader hashes, then reran the shared full plugin/reader verification matrix. The updated SDK integration tests pass; installed scale import remains covered separately by Task 04.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin contract file digest e268a79825b472f5c32162e4e070f640b88eb8829431a2da146009d49ae4226a; core base a238eeaed126cea5fa21d28a21683375e23d9893; core SDK/Host file digest 3b09af87b682b04631abca7347a3e1650e7b4095184e17ebb78dbceb603a7058",
    "digest": "a2f87e41fb6ea6c8ca14e801f74827372472e1549f8004d7135056dbc66d83db",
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
    "id": "recovery",
    "attempt": 2,
    "observed": "Rechecked backfill restart, cancellation, idempotency, and receipt recovery after SDK wiring. The full Go server suite, 11 pinned Rust tests, 85 Node tests, and `go vet` passed.",
    "resolution": "Refreshed scenario inputs with the paired Host SDK and plugin reader hashes, then reran the shared full plugin/reader verification matrix. The updated SDK integration tests pass; installed scale import remains covered separately by Task 04.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin contract file digest e268a79825b472f5c32162e4e070f640b88eb8829431a2da146009d49ae4226a; core base a238eeaed126cea5fa21d28a21683375e23d9893; core SDK/Host file digest 3b09af87b682b04631abca7347a3e1650e7b4095184e17ebb78dbceb603a7058",
    "digest": "a2f87e41fb6ea6c8ca14e801f74827372472e1549f8004d7135056dbc66d83db",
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
    "id": "overlap",
    "attempt": 3,
    "observed": "Rechecked lifetime/daily overlap, late Host revisions, ownership winner selection, and full-totals claim staging against the paired SDK. The Go server suite, 12 pinned Rust tests, 85 Node tests, and `go vet` passed; package checksum verification passed.",
    "resolution": "Refreshed the paired plugin and Host file hashes, then reran the shared full plugin/reader verification matrix. The public SDK and manifest pins remain unchanged; installed scale behavior is verified separately by Task 04.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin contract file digest e04b35cddbd613e669f29989034706e26adb8a8ad9ebda15300df86e800a88d4; core base a238eeaed126cea5fa21d28a21683375e23d9893; core SDK/Host file digest 26c8805c10dac2f0545517048b208ab029ddf467bfb854df918890937938e079; package d9e196b8bd5b9c4be9f645bd8ef5a28747c269d5bd85d0f6248c120bfff56932; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c",
    "digest": "a137714aaae9ec6d3489b3b1bc215180347cc0aaa3b5bad4cf7ca91954cc9553",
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
    "id": "recovery",
    "attempt": 3,
    "observed": "Rechecked backfill restart, cancellation, idempotency, and committed receipt recovery after SDK wiring. The Go server suite, 12 pinned Rust tests, 85 Node tests, and `go vet` passed; package checksum verification passed.",
    "resolution": "Refreshed the paired plugin and Host file hashes, then reran the shared full plugin/reader verification matrix. The public SDK and manifest pins remain unchanged; installed scale behavior is verified separately by Task 04.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin contract file digest e04b35cddbd613e669f29989034706e26adb8a8ad9ebda15300df86e800a88d4; core base a238eeaed126cea5fa21d28a21683375e23d9893; core SDK/Host file digest 26c8805c10dac2f0545517048b208ab029ddf467bfb854df918890937938e079; package d9e196b8bd5b9c4be9f645bd8ef5a28747c269d5bd85d0f6248c120bfff56932; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c",
    "digest": "a137714aaae9ec6d3489b3b1bc215180347cc0aaa3b5bad4cf7ca91954cc9553",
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
    "id": "overlap",
    "attempt": 4,
    "observed": "Rechecked lifetime/daily overlap, late Host revisions, ownership winner selection, and full-totals claim staging against the paired SDK. Full Go, reader, Node, package and vet checks passed.",
    "resolution": "Refreshed paired plugin, reader, Host SDK and snapshot-validation inputs, then reran the full plugin/reader verification matrix. The private SDK override is validation-only; release pins remain unchanged and installed scale behavior is tracked separately.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin file digest 45fc49026907d65a6229730313f6e6fafacfc9b70b726653d1d77326b1f92f54; core base a238eeaed126cea5fa21d28a21683375e23d9893; core SDK/Host file digest ce84912239c402dda753b3d288a0971c2376bc6b4eede0b1398cc4115befa6ed; package 51b998403717dc098daab86eef2b2634de06595806501dca30c67c551bc1d0a5; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c",
    "digest": "9e57b4fa8134f5eae127d40269fd7357a1ffe38304178ded4587e74894b11209",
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
    "id": "recovery",
    "attempt": 4,
    "observed": "Rechecked restart and committed-receipt recovery after SDK wiring. A lost Seal response succeeds only with an exact committed receipt; a sealed receipt remains pending, and unchanged payloads stay unopened. Full Go, reader, Node, package and vet checks passed.",
    "resolution": "Refreshed paired plugin, reader, Host SDK and snapshot-validation inputs, then reran the full plugin/reader verification matrix. The private SDK override is validation-only; release pins remain unchanged and installed scale behavior is tracked separately.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin file digest 45fc49026907d65a6229730313f6e6fafacfc9b70b726653d1d77326b1f92f54; core base a238eeaed126cea5fa21d28a21683375e23d9893; core SDK/Host file digest ce84912239c402dda753b3d288a0971c2376bc6b4eede0b1398cc4115befa6ed; package 51b998403717dc098daab86eef2b2634de06595806501dca30c67c551bc1d0a5; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c",
    "digest": "9e57b4fa8134f5eae127d40269fd7357a1ffe38304178ded4587e74894b11209",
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
    "id": "overlap",
    "attempt": 5,
    "observed": "Rechecked live/history overlap with the paired SDK and reader. Owner selection and full-total claim staging remain stable, prior coverage is retained, and aggregate token totals match the installed control without double counting.",
    "resolution": "Refreshed the paired contract and implementation hashes and reran the shared full plugin/reader verification matrix. The public SDK and manifest pins remain unchanged; the matched installed control also confirms committed publication and visible unavailable-cost state.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; core files cda6b2f36db9d6fdeedc1656ddef8954b5578545d75df1b95d957fff208c109f; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin files 0176941d8afb51d783c90f274caa6b34f9019ebb9cec51e94cdd4db9597cf207; package 975cc269221f9a1ac31450d02be82766087b507edab6a77c0dada9fd0f2e8088; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 6b33811d4a6913b6bf1025c5da0446205bf12b253fcb4c393e4b60ef2d0d1eb9",
    "digest": "93a25f0d017d167c8925ff55095e5ce3f335f30ffcaeca168340f5850da746e5",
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
    "id": "recovery",
    "attempt": 5,
    "observed": "Rechecked restart, cancellation, lost acknowledgement, and explicit legacy reconstruction. Only an exact committed receipt is acknowledged; Import history rebuilds prior proven ranges only, while missing proof remains incomplete and keeps the prior report.",
    "resolution": "Refreshed the paired contract and implementation hashes and reran the shared full plugin/reader verification matrix. The public SDK and manifest pins remain unchanged; the matched installed control also confirms committed publication and visible unavailable-cost state.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; core files cda6b2f36db9d6fdeedc1656ddef8954b5578545d75df1b95d957fff208c109f; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin files 0176941d8afb51d783c90f274caa6b34f9019ebb9cec51e94cdd4db9597cf207; package 975cc269221f9a1ac31450d02be82766087b507edab6a77c0dada9fd0f2e8088; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 6b33811d4a6913b6bf1025c5da0446205bf12b253fcb4c393e4b60ef2d0d1eb9",
    "digest": "93a25f0d017d167c8925ff55095e5ce3f335f30ffcaeca168340f5850da746e5",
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
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-final.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "31eaec371655378ca84eb517b040752f78853389933c131365feefbc7f5963ec",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "dca868a5d7114718adcbb5e2143a005b14ef0bfe79f05f487f173fd0ac22b3d0",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/package-host.txt": "ae7e74d88925a7444b224705ff663f6364e07342b9728442a2956d3affb62c21",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "c6c9dcc957a896dff866127ac45123905f66035c4e7e16b2025025af8495ab27",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt": "05d689366042c1a603f016d4b5de713cae8cc2d8ace20403d34bfc7f87336d78",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-final.json": "76898dcbf0743f16ea12745af752bb7c090c6d3ce7c60333a96154831d4631de"
    }
  },
  {
    "id": "overlap",
    "attempt": 6,
    "observed": "Rechecked live/history overlap, full-total ownership claims, deduplication, and exact committed-receipt acknowledgement against the paired SDK. The installed control published 1,725 claims with exact token parity and no double credit.",
    "resolution": "Refreshed the paired contract, SDK retention, plugin reader, and Host input hashes, then reran the shared full verification matrix. The private SDK override is validation-only; public SDK and manifest pins remain unchanged.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; core files dcf53ce20e5b49da6ab620584de3e6833aebbc7a837b775fa291fd3a7bbd858e; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin files 8a601afca58235c3f7fb11c045afe52247ab01f0e0071e56834d1b2fdd9fd8c8; package c874a42b923b4cdd526e84a60694c8e56d08dcdea6bc53c727184468b81dc6cd; plugin binary 36f938ba9470c80e5d538cee03a6e54d4f02111b94572cfb682dc97cafe62701; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 2342271d7037172cca23aba46a032232f0f2ab9bd0613cc373a85f38e745463a",
    "digest": "7ac88a0a57b092ee95785b7e1dedc4df8c6fa689f846f4469f1aec4bc176aee0",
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
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "9a9b1ca75a404d36ae405d68f767f9651f48fe200c1895dc3dbe85b782c9ee15",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "858bd8f90f5a84f0a396234bc019c693f7b1b8acd86d32608a60d049c0bb5e51",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "dd7c066322772c0e8816c317d4ddd76f156e6460ed88edd9bb1c02fc93d040ae",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-reconciliation.json": "60daac52a9f394f94e53255f65107e013128f568378fc304a4c72c0379494656",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt": "05d689366042c1a603f016d4b5de713cae8cc2d8ace20403d34bfc7f87336d78"
    }
  },
  {
    "id": "recovery",
    "attempt": 6,
    "observed": "Rechecked restart, cancellation, lost acknowledgement, and explicit legacy reconstruction after snapshot-retention wiring. Missing legacy proof stays incomplete; publication requires a matching committed receipt and retained import snapshot.",
    "resolution": "Refreshed the paired contract, SDK retention, plugin reader, and Host input hashes, then reran the shared full verification matrix. The private SDK override is validation-only; public SDK and manifest pins remain unchanged.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; core files dcf53ce20e5b49da6ab620584de3e6833aebbc7a837b775fa291fd3a7bbd858e; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin files 8a601afca58235c3f7fb11c045afe52247ab01f0e0071e56834d1b2fdd9fd8c8; package c874a42b923b4cdd526e84a60694c8e56d08dcdea6bc53c727184468b81dc6cd; plugin binary 36f938ba9470c80e5d538cee03a6e54d4f02111b94572cfb682dc97cafe62701; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 2342271d7037172cca23aba46a032232f0f2ab9bd0613cc373a85f38e745463a",
    "digest": "7ac88a0a57b092ee95785b7e1dedc4df8c6fa689f846f4469f1aec4bc176aee0",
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
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/snapshot-validation-green.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "9a9b1ca75a404d36ae405d68f767f9651f48fe200c1895dc3dbe85b782c9ee15",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "858bd8f90f5a84f0a396234bc019c693f7b1b8acd86d32608a60d049c0bb5e51",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "dd7c066322772c0e8816c317d4ddd76f156e6460ed88edd9bb1c02fc93d040ae",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-reconciliation.json": "60daac52a9f394f94e53255f65107e013128f568378fc304a4c72c0379494656",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt": "05d689366042c1a603f016d4b5de713cae8cc2d8ace20403d34bfc7f87336d78",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/snapshot-validation-green.txt": "34e8358d1b12a9cdc71100d7071ed582f2b0bb0ecb0a0830b433c24114d337fc"
    }
  },
  {
    "id": "overlap",
    "attempt": 7,
    "observed": "The resumed 325-target import now reports 324 found, 323 imported, and one unverified after restart. Token, per-session, and replay-sibling totals matched the oracle; the full server regression and plugin gates passed.",
    "resolution": "Import outcome counts are applied after the ownership results validate, so rebuilt indexes count their final outcomes without clearing earlier missing/ineligible totals. The Attempt42 priced assertion remains separately recorded as a missing fixture input.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; package 9be5f8567d3f01b01ae68866369c467ffff46499f789961eeb02d74c7d19c58d; plugin binary 07331b8d6fd24a7597dfe72039064b6846789fa40d4c75ccf5013ba13395eb30; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39",
    "digest": "18d7b679bc486b2fa1f437cc3ba8124df54d6660f14461aecda73e0898d21e5e",
    "verdict": "pass",
    "commands": [
      "GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' go test ./server -run '^TestHistoricalUsageHistoryResumeRebuildsTheRetainedIndex$' -count=1",
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' make sdk-check test vet",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev"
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
    "id": "recovery",
    "attempt": 7,
    "observed": "Restart and retry behavior passed the resumed-index counter regression and current server suite; the exact paired archive passed Host verification. Desktop and phone review passed on the current pair.",
    "resolution": "Publication still requires the matching committed receipt and retained snapshot. The same-config CLI/reader pricing preflight and Host partial-subtotal regression cover known, unknown, and partial-cost behavior without changing release pins.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; package 9be5f8567d3f01b01ae68866369c467ffff46499f789961eeb02d74c7d19c58d; plugin binary 07331b8d6fd24a7597dfe72039064b6846789fa40d4c75ccf5013ba13395eb30; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39",
    "digest": "18d7b679bc486b2fa1f437cc3ba8124df54d6660f14461aecda73e0898d21e5e",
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
    "id": "overlap",
    "attempt": 8,
    "observed": "Attempt50 restart/resume completed with 324 found, 323 imported, and one unverified. Token totals and per-session/replay checks matched; the same durable pending seal completed after restart with one claim-reader pass and no additional claims read after seal. Repeat import and API parity checkpoints passed.",
    "resolution": "The resumed index counts each final outcome once, and pending-seal replay reuses the same generation/receipt without claiming new coverage. The scale run stopped only at the later unavailable offline CLI gate.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; Host 76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; contract JSON digest 7f280383554684f7f4eea45654e402859133d09cb817c96419f369722310ad7b; package a8cd26a14b77fc45d584acfd01aa89fe43e481bad3e8777803e4cd175c891dda; plugin 8d0c8b47d7ca74c7a7a9ea0ccdab5f4661b452068abd5d898d127c8bfb0112f8; reader 0d3dbf5910ab1f6752de79b7dd7bd2b9662f952e84033b1d20bcbc2b71ebed21",
    "digest": "df767e58959233afa58dcabd5d9e77f06bae9372bce3d12cc29d891b7460713e",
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
    "id": "recovery",
    "attempt": 8,
    "observed": "Focused regressions and Attempt50 cover restart recovery, exact receipt matching, real scope-change invalidation, and cancellation before and after Host Seal. The installed recovery observed one reader-claim pass, zero post-seal reader events, and completed publication; cancellation cleanup left no staging generation or receipt.",
    "resolution": "Recovery retries only the exact pending generation. Pre-Seal Cancel aborts within a bounded call; a sealed conflict is recovered only with a matching receipt.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; Host 76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; contract JSON digest 7f280383554684f7f4eea45654e402859133d09cb817c96419f369722310ad7b; package a8cd26a14b77fc45d584acfd01aa89fe43e481bad3e8777803e4cd175c891dda; plugin 8d0c8b47d7ca74c7a7a9ea0ccdab5f4661b452068abd5d898d127c8bfb0112f8; reader 0d3dbf5910ab1f6752de79b7dd7bd2b9662f952e84033b1d20bcbc2b71ebed21",
    "digest": "df767e58959233afa58dcabd5d9e77f06bae9372bce3d12cc29d891b7460713e",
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
    "id": "overlap",
    "attempt": 9,
    "observed": "Merged SDK race tests and vet, focused Host tests, 12 reader tests, plugin Go tests, 87 Node tests and plugin vet passed. The previous installed scenario and visual checks remain applicable.",
    "resolution": "Regenerated the merged protobuf and checked the additive SDK, required store catalog and public contract changes. The usage implementation and tested UI paths are unchanged.",
    "revision": "Core integration on 5c7be37b6617 and plugin integration on d5e0f77, using a local SDK module override. Earlier installed run revisions are retained above.",
    "digest": "ffd464e809418ee8936fcbc76ba3e93137b7abd760124279cfcdc1aa8f51e6b3",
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
    "id": "recovery",
    "attempt": 9,
    "observed": "Merged SDK race tests and vet, focused Host tests, 12 reader tests, plugin Go tests, 87 Node tests and plugin vet passed. The previous installed scenario and visual checks remain applicable.",
    "resolution": "Regenerated the merged protobuf and checked the additive SDK, required store catalog and public contract changes. The usage implementation and tested UI paths are unchanged.",
    "revision": "Core integration on 5c7be37b6617 and plugin integration on d5e0f77, using a local SDK module override. Earlier installed run revisions are retained above.",
    "digest": "ffd464e809418ee8936fcbc76ba3e93137b7abd760124279cfcdc1aa8f51e6b3",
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
    "id": "overlap",
    "attempt": 10,
    "observed": "18 repository tests passed on SQLite and PostgreSQL 18.6, including a same-currency summary with one missing amount. The plugin recovered both final states and aborted unsealed staging. The SDK race suite and vet passed. The earlier installed and browser evidence predates this focused recheck.",
    "resolution": "Reviewed collector isolation, trusted aggregate repair, partial costs and the sealed and committed cancellation responses. SDK validator helpers preserve the wire format.",
    "revision": "Core ffc2ebbf1b0c7116167d9e125f9645039f265031 with Session Cost 9d7b825b91e7251b8e8ff29e57f4b1139898b047 and a private SDK override.",
    "digest": "a32cfa28b9db68502926fd511e13bba8f085ff41d0749ebb84dd0fc3e2bd467f",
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
    "id": "recovery",
    "attempt": 10,
    "observed": "18 repository tests passed on SQLite and PostgreSQL 18.6, including a same-currency summary with one missing amount. The plugin recovered both final states and aborted unsealed staging. The SDK race suite and vet passed. The earlier installed and browser evidence predates this focused recheck.",
    "resolution": "Reviewed collector isolation, trusted aggregate repair, partial costs and the sealed and committed cancellation responses. SDK validator helpers preserve the wire format.",
    "revision": "Core ffc2ebbf1b0c7116167d9e125f9645039f265031 with Session Cost 9d7b825b91e7251b8e8ff29e57f4b1139898b047 and a private SDK override.",
    "digest": "a32cfa28b9db68502926fd511e13bba8f085ff41d0749ebb84dd0fc3e2bd467f",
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
