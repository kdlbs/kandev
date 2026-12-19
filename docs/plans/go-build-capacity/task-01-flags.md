---
id: "01-flags"
specification_version: 1
title: "Preserve Go flags across local checks"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-GO-RETENTION-002
acceptance_criteria:
  - AC-SYSTEM-PAGE-GO-RETENTION-002.1
system_design:
  - ../../specs/system-page/system-design/go-cache-retention.md
---

# Preserve Go flags across local checks

## Summary

Resolve flags before lint exports defaults. Keep the two-tree reuse probe isolated and preserve caller wrappers. Document precedence and overrides.

## In scope

Deliver the scenarios below using disposable fixtures and the listed integration points.

## Out of scope

Live maintenance, shared cache deletion during verification, platform-wide flags and rendered UI.

## Acceptance

- ChangedGoLintTest.test_effective_flags records one wrapper, the selected package limit and explicit trimpath preference without executing flag contents.
- go-cache-reuse.test.sh observes equal export paths and IDs before editing, invalidation after editing and actual wrapper invocation.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".pre-commit-config.yaml",
    "Makefile",
    "TOOLING-GUIDANCE.md",
    "apps/backend/Makefile",
    "scripts/go-cache-reuse.test.sh",
    "scripts/lint-go-changed",
    "scripts/lint-go-changed.test.py",
    "scripts/resolve-go-lint-base"
  ],
  "scenarios": [
    {
      "id": "flag-precedence",
      "ac": [
        "AC-SYSTEM-PAGE-GO-RETENTION-002.1"
      ],
      "owner": "01-flags",
      "setup": "Use isolated GOENV and a recording tool wrapper, then repeat with explicit process overrides and quoted values",
      "action": "Run the staged lint hook and inspect child arguments",
      "expected": "ChangedGoLintTest.test_effective_flags records one wrapper, the selected package limit and explicit trimpath preference without executing flag contents",
      "check": "python3 scripts/lint-go-changed.test.py\nbash scripts/go-cache-reuse.test.sh",
      "surfaces": []
    },
    {
      "id": "reuse",
      "ac": [
        "AC-SYSTEM-PAGE-GO-RETENTION-002.1"
      ],
      "owner": "01-flags",
      "setup": "Two identical fixture trees share a private cache and recording wrapper",
      "action": "Build and test both, edit one source and repeat",
      "expected": "go-cache-reuse.test.sh observes equal export paths and IDs before editing, invalidation after editing and actual wrapper invocation",
      "check": "python3 scripts/lint-go-changed.test.py\nbash scripts/go-cache-reuse.test.sh",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Retain the command output and independent
observations for each scenario. Cover the failure described under Risks.
These are nonvisual checks.

```bash
python3 scripts/lint-go-changed.test.py
bash scripts/go-cache-reuse.test.sh
```

## Files likely touched

- `scripts/lint-go-changed`
- `scripts/lint-go-changed.test.py`
- `scripts/go-cache-reuse.test.sh`
- `scripts/resolve-go-lint-base`
- `apps/backend/Makefile`
- `Makefile`
- `TOOLING-GUIDANCE.md`
- `.pre-commit-config.yaml`

## Dependencies

None

## Risks

Replacing GOFLAGS silently drops admission controls. Include empty flags and a failing go env probe.

## Parallelism

sequential

## Inputs

Use the linked design and the scenario fixtures above. Preserve existing
safety and cancellation tests alongside new coverage.

## Results

```json
[
  {
    "id": "flag-precedence",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "464f3faea77fc4493879ae742ec33cdd01fb7ee62093d3a2b395e1541b780415",
    "observed": "ChangedGoLintTest.test_effective_flags and the staged hook wrapper tests pass: process GOFLAGS win, go env GOFLAGS is parsed with Go quoted-split rules, explicit -trimpath=false is preserved, missing -trimpath and -p are appended once, empty flags and a failing go env probe fail visibly or use defaults as required.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/01-flag-precedence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/01-flag-precedence.txt": "0fdb61f3ea158af5af873b271a3a184bdd82e35dab26325a2cb9f3264f45c229"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "464f3faea77fc4493879ae742ec33cdd01fb7ee62093d3a2b395e1541b780415",
    "observed": "go-cache-reuse.test.sh observes identical export paths and build IDs across two fixture trees sharing a private GOCACHE, invalidates the build ID after a source edit, and confirms the caller tool wrapper is invoked with -trimpath as a command flag.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/01-reuse.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/01-reuse.txt": "5068e95fc79c34c558cd85a2fd80c3b292d27903f8b48c2f67e2123a914fa48a"
    },
    "verdict": "pass"
  },
  {
    "id": "flag-precedence",
    "attempt": 2,
    "revision": "4bc62fd9d98c807efca7c49d0a7cf2229269d7d2 (working tree)",
    "digest": "4d382ce78923002f77c712ccbcc99ca8c69fea6ff89776c21cda6942b43de7e8",
    "resolution": "Review correction re-run: reuse probe now preserves inherited GOFLAGS and encodes the tool wrapper path; lint-flag behavior rechecked unchanged.",
    "observed": "ChangedGoLintTest.test_effective_flags passes all 12 tests: process GOFLAGS win, go env GOFLAGS uses Go quoted-split parsing, explicit -trimpath=false is preserved, missing -trimpath and -p are appended once, and failing go env probes remain visible.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/01-flag-precedence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/01-flag-precedence.txt": "30c66d1dae1f6908b89b41af36b2aec33827db7b56887153357b0d6a708a7b4c"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse",
    "attempt": 2,
    "revision": "4bc62fd9d98c807efca7c49d0a7cf2229269d7d2 (working tree)",
    "digest": "4d382ce78923002f77c712ccbcc99ca8c69fea6ff89776c21cda6942b43de7e8",
    "resolution": "Review corrections verified: inherited GOFLAGS and wrapper path encoding with a spaced TMPDIR.",
    "observed": "go-cache-reuse.test.sh passes with a spaced temporary path and inherited GOFLAGS: identical export paths and build IDs before editing, invalidation after editing, and the quoted -toolexec wrapper is invoked with -trimpath as a command flag.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/01-reuse.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/01-reuse.txt": "892a320fb4908d722f5baed9d4a79057cda90a7c779274c6e87e7ec991f1f053"
    },
    "verdict": "pass"
  }
]
```
