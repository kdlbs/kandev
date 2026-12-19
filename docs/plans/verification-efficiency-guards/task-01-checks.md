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
    ".agents/skills/feature-workflow/references/evidence-handoff.md",
    ".agents/skills/feature-workflow/references/implementation.md",
    ".agents/skills/plan/SKILL.md",
    ".agents/skills/pr-fixup/SKILL.md",
    ".agents/skills/pr-fixup/references/waiting.md",
    ".agents/skills/pr/SKILL.md",
    ".agents/skills/push/SKILL.md",
    ".agents/skills/qa/references/ui-review.md",
    ".github/scripts/lint-harness-files.py",
    ".github/workflows/lint-harness-files.yml",
    ".pre-commit-config.yaml",
    "apps/web/e2e/README.md",
    "apps/web/e2e/global-setup.test.ts",
    "apps/web/e2e/global-setup.ts",
    "apps/web/e2e/helpers/animations.ts",
    "apps/web/e2e/helpers/mobile-task-views.ts",
    "apps/web/e2e/tests/task/mobile-task-navigation-responsiveness.spec.ts",
    "apps/web/e2e/tests/task/task-navigation-helpers.ts",
    "apps/web/e2e/scripts/host-build.py",
    "apps/web/e2e/scripts/resource-guard.sh",
    "apps/web/e2e/scripts/resource-guard.test.ts",
    "apps/web/e2e/scripts/run-e2e.sh",
    "apps/web/e2e/scripts/run-e2e.test.ts",
    "scripts/check-workflows.py",
    "scripts/git_fixture.py",
    "scripts/kdev-control.mjs",
    "scripts/kdev-control.test.mjs",
    "scripts/lint-harness-files.test.py",
    "scripts/pr-await",
    "scripts/pr-await.test.sh",
    "scripts/pr-state",
    "scripts/pr-state.test.sh",
    "scripts/verification-tools.test.py",
    "scripts/verification_format.py"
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

For the focused CI reproduction below, use existing compatible host artifacts
only when product inputs are unchanged. Otherwise build with the managed runner.

## Verification

```bash
python3 scripts/verification-tools.test.py
python3 scripts/check-workflows.py .github/workflows/lint-harness-files.yml
(cd apps/web && pnpm exec vitest run e2e/global-setup.test.ts e2e/scripts/run-e2e.test.ts e2e/scripts/resource-guard.test.ts)
node --test scripts/kdev-control.test.mjs
bash scripts/pr-state.test.sh
bash scripts/pr-await.test.sh
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/task/mobile-task-navigation-responsiveness.spec.ts --workers=1 --repeat-each=3)
```

## Verification history

Before the first integrated pass, the isolated deadline check failed and
then passed on retry. See the [original outcomes](evidence/strict-deadline.txt).
The first integrated receipt below predates the review corrections.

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
  },
  {
    "id": "checks",
    "attempt": 2,
    "verdict": "pass",
    "revision": "a74a226dd546acfe7390f5425361340a425ccd05",
    "digest": "756008a2618ff9f571245158f067f0526e0ec145870b28350e25d18294f604ad",
    "observed": "An SDK edit rebuilt both Go outputs and reused the web build. Host setup recommended build-dev and containers kept build. Workflow checks distinguished Python source from input data. The integrated suites passed.",
    "resolution": "Corrected the input sets, isolated Git fixtures, updated publication and formatting instructions and refreshed the evidence.",
    "evidence": [
      "docs/plans/verification-efficiency-guards/evidence/review-checks.txt",
      "docs/plans/verification-efficiency-guards/evidence/strict-deadline.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency-guards/evidence/review-checks.txt": "4525bf2fcda26b6be6cc9411ea440823bb9382ae31dcb0ade9064b656c188925",
      "docs/plans/verification-efficiency-guards/evidence/strict-deadline.txt": "f5d53f7c571210c163505492eb5b8e3ba95813f75fbc4d5fb1626f3d282cbb9f"
    }
  },
  {
    "id": "checks",
    "attempt": 3,
    "verdict": "pass",
    "revision": "a6fc454344188e9dd0d79f0542da49271a9bff0d",
    "digest": "f7bc8a6af91b75622e0c88ff942c48412bc965104f941b29c74b5c663fb8e3c7",
    "observed": "Mobile navigation passed three times with the drawer animation wait. Reused the prior results for unchanged tooling.",
    "resolution": "Wait for the moving drawer before tapping a task view. Preserve real touch interaction and the hidden-sheet assertion.",
    "evidence": [
      "docs/plans/verification-efficiency-guards/evidence/mobile-navigation.txt",
      "docs/plans/verification-efficiency-guards/evidence/review-checks.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency-guards/evidence/mobile-navigation.txt": "34d4ef2850e722466394d73ae3276cfc49acc26f90fe7428e42c7bb5bf8fa5a5",
      "docs/plans/verification-efficiency-guards/evidence/review-checks.txt": "4525bf2fcda26b6be6cc9411ea440823bb9382ae31dcb0ade9064b656c188925"
    }
  }
]
```
