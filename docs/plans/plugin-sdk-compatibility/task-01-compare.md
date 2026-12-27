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
(e.g. `pluginsdk/v0.10.0`) and `SDK_BASE_COMMIT` (full peeled commit) from
that evidence. Record both and the evidence reference in Results. Stop if
the release cannot be verified. Reassess expected deltas if the pair changes.
Install workspace dependencies on a fresh checkout. Run classification first.

```bash
set -eu
(cd apps && pnpm install --frozen-lockfile)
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
node scripts/validate-public-docs.mjs
node --test scripts/pluginsdk/pack-candidate.test.mjs
node scripts/pluginsdk/consumer-smoke.mjs --mode local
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
Against the 0.10.0 pin expect additions including
`Session.agent_registry_id` and `ActionMenu`. In a disposable fixture add
an untracked matching Go file and verify its review entry and changed digest.
Staging it without changing bytes must preserve both. An unrelated untracked
file must leave the digest unchanged. Remove a mandatory input and expect 2.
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

## Results

The verification block above ran from the repository root with the 0.10.0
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
  }
]
```
