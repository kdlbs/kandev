---
id: 01-checks
specification_version: 1
title: Validate build reuse and delivery checks
status: done
wave: 1
plan: plan.md
depends_on: []
finishes_after: []
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-015
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-016
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-015.4
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-016.3
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-016.4
---

# Validate build reuse and delivery checks

Exercise the managed runner and checked smoke commands, validate edited
workflows and follow a simulated PR through promotion. Inspect the associated
skill guidance for permission boundaries and low-resource handling.
No product UI changes or hosted provider writes are required.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".agents/skills/control-kandev/SKILL.md",
    ".agents/skills/e2e/SKILL.md",
    ".agents/skills/e2e/references/resource-safety.md",
    ".agents/skills/feature-workflow/references/ci.md",
    ".agents/skills/feature-workflow/references/delivery.md",
    ".agents/skills/feature-workflow/references/implementation.md",
    ".agents/skills/plan/SKILL.md",
    ".agents/skills/pr-fixup/SKILL.md",
    ".agents/skills/pr-fixup/references/waiting.md",
    ".agents/skills/pr/SKILL.md",
    ".agents/skills/push/SKILL.md",
    ".agents/skills/qa/references/ui-review.md",
    ".github/workflows/lint-harness-files.yml",
    ".pre-commit-config.yaml",
    "apps/web/e2e/README.md",
    "apps/web/e2e/scripts/host-build.py",
    "apps/web/e2e/scripts/resource-guard.sh",
    "apps/web/e2e/scripts/run-e2e.sh",
    "scripts/check-workflows.py",
    "scripts/kdev-control.mjs",
    "scripts/kdev-control.test.mjs",
    "scripts/pr-await",
    "scripts/pr-await.test.sh",
    "scripts/pr-state",
    "scripts/pr-state.test.sh",
    "scripts/verification-tools.test.py"
  ],
  "scenarios": [
    {
      "id": "checks",
      "owner": "01-checks",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-015.4",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-016.3",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-016.4"
      ],
      "setup": "Disposable Git checkouts, fake build tools and provider responses",
      "action": "Exercise input and output changes, disk pressure, invalid workflows, draft state and delayed checks.",
      "expected": "Incompatible artifacts rebuild, unsafe builds and invalid YAML stop, and late reviewer holds block delivery.",
      "check": "Run the verification block and inspect the exit status of each suite.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
python3 scripts/verification-tools.test.py
python3 scripts/check-workflows.py .github/workflows/lint-harness-files.yml
(cd apps/web && pnpm exec vitest run e2e/scripts/run-e2e.test.ts e2e/scripts/resource-guard.test.ts)
node --test scripts/kdev-control.test.mjs
bash scripts/pr-state.test.sh
bash scripts/pr-await.test.sh
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

```json
[
  {
    "id": "checks",
    "attempt": 1,
    "verdict": "pass",
    "revision": "2414ef406edbf9efdad0f32394a96f1385e61e52",
    "digest": "6d31048d9110fdd3e09e1648d97194451a66430da9df280eeff75340b1dd2910",
    "observed": "Build reuse, resource guards, workflow validation and PR delivery regressions passed. The initial strict deadline timing failure passed on rerun and in the integrated suite.",
    "resolution": "Added opt-in host receipts, build space checks, workflow validation and bounded post-ready monitoring.",
    "evidence": [
      "docs/plans/verification-efficiency-guards/evidence/verification.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency-guards/evidence/verification.txt": "f4a37380b4d9a596e558132779a24a57399a22851cbe2344a412473c13b29782"
    }
  }
]
```
