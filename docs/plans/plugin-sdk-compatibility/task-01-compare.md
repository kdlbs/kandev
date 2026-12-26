---
id: "01-compare"
specification_version: 1
title: "Compare a candidate and prove consumption"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-SDK-COMPATIBILITY-001
acceptance_criteria:
  - AC-PLUGINS-SDK-COMPATIBILITY-001.1
  - AC-PLUGINS-SDK-COMPATIBILITY-001.2
  - AC-PLUGINS-SDK-COMPATIBILITY-001.3
system_design:
  - ../../specs/plugins/system-design/sdk-compatibility.md
---

# Task 01 – Compare a candidate and prove consumption

## Summary

Expose a deterministic SDK comparison. Demonstrate the upgrade in an
independent consumer and explain how maintainers handle a break.

## In scope

- Implement the design's CLI and disposable regression fixtures with TDD.
- Use the docs-maintainer workflow for the author guide and run existing
  packed and combined consumer proofs.

## Out of scope

Release stamping, private imports, schema copies, provider extraction,
runtime changes and pipeline work.

## Acceptance

1. The CLI reports named differences and fails safely on missing evidence.
2. The release policy and documented deprecation path expose hidden breaks.
3. Both packaged consumer paths pass outside the checkout.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "scripts/pluginsdk/check-contract.mjs",
    "scripts/pluginsdk/check-contract.test.mjs",
    "scripts/pluginsdk/check-proto-generation.mjs",
    "scripts/pluginsdk/sync-record.mjs",
    "scripts/release/plugin-sdk.mjs",
    "scripts/release/plugin-sdk-contract-inputs.json",
    "scripts/pluginsdk/pack-config.json",
    "scripts/pluginsdk/pack-candidate.mjs",
    "scripts/pluginsdk/pack-candidate.test.mjs",
    "scripts/pluginsdk/consumer-smoke.mjs",
    "scripts/pluginsdk/go-consumer.mjs",
    "scripts/pluginsdk/npm-consumer.mjs",
    "apps/packages/plugin-sdk/test/packed-consumer.node.mjs",
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/packages/plugin-sdk/package.json",
    "apps/packages/plugin-sdk/sdk-release.json",
    "apps/pnpm-lock.yaml",
    "pluginsdk/Makefile",
    "pluginsdk/sdk-release.json",
    "pluginsdk/go.mod",
    "pluginsdk/go.sum",
    "pluginsdk/plugin.go",
    "pluginsdk/serve.go",
    "pluginsdk/cmd/kandev-sdk-check/main.go",
    "pluginsdk/proto/buf.yaml",
    "pluginsdk/proto/buf.gen.yaml",
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "pluginsdk/proto/kandev/plugin/v1/plugin.pb.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin_grpc.pb.go",
    "docs/public/plugins-authoring.md"
  ],
  "scenarios": [
    {
      "id": "classify",
      "owner": "01-compare",
      "ac": ["AC-PLUGINS-SDK-COMPATIBILITY-001.1"],
      "risk": "high",
      "cadence": "early",
      "setup": "Use isolated declaration and protocol pairs with matching generated files.",
      "action": "Compare identical, additive and mixed breaking edits twice, then corrupt evidence.",
      "expected": "Stable JSON identifies members and fields. Breaks and missing proof fail.",
      "check": "Node classifies surfaces test and CLI output comparison",
      "surfaces": []
    },
    {
      "id": "upgrade",
      "owner": "01-compare",
      "ac": ["AC-PLUGINS-SDK-COMPATIBILITY-001.2"],
      "setup": "Use released metadata and a proposed minor with additive declaration.",
      "action": "Remove an optional registration then restore it. Walk the author guide.",
      "expected": "The break fails despite the bump. Restoring it clears that diagnostic. Guidance covers removal and recovery.",
      "check": "Node rejects understated changes test and documented example review",
      "surfaces": []
    },
    {
      "id": "outside",
      "owner": "01-compare",
      "ac": ["AC-PLUGINS-SDK-COMPATIBILITY-001.3"],
      "setup": "Use pinned pack tools, fresh external projects and reachable dependency registries.",
      "action": "Install candidate packages, compile guarded UI usage and run Go consumer with valid and low host floors.",
      "expected": "Strict compilation passes both modes. Go succeeds without replacements. Only the low floor fails.",
      "check": "Packed consumer test and local combined smoke output",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the root with Node 24.19.0, npm 11.21.0, Go and the pinned tag.
Install workspace dependencies on a fresh checkout. Run classification first.

```bash
set -eu
(cd apps && pnpm install --frozen-lockfile)
node --test scripts/pluginsdk/check-contract.test.mjs
tmp=$(mktemp -d)
for run in 1 2; do
  node scripts/pluginsdk/check-contract.mjs --base pluginsdk/v0.10.0 --commit a7cdfb9b4da941f5ae7008bbde3943a733da85f0 > "$tmp/$run.json"
done
cmp "$tmp/1.json" "$tmp/2.json"
cat "$tmp/1.json"
node scripts/validate-public-docs.mjs
node --test scripts/pluginsdk/pack-candidate.test.mjs
node scripts/pluginsdk/consumer-smoke.mjs --mode local
git diff --check
```

For classify, preserve JSON and test output for unchanged, fresh field,
optional control, required prop, renumbering, stale generation, wrong commit
and unavailable tool. Highest risk is an addition masking a removed optional
method. Mix both in one fixture and assert nonzero with both names.
Expect real additions including Session.agent_registry_id and ActionMenu.
Inspect all unclassified paths and retain the review disposition.

For upgrade, retain diagnostics for same-version edits, an understated break
and a correctly declared break that still requires review. Verify the guide
against a concrete old/new usage example, dependency ownership, exact pins,
host/API eligibility, deprecation window, removal authority and rollback.

For outside, retain archive integrity, both compiler modes, fixture names,
Go module selection and checker result. Capture missing-tool failures before
restoring pins and rerunning. Keep logs under the private run directory.
No browser surfaces change.

## Files likely touched

- `scripts/pluginsdk/check-contract.mjs`
- `scripts/pluginsdk/check-contract.test.mjs`
- `docs/public/plugins-authoring.md`

## Dependencies

None within the package. Confirm authorization and provisional inputs first.

## Risks

An unavailable compiler or registry can mimic a compatibility failure.
Distinguish diagnostic causes and preserve failed attempts.

## Parallelism

sequential

## Inputs

Use the linked design, the SDK release policy and existing packed tests.

## Results

Pending.
