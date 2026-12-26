---
id: "06-plugin-source-protocol"
specification_version: 1
title: "Plugin subscription source protocol"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-001
acceptance_criteria:
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-001.1
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-001.2
system_design:
  - ../../specs/plugins/system-design/agent-subscription-sources.md
---

# Task 06: Plugin subscription source protocol

## Current disposition

Plugin sources are not shipped in PR 6188. The implementation and its
verification are preserved on the local branch
`feature/agent-subscription-plugin-sources` at `252c2d42d8`; resume this order
from that branch when plugin-source work is authorized.

## Summary

Add the `subscription_sources` manifest contribution, the describe RPC and
the two Host exact commands to the plugin protocol, and the SDK surface for
both sides. Give the fixture plugin a `deploy` source that later orders use
for host and browser tests.

## In scope

- `manifest/subscription_sources.go`: `SubscriptionSource` and
  `validateSubscriptionSources`, called from `Manifest.Validate`, with the
  binary-runtime and `api_write: agent_subscription_sources` rules.
- `plugin.proto`: `DescribeSubscriptionTarget`,
  `ReportSubscriptionOccurrenceExact`, `ListSubscriptionTargetsExact` and
  their messages. Regenerate with `make -C pluginsdk proto`.
- `pluginsdk/subscription_sources.go`: optional `SubscriptionSource` plugin
  interface served like `AutomationAdapter`, and `HostSubscriptionSources`
  returning a `SubscriptionSourceReporter` through a type assertion. Client
  and server mappings, and both new Host RPCs in `hostCallCallerExempt` in
  `host_call_classification.go`, since plugins call them with no foreground
  caller.
- `manifest/clone.go`: deep copy of sources, event lists and `ref_schema`.
- `plugins/approval.go`: `ManifestCapabilityDigest` hashes canonical
  `subscription_sources` when the list is non-empty, leaving existing
  digests unchanged.
- Fixture: `cmd/plugin-fixture/subscription_sources.go` with source `deploy`
  (ref `{env, service}`, events `succeeded` and `failed`, terminal
  `decommissioned`), a webhook key `subscription-report` that reports through
  the host, and the manifest entry in `fixture-package/manifest.yaml`.

## Out of scope

- Host-side handling of the new Host RPCs, which task 07 implements. Until
  then the host returns `Unimplemented` from the generated server stubs.
- Plugin author docs, written in task 07 once behavior exists.

## Acceptance

- Manifests with valid sources install; each invalid shape is rejected with an
  error naming the source.
- A plugin without `SubscriptionSource` answers `Unimplemented`, and a host
  without the reporter returns `false` from `HostSubscriptionSources`.
- The fixture package validates and builds with its new source.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/plugins/manifest/subscription_sources.go",
    "apps/backend/internal/plugins/manifest/subscription_sources_test.go",
    "apps/backend/internal/plugins/manifest/manifest.go",
    "apps/backend/internal/plugins/manifest/validate.go",
    "apps/backend/internal/plugins/manifest/automation.go",
    "apps/backend/internal/plugins/manifest/themes_test.go",
    "apps/backend/internal/plugins/manifest/clone.go",
    "apps/backend/internal/plugins/manifest/clone_test.go",
    "apps/backend/internal/plugins/approval.go",
    "apps/backend/internal/plugins/approval_api_test.go",
    "apps/backend/internal/plugins/subscription_sources_test.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "pluginsdk/proto/kandev/plugin/v1/plugin.pb.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin_grpc.pb.go",
    "pluginsdk/subscription_sources.go",
    "pluginsdk/subscription_sources_test.go",
    "pluginsdk/host_call_classification.go",
    "pluginsdk/automation.go",
    "pluginsdk/host_state_keys.go",
    "apps/backend/cmd/plugin-fixture/subscription_sources.go",
    "apps/backend/cmd/plugin-fixture/subscription_sources_test.go",
    "apps/backend/cmd/plugin-fixture/plugin.go",
    "apps/backend/cmd/plugin-fixture/fixture-package/manifest.yaml",
    "apps/backend/cmd/plugin-fixture/fixture_package_test.go"
  ],
  "scenarios": [
    {
      "id": "manifest-sources",
      "ac": [
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-001.1",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-001.2"
      ],
      "owner": "06-plugin-source-protocol",
      "setup": "A valid managed manifest with one source and the capability",
      "action": "Validate it, then variants: 17 sources, duplicate key, bad key, empty events, 17 events, 9 terminal events, an event also listed as terminal, a 201-character label, a ref schema with an unsupported field type, missing capability, non-binary runtime. Validate the fixture package manifest.",
      "expected": "The valid manifest and the fixture pass. Each variant fails with an error naming the source or rule. The capability digest changes when a source, event or ref schema is added or changed, and stays byte-identical for a manifest without sources. Clone returns sources whose events and ref schema do not alias the original.",
      "check": "go test ./internal/plugins/manifest -run 'TestSubscriptionSources|TestManifestClone' and go test ./internal/plugins -run TestManifestCapabilityDigest and go test ./cmd/plugin-fixture -run TestFixtureManifest",
      "surfaces": []
    },
    {
      "id": "sdk-protocol",
      "ac": ["AC-PLUGINS-SUBSCRIPTION-SOURCES-001.2"],
      "owner": "06-plugin-source-protocol",
      "setup": "In-process gRPC pair with a plugin that implements SubscriptionSource, one that does not, and a fake host with and without the reporter",
      "action": "Call DescribeSubscriptionTarget on both plugins with a nil and a valid request. Call HostSubscriptionSources on both hosts and send Report and ListTargets through the reporter.",
      "expected": "The implementing plugin round-trips every response field. The other returns Unimplemented. A nil request is InvalidArgument. HostSubscriptionSources is false for the old host. Report and ListTargets fields survive the wire, and both methods are classified as exact.",
      "check": "cd pluginsdk && go test -run TestSubscriptionSource ./...",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
make -C pluginsdk proto
(cd pluginsdk && go test -trimpath -race -count=1 -run 'TestSubscriptionSource' ./...)
make -C pluginsdk vet
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/plugins/manifest -run 'TestSubscriptionSources|TestManifestClone|TestValidate')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./cmd/plugin-fixture)
bash scripts/lint-go-changed apps/backend/internal/plugins/manifest/subscription_sources.go apps/backend/internal/plugins/manifest/validate.go apps/backend/internal/plugins/manifest/manifest.go apps/backend/cmd/plugin-fixture/subscription_sources.go
git diff --check
```

## Files likely touched

See the scenario inputs.

## Dependencies

None. It shares no files with tasks 01 to 05.

## Risks

- RPC and message names are public once released; follow the naming in the
  system design exactly.
- Regenerated `plugin.pb.go` is large. Regenerate only with the pinned tool
  versions in `pluginsdk/Makefile`.

## Parallelism

`parallel-safe` with task 01.

## Inputs

- Plugin requirement section 001. System design sections Manifest
  contribution and Protocol.
- Patterns: `manifest/automation.go`, `pluginsdk/automation.go`,
  `pluginsdk/host_state_keys.go`, `cmd/plugin-fixture/automation.go`.

## Results

The earlier implementation and its evidence remain on
`feature/agent-subscription-plugin-sources`. Those historical receipts do not
describe the current PR, which does not ship plugin sources.

TDD: Initial RED failures were observed for manifest parsing and validation,
the protocol descriptors and caller classification, clone and digest
behavior, and the fixture source/report path. SDK transport tests were added
after the SDK adapter implementation; their passing result is verification
evidence, not a claim of full test-first coverage.

Auxiliary checks passed: `make -C pluginsdk proto`, `make -C pluginsdk vet`,
the Task 06 `lint-go-changed` command, and `git diff --check`.

```json
[
  {
    "id": "manifest-sources",
    "attempt": 1,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "648a8acccdaba0d12630c22eb547b68c4a7477014bcb77eef74608262bb818fe",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/plugins/manifest -run 'TestSubscriptionSources|TestManifestClone|TestValidate'); go test -trimpath -tags fts5 -count=1 ./internal/plugins -run TestManifestCapabilityDigest; go test -trimpath -tags fts5 -count=1 ./cmd/plugin-fixture",
    "observed": "Valid and invalid manifest declarations, clone isolation, capability digest behavior, and the full fixture package tests passed.",
    "evidence": [
      "apps/backend/internal/plugins/manifest/subscription_sources_test.go",
      "apps/backend/internal/plugins/manifest/clone_test.go",
      "apps/backend/internal/plugins/approval_api_test.go",
      "apps/backend/cmd/plugin-fixture/subscription_sources_test.go",
      "apps/backend/cmd/plugin-fixture/fixture_package_test.go"
    ],
    "sha256": {
      "apps/backend/internal/plugins/manifest/subscription_sources_test.go": "dc246bf7ff7e5e69735755b4f57d6269d52f8764ddb60187a4783ddab1dd89ff",
      "apps/backend/internal/plugins/manifest/clone_test.go": "a4c3205c75690dc632d508195f97fa26a275c004784325f8a68c387d3740185d",
      "apps/backend/internal/plugins/approval_api_test.go": "77f6e64668292b562098fdaf83d8e7c04d051183d80914c4f1bfe5cde23475e1",
      "apps/backend/cmd/plugin-fixture/subscription_sources_test.go": "15d0d105be06647c29b776bc6420f1b41bbc89f3ca686548d8c6c4e68c54febc",
      "apps/backend/cmd/plugin-fixture/fixture_package_test.go": "9f1b4eff40929f600ac8bc5f13ab2000d7af768495702454ef6888eceeae6a73"
    },
    "verdict": "pass"
  },
  {
    "id": "sdk-protocol",
    "attempt": 1,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "648a8acccdaba0d12630c22eb547b68c4a7477014bcb77eef74608262bb818fe",
    "command": "(cd pluginsdk && go test -trimpath -race -count=1 -run 'TestSubscriptionSource' ./...)",
    "observed": "Generated protocol descriptors, caller-exempt classification, optional plugin behavior, nil request rejection, Host capability detection, and Report/ListTargets transport round-trips passed.",
    "evidence": [
      "pluginsdk/subscription_sources_test.go",
      "pluginsdk/proto/kandev/plugin/v1/plugin.pb.go"
    ],
    "sha256": {
      "pluginsdk/subscription_sources_test.go": "8be00666da513f4963d955abfbb9198d8be6e6e0f18e3af15bed58b8b2d84b35",
      "pluginsdk/proto/kandev/plugin/v1/plugin.pb.go": "b0f09c079e4cae4d5d6593df4a6e927254d6bcb40c2810aa2754f19b82a1982f"
    },
    "verdict": "pass"
  },
  {
    "id": "manifest-sources",
    "attempt": 2,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "40cdcea81c5c635651b7c5b99f7952b7f6a8e1a9bf872b870c68a3a4bf7481b8",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/plugins/manifest -run 'TestSubscriptionSources|TestManifestClone|TestValidate' && go test -trimpath -tags fts5 -count=1 ./internal/plugins -run TestManifestCapabilityDigest && go test -trimpath -tags fts5 -count=1 ./cmd/plugin-fixture)",
    "observed": "Manifest validation, clone isolation, capability digest behavior and the fixture package passed on the current candidate.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Reran after the plugin work-order and linked design evidence inputs changed."
  },
  {
    "id": "sdk-protocol",
    "attempt": 2,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "40cdcea81c5c635651b7c5b99f7952b7f6a8e1a9bf872b870c68a3a4bf7481b8",
    "command": "make -C pluginsdk proto; (cd pluginsdk && go test -trimpath -race -count=1 -run TestSubscriptionSource ./... && go vet ./...)",
    "observed": "Pinned protobuf generation reproduced the protocol; SDK transport and caller classification tests and go vet passed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.codegen.kzDJgq4u.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.codegen.kzDJgq4u.log": "ade358ff2c0a91c8836480b8737432560fc6e75d190fcf1d978df55c76f5aed3",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Reran the SDK protocol tests and regeneration after formatting the evidence-bearing work order."
  },
  {
    "id": "manifest-sources",
    "attempt": 3,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "3f9898dafdd50455754a08aaf4d4a08682ae9b9a84f12584b4de540914caf0f3",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/plugins/manifest -run 'TestSubscriptionSources|TestManifestClone|TestValidate' && go test -trimpath -tags fts5 -count=1 ./internal/plugins -run TestManifestCapabilityDigest && go test -trimpath -tags fts5 -count=1 ./cmd/plugin-fixture)",
    "observed": "Manifest validation, clone isolation, capability digest behavior and the fixture package passed on the current candidate.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Bound the completed manifest and fixture checks to the current plan digest."
  },
  {
    "id": "sdk-protocol",
    "attempt": 3,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "3f9898dafdd50455754a08aaf4d4a08682ae9b9a84f12584b4de540914caf0f3",
    "command": "make -C pluginsdk proto; (cd pluginsdk && go test -trimpath -race -count=1 -run TestSubscriptionSource ./... && go vet ./...)",
    "observed": "Pinned protobuf generation reproduced the protocol; SDK transport and caller classification tests and go vet passed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.codegen.kzDJgq4u.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.codegen.kzDJgq4u.log": "ade358ff2c0a91c8836480b8737432560fc6e75d190fcf1d978df55c76f5aed3",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Bound the completed SDK checks to the current plan digest."
  },
  {
    "id": "manifest-sources",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "4bf94cbde03e37a930d45bc3e228b2ad77576831f1de1f390cfdea77ae6bd6f3",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/plugins/manifest -run 'TestSubscriptionSources|TestManifestClone|TestValidate' && go test -trimpath -tags fts5 -count=1 ./internal/plugins -run TestManifestCapabilityDigest && go test -trimpath -tags fts5 -count=1 ./cmd/plugin-fixture)",
    "observed": "Manifest validation, clone isolation, capability digest behavior and the fixture package passed on the current candidate.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Bound the completed manifest and fixture checks to the canonical current plan digest."
  },
  {
    "id": "sdk-protocol",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3 + working tree",
    "digest": "4bf94cbde03e37a930d45bc3e228b2ad77576831f1de1f390cfdea77ae6bd6f3",
    "command": "make -C pluginsdk proto; (cd pluginsdk && go test -trimpath -race -count=1 -run TestSubscriptionSource ./... && go vet ./...)",
    "observed": "Pinned protobuf generation reproduced the protocol; SDK transport and caller classification tests and go vet passed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.codegen.kzDJgq4u.log",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.codegen.kzDJgq4u.log": "ade358ff2c0a91c8836480b8737432560fc6e75d190fcf1d978df55c76f5aed3",
      "/Users/cfl12/.cache/kdev-control/runs/agent-subscriptions-final/kandev-run.backend-test.PYUmZv0K.log": "dd8a392dbbd56fdb97675ba1343db655528d6182856de6dbe9dee408a448080e"
    },
    "verdict": "pass",
    "resolution": "Bound the completed SDK checks to the canonical current plan digest."
  }
]
```
