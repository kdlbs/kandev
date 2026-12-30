---
id: "01-format"
specification_version: 1
title: "Validate portable browser archives"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-UI-ONLY-001
acceptance_criteria:
  - AC-PLUGINS-UI-ONLY-001.1
  - AC-PLUGINS-UI-ONLY-001.2
system_design:
  - ../../specs/plugins/system-design/ui-only.md
---

# Task 01: Validate portable browser archives

## Summary

Build and verify the exact profile while leaving production admission closed. Reuse manifest validation and pkgtar with a distinct positive branch.

## In scope

Add strict presence checks, canonical entry validation, both packing modes and verifier expected-kind handling. Preserve raw member metadata through validation. Exercise isolated extraction via a dedicated verified UI path. Keep generic Install and registration closed to this kind until 02 routes it safely.

## Out of scope

Service state, trust and browser imports.

## Acceptance

- A valid archive round trips with identical manifest and JS on both packing paths. Invalid inputs leave no extracted files.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "pluginsdk/sdk-release.json",
    "apps/packages/plugin-sdk/package.json",
    "apps/packages/plugin-sdk/sdk-release.json",
    "apps/backend/cmd/plugin-pack/pack_umask_test.go",
    "apps/backend/cmd/plugin-pack/pack.go",
    "apps/backend/cmd/plugin-pack/pack_test.go",
    "apps/backend/cmd/plugin-package-verify/main.go",
    "apps/backend/cmd/plugin-package-verify/main_test.go",
    "apps/backend/internal/plugins/manifest/manifest.go",
    "apps/backend/internal/plugins/manifest/validate.go",
    "apps/backend/internal/plugins/manifest/runtime.go",
    "apps/backend/internal/plugins/manifest/min_version_policy.go",
    "apps/backend/internal/plugins/manifest/manifest_test.go",
    "apps/backend/internal/plugins/manifest/themes_test.go",
    "apps/backend/internal/plugins/pkgtar/pkgtar.go",
    "apps/backend/internal/plugins/pkgtar/pkgtar_test.go",
    "apps/backend/cmd/plugin-pack/links_unix.go",
    "apps/backend/cmd/plugin-pack/links_windows.go",
    "apps/backend/cmd/plugin-pack/links_other.go",
    "apps/backend/internal/plugins/manifest/ui_only.go",
    "apps/backend/internal/plugins/manifest/ui_only_test.go",
    "apps/backend/internal/plugins/pkgtar/ui_only.go",
    "apps/backend/internal/plugins/pkgtar/ui_only_test.go",
    "apps/backend/internal/plugins/pkgtar/themes.go",
    "apps/backend/internal/plugins/pkgtar/theme_test.go",
    "apps/backend/internal/plugins/pkgtar/pkgtartest/pkgtartest.go",
    "apps/backend/internal/plugins/manifest/semver.go"
  ],
  "scenarios": [
    {
      "id": "portable",
      "owner": "01-format",
      "ac": [
        "AC-PLUGINS-UI-ONLY-001.1"
      ],
      "setup": "Use a test floor and a minimal registering JS package plus malformed copies.",
      "action": "Pack normally and platform-only, verify kind, extract privately. Try absent entry, links, duplicate digest, changed bytes, extra server file, traversal, runtime, capabilities, null kind and too-low minimum.",
      "expected": "Both valid modes produce the same file set and checksums. Every invalid case fails at its relevant boundary before execution.",
      "check": "TestUIOnlyProfile in manifest/ui_only_test.go and TestUIOnlyArchive in pack_test.go, pkgtar/ui_only_test.go and verifier main_test.go. Retain case output, member hashes and empty failure destinations.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "legacy",
      "owner": "01-format",
      "ac": [
        "AC-PLUGINS-UI-ONLY-001.2"
      ],
      "setup": "Use existing managed, theme, remote and static manifest fixtures and a binary with a missing foreign executable.",
      "action": "Remove the discriminator and host binary independently. Compare host extraction against full Verify and check existing profiles.",
      "expected": "No implicit UI-only admission. Verify rejects missing declarations' files, Install permits only the existing foreign omission. Other profile results match base.",
      "check": "TestUIOnlyLegacyMatrix in pkgtar/ui_only_test.go plus existing TestInstall_LegacyMultiPlatformPackageMayOmitForeignExecutable and TestValidate_RejectsManagedManifestWithNoExecutables. Record verdict by profile.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run from the root with the [plan prerequisites](plan.md#tests).
A platform-only filter could hide a server payload. Put an undeclared server binary beside the valid entry and require rejection before filtering.
Nonvisual. Retain verbose per-case results and independent readback.
Keep private evidence per attempt with fixture hashes, revision and verdict.

```bash
set -e
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./cmd/plugin-pack ./cmd/plugin-package-verify ./internal/plugins/manifest ./internal/plugins/pkgtar -run 'Test(UIOnly|Pack_PlatformOnly|Validate_Managed|Validate_RejectsManaged|Verify_|Install_(LegacyMultiPlatform|MissingHostPlatform)|ExpectedKind|RunVerifies)')
```

## Files likely touched

- `apps/backend/cmd/plugin-pack/pack.go`
- `apps/backend/cmd/plugin-pack/pack_test.go`
- `apps/backend/cmd/plugin-package-verify/main.go`
- `apps/backend/cmd/plugin-package-verify/main_test.go`
- `apps/backend/internal/plugins/manifest/manifest.go`
- `apps/backend/internal/plugins/manifest/validate.go`
- `apps/backend/internal/plugins/manifest/runtime.go`
- `apps/backend/internal/plugins/manifest/min_version_policy.go`
- `apps/backend/internal/plugins/manifest/manifest_test.go`
- `apps/backend/internal/plugins/pkgtar/pkgtar.go`
- `apps/backend/internal/plugins/pkgtar/pkgtar_test.go`

## Dependencies

None.

## Risks

A platform-only filter could hide a server payload. Put an undeclared server binary beside the valid entry and require rejection before filtering.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/plugins/requirements/ui-only.md) and
[design](../../specs/plugins/system-design/ui-only.md) for the IDs above.
Include any additional wiring and fixtures in scenario inputs before proof.

## Results

Ran the Verification command above and the same four packages without the
test filter on the local uncommitted changes over the recorded revision.
The input digest includes new files. The archive checks are nonvisual.

Before implementation, the same packages with `-run TestUIOnly` accepted
unknown kinds, treated the portable manifest as remote and required a host
executable for platform-only packing. The explicit profile and the isolated
test floor resolved those failures. A subsequent focused
`-run TestUIOnlySourceLinks` in `./cmd/plugin-pack` exposed a hard-linked
source passing as regular. The opened-file link count check fixed it.
Both regressions passed in the final run. Production admission stays closed.

```json
[
  {
    "id": "portable",
    "attempt": 1,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "786d744d625b03702bf42d33c737af9f5b54cfcd26fcdda24fe8381739e5c6e3",
    "observed": "Both modes yielded identical archives and extracted bytes with the injected 9.0.0 floor. The verifier distinguished ui-only from plugin and theme. Invalid members and digests left empty destinations. Unset floor, unknown or older host, registration and generic installation refused the profile.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/command",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/sources.sha256",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/green.log",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/packages.log",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/red.log",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/links-red.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/command": "fb62a6427df18abeefd95ddb94616f84361752f485260443c8ea960b4a0adb4c",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/sources.sha256": "ac9f322a4e7a83fb4afd54ef2410eef061b4c35ff0811d7e77c6d24e134d0bd9",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/green.log": "c5345e1274c8cebe3f5f96d1a235d7d998967e151ec613cbacc025aa0f19b36d",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/packages.log": "27f0b43759bf0fe443f1a368cef94566c7ea45dab43d134fa7d4d5577bcd2d0e",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/red.log": "02d689c96bebaa5e15845ae08404a31b8e61b74a447e0722ce1a07bde79bc6b9",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/links-red.log": "c4ba9c222ad1db35e2eef9eaed5159bf2d04cf1738ad282db4234647023a5e9c"
    },
    "verdict": "pass"
  },
  {
    "id": "legacy",
    "attempt": 1,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "e650d936e2f63467c408ec68bec7de277aa5b215c24a69cf557f32ca7ee18104",
    "observed": "The filtered suite passed. The unfiltered manifest suite failed TestThemeProfileFieldDecisions because PackageKind lacked an explicit decision.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/pre-theme/packages.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/pre-theme/packages.log": "12a5979aa2b928483b5d9e8196bcd00839a76c5dd9f07de08e46cef412119291"
    },
    "verdict": "fail"
  },
  {
    "id": "legacy",
    "attempt": 2,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "786d744d625b03702bf42d33c737af9f5b54cfcd26fcdda24fe8381739e5c6e3",
    "observed": "Managed and theme archives verified and installed. Remote and static manifests inspected successfully but stayed outside archive installation. Missing kind did not infer UI-only. Missing host failed. A missing declared foreign executable failed full verification and passed host installation.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/command",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/sources.sha256",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/green.log",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/packages.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/command": "fb62a6427df18abeefd95ddb94616f84361752f485260443c8ea960b4a0adb4c",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/sources.sha256": "ac9f322a4e7a83fb4afd54ef2410eef061b4c35ff0811d7e77c6d24e134d0bd9",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/green.log": "c5345e1274c8cebe3f5f96d1a235d7d998967e151ec613cbacc025aa0f19b36d",
      "~/.cache/kdev-control/runs/6215-08dfcd52/01/packages.log": "27f0b43759bf0fe443f1a368cef94566c7ea45dab43d134fa7d4d5577bcd2d0e"
    },
    "verdict": "pass",
    "resolution": "Recorded PackageKind as denied in the exhaustive theme field test and reran both commands."
  },
  {
    "id": "portable",
    "attempt": 2,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "d9ed470ecaabeb5a7846ef794f4acc0bf0b1ee97b047881ae8aa5835cb93001e",
    "observed": "Both packing modes round-tripped the injected profile. A 255-byte basename worked. Longer and reserved names, truncated member padding, missing EOF blocks and bad gzip checksums failed without extraction. Extra complete zero blocks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A04.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated4",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red",
      "~/.cache/kdev-control/runs/6215-round2-a/format4",
      "~/.cache/kdev-control/runs/6215-round2-a/format4focused"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A04.sha256": "b59fb1ea0b59f589f8926358753edd4481c9a630def7d05016506c94fe7f8522",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated4": "9e4520404331e10a4c9aa5c9a32b502abea50ed548428e6c1ac98edd5a1687f0",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red": "28d81529078f2a73fe74ab090ec6a4b5fbda41c84fcabb7e53a51570619fe608",
      "~/.cache/kdev-control/runs/6215-round2-a/format4": "8b96dc6cef7e59ef3ab298be2baa9297a012dba6ed95da42f95bd55be543b1e8",
      "~/.cache/kdev-control/runs/6215-round2-a/format4focused": "77b388f8a0d0f884799cacf967b4a83c44a1d4c0599ad5555625791117ff9683"
    },
    "verdict": "pass",
    "resolution": "Refreshed after correcting portable names, tar termination, legacy manifest links and archive replacement."
  },
  {
    "id": "legacy",
    "attempt": 3,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "d9ed470ecaabeb5a7846ef794f4acc0bf0b1ee97b047881ae8aa5835cb93001e",
    "observed": "The managed, theme, remote and static profile matrix passed. Confined legacy manifest links worked in both modes. Escapes failed and the prior archive remained intact. The unchanged managed fixture was exercised alongside the UI-only install.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A04.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated4",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red",
      "~/.cache/kdev-control/runs/6215-round2-a/format4",
      "~/.cache/kdev-control/runs/6215-round2-a/format4focused",
      "~/.cache/kdev-control/runs/6215-round2-a/history4",
      "~/.cache/kdev-control/runs/6215-round2-a/run4.py",
      "~/.cache/kdev-control/runs/6215-round2-a/old/kandev"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A04.sha256": "b59fb1ea0b59f589f8926358753edd4481c9a630def7d05016506c94fe7f8522",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated4": "9e4520404331e10a4c9aa5c9a32b502abea50ed548428e6c1ac98edd5a1687f0",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red": "28d81529078f2a73fe74ab090ec6a4b5fbda41c84fcabb7e53a51570619fe608",
      "~/.cache/kdev-control/runs/6215-round2-a/format4": "8b96dc6cef7e59ef3ab298be2baa9297a012dba6ed95da42f95bd55be543b1e8",
      "~/.cache/kdev-control/runs/6215-round2-a/format4focused": "77b388f8a0d0f884799cacf967b4a83c44a1d4c0599ad5555625791117ff9683",
      "~/.cache/kdev-control/runs/6215-round2-a/history4": "e3e75bcf3f439f1cf0e6061c3ceb48a6a9eb94ead373dafc33df3d0ce89cee4e",
      "~/.cache/kdev-control/runs/6215-round2-a/run4.py": "e7b3d3440bcd78e33ddac7fb45a4d342ea65b4edb47661282e5d057280fcb55e",
      "~/.cache/kdev-control/runs/6215-round2-a/old/kandev": "a9ebe51ea30fe0c2dc8ec8a94b50e1696491b553e5f7e63644734434f7529252"
    },
    "verdict": "pass",
    "resolution": "Refreshed after correcting portable names, tar termination, legacy manifest links and archive replacement."
  },
  {
    "id": "portable",
    "attempt": 3,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "e14407b1faf9a8ad9ad6b45caa08caf614dd605b4651e28c18667999978734b7",
    "observed": "Both packing modes round-tripped the injected profile. A 255-byte basename worked. Longer and reserved names, truncated member padding, missing EOF blocks and bad gzip checksums failed without extraction. Extra complete zero blocks passed. Orphan PAX metadata failed verification and extraction whether or not a terminator followed it.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A06.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated5",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated6",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-red",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-green",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-red",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-green",
      "~/.cache/kdev-control/runs/6215-round2-a/format6",
      "~/.cache/kdev-control/runs/6215-round2-a/format6focused"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A06.sha256": "382b0476b6a1e374a3488b26c2e213c55f926fb055b2bba12303077cb285b1f2",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated5": "40c576767431f22dc60945bc4f1eeff8d1b3ffcc05f12f8797f7f5957a564b25",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated6": "e5f809ea9a15bd9725a2c994e25035d6fd405d2441321eb502c1a70454b88c84",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red": "28d81529078f2a73fe74ab090ec6a4b5fbda41c84fcabb7e53a51570619fe608",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-red": "b8101b0bd5eccd17c54852b9bf9a518a3d8576437326788b8cf63b0344ec35a9",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-green": "d67ac9bee11b99394476e9e4b400cb2750d5aecd73b45d09de0a09b0b95b1b64",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-red": "28795b0ab7b9ac00907ec24df5effde22f558e68f77d76a204013a695c8aa8b6",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-green": "dc411b200223d70ced56dd1e650c5bd06107913a2f4e517b5f697e1e890ac432",
      "~/.cache/kdev-control/runs/6215-round2-a/format6": "b85fd986dbaaadbc514ff02a9981ec7db4aa5555c73b53e1d25bfa90292ad0df",
      "~/.cache/kdev-control/runs/6215-round2-a/format6focused": "1395ce307889025bf0df55d47a419c755c72fb793438eba3e8454228a556ab4e"
    },
    "verdict": "pass",
    "resolution": "Refreshed after rejecting orphan tar metadata and correcting in-tree repacking and output permissions. Fresh installed trials use the host built after the tar correction."
  },
  {
    "id": "legacy",
    "attempt": 4,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "e14407b1faf9a8ad9ad6b45caa08caf614dd605b4651e28c18667999978734b7",
    "observed": "The managed, theme, remote and static profile matrix passed. Confined legacy manifest links worked in both modes. Escapes failed and the prior archive remained intact. Repacking under umask 077 omitted the previous archive, preserved required members and existing output permissions, and kept new output private. The unchanged managed fixture was exercised alongside the UI-only install.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A06.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated5",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated6",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-red",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-green",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-red",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-green",
      "~/.cache/kdev-control/runs/6215-round2-a/format6",
      "~/.cache/kdev-control/runs/6215-round2-a/format6focused",
      "~/.cache/kdev-control/runs/6215-round2-a/history5",
      "~/.cache/kdev-control/runs/6215-round2-a/run5.py",
      "~/.cache/kdev-control/runs/6215-round2-a/old/kandev"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A06.sha256": "382b0476b6a1e374a3488b26c2e213c55f926fb055b2bba12303077cb285b1f2",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated5": "40c576767431f22dc60945bc4f1eeff8d1b3ffcc05f12f8797f7f5957a564b25",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated6": "e5f809ea9a15bd9725a2c994e25035d6fd405d2441321eb502c1a70454b88c84",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red": "28d81529078f2a73fe74ab090ec6a4b5fbda41c84fcabb7e53a51570619fe608",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-red": "b8101b0bd5eccd17c54852b9bf9a518a3d8576437326788b8cf63b0344ec35a9",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-green": "d67ac9bee11b99394476e9e4b400cb2750d5aecd73b45d09de0a09b0b95b1b64",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-red": "28795b0ab7b9ac00907ec24df5effde22f558e68f77d76a204013a695c8aa8b6",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-green": "dc411b200223d70ced56dd1e650c5bd06107913a2f4e517b5f697e1e890ac432",
      "~/.cache/kdev-control/runs/6215-round2-a/format6": "b85fd986dbaaadbc514ff02a9981ec7db4aa5555c73b53e1d25bfa90292ad0df",
      "~/.cache/kdev-control/runs/6215-round2-a/format6focused": "1395ce307889025bf0df55d47a419c755c72fb793438eba3e8454228a556ab4e",
      "~/.cache/kdev-control/runs/6215-round2-a/history5": "fc1104f4399378df5c456e23cf767e8cbbcb7c3fd35de478b08d4d907d2ae975",
      "~/.cache/kdev-control/runs/6215-round2-a/run5.py": "9199bf40d7decc3a52ec198354a2ba0f127a0db9a1ccb080830e37af2335d298",
      "~/.cache/kdev-control/runs/6215-round2-a/old/kandev": "a9ebe51ea30fe0c2dc8ec8a94b50e1696491b553e5f7e63644734434f7529252"
    },
    "verdict": "pass",
    "resolution": "Refreshed after rejecting orphan tar metadata and correcting in-tree repacking and output permissions. Fresh installed trials use the host built after the tar correction."
  },
  {
    "id": "portable",
    "attempt": 4,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "ac397f907eee899cb8756d7f86b77516f15281e560c63c1d8a142610675595a0",
    "observed": "Both packing modes round-tripped the injected profile. A 255-byte basename worked. Longer and reserved names, truncated member padding, missing EOF blocks and bad gzip checksums failed without extraction. Extra complete zero blocks passed. Orphan PAX metadata failed verification and extraction whether or not a terminator followed it.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A09.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins10-all",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-plugins",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-boot",
      "~/.cache/kdev-control/runs/6215-round2-a/format9focused",
      "~/.cache/kdev-control/runs/6215-round2-a/packer8",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-red",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-green",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-red",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-green",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-red-both",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-green"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A09.sha256": "fca436b000fb59b59d50df85c875f666a8a0f6421bc5b94acbd42cd703868266",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins10-all": "f154c563c68bfb58855cc6eb5b4d87eeb65020438b5a7a761a4ef2403c104d46",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-plugins": "4f12a31c3aadc457220df1f329790f61ad16e0d4457263d1fc6d1a5d09f071f9",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-boot": "6153f2589ddea6b9f2ceaaa15e52788febe48c375841cffad2b1457396fd2bc2",
      "~/.cache/kdev-control/runs/6215-round2-a/format9focused": "b3ae9e1426f20e16bf0ddc9e6914455b7b7804cdf62f8cb5738d23dd79c2f6bd",
      "~/.cache/kdev-control/runs/6215-round2-a/packer8": "dabb12834981e8408fc12a3bb300c4fd96b3af47e50dc96a9241c0e796e1bea8",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red": "28d81529078f2a73fe74ab090ec6a4b5fbda41c84fcabb7e53a51570619fe608",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-red": "b8101b0bd5eccd17c54852b9bf9a518a3d8576437326788b8cf63b0344ec35a9",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-green": "d67ac9bee11b99394476e9e4b400cb2750d5aecd73b45d09de0a09b0b95b1b64",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-red": "28795b0ab7b9ac00907ec24df5effde22f558e68f77d76a204013a695c8aa8b6",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-green": "dc411b200223d70ced56dd1e650c5bd06107913a2f4e517b5f697e1e890ac432",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-red-both": "64b42772434ee5d1d29aa5e0e8e4bf3e0df21314a6da48a4dc5ccc8855748852",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-green": "65f084a73d2938736182a345d533dac329d27754429b0572305f3dbbcd04d9da"
    },
    "verdict": "pass",
    "resolution": "Refreshed against frozen A09 after fixing final uninstall journal recovery and zero-value Service nil guards; all archive and packer files remain identical to A08."
  },
  {
    "id": "legacy",
    "attempt": 5,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "ac397f907eee899cb8756d7f86b77516f15281e560c63c1d8a142610675595a0",
    "observed": "The managed, theme, remote and static profile matrix passed. Confined legacy manifest links worked in both modes. Escapes failed and the prior archive remained intact. Repacking under umask 077 omitted the previous archive, preserved required members and existing output permissions, kept new output private, preserved declared stylesheet bytes, and handled symlink-plus-parent destination aliases and case-variant output names. Native case-insensitive storage runtime testing is unavailable on Linux. The unchanged managed fixture was exercised alongside the UI-only install.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A09.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins10-all",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-plugins",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-boot",
      "~/.cache/kdev-control/runs/6215-round2-a/format9focused",
      "~/.cache/kdev-control/runs/6215-round2-a/packer8",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-red",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-green",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-red",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-green",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-red-both",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-green"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A09.sha256": "fca436b000fb59b59d50df85c875f666a8a0f6421bc5b94acbd42cd703868266",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins10-all": "f154c563c68bfb58855cc6eb5b4d87eeb65020438b5a7a761a4ef2403c104d46",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-plugins": "4f12a31c3aadc457220df1f329790f61ad16e0d4457263d1fc6d1a5d09f071f9",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated10-boot": "6153f2589ddea6b9f2ceaaa15e52788febe48c375841cffad2b1457396fd2bc2",
      "~/.cache/kdev-control/runs/6215-round2-a/format9focused": "b3ae9e1426f20e16bf0ddc9e6914455b7b7804cdf62f8cb5738d23dd79c2f6bd",
      "~/.cache/kdev-control/runs/6215-round2-a/packer8": "dabb12834981e8408fc12a3bb300c4fd96b3af47e50dc96a9241c0e796e1bea8",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red": "28d81529078f2a73fe74ab090ec6a4b5fbda41c84fcabb7e53a51570619fe608",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-red": "b8101b0bd5eccd17c54852b9bf9a518a3d8576437326788b8cf63b0344ec35a9",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-green": "d67ac9bee11b99394476e9e4b400cb2750d5aecd73b45d09de0a09b0b95b1b64",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-red": "28795b0ab7b9ac00907ec24df5effde22f558e68f77d76a204013a695c8aa8b6",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-green": "dc411b200223d70ced56dd1e650c5bd06107913a2f4e517b5f697e1e890ac432",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-red-both": "64b42772434ee5d1d29aa5e0e8e4bf3e0df21314a6da48a4dc5ccc8855748852",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-green": "65f084a73d2938736182a345d533dac329d27754429b0572305f3dbbcd04d9da"
    },
    "verdict": "pass",
    "resolution": "Refreshed against frozen A09 after fixing final uninstall journal recovery and zero-value Service nil guards; all archive and packer files remain identical to A08."
  },
  {
    "id": "portable",
    "attempt": 5,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "7881e2cd86e745419f55b3dd858925864ee8b7288fcea22b4750cbaa0071a561",
    "observed": "Both packing modes round-tripped the injected profile. A 255-byte basename worked. Longer and reserved names, truncated member padding, nonzero inter-member alignment padding (TestUIOnlyInterMemberPadding), missing EOF blocks and bad gzip checksums failed without extraction. Extra complete zero blocks passed. Orphan PAX metadata failed verification and extraction whether or not a terminator followed it.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A10.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins11-all",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated11-plugins",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated11-boot",
      "~/.cache/kdev-control/runs/6215-round2-a/pr6281-red-pkgtar",
      "~/.cache/kdev-control/runs/6215-round2-a/format11focused",
      "~/.cache/kdev-control/runs/6215-round2-a/packer8",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-red",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-green",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-red",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-green",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-red-both",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-green"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A10.sha256": "1a2a1524844a0b5e5744f422cf02e87eae4f551be79b2f43a0e32f275e6d04ef",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins11-all": "c1ebdc52fa56def1bdfcc32e99f4152ed5aa98a298d0f0e0b5ab76ef2eac7127",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated11-plugins": "e7f3d1ce7c8cc48d81a998bcd2296f02a3d61f315325a21e3aef2fe415001e05",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated11-boot": "1364e2394ff5bf64c026d44814d7985a63b29d3f908bbbdacdea1eaed76da6d1",
      "~/.cache/kdev-control/runs/6215-round2-a/pr6281-red-pkgtar": "1e706085fcfa9bddad2f83cfe1c5de4e6420132b29b60e8b719a9d54b5ea37d5",
      "~/.cache/kdev-control/runs/6215-round2-a/format11focused": "df0f9507065114cc66fd15dbf294e80b8b72925fbd15166539f4ededd2a42be5",
      "~/.cache/kdev-control/runs/6215-round2-a/packer8": "dabb12834981e8408fc12a3bb300c4fd96b3af47e50dc96a9241c0e796e1bea8",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red": "28d81529078f2a73fe74ab090ec6a4b5fbda41c84fcabb7e53a51570619fe608",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-red": "b8101b0bd5eccd17c54852b9bf9a518a3d8576437326788b8cf63b0344ec35a9",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-green": "d67ac9bee11b99394476e9e4b400cb2750d5aecd73b45d09de0a09b0b95b1b64",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-red": "28795b0ab7b9ac00907ec24df5effde22f558e68f77d76a204013a695c8aa8b6",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-green": "dc411b200223d70ced56dd1e650c5bd06107913a2f4e517b5f697e1e890ac432",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-red-both": "64b42772434ee5d1d29aa5e0e8e4bf3e0df21314a6da48a4dc5ccc8855748852",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-green": "65f084a73d2938736182a345d533dac329d27754429b0572305f3dbbcd04d9da"
    },
    "verdict": "pass",
    "resolution": "Refreshed against frozen A10 after adding streaming inter-member tar alignment padding verification (Greptile r5062468935; pr6281-red-pkgtar -> format11focused)."
  },
  {
    "id": "legacy",
    "attempt": 6,
    "revision": "541bf02107880d4de5260bfc8061e718392d781d",
    "digest": "7881e2cd86e745419f55b3dd858925864ee8b7288fcea22b4750cbaa0071a561",
    "observed": "The managed, theme, remote and static profile matrix passed. Confined legacy manifest links worked in both modes. Escapes failed and the prior archive remained intact. Repacking under umask 077 omitted the previous archive, preserved required members and existing output permissions, kept new output private, preserved declared stylesheet bytes, and handled symlink-plus-parent destination aliases and case-variant output names. Native case-insensitive storage runtime testing is unavailable on Linux. The unchanged managed fixture was exercised alongside the UI-only install.",
    "evidence": [
      "~/.cache/kdev-control/runs/6215-round2-a/A10.sha256",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins11-all",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated11-plugins",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated11-boot",
      "~/.cache/kdev-control/runs/6215-round2-a/pr6281-red-pkgtar",
      "~/.cache/kdev-control/runs/6215-round2-a/format11focused",
      "~/.cache/kdev-control/runs/6215-round2-a/packer8",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-red",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-green",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-red",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-green",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-red-both",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-green"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6215-round2-a/A10.sha256": "1a2a1524844a0b5e5744f422cf02e87eae4f551be79b2f43a0e32f275e6d04ef",
      "~/.cache/kdev-control/runs/6215-round2-a/plugins11-all": "c1ebdc52fa56def1bdfcc32e99f4152ed5aa98a298d0f0e0b5ab76ef2eac7127",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated11-plugins": "e7f3d1ce7c8cc48d81a998bcd2296f02a3d61f315325a21e3aef2fe415001e05",
      "~/.cache/kdev-control/runs/6215-round2-a/integrated11-boot": "1364e2394ff5bf64c026d44814d7985a63b29d3f908bbbdacdea1eaed76da6d1",
      "~/.cache/kdev-control/runs/6215-round2-a/pr6281-red-pkgtar": "1e706085fcfa9bddad2f83cfe1c5de4e6420132b29b60e8b719a9d54b5ea37d5",
      "~/.cache/kdev-control/runs/6215-round2-a/format11focused": "df0f9507065114cc66fd15dbf294e80b8b72925fbd15166539f4ededd2a42be5",
      "~/.cache/kdev-control/runs/6215-round2-a/packer8": "dabb12834981e8408fc12a3bb300c4fd96b3af47e50dc96a9241c0e796e1bea8",
      "~/.cache/kdev-control/runs/6215-round2-a/corrections-red": "28d81529078f2a73fe74ab090ec6a4b5fbda41c84fcabb7e53a51570619fe608",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-red": "b8101b0bd5eccd17c54852b9bf9a518a3d8576437326788b8cf63b0344ec35a9",
      "~/.cache/kdev-control/runs/6215-round2-a/orphan-green": "d67ac9bee11b99394476e9e4b400cb2750d5aecd73b45d09de0a09b0b95b1b64",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-red": "28795b0ab7b9ac00907ec24df5effde22f558e68f77d76a204013a695c8aa8b6",
      "~/.cache/kdev-control/runs/6215-round2-a/repack-green": "dc411b200223d70ced56dd1e650c5bd06107913a2f4e517b5f697e1e890ac432",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-red-both": "64b42772434ee5d1d29aa5e0e8e4bf3e0df21314a6da48a4dc5ccc8855748852",
      "~/.cache/kdev-control/runs/6215-round2-a/protected-green": "65f084a73d2938736182a345d533dac329d27754429b0572305f3dbbcd04d9da"
    },
    "verdict": "pass",
    "resolution": "Refreshed against frozen A10 after adding streaming inter-member tar alignment padding verification (Greptile r5062468935; pr6281-red-pkgtar -> format11focused)."
  },
{"id":"portable","attempt":6,"revision":"dfd7904c71007191a3ce5de6a23209dd56beb34d","digest":"9f33d67a1d1229a8d030ea7e9330946aeed7bc1a7d3e4def831f58d8c2cf4497","observed":"The pack, verifier, manifest and archive packages passed. The new metadata case failed on the merge tree, then passed with confined long-path metadata and strict rejection of unrelated headers. Closed policy, padding, links and caps remained covered.","evidence":["/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/archive-final.log","/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/archive-metadata-red.log","/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/archive-green.log","/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/go-lint-final.log","/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/tested-inputs.sha256"],"verdict":"pass","resolution":"Fresh evidence on 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053 with only the UI-only feature delta.","sha256":{"/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/archive-final.log":"f0fdd68760df131c3bbdb7d2df2fbc47111e003953e8cfbf529be95bfc6ee005","/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/archive-metadata-red.log":"48388801128be8c94b1db62bd70a7c46ac73023a1714bc5df23dde44f0c43170","/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/archive-green.log":"720e11fe91eb5273ff604f1638c2a427f619ebdf53ff2acf1602d89009283fcd","/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/go-lint-final.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47","/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/tested-inputs.sha256":"a69b4a39873bd974ca3b546dde4c890f0fb0aea193f7bfaf525e37bfeaea6d32"}},
{"id":"legacy","attempt":7,"revision":"dfd7904c71007191a3ce5de6a23209dd56beb34d","digest":"9f33d67a1d1229a8d030ea7e9330946aeed7bc1a7d3e4def831f58d8c2cf4497","observed":"Managed, theme, remote, static, missing-host and undiscriminated archives passed the existing profile matrix. Legacy host-only extraction and registry policies passed their package tests. Current main package limits are retained.","evidence":["/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/archive-final.log","/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/focused-final.log","/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/scope.txt"],"verdict":"pass","resolution":"Fresh evidence on 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053 with only the UI-only feature delta.","sha256":{"/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/archive-final.log":"f0fdd68760df131c3bbdb7d2df2fbc47111e003953e8cfbf529be95bfc6ee005","/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/focused-final.log":"3cbcf292a77c13534c8bde5c934ea4b0361a6e0b446f976b91662e26d9076500","/root/.cache/kdev-control/runs/6215-a-main.SAQfxA/scope.txt":"38df1a8a5c66916b03839afc2870fc8e13c6a72c9a45ee3d9161dc8a3c14f9ad"}},
{"id":"portable","attempt":7,"revision":"bdaf8df51adc5b3df9a48404dbdeaac99705dc05","digest":"2d14b2323b365f5e224b452bc39e73fa8828b1d4410289b0caa13942234474d5","observed":"Portable manifest, packer and verifier tests passed with closed production admission and the existing archive limits.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/format-go-r3.log","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/closed-production.log"],"verdict":"pass","resolution":"Revalidated the coordinator-approved fixture and layout correction against 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053.","sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/format-go-r3.log":"19d268eb71be9e1480f488111f3376a0065dd93221285e09b92d47aa6a675765","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/closed-production.log":"81b048ac93eb86347620fa875e64013660aa80fcffca353ed384a1e9f1cbc52c"}},
{"id":"legacy","attempt":8,"revision":"bdaf8df51adc5b3df9a48404dbdeaac99705dc05","digest":"2d14b2323b365f5e224b452bc39e73fa8828b1d4410289b0caa13942234474d5","observed":"Existing managed, theme, remote and static profile checks passed. Both deterministic managed fixtures passed registry verification and repeated builds matched byte for byte.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/format-go-r3.log","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/managed-verifier-final.log","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/host-build-reuse.log"],"verdict":"pass","resolution":"Revalidated the coordinator-approved fixture and layout correction against 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053.","sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/format-go-r3.log":"19d268eb71be9e1480f488111f3376a0065dd93221285e09b92d47aa6a675765","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/managed-verifier-final.log":"e7e264047b34db476f20dc2d229666e5adfdd0298884a088cd45ed5ccd85d6f8","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/host-build-reuse.log":"ae78b5b03563e582fa76cbc6d6d945bc75deaff03ff8693e23a6ef22365ba54c"}},
{"id":"portable","attempt":8,"revision":"39436c0abdb41240df2d002e1746c572b13492bb","digest":"28402b34e6b76ac16e737bc8dac0ffa9d53f3591b536a21a9b98f49d60b92977","observed":"UI-only packaging and metadata limits passed. The ordinary binary excludes the test policy and remains byte-identical after the E2E build.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-final.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/binary-separation.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/closed-production.log"],"verdict":"pass","resolution":"Revalidated the corrected plugin package against 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-final.log":"147e0a51d03c6ffa65ac5a30cacd897f6d07cbe8852045e708ca2fef88b30f71","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/binary-separation.log":"75ef169cac63ec157d276f90dd7a3a5f0963390546d114dc6bfe89c6f90a2e4d","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/closed-production.log":"d6b43b62db9d3a90c48634f72b3e042f2e5fc681fd5a01c5ca376ce0b95319db"}},
{"id":"legacy","attempt":9,"revision":"39436c0abdb41240df2d002e1746c572b13492bb","digest":"28402b34e6b76ac16e737bc8dac0ffa9d53f3591b536a21a9b98f49d60b92977","observed":"Managed manifests used relative and absolute confined symlinks in both pack modes. Outside targets were rejected, failed writes kept the existing archive, and subprocess umasks 022 and 077 preserved output creation and replacement permissions. Both generated archives passed registry verification and repeated builds matched.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-final.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/managed-verifier-final.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-red.log"],"verdict":"pass","resolution":"Revalidated the corrected plugin package against 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-final.log":"147e0a51d03c6ffa65ac5a30cacd897f6d07cbe8852045e708ca2fef88b30f71","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/managed-verifier-final.log":"e7e264047b34db476f20dc2d229666e5adfdd0298884a088cd45ed5ccd85d6f8","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-red.log":"790d55b1900c33af2f8fed05d87cb372270a446361c90a7ab4b7e30798f3ce9a"}},
{"id":"portable","attempt":9,"revision":"ffaa1fc6f2dd21498a3f4d25410c335bc7b8385f","digest":"bf21c72aede5ea85450beb5323a89f01205d8280b843631479d78f32962a6d91","observed":"UI-only packaging and metadata limits passed. The ordinary binary excludes the test policy and remains byte-identical after the E2E build. The 0.13.0 SDK metadata passed the additive guard, manifest compatibility and packed Go and npm consumer checks. Both host baseline fields are null.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-final.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/binary-separation.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/closed-production.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/guard-committed.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-typecheck.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/manifest-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/go-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-contract-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/consumer-smoke.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/web-sdk-contract.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-source-scope.log"],"verdict":"pass","resolution":"Rebound the prior host proof after verifying the metadata-only SDK delta and checking the packed 0.13.0 candidate.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-final.log":"147e0a51d03c6ffa65ac5a30cacd897f6d07cbe8852045e708ca2fef88b30f71","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/binary-separation.log":"75ef169cac63ec157d276f90dd7a3a5f0963390546d114dc6bfe89c6f90a2e4d","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/closed-production.log":"d6b43b62db9d3a90c48634f72b3e042f2e5fc681fd5a01c5ca376ce0b95319db","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/guard-committed.log":"e60b89663d3bc6c95b54b9fc3cb04fa57760e019867c31fd7c35f390c3c5c4ef","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-typecheck.log":"064fc261a2a599ea20c64453dbf6e396795af836e45f8a6ada5d1e9d843ede9a","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/manifest-tests.log":"32b2cdd8d373fe40f82dde40bf1f6bf97b3a934b244f9a122825e5117e8fd180","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-tests.log":"e1297749c9ddf37e5e050aa7d5ca01c2cd888c30d0508e8edb5f9ed07d70156a","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/go-tests.log":"5972e899dd55f5098ce1b621aa2108bf53e7ae232a4c8c4d9ff2feedff46e68f","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-contract-tests.log":"8729bfc3fe47bf987aa3c699f9664c22cf1e761da95d5164aa656cd23c8fae21","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/consumer-smoke.log":"32e38e8e7f053fbe4beda5d0d23e24e575e13b4357eac3bb1e2099ee63d755a9","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/web-sdk-contract.log":"c5142b9f941bfade9433b6cbe71f5037c558680331450fd8cccdc7383790b208","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-source-scope.log":"6ad582a5afef64ea51ac2925183d0a2582d611d6b944b5c150590170fe09c58c"}},
{"id":"legacy","attempt":10,"revision":"ffaa1fc6f2dd21498a3f4d25410c335bc7b8385f","digest":"bf21c72aede5ea85450beb5323a89f01205d8280b843631479d78f32962a6d91","observed":"Managed manifests used relative and absolute confined symlinks in both pack modes. Outside targets were rejected, failed writes kept the existing archive, and subprocess umasks 022 and 077 preserved output creation and replacement permissions. Both generated archives passed registry verification and repeated builds matched. The 0.13.0 SDK metadata passed the additive guard, manifest compatibility and packed Go and npm consumer checks. Both host baseline fields are null.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-final.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/managed-verifier-final.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-red.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/guard-committed.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-typecheck.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/manifest-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/go-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-contract-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/consumer-smoke.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/web-sdk-contract.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-source-scope.log"],"verdict":"pass","resolution":"Rebound the prior host proof after verifying the metadata-only SDK delta and checking the packed 0.13.0 candidate.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-final.log":"147e0a51d03c6ffa65ac5a30cacd897f6d07cbe8852045e708ca2fef88b30f71","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/managed-verifier-final.log":"e7e264047b34db476f20dc2d229666e5adfdd0298884a088cd45ed5ccd85d6f8","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-red.log":"790d55b1900c33af2f8fed05d87cb372270a446361c90a7ab4b7e30798f3ce9a","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/guard-committed.log":"e60b89663d3bc6c95b54b9fc3cb04fa57760e019867c31fd7c35f390c3c5c4ef","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-typecheck.log":"064fc261a2a599ea20c64453dbf6e396795af836e45f8a6ada5d1e9d843ede9a","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/manifest-tests.log":"32b2cdd8d373fe40f82dde40bf1f6bf97b3a934b244f9a122825e5117e8fd180","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-tests.log":"e1297749c9ddf37e5e050aa7d5ca01c2cd888c30d0508e8edb5f9ed07d70156a","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/go-tests.log":"5972e899dd55f5098ce1b621aa2108bf53e7ae232a4c8c4d9ff2feedff46e68f","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-contract-tests.log":"8729bfc3fe47bf987aa3c699f9664c22cf1e761da95d5164aa656cd23c8fae21","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/consumer-smoke.log":"32e38e8e7f053fbe4beda5d0d23e24e575e13b4357eac3bb1e2099ee63d755a9","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/web-sdk-contract.log":"c5142b9f941bfade9433b6cbe71f5037c558680331450fd8cccdc7383790b208","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-source-scope.log":"6ad582a5afef64ea51ac2925183d0a2582d611d6b944b5c150590170fe09c58c"}},
{"id":"portable","attempt":10,"revision":"e78e5263d576db1d2c88d0d6fdc2ae6ac8081472","digest":"3e6085ac0f3094a04898371168e12d88bc644af0849d991d9f19c28769ec34a4","observed":"UI-only packaging and metadata limits passed. The ordinary binary excludes the test policy and remains byte-identical after the E2E build. The 0.13.0 SDK metadata passed the additive guard, manifest compatibility and packed Go and npm consumer checks. Both host baseline fields are null. The portable package still verifies before writing to its reserved staging destination. The normal and platform-only pack round trips, rejected archives and theme archive limit checks passed with both Go tag sets.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-final.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/binary-separation.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/closed-production.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/guard-committed.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-typecheck.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/manifest-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/go-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-contract-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/consumer-smoke.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/web-sdk-contract.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-source-scope.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5,e2e_ui_only.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/focused-go.sh","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/source-commit.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/changed-lint.log"],"verdict":"pass","resolution":"Rechecked the reserved extraction path in the archive and pack suites. Reused the prior SDK and ordinary binary proof.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-final.log":"147e0a51d03c6ffa65ac5a30cacd897f6d07cbe8852045e708ca2fef88b30f71","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/binary-separation.log":"75ef169cac63ec157d276f90dd7a3a5f0963390546d114dc6bfe89c6f90a2e4d","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/closed-production.log":"d6b43b62db9d3a90c48634f72b3e042f2e5fc681fd5a01c5ca376ce0b95319db","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/guard-committed.log":"e60b89663d3bc6c95b54b9fc3cb04fa57760e019867c31fd7c35f390c3c5c4ef","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-typecheck.log":"064fc261a2a599ea20c64453dbf6e396795af836e45f8a6ada5d1e9d843ede9a","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/manifest-tests.log":"32b2cdd8d373fe40f82dde40bf1f6bf97b3a934b244f9a122825e5117e8fd180","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-tests.log":"e1297749c9ddf37e5e050aa7d5ca01c2cd888c30d0508e8edb5f9ed07d70156a","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/go-tests.log":"5972e899dd55f5098ce1b621aa2108bf53e7ae232a4c8c4d9ff2feedff46e68f","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-contract-tests.log":"8729bfc3fe47bf987aa3c699f9664c22cf1e761da95d5164aa656cd23c8fae21","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/consumer-smoke.log":"32e38e8e7f053fbe4beda5d0d23e24e575e13b4357eac3bb1e2099ee63d755a9","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/web-sdk-contract.log":"c5142b9f941bfade9433b6cbe71f5037c558680331450fd8cccdc7383790b208","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-source-scope.log":"6ad582a5afef64ea51ac2925183d0a2582d611d6b944b5c150590170fe09c58c","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5.log":"408ef6817f80d7d204b96dfa25af5c0b136c3cb9015f08c5b0a47e2841bc67c9","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5,e2e_ui_only.log":"3c8ab143080b8bd78921e144871abd7cfcecf5e2ccd4e9c368c258567d79c1b3","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/focused-go.sh":"924fdad8690f3f815a1e1b9380c2680fe3c554e58c54b6dc05166d33d766c556","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/source-commit.log":"35e8189e27c628310d89720ae4c1bcb8db1f7be58d4be7a2eb1c89394149cb4a","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/changed-lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"}},
{"id":"legacy","attempt":11,"revision":"e78e5263d576db1d2c88d0d6fdc2ae6ac8081472","digest":"3e6085ac0f3094a04898371168e12d88bc644af0849d991d9f19c28769ec34a4","observed":"Managed manifests used relative and absolute confined symlinks in both pack modes. Outside targets were rejected, failed writes kept the existing archive, and subprocess umasks 022 and 077 preserved output creation and replacement permissions. Both generated archives passed registry verification and repeated builds matched. The 0.13.0 SDK metadata passed the additive guard, manifest compatibility and packed Go and npm consumer checks. Both host baseline fields are null. Managed archive validation and legacy host selection passed with both Go tag sets. The package staging change is confined to the portable profile.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-final.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/managed-verifier-final.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-red.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/guard-committed.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-typecheck.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/manifest-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/go-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-contract-tests.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/consumer-smoke.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/web-sdk-contract.log","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-source-scope.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5,e2e_ui_only.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/focused-go.sh","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/source-commit.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/changed-lint.log"],"verdict":"pass","resolution":"Rechecked the reserved extraction path in the archive and pack suites. Reused the prior SDK and ordinary binary proof.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-final.log":"147e0a51d03c6ffa65ac5a30cacd897f6d07cbe8852045e708ca2fef88b30f71","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/managed-verifier-final.log":"e7e264047b34db476f20dc2d229666e5adfdd0298884a088cd45ed5ccd85d6f8","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/go-red.log":"790d55b1900c33af2f8fed05d87cb372270a446361c90a7ab4b7e30798f3ce9a","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/guard-committed.log":"e60b89663d3bc6c95b54b9fc3cb04fa57760e019867c31fd7c35f390c3c5c4ef","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-typecheck.log":"064fc261a2a599ea20c64453dbf6e396795af836e45f8a6ada5d1e9d843ede9a","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/manifest-tests.log":"32b2cdd8d373fe40f82dde40bf1f6bf97b3a934b244f9a122825e5117e8fd180","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/frontend-tests.log":"e1297749c9ddf37e5e050aa7d5ca01c2cd888c30d0508e8edb5f9ed07d70156a","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/go-tests.log":"5972e899dd55f5098ce1b621aa2108bf53e7ae232a4c8c4d9ff2feedff46e68f","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-contract-tests.log":"8729bfc3fe47bf987aa3c699f9664c22cf1e761da95d5164aa656cd23c8fae21","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/consumer-smoke.log":"32e38e8e7f053fbe4beda5d0d23e24e575e13b4357eac3bb1e2099ee63d755a9","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/web-sdk-contract.log":"c5142b9f941bfade9433b6cbe71f5037c558680331450fd8cccdc7383790b208","/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/sdk-source-scope.log":"6ad582a5afef64ea51ac2925183d0a2582d611d6b944b5c150590170fe09c58c","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5.log":"408ef6817f80d7d204b96dfa25af5c0b136c3cb9015f08c5b0a47e2841bc67c9","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5,e2e_ui_only.log":"3c8ab143080b8bd78921e144871abd7cfcecf5e2ccd4e9c368c258567d79c1b3","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/focused-go.sh":"924fdad8690f3f815a1e1b9380c2680fe3c554e58c54b6dc05166d33d766c556","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/source-commit.log":"35e8189e27c628310d89720ae4c1bcb8db1f7be58d4be7a2eb1c89394149cb4a","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/changed-lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"}}
]
```
