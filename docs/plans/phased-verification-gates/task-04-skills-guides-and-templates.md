---
id: "04-skills-guides-and-templates"
specification_version: 1
title: "Align spec, plan and workflow skills, guides and templates"
status: done
wave: 2
depends_on: []
finishes_after:
  - "01-plan-gates-and-diagnostics"
  - "02-review-carryover-and-delivery"
  - "03-control-capabilities-and-contention"
plan: plan.md
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-013
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-015
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-013.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-013.2
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-015.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-015.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Align spec, plan and workflow skills, guides and templates

## Summary

Update `/spec`, `/plan`, `/feature-workflow` (and references), `/planner-orchestration`, `/spec-driven-development`, `docs/specs/guide/`, and `docs/specs/templates/` so behavior-vs-evidence separation, phased scenario fields, `depends_on` vs `finishes_after` preference, blocker exhaustion, planner dependency reconsideration, failed-gate non-signaling, and reviewer-only correction loops are documented in one consistent voice within all harness and specification budgets.

## In scope

- Update `.agents/skills/spec/SKILL.md`, `docs/specs/guide/requirements.md`, `docs/specs/templates/requirement.md`, and `docs/specs/templates/system-design.md` to separate observable behavior from verification evidence and flag unavailable external prerequisites early.
- Update `.agents/skills/plan/SKILL.md` and `docs/specs/guide/plans-and-work-orders.md` with the phased scenario contract (`phase`, `prerequisites`, `owner`, `blocking_gate`, `verification_kind`, mandatory `approval`), `finishes_after` preference, and no-silent-waiver / no-new-credential rules.
- Update `.agents/skills/planner-orchestration/SKILL.md`, `.agents/skills/spec-driven-development/SKILL.md`, `.agents/skills/feature-workflow/SKILL.md`, and `.agents/skills/feature-workflow/references/{analysis,implementation,review,review-report,delivery,evidence-handoff}.md` for blocker Resume + scope-wide continuation, planner dependency reconsideration via authorized existing channels, cross-session decision reconciliation, failed implementation gate non-signaling, reviewer-only corrections, and `--phase delivery` verification.

## Out of scope

- Product code, workflow settings, `scripts/plan.py`, `scripts/review-handoff.py`, and `scripts/kdev-control.mjs`.
- Creating custom role-agent files or changing single-session model policy.

## Acceptance

- Every touched skill, reference, guide and template stays within `.github/scripts/lint-harness-files.py --all` line/word/byte budgets and `scripts/lint-spec-files.py --all` size limits.
- All documented CLI commands, flags, JSON fields and gate rules match the finalized implementations in orders `01`, `02` and `03`.
- Behavior-vs-evidence separation, blocker exhaustion, planner reconsideration, failed-gate non-signaling and reviewer-only approval rules are unambiguous with no contradictory legacy wording.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".agents/skills/spec/SKILL.md",
    ".agents/skills/plan/SKILL.md",
    ".agents/skills/feature-workflow/SKILL.md",
    ".agents/skills/feature-workflow/references/analysis.md",
    ".agents/skills/feature-workflow/references/implementation.md",
    ".agents/skills/feature-workflow/references/review.md",
    ".agents/skills/feature-workflow/references/review-report.md",
    ".agents/skills/feature-workflow/references/delivery.md",
    ".agents/skills/feature-workflow/references/evidence-handoff.md",
    ".agents/skills/planner-orchestration/SKILL.md",
    ".agents/skills/spec-driven-development/SKILL.md",
    "docs/specs/guide/requirements.md",
    "docs/specs/guide/plans-and-work-orders.md",
    "docs/specs/templates/requirement.md",
    "docs/specs/templates/system-design.md"
  ],
  "scenarios": [
    {
      "id": "authoring-behavior-vs-evidence",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-013.1",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-013.2"
      ],
      "owner": "04-skills-guides-and-templates",
      "setup": "Inspect updated spec/plan skills, guides and templates against docs/specs/spec-lint.json and .github/scripts/lint-harness-files.py rules.",
      "action": "Run specification catalog validation, specification lint and harness lint, and verify documented scenario keys, dependency gates, versioned-to-legacy evidence rules and deferral-approval rules against scripts/plan.py.",
      "expected": "All spec and harness linters pass with zero violations. Templates and guides clearly separate behavior from phased evidence, explain both dependency gate behaviors, preserve legacy-only status/checklist handling, and forbid silent waivers or new credentials.",
      "check": "python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all && python3 .github/scripts/lint-harness-files.py --all",
      "surfaces": []
    },
    {
      "id": "workflow-blocker-and-gate-rules",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-015.1",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-015.2"
      ],
      "owner": "04-skills-guides-and-templates",
      "setup": "Inspect updated planner-orchestration, spec-driven-development and feature-workflow skills and references after orders 01-03 land.",
      "action": "Run harness linter tests and cross-check every documented plan.py and review-handoff.py invocation and gate rule against the implemented CLIs.",
      "expected": "Harness linter unit tests and full repo harness lint pass. Guidance consistently directs Resume+proof on blockers, continuing independent ready orders, planner dependency reconsideration, no signaling on failed implementation gates, and reviewer-only approval on corrections.",
      "check": "python3 scripts/lint-harness-files.test.py && python3 .github/scripts/lint-harness-files.py --all",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest-risk failure: documentation drifts from actual `plan.py` / `review-handoff.py` flags or exceeds a harness line/byte budget or spec byte limit. Run all spec and harness linters from repository root after orders `01`–`03` finish.

```bash
set -e
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `.agents/skills/spec/SKILL.md`
- `.agents/skills/plan/SKILL.md`
- `.agents/skills/feature-workflow/SKILL.md`
- `.agents/skills/feature-workflow/references/analysis.md`
- `.agents/skills/feature-workflow/references/implementation.md`
- `.agents/skills/feature-workflow/references/review.md`
- `.agents/skills/feature-workflow/references/review-report.md`
- `.agents/skills/feature-workflow/references/delivery.md`
- `.agents/skills/feature-workflow/references/evidence-handoff.md`
- `.agents/skills/planner-orchestration/SKILL.md`
- `.agents/skills/spec-driven-development/SKILL.md`
- `docs/specs/guide/requirements.md`
- `docs/specs/guide/plans-and-work-orders.md`
- `docs/specs/templates/requirement.md`
- `docs/specs/templates/system-design.md`

## Dependencies

`finishes_after`: `01-plan-gates-and-diagnostics`, `02-review-carryover-and-delivery`, `03-control-capabilities-and-contention` (drafting can proceed locally, while finalization waits for the finalized CLI contracts).

## Risks

Growing `SKILL.md` or guide files past line/byte caps can fail CI; keep wording crisp and move detailed examples to existing references.

## Parallelism

`sequential` (closes after `01`, `02`, `03` finish).

## Inputs

- [Verification workflows system design](../../specs/platform/system-design/verification-workflows.md)
- Finalized CLI flags and JSON shapes from `01`, `02`, `03`

## Results

Review-correction revalidation: Reran the specification, documentation and harness checks after the linked system design identity clarification; all authoring guidance and CLI references remain valid.

This order changes guidance and templates only; no product behavior changed, so rendered UI checks do not apply. The test-value gate did not justify adding phrase-matching tests. I checked the documented scenario fields and gates against `scripts/plan.py` and the review report contract against `scripts/review-handoff.py`; CLI help confirms `--phase {plan,implement,delivery}`, `--base`, `--report` and `--json`.

All guide and template edits pass the harness and spec budgets. The catalog reports 504 decisions and 2338 specifications. No requirement or system-design criterion changed in this order.

Round-5 review correction: refreshed all scenario proof after the linked system-design clarification. Review readiness is recomputed from validated package-scoped evidence; matching cross-package IDs do not satisfy an external Review prerequisite. Both dependency types block and recover after hosted proof; same-package Review-only evidence and delivery-only Review readiness remain valid. The TDD red cases, passing regressions and full order checks are preserved under /root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/.

Round-7 privacy correction: removed reviewer session identifiers from identity-bound Decisions while preserving the review role, dates, criteria and recorded expectations. Refreshed this order against the sanitized manifest; candidate privacy scan and current verification evidence are under /root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/.

```json
[
  {
    "id": "authoring-behavior-vs-evidence",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (working tree changes present)",
    "digest": "46817a694dd381cc814effb081bdc32579da0ee471dbadf0839ae59edf851a66",
    "observed": "Requirement guidance and templates keep observable unavailable-resource, failure and recovery behavior in product contracts while phase, prerequisite, proof-kind and approval metadata remain in work-order scenarios. Catalog validation and both spec linter checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/docs-validate-order04.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/spec-tests-order04.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/spec-lint-order04.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/harness-lint-order04.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/docs-validate-order04.txt": "c8b223e56dbc88f6214ef3d6247cee2e30ceb2a9df07213c2922c21de2ba1d52",
      "/root/.cache/kdev-control/runs/phased-verification-gates/spec-tests-order04.txt": "894b87b2fc94bcfdffc517f6902c7a5e565d375a4288b0337a3a32576b9a3b9f",
      "/root/.cache/kdev-control/runs/phased-verification-gates/spec-lint-order04.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/phased-verification-gates/harness-lint-order04.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "workflow-blocker-and-gate-rules",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (working tree changes present)",
    "digest": "46817a694dd381cc814effb081bdc32579da0ee471dbadf0839ae59edf851a66",
    "observed": "Workflow guidance directs Resume plus evidence and full-scope readiness recomputation, planner-led dependency reconsideration, no signaling on failed Implement gates and reviewer-only correction approval. Delivery guidance preserves the approved report and uses the delivery gate. CLI flags match the implemented commands; harness unit tests and full lint pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/harness-tests-order04.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/harness-lint-order04.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/cli-flags-order04.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/harness-tests-order04.txt": "14b1fd6c80d9dc087a87786f5b4e71127ef2f726776b681938d0a6f8ecd0f3d2",
      "/root/.cache/kdev-control/runs/phased-verification-gates/harness-lint-order04.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939",
      "/root/.cache/kdev-control/runs/phased-verification-gates/cli-flags-order04.txt": "efdc596d9e33f6a05f922d17372e9f5b91d983e2a48354ae6ea40c1aaf0c5409"
    },
    "verdict": "pass"
  },
  {
    "id": "authoring-behavior-vs-evidence",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "91f6b7f0a510a230670ea16350d2a35ce29af2e7f4ec5a8e71f1765a93dbb707",
    "observed": "Requirement and template guidance remains consistent with the system design; catalog validation and spec and harness lints pass.",
    "resolution": "Reran the specification, documentation and harness checks after the linked system design identity clarification; all authoring guidance and CLI references remain valid.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/docs-validate.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/docs-tests.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/spec-tests.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/spec-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/docs-validate.txt": "c8b223e56dbc88f6214ef3d6247cee2e30ceb2a9df07213c2922c21de2ba1d52",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/docs-tests.txt": "53282388bf344d6874a42f95519a29da3eb9901f76f4d388871aa9a1c07785cc",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/spec-tests.txt": "7bf47131a1eb2a86b802746ac8ae2bb9869ca0fc8bc44b163aca986d97e56e4d",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "workflow-blocker-and-gate-rules",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "91f6b7f0a510a230670ea16350d2a35ce29af2e7f4ec5a8e71f1765a93dbb707",
    "observed": "Workflow and reviewer guidance is consistent with the repaired gates; harness tests and full lint pass.",
    "resolution": "Reran the specification, documentation and harness checks after the linked system design identity clarification; all authoring guidance and CLI references remain valid.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/harness-tests.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/harness-tests.txt": "8f60d374709dedefa92ffba3b3af9976f2acb98ff11579b539e286719205a4cd",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "authoring-behavior-vs-evidence",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "b1a68904fa4977545aa59cdcffa6fbddea54b217e7ceb3c6679f3cc048e294de",
    "observed": "The authoring guides explain phase-specific dependency gates and versioned-to-legacy evidence compatibility; documentation validation, spec lint and harness lint pass.",
    "resolution": "Reran the exact documentation/spec/harness checks after updating the dependency guide and recording the review correction.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/docs-spec-final-3.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/list-docs-tests-final-3.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/spec-lint-tests-final-3.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/docs-spec-final-3.txt": "c64a463acf8169729eda6230b6afe88eeac588f9ed10754e12a015c52c7891f0",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/list-docs-tests-final-3.txt": "a322b3547d989030bdc0b05ba5c9bbf815b062a1d604f2a1f7afc1965cfb26a6",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/spec-lint-tests-final-3.txt": "4739d6d4d7e1de45f666fec0f56c12431200f11710ceab03e161604cbfa096d5"
    },
    "verdict": "pass"
  },
  {
    "id": "workflow-blocker-and-gate-rules",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "b1a68904fa4977545aa59cdcffa6fbddea54b217e7ceb3c6679f3cc048e294de",
    "observed": "Workflow guidance remains consistent with dependency and reviewer authority; harness tests and full harness lint pass.",
    "resolution": "Reran the exact workflow guidance checks after recording the dependency correction.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/workflow-guidance-final-3.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/harness-lint-tests-final-3.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/workflow-guidance-final-3.txt": "c64a463acf8169729eda6230b6afe88eeac588f9ed10754e12a015c52c7891f0",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/harness-lint-tests-final-3.txt": "2466167bd2656dd4941c70e84d25c8ad9f591701c7693ce72394e44fe81a553c"
    },
    "verdict": "pass"
  },
  {
    "id": "authoring-behavior-vs-evidence",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "f98499be0c1a1cfc8b059a4df2bbd0c63d69785a586e7df35da6597dbbcce101",
    "observed": "Requirement and template guidance remains consistent with phased evidence rules; documentation catalog validation, specification tests and spec/harness lints pass.",
    "resolution": "Reran after the package-scoped Review readiness correction and linked system-design update; prior findings and stale design-bound proofs are retained in earlier attempts and round-5 logs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/docs-validate.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/spec-lint-tests.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/spec-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/docs-validate.txt": "c8b223e56dbc88f6214ef3d6247cee2e30ceb2a9df07213c2922c21de2ba1d52",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/spec-lint-tests.txt": "38a688ca4c37b0777efd4bb7bf1dfdff54c3fb4075016a2a7570e81362a8595e",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "workflow-blocker-and-gate-rules",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "f98499be0c1a1cfc8b059a4df2bbd0c63d69785a586e7df35da6597dbbcce101",
    "observed": "Workflow guidance remains consistent with Review-only approval and phase-gated dependencies; harness tests and full lint pass, and both CLI help outputs match the documented flags.",
    "resolution": "Reran after the package-scoped Review readiness correction and linked system-design update; prior findings and stale design-bound proofs are retained in earlier attempts and round-5 logs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/harness-lint-tests.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/harness-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/plan-cli-help.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-cli-help.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/harness-lint-tests.txt": "9e39e745452986fff22b85f3007180b1389757ceaa19f4a7f9eebcfc1ad2bc7e",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/plan-cli-help.txt": "6ec4071b89d203b4050d697fd6bab00504402f75cd4042f6e44cd59ce3ea2568",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/review-cli-help.txt": "39ace5d19738537f975bb3596f6edbe3144aff9d4930091352b471d1ecabc0c4"
    },
    "verdict": "pass"
  },
  {
    "id": "authoring-behavior-vs-evidence",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "0e3dcf657e3b1024a2a0a59e927fe9b364ab2e9fc8e89ec82aa9cd8f57beabc9",
    "observed": "Requirement and template guidance remains consistent with phased evidence rules; documentation catalog validation, documentation/spec tests and spec/harness lints pass.",
    "resolution": "Reran the exact checks after sanitizing identity-bound Decisions attribution; prior attempts and the pre-refresh stale output are retained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/docs-validate.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/docs-tests.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/spec-tests.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/spec-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/docs-validate.txt": "c8b223e56dbc88f6214ef3d6247cee2e30ceb2a9df07213c2922c21de2ba1d52",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/docs-tests.txt": "0261e70656e77e88d36c79577775b3d5b3985841a24b9ec419ca0758241c35c8",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/spec-tests.txt": "48f89c18d93c6f93e1c73da8f8069c9d8b32707f56a1d6991f96f23a7e701ece",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "workflow-blocker-and-gate-rules",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "0e3dcf657e3b1024a2a0a59e927fe9b364ab2e9fc8e89ec82aa9cd8f57beabc9",
    "observed": "Workflow guidance remains consistent with Review-only approval and phase-gated dependencies; harness tests and full lint pass, and plan/review CLI help matches documentation.",
    "resolution": "Reran the exact checks after sanitizing identity-bound Decisions attribution; prior attempts and the pre-refresh stale output are retained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/harness-tests.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/harness-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/plan-cli-help.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/review-cli-help.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/harness-tests.txt": "45714d702038f12466797eb9373aeef9ef39caea126b5dd8b99b03ec8b024a51",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/plan-cli-help.txt": "6ec4071b89d203b4050d697fd6bab00504402f75cd4042f6e44cd59ce3ea2568",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/review-cli-help.txt": "39ace5d19738537f975bb3596f6edbe3144aff9d4930091352b471d1ecabc0c4"
    },
    "verdict": "pass"
  },
  {
    "id": "authoring-behavior-vs-evidence",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "6778ec46edd264bd1ca3777aae4efe891e867404c776b6acde9dd26a5e0b84f7",
    "observed": "Workflow and guide checks, harness lint, specification lint and catalog validation passed.",
    "resolution": "Revalidated after package scheduling, compact context and skill updates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/harness.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/harness-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/specs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/spec-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/docs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/catalog.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/harness.txt": "0ccbdb0c44a8d2c12918c8a5945f9c31f5a3b34ee42261ec8eaa622db2b4cdfa",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/specs.txt": "255fd4e68638d8596482813c71c145bbce0b723646c2cebc4fc7944c68748344",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/docs.txt": "ba01f4c0cdb8fcd845dea86c81680d94a95527beb2f5f6ba018eacb16794298b",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/catalog.txt": "c8b223e56dbc88f6214ef3d6247cee2e30ceb2a9df07213c2922c21de2ba1d52"
    },
    "verdict": "pass"
  },
  {
    "id": "workflow-blocker-and-gate-rules",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "6778ec46edd264bd1ca3777aae4efe891e867404c776b6acde9dd26a5e0b84f7",
    "observed": "Workflow and guide checks, harness lint, specification lint and catalog validation passed.",
    "resolution": "Revalidated after package scheduling, compact context and skill updates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/harness.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/harness-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/specs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/spec-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/docs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/catalog.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/harness.txt": "0ccbdb0c44a8d2c12918c8a5945f9c31f5a3b34ee42261ec8eaa622db2b4cdfa",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/specs.txt": "255fd4e68638d8596482813c71c145bbce0b723646c2cebc4fc7944c68748344",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/docs.txt": "ba01f4c0cdb8fcd845dea86c81680d94a95527beb2f5f6ba018eacb16794298b",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/catalog.txt": "c8b223e56dbc88f6214ef3d6247cee2e30ceb2a9df07213c2922c21de2ba1d52"
    },
    "verdict": "pass"
  },
  {
    "id": "authoring-behavior-vs-evidence",
    "attempt": 7,
    "revision": "ab7a81a598becba089b94daf112a3f10cc7d8a2f",
    "digest": "aeb627bc9ce3e47a677276ad76daed214db0f1995474e98469391c6e119dba36",
    "observed": "Workflow and guide checks, harness lint, specification lint and catalog validation passed.",
    "resolution": "Rechecked after waiting-state, delivery probe and asynchronous maintenance corrections.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/harness.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/harness-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/specs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/spec-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/docs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/catalog.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/harness.txt": "6adac839302d32c178c0e7ae0d37fb910302fb6d94744c84d9188d99106429d3",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/specs.txt": "7d159e357e796965be40b846d3ad0d93fa3b8ab579339848a7f4e2c4d98b28b0",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/docs.txt": "e02c1329279f5bd82e8fa970fc5eed6f9f6c0b274c265bb2fd229cfac6f3499f",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/catalog.txt": "c8b223e56dbc88f6214ef3d6247cee2e30ceb2a9df07213c2922c21de2ba1d52"
    },
    "verdict": "pass"
  },
  {
    "id": "workflow-blocker-and-gate-rules",
    "attempt": 7,
    "revision": "ab7a81a598becba089b94daf112a3f10cc7d8a2f",
    "digest": "aeb627bc9ce3e47a677276ad76daed214db0f1995474e98469391c6e119dba36",
    "observed": "Workflow and guide checks, harness lint, specification lint and catalog validation passed.",
    "resolution": "Rechecked after waiting-state, delivery probe and asynchronous maintenance corrections.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/harness.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/harness-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/specs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/spec-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/docs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/catalog.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/harness.txt": "6adac839302d32c178c0e7ae0d37fb910302fb6d94744c84d9188d99106429d3",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/specs.txt": "7d159e357e796965be40b846d3ad0d93fa3b8ab579339848a7f4e2c4d98b28b0",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/docs.txt": "e02c1329279f5bd82e8fa970fc5eed6f9f6c0b274c265bb2fd229cfac6f3499f",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/catalog.txt": "c8b223e56dbc88f6214ef3d6247cee2e30ceb2a9df07213c2922c21de2ba1d52"
    },
    "verdict": "pass"
  },
  {
    "id": "authoring-behavior-vs-evidence",
    "attempt": 8,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "b7a5b7e780082e83740b0328941b2eeeda62fdd1a40cd51382394ee2fa5dc721",
    "observed": "Workflow and guide checks, harness lint, specification lint and catalog validation passed.",
    "resolution": "Rechecked report-aware closure, dependency validation, scoped retries and streamlined guidance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/harness.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/harness-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/specs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/spec-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/docs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/catalog.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/harness.txt": "3b83fb3ef3af78cc3c7f36a0caeb1bc8b882d5a1f73e379981f228f62acf34f8",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/specs.txt": "03f43e0ba7a0720c406bc86153e207fd76bbc0a29ece9375b6fc71ad410112de",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/docs.txt": "6ae2d4c644ac63467a389970e5af77127c5023570bbaad0086ac93413666bcfd",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/catalog.txt": "c8b223e56dbc88f6214ef3d6247cee2e30ceb2a9df07213c2922c21de2ba1d52"
    },
    "verdict": "pass"
  },
  {
    "id": "workflow-blocker-and-gate-rules",
    "attempt": 8,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "b7a5b7e780082e83740b0328941b2eeeda62fdd1a40cd51382394ee2fa5dc721",
    "observed": "Workflow and guide checks, harness lint, specification lint and catalog validation passed.",
    "resolution": "Rechecked report-aware closure, dependency validation, scoped retries and streamlined guidance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/harness.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/harness-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/specs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/spec-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/docs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/catalog.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/harness.txt": "3b83fb3ef3af78cc3c7f36a0caeb1bc8b882d5a1f73e379981f228f62acf34f8",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/specs.txt": "03f43e0ba7a0720c406bc86153e207fd76bbc0a29ece9375b6fc71ad410112de",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/docs.txt": "6ae2d4c644ac63467a389970e5af77127c5023570bbaad0086ac93413666bcfd",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/catalog.txt": "c8b223e56dbc88f6214ef3d6247cee2e30ceb2a9df07213c2922c21de2ba1d52"
    },
    "verdict": "pass"
  },
  {
    "id": "authoring-behavior-vs-evidence",
    "attempt": 9,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "c8b0a5b854eab2ced93337190c739d46b2d0c5d346ba1a9402b5f6f28d3671a8",
    "observed": "Workflow and guide checks, harness lint, specification lint and catalog validation passed.",
    "resolution": "Revalidated read-only historical receipt handling and the integrated fixup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/harness.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/harness-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/specs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/spec-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/docs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/catalog.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/harness.txt": "11cd8bb9884934b362acb013b2cb2a6731586cb1584991992380f79de022b950",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/specs.txt": "41c1fcf18202a705834139cb8d3ca39427e588854a1a0e68beddb883a6740304",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/docs.txt": "e8b685e31d12d70f2a4c430139c4ed2e48619f823ab72e12c042d43b5295c38d",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/catalog.txt": "c8b223e56dbc88f6214ef3d6247cee2e30ceb2a9df07213c2922c21de2ba1d52"
    },
    "verdict": "pass"
  },
  {
    "id": "workflow-blocker-and-gate-rules",
    "attempt": 9,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "c8b0a5b854eab2ced93337190c739d46b2d0c5d346ba1a9402b5f6f28d3671a8",
    "observed": "Workflow and guide checks, harness lint, specification lint and catalog validation passed.",
    "resolution": "Revalidated read-only historical receipt handling and the integrated fixup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/harness.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/harness-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/specs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/spec-lint.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/docs.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/catalog.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/harness.txt": "11cd8bb9884934b362acb013b2cb2a6731586cb1584991992380f79de022b950",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/specs.txt": "41c1fcf18202a705834139cb8d3ca39427e588854a1a0e68beddb883a6740304",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/docs.txt": "e8b685e31d12d70f2a4c430139c4ed2e48619f823ab72e12c042d43b5295c38d",
      "/root/.cache/kdev-control/runs/phased-verification-gates/compatibility/catalog.txt": "c8b223e56dbc88f6214ef3d6247cee2e30ceb2a9df07213c2922c21de2ba1d52"
    },
    "verdict": "pass"
  }
]
```
