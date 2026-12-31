---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-SDK-COMPATIBILITY-001
---

# SDK contract compatibility design

## Purpose and mapping

REQ-PLUGINS-SDK-COMPATIBILITY-001 maps to comparison (.1), release review
(.2) and outside consumers (.3). This maintainer check precedes the existing
[distribution gates](sdk-distribution.md). It grants no permissions and
makes no claim about lifecycle safety or binary interoperability.

## Comparison

Use the tagged SDK source as the machine-readable baseline. Require an explicit
`pluginsdk/vX.Y.Z` tag and expected peeled commit from release evidence.
Resolve the full tag ref locally, match the commit and canonical version,
and validate the resolved release record. Never execute baseline code.
Read only contract data from the baseline. Before each assessment, confirm
the tag and full commit together against the verified SDK release selected
for the upgrade. Never infer the pin from the newest local tag.

Discover paths on both sides with `isContractInput` from
`scripts/release/plugin-sdk.mjs`, using the include and exclude patterns in
`scripts/release/plugin-sdk-contract-inputs.json`. Include both SDK release
records and generation configuration explicitly. Compare the union so
baseline-only declarations cannot disappear silently. Report removed paths
as deletions. Missing mandatory inputs, unexpected links or mismatched tags
make the comparison inconclusive.

Identify the candidate by HEAD and a digest over sorted repository-relative
paths and their length-delimited working-tree bytes. Use the same input set
for comparison and hashing, including unstaged edits and untracked declared
inputs even before staging. Exclude unrelated untracked files. Record deleted
paths with a distinct absence marker. The comparator and its tests are
verification tools outside the SDK contract. Track them in the work order.

Reuse the [bb-lite API lock idea](https://github.com/get-bb/bb-lite/blob/19e1804266d476a89def44d07361e2f992cec4aa/packages/plugin/scripts/api-lock.ts#L36-L58)
of classifying differences before checking the version. Kandev already freezes
the public definitions in each SDK tag. A regenerated lock in the candidate
could erase the very deletion under review. Keep derived representations
temporary and emit deterministic JSON with identities, sorted findings by
surface and symbol, severity, policy errors and a separate review list.

- Parse the single public npm entry with its existing TypeScript compiler.
  Compare declarations by name and kind using comment-free printed syntax.
  Include supporting local types. New exports and fresh optional named
  members on unchanged interfaces are additions. Compare inline object
  properties recursively while preserving each containing property's
  modifiers and optionality. Support the kit's existing
  mapped type extended by an intersection with optional properties, preserving
  the original operand. Removal even of optional members, required additions
  to existing shapes and optional-to-required transitions break callers.
  Treat other changed signatures conservatively as potential breaks requiring
  review. Reject unsupported exports, parse errors and ambiguous merges.
  This bounded comparison cannot infer all TypeScript assignability.
- Use the Makefile's pinned Buf with the current FILE policy against a
  temporary baseline module. Compare built descriptors without source info
  for equality. Report Buf breaking diagnostics with their field or RPC.
  Recognize fresh ordinary fields on existing messages, new top-level
  messages in existing files and new RPCs on existing services when the
  remaining descriptors agree. Review generated Go interface implementations
  separately when a service gains methods. Other unexplained deltas require
  review. Tool failures are inconclusive. Verify generated Go parity
  separately using
  `checkGeneration` on a disposable SDK copy to avoid editing the checkout.
- Include supported manifest API versions in the diff. A removal breaks
  compatibility. List remaining changed `isContractInput` paths for human
  review, including handwritten Go, dependency and host behavior changes.
  Report only the bounded surfaces as classified. Require explicit review
  of listed paths before accepting the upgrade.

## Required merge check

The required Plugin SDK compatibility job invokes the comparator with
`--required-gate`. A complete comparison passes when release policy has no
errors, including a correctly versioned release record with
`change_kind: breaking` when the report finds breaks. The job summary lists
every breaking finding and policy error. Undeclared breaks, an invalid SDK
version or change kind, and other release policy errors fail the check. Tool
failures and incomplete comparisons remain inconclusive and fail with the
comparator's tool-error status. Without `--required-gate`, keep the release
review statuses below: any break returns 1 even when declared, policy errors
return 1, and inconclusive comparisons return 2.

## Release review

Run `syncRecord` in check mode and `planSDKRelease` with the complete changed
path set and null host version. Reject understated `change_kind` even when
the version bump alone would pass. Breaks dominate additions. Use these exit statuses.

- `0` means the classified surfaces are unchanged or additive and policy
  checks pass. Separate manual review items can still be outstanding.
- `1` means a completed comparison found a break, even if correctly declared,
  or a release policy violation.
- `2` means evidence was incomplete or a tool failed. This takes precedence
  over findings. Preserve individual diagnostics, restore prerequisites and
  rerun. Never treat a partial report as a compatibility verdict.

No automatic baseline updates or override switch.

Follow the [SDK decision](../../../decisions/2026-10-09-published-plugin-sdk.md).
SDK maintainers own Go dependencies and the dependency-free npm surface.
The host supplies UI and React. Authors own their exact pins and lockfiles,
check the maximum SDK host floor and common manifest API, and feature-detect
optional members. Keep transport and manifest versions independent.

Introduce a replacement alongside the old member. Document old and new usage,
first deprecated version, supported host range, earliest removal release and
fallback. Keep the old path through the announced window. Require maintainer
approval of the migration, consumer evidence and explicit breaking report
before removal. Apply the existing pre-1 minor or post-1 major rule and
respect the Go major-path guard. Record approval in the change review.
Only a verified new release supplies the next baseline. Authors can retain
or restore the last compatible pins, lockfiles and manifest, then repeat
the consumer checks before deployment.

## Outside consumers

Reuse the current packed consumers in `pack-candidate.test.mjs` and exercise a
supported optional UI control with `checkPackedConsumer`. Verify the installed
archive integrity, strict NodeNext and Bundler compilation, and fallback when
the host omits the control. Preserve the generic historical backfill fixture.
Run local `consumer-smoke.mjs` for a replacement-free Go build, vet, tests and
combined `kandev-sdk-check` positive and low-floor rejection in disposable
projects. Draft floors in those copies are synthetic. Record failures separately
from the comparison. Verify public availability and signed source through the
release gates.
