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
Exclude new runtime APIs, release mutations, CI changes and UI work.
R05 is stacked on R16 #6246, which includes R06 #6244. The comparison
assesses a candidate locally. Publication of SDK artifacts stays with Stable.

## Technical approach

Add `scripts/pluginsdk/check-contract.mjs` beside `sync-record.mjs`.
Use the SDK package's TypeScript resolution, Buf FILE checks and existing
`planSDKRelease`. Compare directly against tagged sources to avoid maintaining
another schema. Reuse packed consumer cases without extending historical
release fixtures. All checks are local and nonvisual.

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
acceptance remain pending. The verified baseline is pluginsdk/v0.10.0,
peeled to a7cdfb9b4da941f5ae7008bbde3943a733da85f0. Its signed receipt matches the
canonical record digest. Refresh the pair when selecting another release.

## Verification results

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
