---
id: "01-versioned-record"
specification_version: 1
title: Version saved launch settings
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-SAVED-LAUNCH-SETTINGS-001
acceptance_criteria:
  - AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.1
  - AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.2
  - AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.3
  - AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.4
  - AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.5
system_design:
  - ../../specs/platform/system-design/saved-launch-settings.md
---

# Task 01: Version saved launch settings

## Summary

Give both saved settings types a format version, a migration from legacy records
and frozen samples. Existing writers and readers keep working.

## In scope

- Move the two types and their loaders from `models.go` to `launch_settings.go`.
- Add `version`, `MarshalJSON`, one shared decoder, the 0 to 1 migration and the
  samples.
- Confirm that no compare-and-swap caller passes a re-encoded record as the
  expected value.

## Out of scope

- Rewriting stored rows, and any launch behavior (task 02).

## Acceptance

1. All six records are saved with version 1. Records without a version load with
   the same model, mode and options.
2. Adding, removing or renaming a JSON field without a new version fails a test.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/launch_settings.go",
    "apps/backend/internal/task/models/launch_settings_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/models/testdata/launch_settings/v0.expected.json",
    "apps/backend/internal/task/models/testdata/launch_settings/v0.json",
    "apps/backend/internal/task/models/testdata/launch_settings/v1.expected.json",
    "apps/backend/internal/task/models/testdata/launch_settings/v1.json",
    "apps/backend/internal/task/repository/sqlite/launch_settings_store_test.go",
    "docs/decisions/2026-12-25-versioned-launch-settings.md"
  ],
  "scenarios": [
    {
      "id": "frozen-samples",
      "ac": [
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.2",
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.3",
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.4"
      ],
      "owner": "01-versioned-record",
      "setup": "Frozen samples for formats 0 and 1, including the historical string map.",
      "action": "Load each sample, encode a fully populated record and compare the JSON field sets.",
      "expected": "Every sample loads as expected. The encoding equals the v1 sample, which also decodes into the unversioned struct shape with the same values.",
      "check": "TestLaunchSettingsFrozenSamples and TestLaunchSettingsFormatIsPinned",
      "surfaces": []
    },
    {
      "id": "stored-records",
      "ac": [
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.1",
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.2"
      ],
      "owner": "01-versioned-record",
      "setup": "A SQLite database with a task seed and unversioned rows written as raw JSON.",
      "action": "Create the first session, update provider settings and overrides, then read the raw JSON.",
      "expected": "Written records carry version 1 and untouched records stay unversioned. UpdateSessionRuntimeConfig replaces the raw legacy value on its first attempt. A legacy digest matches its value before this change, and a typed version 1 seed matches its stored form.",
      "check": "TestLaunchSettingsStoreStampsVersion and TestLaunchSettingsDigestIsStable",
      "surfaces": []
    },
    {
      "id": "unusual-versions",
      "ac": [
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.5"
      ],
      "owner": "01-versioned-record",
      "setup": "Both record types with a newer, negative, fractional and text version, a version without settings, a zero value, and a string map with a version key.",
      "action": "Load each record, and encode the zero value.",
      "expected": "Known settings load for every version. Version-only records report no settings, no version key becomes an option, and the zero value encodes as version 1 only.",
      "check": "TestLaunchSettingsUnusualVersions",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is a compare-and-swap that stops matching after encoding
adds the version. Check it with stored legacy JSON.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/models ./internal/task/repository/... ./internal/task/service -count=1 -run 'LaunchSettings|RuntimeConfig|PublicMetadata')
git diff --check
```

## Files likely touched

The files in the scenario inputs.

## Dependencies

None.

## Risks

Code that marshals these types for comparison sees the added field. Check the
workflow preview callers.

## Parallelism

`sequential`

## Inputs

Design sections "Record format" and "Frozen samples".

## Results

```json
[
  {
    "id": "frozen-samples",
    "attempt": 1,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "a6470f40716b4e10f9a881ff72da607cc6bb77882d5182fadd1e0005d6616a1c",
    "observed": "Formats 0 and 1 load with the expected model, mode, and options; reads re-encode as the exact pinned format 1 shape, which remains readable as the old unversioned struct.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/01-versioned-record-go-test.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/01-versioned-record-go-test.log": "498512a0d16e07d645cd23f518e7aec41cbdbd873d86d08a84dd8bd9ef3840f6"
    },
    "verdict": "pass"
  },
  {
    "id": "frozen-samples",
    "attempt": 2,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "12625301d59e277bfe03ac5e4ca509076acde4dfa5c34c8919fd859bd93964e3",
    "observed": "The versioned-record regression passed: legacy and version 1 frozen samples load with the expected values, and the encoded shape matches the pinned version 1 sample.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-versioned-record-go-test.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-versioned-record-go-test.log": "72ac446b11394cdcdbcfafb5b3a4bb271ff4e72c3e3648c448d865ca6b94b886"
    },
    "verdict": "pass",
    "resolution": "Reran the saved-record regressions after the shared implementation and design inputs changed."
  },
  {
    "id": "stored-records",
    "attempt": 1,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "a6470f40716b4e10f9a881ff72da607cc6bb77882d5182fadd1e0005d6616a1c",
    "observed": "SQLite readback shows version 1 on all six typed records. A legacy runtime record upgrades on its first raw-value compare-and-swap while an untouched legacy override stays unversioned.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/01-versioned-record-go-test.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/01-versioned-record-go-test.log": "498512a0d16e07d645cd23f518e7aec41cbdbd873d86d08a84dd8bd9ef3840f6"
    },
    "verdict": "pass"
  },
  {
    "id": "stored-records",
    "attempt": 2,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "12625301d59e277bfe03ac5e4ca509076acde4dfa5c34c8919fd859bd93964e3",
    "observed": "SQLite persistence and digest regressions passed. Version 1 is stamped on typed writes, and legacy raw JSON compare-and-swap behavior remains stable.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-versioned-record-go-test.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-versioned-record-go-test.log": "72ac446b11394cdcdbcfafb5b3a4bb271ff4e72c3e3648c448d865ca6b94b886"
    },
    "verdict": "pass",
    "resolution": "Reran the saved-record regressions after the shared implementation and design inputs changed."
  },
  {
    "id": "unusual-versions",
    "attempt": 1,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "a6470f40716b4e10f9a881ff72da607cc6bb77882d5182fadd1e0005d6616a1c",
    "observed": "Newer, negative, fractional, text, and zero versions retain recognized settings; version-only records are empty, historical version keys are not options, and zero values encode as version 1 only.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/01-versioned-record-go-test.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/01-versioned-record-go-test.log": "498512a0d16e07d645cd23f518e7aec41cbdbd873d86d08a84dd8bd9ef3840f6"
    },
    "verdict": "pass"
  },
  {
    "id": "unusual-versions",
    "attempt": 2,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "12625301d59e277bfe03ac5e4ca509076acde4dfa5c34c8919fd859bd93964e3",
    "observed": "The version parser regression passed for unusual and zero versions; known settings are preserved and version metadata is not exposed as an option.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-versioned-record-go-test.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-versioned-record-go-test.log": "72ac446b11394cdcdbcfafb5b3a4bb271ff4e72c3e3648c448d865ca6b94b886"
    },
    "verdict": "pass",
    "resolution": "Reran the saved-record regressions after the shared implementation and design inputs changed."
  },
  {
    "id": "frozen-samples",
    "attempt": 3,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "2ab25459b407a4666594aee764ede6d4ecc666c46fff1afbb277182eb392aee6",
    "observed": "The versioned-record regression passed: legacy and version 1 frozen samples load with the expected values, and the encoded shape matches the pinned version 1 sample.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-versioned-record-go-test.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-versioned-record-go-test.log": "72ac446b11394cdcdbcfafb5b3a4bb271ff4e72c3e3648c448d865ca6b94b886"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after declaring the saved-settings decision document as a task input; code and tests were unchanged."
  },
  {
    "id": "stored-records",
    "attempt": 3,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "2ab25459b407a4666594aee764ede6d4ecc666c46fff1afbb277182eb392aee6",
    "observed": "SQLite persistence and digest regressions passed. Version 1 is stamped on typed writes, and legacy raw JSON compare-and-swap behavior remains stable.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-versioned-record-go-test.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-versioned-record-go-test.log": "72ac446b11394cdcdbcfafb5b3a4bb271ff4e72c3e3648c448d865ca6b94b886"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after declaring the saved-settings decision document as a task input; code and tests were unchanged."
  },
  {
    "id": "unusual-versions",
    "attempt": 3,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "2ab25459b407a4666594aee764ede6d4ecc666c46fff1afbb277182eb392aee6",
    "observed": "The version parser regression passed for unusual and zero versions; known settings are preserved and version metadata is not exposed as an option.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-versioned-record-go-test.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-versioned-record-go-test.log": "72ac446b11394cdcdbcfafb5b3a4bb271ff4e72c3e3648c448d865ca6b94b886"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after declaring the saved-settings decision document as a task input; code and tests were unchanged."
  },
  {
    "id": "frozen-samples",
    "attempt": 4,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "86f3c5788741ed0d9a8582d89b2c7884e28766a3dd5ca120a7a4977ee6072f97",
    "observed": "Legacy and version 1 records load with expected values; encoded reads match the frozen version 1 shape.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/models-repository-service-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/models-repository-service-final.log": "d051f2a7d1a0a7cc4d240cccc421c05ee5b08aa7801d57930108dc76f9436def"
    },
    "verdict": "pass",
    "resolution": "Reran record compatibility checks after implementation and review fixes changed shared inputs."
  },
  {
    "id": "stored-records",
    "attempt": 4,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "86f3c5788741ed0d9a8582d89b2c7884e28766a3dd5ca120a7a4977ee6072f97",
    "observed": "Typed persistence and legacy compare-and-swap behavior pass across the task model, repository and service regression set.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/models-repository-service-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/models-repository-service-final.log": "d051f2a7d1a0a7cc4d240cccc421c05ee5b08aa7801d57930108dc76f9436def"
    },
    "verdict": "pass",
    "resolution": "Reran persistence checks after implementation and review fixes changed shared inputs."
  },
  {
    "id": "unusual-versions",
    "attempt": 4,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "86f3c5788741ed0d9a8582d89b2c7884e28766a3dd5ca120a7a4977ee6072f97",
    "observed": "Zero, negative, fractional, text and newer versions retain the documented parsing behavior without exposing metadata as an option.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/models-repository-service-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/models-repository-service-final.log": "d051f2a7d1a0a7cc4d240cccc421c05ee5b08aa7801d57930108dc76f9436def"
    },
    "verdict": "pass",
    "resolution": "Reran unusual-version checks after implementation and review fixes changed shared inputs."
  },
  {
    "id": "frozen-samples",
    "attempt": 5,
    "revision": "f647fca0070d052e8306174443f2bf4d30563ba6 (documentation fixup working tree)",
    "digest": "f9a9d0b2da346223f6e543d26c4377d5aedce9ef60b3201fde70f114bab70430",
    "observed": "Format 0 and 1 frozen records load, and encoded version 1 JSON matches the pinned sample.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-f647-paperwork/01-model-repository-service.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-f647-paperwork/01-model-repository-service.log": "119a6820bff071139f9015ed8176f051e2fb74ccbf239afff8bf1e3ba248e5a7"
    },
    "verdict": "pass",
    "resolution": "Reran task-01 compatibility regressions after the linked specification and plan matrix changed."
  },
  {
    "id": "stored-records",
    "attempt": 5,
    "revision": "f647fca0070d052e8306174443f2bf4d30563ba6 (documentation fixup working tree)",
    "digest": "f9a9d0b2da346223f6e543d26c4377d5aedce9ef60b3201fde70f114bab70430",
    "observed": "SQLite write/readback and raw legacy digest compare-and-swap behavior pass with version 1 stamping.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-f647-paperwork/01-model-repository-service.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-f647-paperwork/01-model-repository-service.log": "119a6820bff071139f9015ed8176f051e2fb74ccbf239afff8bf1e3ba248e5a7"
    },
    "verdict": "pass",
    "resolution": "Reran task-01 compatibility regressions after the linked specification and plan matrix changed."
  },
  {
    "id": "unusual-versions",
    "attempt": 5,
    "revision": "f647fca0070d052e8306174443f2bf4d30563ba6 (documentation fixup working tree)",
    "digest": "f9a9d0b2da346223f6e543d26c4377d5aedce9ef60b3201fde70f114bab70430",
    "observed": "Newer and invalid versions preserve known settings; version metadata stays out of options, and zero values encode as version 1.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-f647-paperwork/01-model-repository-service.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-f647-paperwork/01-model-repository-service.log": "119a6820bff071139f9015ed8176f051e2fb74ccbf239afff8bf1e3ba248e5a7"
    },
    "verdict": "pass",
    "resolution": "Reran task-01 compatibility regressions after the linked specification and plan matrix changed."
  }
]
```
