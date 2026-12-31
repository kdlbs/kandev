---
id: "01-compare"
specification_version: 1
title: "Compare a candidate and prove consumption"
status: done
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
    "scripts/pluginsdk/contract-inputs.mjs",
    "scripts/pluginsdk/contract-proto.mjs",
    "scripts/pluginsdk/contract-types.mjs",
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
    "apps/web/lib/plugins/host-api.ts",
    "apps/web/lib/plugins/types.ts",
    "pluginsdk/agent_profile_model.go",
    "pluginsdk/host_call_classification.go",
    "pluginsdk/data_types.go",
    "pluginsdk/usage_history.go",
    "pluginsdk/usage_ownership_identity.go",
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

Run from the root with Node 24.19.0, npm 11.21.0, jq and Go. Before running,
refresh the [plan's baseline](plan.md#decisions) from the verified release
record and signed source for the intended upgrade. Export `SDK_BASE_TAG`
(`pluginsdk/v0.12.0`) and `SDK_BASE_COMMIT` (full peeled commit) from
that evidence. Record both and the evidence reference in Results. Stop if
the release cannot be verified. Reassess expected deltas if the pair changes.
Install workspace dependencies on a fresh checkout. Provision the Go version
from `pluginsdk/go.mod` and run `GOWORK=off make -C pluginsdk proto` in a
disposable SDK copy with the normal Go proxy. Versioned `go run` and
`go install` also look up module deprecation metadata. Use the verified
Go download cache as a file-only proxy. If provisioning is incomplete,
refresh the missing metadata or dependencies with the normal trusted proxy
before retrying. Run classification first.

```bash
set -eu
(cd apps && pnpm install --frozen-lockfile)
(
  export GOPROXY="file://$(go env GOMODCACHE)/cache/download"
  export GONOPROXY=none GOSUMDB=off GOTOOLCHAIN=local
  node --test scripts/pluginsdk/check-contract.test.mjs
  test "$(git rev-parse --verify "refs/tags/${SDK_BASE_TAG:?}^{commit}")" = "${SDK_BASE_COMMIT:?}"
  tmp=$(mktemp -d)
  echo "Comparison evidence in $tmp"
  for run in 1 2; do
    status=0
    node scripts/pluginsdk/check-contract.mjs --base "$SDK_BASE_TAG" \
      --commit "$SDK_BASE_COMMIT" > "$tmp/$run.json" || status=$?
    echo "$status" > "$tmp/$run.status"
    case "$status" in
      0|1) jq -se 'length == 1 and (.[0] | type == "object")' "$tmp/$run.json" >/dev/null || exit 2 ;;
      *) echo "Run $run inconclusive (exit $status)" >&2; exit 2 ;;
    esac
  done
  cmp "$tmp/1.status" "$tmp/2.status" || exit 2
  cmp "$tmp/1.json" "$tmp/2.json" || exit 2
  cat "$tmp/1.json"
  if [ "$status" = 1 ]; then exit 1; fi
)
node scripts/release/plugin-sdk.mjs --check
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
(cd apps && pnpm --filter @kdlbs/plugin-sdk typecheck && pnpm --filter @kdlbs/plugin-sdk test)
npm exec --yes --package=npm@11.21.0 -- node --test scripts/pluginsdk/pack-candidate.test.mjs
npm exec --yes --package=npm@11.21.0 -- node scripts/pluginsdk/consumer-smoke.mjs --mode local
git diff --check
```

Repeat completed comparisons even on findings. Exit 0 allows additions and
manual review items. Exit 1 blocks verification after comparing both statuses
and reports. Exit 2 or an unexpected process failure stops the run immediately.
Keep the evidence and repair the cause before repeating the block.

For classify, preserve JSON and test output for unchanged, fresh field,
optional control, required prop, renumbering, stale generation, wrong commit
and unavailable tool. Highest risk is an addition masking a removed optional
method. Mix both in one fixture and assert nonzero with both names.
Against the 0.12.0 pin expect main to be unchanged. As a secondary check
compare the shipped candidate to the prior 0.11.0 tag at
`0a73c8bf962e66c107537f44cb6af7090ceceae5`. Expect additions including
`AgentProfile.fallback_model`, `Host.ReplaceAgentProfileModel`, its two new
messages, `PluginPersonalSettingsSlotProps.shortcutEditor` and
`PluginHostApi.api.supportsCostEstimates`. Check that changing an
existing nested signature still breaks compatibility. In a disposable fixture add
an untracked matching Go file and verify its review entry and changed digest.
Staging it without changing bytes must preserve both. An unrelated untracked
file must leave the digest unchanged. Remove a mandatory input and expect 2.
Inspect all unclassified paths and retain the review disposition.

For upgrade, retain diagnostics for same-version edits, an understated break
and a correctly declared break that still requires review. Verify the guide
against a concrete old/new usage example, dependency ownership, exact pins,
host/API eligibility, deprecation window, removal authority and rollback.

For outside, retain archive integrity, both compiler modes, fixture names,
Go module selection and checker result. Reuse the current range viewer, linked
navigation and workspace panel packed cases. With `checkPackedConsumer` on
the signed archive, compile a personal settings slot that calls
`slot.shortcutEditor?.("toggle-dictation")` and returns a fallback when the
call returns null or the method is missing. Exercise both fallbacks and a
present recorder mount. Reject a mount without `ref`. Capture missing-tool failures before
restoring pins and rerunning. Keep logs under the private run directory.
No browser surfaces change.

## Files likely touched

- `scripts/pluginsdk/check-contract.mjs`
- `scripts/pluginsdk/check-contract.test.mjs`
- `scripts/pluginsdk/contract-inputs.mjs`, `contract-proto.mjs` and `contract-types.mjs`
- `docs/public/plugins-authoring.md`

Read `scripts/release/plugin-sdk-contract-inputs.json` through
`scripts/release/plugin-sdk.mjs` and call `syncRecord` from
`scripts/pluginsdk/sync-record.mjs` in check mode. All three remain unchanged.
The new tool belongs in scenario inputs only, outside release contract globs.

## Dependencies

None within the package. Confirm authorization and provisional inputs first.

## Risks

An unavailable compiler or registry can mimic a compatibility failure.
Distinguish diagnostic causes and preserve failed attempts.

## Parallelism

sequential

## Inputs

Use the linked design, the SDK release policy and existing packed tests.

## CI coverage

`sdk_package` runs release planning, selected SDK tests and the local combined
consumer on full CI. `static_checks` runs generation parity and the local
backend-only consumer. The separate `sdk_compatibility` job runs for every
backend change in both quick and full CI. It installs the pinned Node/npm and
workspace pnpm dependencies, provisions Go from `pluginsdk/go.mod`, verifies
the full-history `pluginsdk/v0.12.0` tag against its peeled commit, then runs
`check-contract.test.mjs` and `check-contract.mjs`. The required `test` verdict
checks its result in quick and full modes, so the existing full-CI backend
verdict includes the comparison as well.

The contract tests cover classifying a fresh proto3 optional field as an
additive API field. The comparator removes its synthetic oneof descriptor
along with the new field before checking the remaining descriptor shape.

## Results

The first two attempts ran from the repository root with the 0.10.0
tag and commit from the [release receipt](https://github.com/kdlbs/kandev/releases/tag/pluginsdk/v0.10.0).
The release signing key verified the tag and detached receipt signature.
The canonical record digest matched. The unchanged draft archive and the
temporary copy with a synthetic host floor have separate integrity records.

The initial tests failed because the CLI was absent. The first implementation
misread the newline between Git blobs. Advancing past it restored the baseline.
A deletion test exposed the missing deletion list. A fixture needed a phony
generation target to avoid treating its proto directory as up to date. The
mixed test then caught a fresh field hidden by a Buf break. Collecting fresh
fields independently retained both findings. All cases passed on rerun.

```json
[
  {
    "id": "classify",
    "attempt": 1,
    "revision": "44ac891f9ee4f420d807f392a24d93a4a2ec2550 plus working files bound by digest",
    "digest": "7bd41cc8f04a50916d10ee7d7bcee5412452245631e3f5dcfe9f761a996ca02d",
    "observed": "The three Node tests passed. Two CLI runs returned 0 and byte-identical JSON against the signed SDK 0.10.0 release. Ten additions, no breaks or policy errors. Mixed fixtures reported both protocol and type findings. Incomplete evidence returned 2.",
    "evidence": [
      "~/.cache/kdev-control/runs/r05-20979fcf/green",
      "~/.cache/kdev-control/runs/r05-20979fcf/compare/1.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/compare/2.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/compare/1.status",
      "~/.cache/kdev-control/runs/r05-20979fcf/compare/2.status",
      "~/.cache/kdev-control/runs/r05-20979fcf/tag",
      "~/.cache/kdev-control/runs/r05-20979fcf/signature",
      "~/.cache/kdev-control/runs/r05-20979fcf/plugin-sdk-0.10.0.receipt.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/red",
      "~/.cache/kdev-control/runs/r05-20979fcf/early",
      "~/.cache/kdev-control/runs/r05-20979fcf/red-deletion",
      "~/.cache/kdev-control/runs/r05-20979fcf/redmixed",
      "~/.cache/kdev-control/runs/r05-20979fcf/redmixed2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/r05-20979fcf/green": "64cbf08593d6fda063152f4cb20a438dcd229e37ed95aff9b2abd74c7850bf91",
      "~/.cache/kdev-control/runs/r05-20979fcf/compare/1.json": "732a9cf9b66104ffe34f793d57c7dc2c8c4b9e0eeabe17cb332f59a8c82ecc1b",
      "~/.cache/kdev-control/runs/r05-20979fcf/compare/2.json": "732a9cf9b66104ffe34f793d57c7dc2c8c4b9e0eeabe17cb332f59a8c82ecc1b",
      "~/.cache/kdev-control/runs/r05-20979fcf/compare/1.status": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
      "~/.cache/kdev-control/runs/r05-20979fcf/compare/2.status": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
      "~/.cache/kdev-control/runs/r05-20979fcf/tag": "ff087c9e55fdfbbc023a163316aea83a1598fa0ca2e22596567776c5014db01b",
      "~/.cache/kdev-control/runs/r05-20979fcf/signature": "e9b86a780f46f72191666febe7ef53e4ee2a9f53c99d12ba51da2dbcd8bfc56f",
      "~/.cache/kdev-control/runs/r05-20979fcf/plugin-sdk-0.10.0.receipt.json": "eebcef360c0b03aca533922e837a0da037a4921772a6751adc82dcce8059d292",
      "~/.cache/kdev-control/runs/r05-20979fcf/red": "a65c5ae4ea0b649005346480b85b9ed7ad94e50a436957c758a9eea1933d96a3",
      "~/.cache/kdev-control/runs/r05-20979fcf/early": "d0051b4fb2a5a0b2cf08bf648c7b24824f2e94969e9cb47d9d4a96819c37c500",
      "~/.cache/kdev-control/runs/r05-20979fcf/red-deletion": "f632ddb90e4775a6de4ce51046e52dd3e5a302e7756e54c16208ce6054636e09",
      "~/.cache/kdev-control/runs/r05-20979fcf/redmixed": "012073eadf7332164ffffe8877b0a065fc106b30e81121e177456084ead9f1eb",
      "~/.cache/kdev-control/runs/r05-20979fcf/redmixed2": "08238da29a1203931bad4ad367151331da768e0d40cbe3a76ef1509c6fbe3d2c"
    },
    "verdict": "pass"
  },
  {
    "id": "upgrade",
    "attempt": 1,
    "revision": "44ac891f9ee4f420d807f392a24d93a4a2ec2550 plus working files bound by digest",
    "digest": "7bd41cc8f04a50916d10ee7d7bcee5412452245631e3f5dcfe9f761a996ca02d",
    "observed": "Same-version and understated changes failed. Correctly declared removals remained breaking. The restored fixture passed. Reviewed six paths and the optional menu migration, pinning and removal procedure. Public docs validation and 63 tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/r05-20979fcf/green",
      "~/.cache/kdev-control/runs/r05-20979fcf/review.md",
      "~/.cache/kdev-control/runs/r05-20979fcf/docs-final",
      "~/.cache/kdev-control/runs/r05-20979fcf/docs-tests-final",
      "~/.cache/kdev-control/runs/r05-20979fcf/adjacent"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/r05-20979fcf/green": "64cbf08593d6fda063152f4cb20a438dcd229e37ed95aff9b2abd74c7850bf91",
      "~/.cache/kdev-control/runs/r05-20979fcf/review.md": "08e6802c6e7cb2077b4c56215da742b28b88de349ddddef9fd06074d8332ec57",
      "~/.cache/kdev-control/runs/r05-20979fcf/docs-final": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
      "~/.cache/kdev-control/runs/r05-20979fcf/docs-tests-final": "5bbdc75570bc537ac53a33b2d900958406da4c552c8b99224660729660f057e8",
      "~/.cache/kdev-control/runs/r05-20979fcf/adjacent": "62e3ac7b00d95be912624fe488ab6240aea707f5af3f9dd0aca1c6c96eeaeea9"
    },
    "verdict": "pass"
  },
  {
    "id": "outside",
    "attempt": 1,
    "revision": "44ac891f9ee4f420d807f392a24d93a4a2ec2550 plus working files bound by digest",
    "digest": "7bd41cc8f04a50916d10ee7d7bcee5412452245631e3f5dcfe9f761a996ca02d",
    "observed": "Five packed tests passed with Node 24.19.0 and npm 11.21.0. NodeNext and Bundler covered changes-view.ts and action-menu.ts. Local smoke selected v0.11.0 without replacements, built, vetted and tested Go and verified the valid and low-floor manifests using a synthetic host floor.",
    "evidence": [
      "~/.cache/kdev-control/runs/r05-20979fcf/pack",
      "~/.cache/kdev-control/runs/r05-20979fcf/archive.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/smoke"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/r05-20979fcf/pack": "25630ed272ec2684a590c7a4a7648af596a482132ae51073010f61b5dac91194",
      "~/.cache/kdev-control/runs/r05-20979fcf/archive.json": "1bd5ab3913ef46ad93152ea375879af60b9c4486d43dde0cfe90b6512c3b6153",
      "~/.cache/kdev-control/runs/r05-20979fcf/smoke": "4f71c9cc417b1b36833aebdf5ff86b155ce8ca27cfdf514cc10226a301b0e385"
    },
    "verdict": "pass"
  },
  {
    "id": "classify",
    "attempt": 2,
    "revision": "1f47208f588124f35021591909edeccbb06246a6 plus working files bound by digest",
    "digest": "26438c5fadf711973c5eecf805328863228abf66470a4f0123028a33f0f91bfd",
    "resolution": "After the R16 base sync, refreshed this scenario because the declared SDK release input changed. The prior implementation receipt was preserved; the first handoff correctly marked it stale.",
    "observed": "Verified the signed 0.10.0 tag and detached receipt; the peeled commit and canonical record digest match. Comparator tests passed. Two runs against candidate head 1f47208f588124f35021591909edeccbb06246a6 were byte-identical with exit 0: ten additions, no breaks or policy errors, no deletions, and input digest 4e47ea1abafd0368f270250d047f3d79cd8cfb9499d68488ccf7d6bee0c20453. The candidate record is 0.11.0 with host/minimum host 0.111.0.",
    "evidence": [
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/candidate-head",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/baseline-tag-verify.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/baseline-receipt-verify.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/baseline-sdk-release.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/candidate-sdk-release.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/comparator-tests.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/compare-1.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/compare-1.status",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/compare-2.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/compare-2.status"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/candidate-head": "eb5065d9069fbfa4282c74fee934b66c943d93d12ee83257f87e6279b30ab622",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/baseline-tag-verify.log": "ff087c9e55fdfbbc023a163316aea83a1598fa0ca2e22596567776c5014db01b",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/baseline-receipt-verify.log": "e9b86a780f46f72191666febe7ef53e4ee2a9f53c99d12ba51da2dbcd8bfc56f",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/baseline-sdk-release.json": "f675a9e47d8cdb6797bbe226b06416e4119d1cd8aaeaf5ab498a6f09d259701d",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/candidate-sdk-release.json": "e83b5d307f9330b98621e21ec7db681540c81afa057fe96e1aa42ca1e07f4228",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/comparator-tests.log": "7b3c30d0aa7a3aa2e0956452e8baf90c01f378e48ab616ffcf6970ea6ee0dcab",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/compare-1.json": "b2f90451e9670ade71aec58e6ebb9c2412f9121b8096aeff2ae08d9a828f7486",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/compare-1.status": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/compare-2.json": "b2f90451e9670ade71aec58e6ebb9c2412f9121b8096aeff2ae08d9a828f7486",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/compare-2.status": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa"
    },
    "verdict": "pass"
  },
  {
    "id": "upgrade",
    "attempt": 2,
    "revision": "1f47208f588124f35021591909edeccbb06246a6 plus working files bound by digest",
    "digest": "26438c5fadf711973c5eecf805328863228abf66470a4f0123028a33f0f91bfd",
    "resolution": "After the R16 base sync, refreshed this scenario because the declared SDK release input changed. The prior implementation receipt was preserved; the first handoff correctly marked it stale.",
    "observed": "The current author guide still requires verified Stable publication before public installation, exact SDK pins, installed-record host floors, minimum-host testing, rollback, and verified baseline advancement. It does not claim that 0.111.0 is publicly available. The ten reported additions are present in R16 source; the comparator found no break or policy error. Public docs validation passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/candidate-sdk-release.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/compare-1.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/candidate-api-presence.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/author-guide-review.md",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/public-docs.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/candidate-sdk-release.json": "e83b5d307f9330b98621e21ec7db681540c81afa057fe96e1aa42ca1e07f4228",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/compare-1.json": "b2f90451e9670ade71aec58e6ebb9c2412f9121b8096aeff2ae08d9a828f7486",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/candidate-api-presence.log": "698a38fe3dd44a0add0a605ae80f40dffac1adbddd2adbc0225243bd65f526d1",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/author-guide-review.md": "6c24281669ffe40932018092f339dfcecc02af318a687fc603293f7fe0cbfbef",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/public-docs.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968"
    },
    "verdict": "pass"
  },
  {
    "id": "outside",
    "attempt": 2,
    "revision": "1f47208f588124f35021591909edeccbb06246a6 plus working files bound by digest",
    "digest": "26438c5fadf711973c5eecf805328863228abf66470a4f0123028a33f0f91bfd",
    "resolution": "After the R16 base sync, refreshed this scenario because the declared SDK release input changed. The prior implementation receipt was preserved; the first handoff correctly marked it stale.",
    "observed": "All five packed-artifact tests passed with Node 24.19.0 and npm 11.21.0. Local combined Go consumer smoke selected v0.11.0 without replacements, used the SDK module, and passed compatibility checks. This is local stacked-source evidence; registry and release acceptance remain open.",
    "evidence": [
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/candidate-head",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/candidate-sdk-release.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/pack-tests.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/consumer-smoke.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/candidate-head": "eb5065d9069fbfa4282c74fee934b66c943d93d12ee83257f87e6279b30ab622",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/candidate-sdk-release.json": "e83b5d307f9330b98621e21ec7db681540c81afa057fe96e1aa42ca1e07f4228",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/pack-tests.log": "202b91b9df72be949ca2e0df179d8fdc9640bf991cfca3821a40e5d15bfa1ccf",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-r16-6248.tnmSVV/consumer-smoke.log": "0ecf63f72a1148552aaa58b613d8cb35407679d5cc011a78fa642a4e2871fbdb"
    },
    "verdict": "pass"
  },
  {
    "id": "classify",
    "attempt": 3,
    "revision": "46d9d46809bacaa4def1b0c617857baf9b8b3928 plus working files bound by digest",
    "digest": "97caeb79c97ca0e5845fa7b151c10a18af790ef0a26cc618f079915784b93117",
    "resolution": "Refreshed stale evidence after the #6217 sync moved the candidate to 0.12.0 and the signed baseline to 0.11.0.",
    "observed": "The previous comparator stopped on new protobuf descriptors and treated an optional inline property as a break. After handling these additions and fixing a fixture scope error, all four tests passed, including a changed RPC response and nested method. Two CLI runs returned 0 with identical JSON, 17 additions, no breaks or policy errors and SDK digest 1c247a5712e152a0cb363aa29d10e8bc9e3a574767f9832de15c6a3bb74b08e1.",
    "evidence": [
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/initial.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/red",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/fixture-failure",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/comparator",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/1.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/2.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/1.status",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/2.status",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/manual"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/initial.json": "0abfc8856b880979960a5124c9ddeae30eb8593ffdc59a2a07b5ee7574f45790",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/red": "f3a0e474a04f8b5fc337aabb82b52c683487445cc9f8f19d6cf4212096c682b4",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/fixture-failure": "fe02d4c2993de75c894056a8d2014b195de7d4e8d3854386493433b093957e99",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/comparator": "bf9417973e17cff901c2ccd1a01e636cb9dedf7d03d5061792e5252b5c437f4b",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/1.json": "ad2c8eb0ef35062562f16e3b28046da6dc64221634e8f151208e792204d58c06",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/2.json": "ad2c8eb0ef35062562f16e3b28046da6dc64221634e8f151208e792204d58c06",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/1.status": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/2.status": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/manual": "6c5e46e36bb6f215983dbb5fc4ebd2c91ff87bf72b02a98ad1dbb64f8c9e33a3"
    },
    "verdict": "pass"
  },
  {
    "id": "upgrade",
    "attempt": 3,
    "revision": "46d9d46809bacaa4def1b0c617857baf9b8b3928 plus working files bound by digest",
    "digest": "97caeb79c97ca0e5845fa7b151c10a18af790ef0a26cc618f079915784b93117",
    "resolution": "Refreshed stale evidence after the #6217 sync moved the candidate to 0.12.0 and the signed baseline to 0.11.0.",
    "observed": "Verified pluginsdk/v0.11.0 at 0a73c8bf962e66c107537f44cb6af7090ceceae5 against the signed receipt, tagged record, Go proxy and npm bytes. Reproduced the same-version error on 09775cbbcb1c. The release planner now accepts draft 0.12.0. All 146 release SDK tests passed. Reviewed six paths, fallback, deprecation and rollback guidance. Public docs validation passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/tag",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/receipt.sig",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/plugin-sdk-0.11.0.receipt.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/record",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/npm-tags",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/npm.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/go-latest",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/regression",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/planner",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/release",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/manual",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/docs",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/doc-tests"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/tag": "3b8d50c2ed71eb11af52a629616472d15640ca853325e6e13bb08276e7202925",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/receipt.sig": "d53c90f8b5cfd3e25f6dceb94d561cca1570bd6a48764c13cffc1f3c678cfe0d",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/plugin-sdk-0.11.0.receipt.json": "5245e0bd585a0455191f4980a77eb008558d258e92b3e27d3886bc6578476d13",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/record": "e83b5d307f9330b98621e21ec7db681540c81afa057fe96e1aa42ca1e07f4228",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/npm-tags": "e87a96529f9222f66d70a411a57c5e7781dd03736cdc22d9077650b91c2b9d4c",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/npm.json": "bef6b71036c7d9833173b3708a9ec05bca016e2e63a169a340dd7ac43f8c5d49",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/go-latest": "e6afcd56518bfc6097d8d83bf1c57fcd6819534842afa8465319454d124eef35",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/regression": "5f41e4836e932ffb2e2592b0a344fe99f24472a4e83d2e6205014151085dc7ba",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/planner": "f2f0a52ac52f9e2f4703fa6880a42b1ba7f2df903ea87d53739fcd5bbd0c79dc",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/release": "2f3ee0d7301963ef93d0eb6964c236c3dcd0300cdea25fe0b71176137b316e87",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/manual": "6c5e46e36bb6f215983dbb5fc4ebd2c91ff87bf72b02a98ad1dbb64f8c9e33a3",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/docs": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/doc-tests": "9eafa122ba2f18b7b5cfba2d435369d8aa392c9cad197ccc61f4d58555d41c04"
    },
    "verdict": "pass"
  },
  {
    "id": "outside",
    "attempt": 3,
    "revision": "46d9d46809bacaa4def1b0c617857baf9b8b3928 plus working files bound by digest",
    "digest": "97caeb79c97ca0e5845fa7b151c10a18af790ef0a26cc618f079915784b93117",
    "resolution": "Refreshed stale evidence after the #6217 sync moved the candidate to 0.12.0 and the signed baseline to 0.11.0.",
    "observed": "All 22 remaining SDK script tests passed with pinned npm, including packed Changes and ActionMenu consumers in NodeNext and Bundler modes. Local combined smoke selected v0.12.0 and passed compatibility with a synthetic host floor. The unchanged draft archive has separate integrity evidence. SDK typecheck, three package tests and web typecheck passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/sdk-node",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/packed.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/smoke",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/sdk-ts",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/sdk-test",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/web"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/sdk-node": "b7f808c953fe4f69b66353df9c437340c2ada5afcc22ee3a73b6002eb9a6c1c0",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/packed.json": "6be2f5049687f4d854e5518a5057e17973a84eec9f2b49dc2d11b09d8974a3a5",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/smoke": "60497c93e998bcac68322f1ea1872de82335b567904f09ef1e482ac41aa2679a",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/sdk-ts": "94e9cb657c88ad84b0f548f9fe23089347359767d634478a794309be64f1eb8d",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/sdk-test": "f5f9ba82206755b39c311ecaee032c3f6c67fc5fe46d524ad71c640272a69766",
      "~/.cache/kdev-control/runs/r05-20979fcf/sync-6217-1228/web": "b9976292d249668deea0c227fdd19319bf481653805dc5a20899cb35bc03f288"
    },
    "verdict": "pass"
  },
  {
    "id": "classify",
    "attempt": 4,
    "revision": "72e6c2e2ca1fdd4b7fa847ef6b8ec6ed7345b1f6 with working files bound by digest",
    "digest": "e281a6f27d161934fabf0c1a40bf2eb68a993cbe9eeef50ea5aa29a7f4b1dae7",
    "resolution": "Refreshed after unstacking onto 8c3c89b04dd7 and advancing the signed baseline. GOPROXY=off initially exited 2 because Go could not look up Buf deprecation metadata. Repeated with the provisioned download cache as the only Go proxy.",
    "observed": "All four comparison tests passed. A file-only Go proxy gave two identical unchanged comparisons with exit 0 against signed 0.12.0. The comparison against 0.11.0 exited 0 with 14 additions and no breaks or policy errors. In a disposable SDK copy, CompatibilityPreview was additive with exit 0. Its addition remained visible alongside the named removal of PluginPersonalSettingsSlotProps.shortcutEditor with exit 1. Wrong commit and stale generation failed closed in the test suite.",
    "evidence": [
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/initial-0.12.0.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/comparator-tests.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/compare-0.12.0.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/compare-0.12.0.status",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/compare-0.12.0-repeat.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/compare-0.12.0-repeat.status",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/compare-0.11.0.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/compare-0.11.0.status",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/cli-cases.sh",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/cli-cases.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/deliberate-addition.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/deliberate-break.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/initial-0.12.0.json": "8746b8998d37d5ef092c11d1ebafd87093ff8d8a95fbc09eecbdc68b6bb8707a",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/comparator-tests.log": "5c4cf10346d78d5b21b943c29257026d048577443b9f49b615b558ede40d5ba8",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/compare-0.12.0.json": "15c6bcc2793aa940a5848166bd3dc4ed8c69f3acaffa841903cfff4a08aae0f6",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/compare-0.12.0.status": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/compare-0.12.0-repeat.json": "15c6bcc2793aa940a5848166bd3dc4ed8c69f3acaffa841903cfff4a08aae0f6",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/compare-0.12.0-repeat.status": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/compare-0.11.0.json": "9bc88652209d6a0babadc1a1fc7d0474e838ae7d332f32c7bd7f269feddf2df6",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/compare-0.11.0.status": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/cli-cases.sh": "99fa4575dfbc95d60cc574b72be0edd46424d4cf15622614ac439711813d3868",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/cli-cases.log": "21d91041c5d1a59661f8936571ee5c87e96f6f0c7a532b52ec17c5b9bea8220b",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/deliberate-addition.json": "65849c2728b0bb343cf7cf9739671eaae39408656608d78f5b3855e1fc559453",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/deliberate-break.json": "4535b6eac981fceb6480d6cfead0bf142856ed9b5f296bdf14826b60e3892497"
    },
    "verdict": "pass"
  },
  {
    "id": "upgrade",
    "attempt": 4,
    "revision": "72e6c2e2ca1fdd4b7fa847ef6b8ec6ed7345b1f6 with working files bound by digest",
    "digest": "e281a6f27d161934fabf0c1a40bf2eb68a993cbe9eeef50ea5aa29a7f4b1dae7",
    "resolution": "Advanced the baseline after the coordinator verified the signed 0.12.0 publication. Swapped the provisional menu example for the shipped shortcut editor and documented offline provisioning. The initial release-script run used the default npm and failed five tool-version checks. The pinned invocation resolved them.",
    "observed": "The release planner reused signed 0.12.0 and returned no changed SDK inputs. Verified the prior tag and receipt signature proof against the release fingerprint and matched the tagged record, direct npm metadata and both archives to the signed digests. The coordinator verified the Go proxy. The deliberate removed shortcut editor names the break and requires change_kind breaking. Review of the six earlier-baseline paths checked the npm version, new capability and settings docs, optional Go host extension, mirrored profile fields and RPC classification. SDK consumers with unkeyed AgentProfile literals or custom generated interface implementations still require inspection. Public docs, spec lint, formatting and git diff checks passed. All 146 SDK release-script tests passed with npm 11.21.0.",
    "evidence": [
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/tag",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/sig",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/record",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/plugin-sdk-0.12.0.receipt.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/plugin-sdk-0.12.0.receipt.json.asc",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/release-evidence.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/release-planner.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/deliberate-break.json",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/manual-review.patch",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/docs-validation.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/prettier.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/format.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/release-tests.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/release-tests-pinned.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/tag": "87f93db13b3b53dbe30ea9c3ad9268a6d70faa357d57757685407b100e224bc1",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/sig": "aaf9b3affe70a9af5069e8c1dca13625197a3fc2901d3c549ef604e4af679f48",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/record": "54bab8482bdbb7816855330e6343610b1abd7da0b9397659bd92aa4cb9153468",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/plugin-sdk-0.12.0.receipt.json": "988b3fce4f59cd3d689b6aa97a3d7c90e8e32fc5aa6591c00920e13abe894b3f",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/plugin-sdk-0.12.0.receipt.json.asc": "51bbb933963814722d0bacfa0219985ed279df29acd8ed60786cef0c9c0e3b31",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/release-evidence.log": "dcb12144dfb8f9a24e545f4f69b48fa02923bddbc1a8e624320ade29a5592982",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/release-planner.log": "e8a4db50a64a1adad1ebbadae0e33f7b9102d2fac3272f7be9c2bc2188fb6e7d",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/deliberate-break.json": "4535b6eac981fceb6480d6cfead0bf142856ed9b5f296bdf14826b60e3892497",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/manual-review.patch": "70b75788a55f41ab525027362edfcd74b72270173290a9af345dce95d87660f4",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/docs-validation.log": "9bd9c9ecbd09ae4ea2fb91f3c3614c4f8c23567438fa1999715a2628831bbd8a",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/format.log": "1aaf84447a358e396f5cd227a9d777ef15fb389b28bb04479e7f9c5e67c2f787",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/release-tests.log": "28303c19ad0c98f6bbfbc432c5f9fbfbe3f702d1fb654beef2e2538d3107c858",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/release-tests-pinned.log": "80450e7e240963759d3eca7c4125e61b7dd7745428930c1eccc4a5da3b8321aa"
    },
    "verdict": "pass"
  },
  {
    "id": "outside",
    "attempt": 4,
    "revision": "72e6c2e2ca1fdd4b7fa847ef6b8ec6ed7345b1f6 with working files bound by digest",
    "digest": "e281a6f27d161934fabf0c1a40bf2eb68a993cbe9eeef50ea5aa29a7f4b1dae7",
    "resolution": "Replaced the provisional Changes and ActionMenu proof with current main packed consumers and an independent settings slot against the signed npm archive. Restored pinned npm after the initial SDK script run failed its packaging version check.",
    "observed": "All 5 packed tests and 17 supporting SDK script tests passed with Node 24.19.0 and npm 11.21.0. Main packed the range viewer, linked navigation and workspace panel examples in strict NodeNext and Bundler. The signed 0.12.0 archive verified its receipt integrity and compiled the shortcut editor fixture in both modes. Its executable assertions exercised the existing shortcuts card fallback for a missing method or undeclared binding and returned the recorder mount for a declared binding. Local combined smoke reproduced the signed npm integrity, selected Go SDK v0.12.0 without replacements, built, vetted and tested Go and accepted the real 0.112.0 floor. It rejected the deliberately low floor. SDK typecheck and all three package tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/packed-tests.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/shortcut-packed.mjs",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/shortcut-packed.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/sdk-checks.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/sdk-checks-pinned.log",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/smoke.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/packed-tests.log": "b89ebd561ffdf1c2ed966c54afa8cc9a688dbc47c055c5f1a6d6616f63616cd5",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/shortcut-packed.mjs": "1701ea6fe0698e6dd782cfef1f7751107056a140cde7e23fb3e7c75b6e2817e4",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/shortcut-packed.log": "084ede4a5a1e8b36f9edc02bf263f4964a30536eea204a7dc7f201d6d33cfa2e",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/sdk-checks.log": "5a0cb794cb99718609717dc04696b1fc634f0ef6996d10f21e456a8d6feb8661",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/sdk-checks-pinned.log": "f77f19c7ad3adc079f6ad4db863d261b1f1431cdc055a7fa59abc0f13f5ed000",
      "~/.cache/kdev-control/runs/r05-20979fcf/main-1230/implement/smoke.log": "a7a116acfdf3ed29dc8db8ff70e0a440b904526b5bf2d0a35d3fdafbcef55d99"
    },
    "verdict": "pass"
  }
]
```

### Required CI gate follow-up

The backend workflow now runs both the contract tests and the live comparison
in a separate job required by its quick and full verdicts. The Full CI gate
continues to require those backend verdicts. The CI contract tests and the
Full CI gate tests verify that dependency chain.

The contract fixture also covers additive proto3 optional fields. The
comparator removes their synthetic oneof descriptors with the new field so
the remaining protocol descriptor can still be checked for unrelated changes.

The current SDK draft comparison against `pluginsdk/v0.12.0` is classified as
breaking and exits nonzero with 104 additions, 110 declared API breaks and no
policy errors. The new required CI job therefore blocks this candidate until
the compatibility report is resolved.
