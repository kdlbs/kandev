---
created: 2026-12-26
status: implemented
requirements:
  - REQ-PLUGINS-SDK-COMPATIBILITY-001
system_design:
  - ../../specs/plugins/system-design/sdk-compatibility.md
legacy_specs: []
---

# Implementation plan for plugin SDK compatibility

## Overview

R05 gives maintainers one read-only comparison and an author upgrade procedure.
[Requirements](../../specs/plugins/requirements/sdk-compatibility.md) and
[design](../../specs/plugins/system-design/sdk-compatibility.md) cover the
pre-release decision. One order exercises that decision with existing consumers.

## Scope

Compare public TypeScript, protobuf and manifest API support. Document
unclassified paths, deprecation and rollback in the author guide.
Run the comparison locally and as a required backend quick and full CI check.
Exclude new runtime APIs, release mutations and UI work. Publication of SDK
artifacts stays with Stable.

## Technical approach

Add `scripts/pluginsdk/check-contract.mjs` beside `sync-record.mjs`.
Use the SDK package's TypeScript resolution, Buf FILE checks and existing
`planSDKRelease`. Compare directly against tagged sources to avoid maintaining
another schema. Reuse packed consumer cases without extending historical
release fixtures. Backend CI runs its contract tests and compares against the
verified `pluginsdk/v0.12.0` baseline before returning either quick or full
backend verdict.

## Tests

For AC-PLUGINS-SDK-COMPATIBILITY-001.1 and .2 add Node tests in
`scripts/pluginsdk/check-contract.test.mjs` named `classifies surfaces`
and `rejects understated changes`. Inspect the documented migration on
the actual comparison. For .3 use `packs one standalone artifact with a
verified byte integrity and complete inventory` and `smokeGo` in local mode.

## Work orders

- [x] [Task 01 – Compare a candidate and prove consumption](task-01-compare.md)

## Decisions

2026-12-26. The coordinator allowed design against provisional R04 #6240
and R02 #6242 at 57bbf4ebf890 (combined checkout). Release and merge
acceptance remain pending. The original baseline was pluginsdk/v0.10.0,
peeled to a7cdfb9b4da941f5ae7008bbde3943a733da85f0. Its signed receipt matches the
canonical record digest. Refresh the pair when selecting another release.

2026-12-28. The coordinator requested the #6217 sync and a baseline refresh
for all three scenarios. The previous candidate version has shipped. Compare
draft 0.12.0 with [pluginsdk/v0.11.0](https://github.com/kdlbs/kandev/releases/tag/pluginsdk/v0.11.0)
at `0a73c8bf962e66c107537f44cb6af7090ceceae5`. The tag and receipt
verify with the repository release key. npm latest and the Go proxy agree.
The tagged record and npm archive match the signed receipt.

- Record SHA-256 `e83b5d307f9330b98621e21ec7db681540c81afa057fe96e1aa42ca1e07f4228`
- Archive integrity `sha512-6Rim12Y2I9Kzhh/VD1zbtAedNdNwOpz9ZvDY0XxmQJo1iAFqwOo+l7+2jr4RFrEEwnI/P1AYTXv+Yw3u8tsQbg==`

Recheck nested optional properties, new messages and RPCs, manual Go
compatibility and packed consumers. Preserve the earlier attempts below.

2026-12-30. The reviewer requested unstacking #6248 onto main at
`8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053`. SDK 0.12.0 has shipped with host
v0.112.0. Use the signed [SDK 0.12.0 release](https://github.com/kdlbs/kandev/releases/tag/pluginsdk/v0.12.0)
at peeled commit `f05cdd1e912e98dd5c5c9070c8f968236d724dca` for current
verification. The reviewer verified the tag, receipt, canonical record, direct
npm registry bytes and Go proxy. Refresh all three scenarios and keep the
previous 0.11.0 tag as a comparison for the additions that shipped.

- Record SHA-256 `54bab8482bdbb7816855330e6343610b1abd7da0b9397659bd92aa4cb9153468`
- Archive integrity `sha512-5lPzK6nrOku4CLsaeGLES4Th23ys+wpPcxuuUabWkTGJ3Sc/3tcyZ5pjencaQnw3kP4vTldSvzKsWMw7LsXbmw==`

For outside-consumer proof, use main's packed test fixtures and verify the
optional shortcut editor with and without a mount. This replaces the
provisional fixture dependency for AC-PLUGINS-SDK-COMPATIBILITY-001.3.

## Verification results

### Current 0.12.0 baseline

The merged candidate's contract inputs agree with the signed 0.12.0 release.
Two offline runs returned identical JSON, exit 0 and SDK input digest
`e952bf2b754a57b36f64a122a9e5dfbd48b558a66ddea7464f77572994052470`.
The earlier 0.11.0 tag comparison returned exit 0 and 14 named additions,
including four profile fields, two messages, a profile RPC and seven
TypeScript declarations or members. The six paths listed for manual review
cover version metadata, host wiring, Go profile writes and conversions, and
RPC classification. Work-order results record negative probes and consumer
verification. The signed archive passed the shortcut editor consumer in both
compiler modes. Main packed consumers and local combined Go/npm smoke passed
with the published 0.112.0 minimum host.

### Earlier 0.11.0 baseline

The draft 0.12.0 comparison ran twice with identical output and exit 0.
The SDK input digest was
`1c247a5712e152a0cb363aa29d10e8bc9e3a574767f9832de15c6a3bb74b08e1`.
The 17 additions include ten TypeScript declarations or optional members,
four AgentProfile fields, two messages and one RPC. No classified breaks,
policy errors, deletions or manifest API changes were found.

Review of six paths covered the package version, web host wiring, type
aliases, optional Go profile writer, field conversions and RPC classification.
Check unkeyed Go literals and custom generated interface implementations
before upgrading. The packed and local combined consumers passed. Draft
host floors remain unset. Runtime and release acceptance remain open.

### Earlier 0.10.0 baseline

Local implementation proof passed for all three scenarios. The work order
contains the commands, test history, input digest and evidence hashes.
Both comparisons of the draft SDK 0.11.0 returned identical JSON and exit 0.
The SDK input digest was
`0ec85f240e957943bdfd6e34038df4069d2cc0b34cdcea3e791b804458e41aad`.

After syncing the reviewed R16 base, the exact candidate at
`1f47208f588124f35021591909edeccbb06246a6` was checked against the same signed
0.10.0 baseline. Its local SDK record is 0.11.0 with host and minimum host
versions set to 0.111.0. Two runs returned byte-identical JSON with ten
additions, no breaks or policy errors, and input digest
`4e47ea1abafd0368f270250d047f3d79cd8cfb9499d68488ccf7d6bee0c20453`. This is
stacked source-tree evidence; it does not establish Stable publication or
release acceptance. The API additions are present in the R16 source tree, and
the author guide still requires verified Stable publication before public
installation. Fresh attempts and proof hashes are recorded in Task 01.

- The eight TypeScript additions cover Changes and ActionMenu. Both new
  protocol fields carry agent registry IDs. No manifest API was dropped.
- Manual review found only a version change in the npm manifest, new menu
  wiring and Changes aliases in the two web files, new registry ID fields
  and conversions in Go session and usage types, and transcript helpers in
  the ownership code. Check downstream unkeyed Go struct literals and method
  collisions before upgrading. No exhaustive Go compatibility claim follows.
- Packed and combined consumers passed locally. Only the combined check
  fills in draft host values in its disposable copy. Registry availability,
  host runtime behavior and release acceptance remain separate checks.

## Risks

A version bump alone can hide a removed optional method. Descriptor checks
cannot cover handwritten Go behavior. The packed proof requires the pinned
npm and public access for third-party dependencies. Missing evidence blocks
completion. No CI substitution is planned.
