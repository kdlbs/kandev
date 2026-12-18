---
id: "03-control-capabilities-and-contention"
specification_version: 1
title: "Add safe capability discovery, contention recovery and proof provenance"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-016
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-016.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-016.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Add safe capability discovery, contention recovery and proof provenance

## Summary

Extend `scripts/kdev-control.mjs` and `scripts/kdev-verification.mjs` with safe read-only capability discovery, bounded recovery from transient build/runner contention preserving the first failure observation, and explicit `local_simulated` proof provenance, then align `/qa`, `ui-review.md`, and `/control-kandev`.

## In scope

- Expand `doctor --capabilities --json` in `scripts/kdev-control.mjs` with safe local tool/browser checks and an explicit `environment` block (`proof_kind: "local_simulated"`, `simulated_provider: true`, `hosted: false`, `physical_device: false`) without reading credentials or contacting external providers.
- Add pure `classifyFailure` and `withContentionRecovery` helpers in `scripts/kdev-verification.mjs` and wire bounded contention retries into idempotent startup/build steps in `scripts/kdev-control.mjs`, preserving the first failure diagnostic and never retrying credential, auth, product or non-idempotent write failures.
- Stamp `proof_environment: "local_simulated"` and `simulated_provider: true` on local smoke/doctor summaries.
- Update `.agents/skills/qa/SKILL.md`, `.agents/skills/qa/references/ui-review.md`, and `.agents/skills/control-kandev/SKILL.md` to document safe capability discovery, bounded contention recovery, exhausting local alternatives, distinguishing simulated from hosted/device proof, and preserving UI simplicity, visual quality, accessibility and adversarial probes.
- Add deterministic unit tests in `scripts/kdev-control.test.mjs`.

## Out of scope

- Changing product backend/frontend code, Playwright test files, or running real external provider calls.
- Modifying `scripts/plan.py` or `scripts/review-handoff.py`.

## Acceptance

- `doctor --capabilities --json` safely reports host/tool/browser capabilities and `local_simulated` environment flags without touching credentials or external services.
- Transient build/runner contention recovers within bounded retries while recording the first failure; auth, product and non-idempotent errors stop immediately without retry.
- Updated QA and control-kandev skills pass `.github/scripts/lint-harness-files.py --all` and preserve UI simplicity, visual quality, accessibility and adversarial checks.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "scripts/kdev-control.mjs",
    "scripts/kdev-verification.mjs",
    "scripts/kdev-control.test.mjs",
    ".agents/skills/qa/SKILL.md",
    ".agents/skills/qa/references/ui-review.md",
    ".agents/skills/control-kandev/SKILL.md",
    ".agents/skills/control-kandev/references/features/inventory.txt"
  ],
  "scenarios": [
    {
      "id": "safe-capabilities-and-contention-recovery",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-016.1"
      ],
      "owner": "03-control-capabilities-and-contention",
      "setup": "Use isolated test fixtures in scripts/kdev-control.test.mjs with synthetic transient contention errors (EADDRINUSE, build/lock contention) and non-retryable errors (auth failure, product assertion, non-idempotent write).",
      "action": "Invoke doctor --capabilities --json and exercise classifyFailure / withContentionRecovery across transient recovery, retry-budget exhaustion, and non-retryable failures.",
      "expected": "Capabilities report local tools and simulated flags without touching credentials. Transient contention recovers within bounded retries while preserving firstFailure. Exhausted retries and non-retryable errors fail cleanly without blind retries.",
      "check": "node --test scripts/kdev-control.test.mjs",
      "surfaces": []
    },
    {
      "id": "proof-provenance-and-qa-guidance",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-016.2"
      ],
      "owner": "03-control-capabilities-and-contention",
      "setup": "Inspect smoke/doctor JSON provenance fields and lint updated QA, UI review and control-kandev skill documents.",
      "action": "Assert proof_environment and simulated_provider metadata in scripts/kdev-control.test.mjs and run harness lint across modified skills.",
      "expected": "Local runs explicitly declare local_simulated provenance distinct from hosted/staging/device proof. QA, UI review and control-kandev preserve UI simplicity, visual quality, accessibility and adversarial probe requirements within harness line limits.",
      "check": "node --test scripts/kdev-control.test.mjs && python3 .github/scripts/lint-harness-files.py --all",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest-risk failure: retrying a product failure or non-idempotent write as if it were transient contention, or losing the first failure observation on retry. Assert both negative controls in `scripts/kdev-control.test.mjs`.

```bash
set -e
node --test scripts/kdev-control.test.mjs
python3 .github/scripts/lint-harness-files.py --all
git diff --check
```

## Files likely touched

- `scripts/kdev-control.mjs`
- `scripts/kdev-verification.mjs`
- `scripts/kdev-control.test.mjs`
- `.agents/skills/qa/SKILL.md`
- `.agents/skills/qa/references/ui-review.md`
- `.agents/skills/control-kandev/SKILL.md`
- `.agents/skills/control-kandev/references/features/inventory.txt`

## Dependencies

None.

## Risks

Capability probing must never block on missing executables, spawn network calls, or leak host environment variables or paths containing secrets. Keep `doctor --capabilities --json` fast and strictly read-only.

## Parallelism

`parallel-safe` (disjoint from `01-plan-gates-and-diagnostics`).

## Inputs

- [Verification workflows system design](../../specs/platform/system-design/verification-workflows.md#capability-discovery-contention-recovery-and-proof-provenance)
- `scripts/kdev-control.mjs`, `scripts/kdev-verification.mjs`, `scripts/kdev-control.test.mjs`

## Results

Review-correction revalidation: Reran after the linked system design clarified normalized document identity. Capability probes, bounded contention recovery, provenance and harness guidance remain passing.

TDD record: the first regression run failed as expected: capabilities lacked local probes and provenance, the mocked `EADDRINUSE` runner stopped after its first failure, and the recovery helpers were absent. The failed run is preserved in `/root/.cache/kdev-control/runs/phased-verification-gates/control-red-01.txt`. A subsequent full-suite run exposed temporary fixtures that did not copy the new helper and static journey inventory drift: commit `e5055bf6611f` added the `environment` panel but the inventory omitted `panel:environment`. Those failures are preserved in `control-suite-current.txt`; the temporary fixtures now include the helper and the inventory matches the current renderable panel list.

No product or provider calls were made. Capability discovery only checks PATH entries and the installed Chromium executable path. The smoke integration test uses fake Git and pnpm commands and synthetic reports; a single pre-report `EADDRINUSE` failure is retained while the disposable project retries once. Lock contention exhaustion, authentication, product assertion and non-idempotent failures do not retry. No product screen changed, so rendered UI checks do not apply.

Round-5 review correction: refreshed all scenario proof after the linked system-design clarification. Review readiness is recomputed from validated package-scoped evidence; matching cross-package IDs do not satisfy an external Review prerequisite. Both dependency types block and recover after hosted proof; same-package Review-only evidence and delivery-only Review readiness remain valid. The TDD red cases, passing regressions and full order checks are preserved under /root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/.

Round-7 privacy correction: removed reviewer session identifiers from identity-bound Decisions while preserving the review role, dates, criteria and recorded expectations. Refreshed this order against the sanitized manifest; candidate privacy scan and current verification evidence are under /root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/.

```json
[
  {
    "id": "safe-capabilities-and-contention-recovery",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (working tree changes present)",
    "digest": "d0add6a7f15f92184ac0c013784d962fce14a65d5cf45793385ae039b37e639b",
    "observed": "The capability report contains boolean local tool and Chromium availability plus local_simulated flags without changing its credential fixture. A mocked pre-report EADDRINUSE runner failure is retried once and remains in firstFailure. Lock retry exhaustion, authentication, product assertion and non-idempotent failures stop within the bound.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/control-suite-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/control-suite-final.txt": "7d00d1f4053367c0fe970e320cd9837c30270d89a475eb5049d1ef44184ccade"
    },
    "verdict": "pass"
  },
  {
    "id": "proof-provenance-and-qa-guidance",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (working tree changes present)",
    "digest": "d0add6a7f15f92184ac0c013784d962fce14a65d5cf45793385ae039b37e639b",
    "observed": "Doctor and smoke summaries label local_simulated proof and simulated_provider. QA, UI review and control guidance preserve separate simplicity and visual judgments, accessibility, independent probes and hosted/device boundaries. The full harness lint passes, and the current control journey inventory includes the shipped Environment panel.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/control-suite-final.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/harness-lint-order03.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/control-suite-final.txt": "7d00d1f4053367c0fe970e320cd9837c30270d89a475eb5049d1ef44184ccade",
      "/root/.cache/kdev-control/runs/phased-verification-gates/harness-lint-order03.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "safe-capabilities-and-contention-recovery",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "7ef2977aef16a3c9212b7c3d66da33222d5354a9cfd8f41522713da13d46e180",
    "observed": "Local capability reporting remains credential-safe; bounded contention recovery preserves the first failure and excludes non-retryable errors.",
    "resolution": "Reran after the linked system design clarified normalized document identity. Capability probes, bounded contention recovery, provenance and harness guidance remain passing.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/control-tests.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/control-tests.txt": "2faa69a7e8b1b1cc588cd7d7a38b75a580ead2fa1dc98734b41ead4f90b5f645"
    },
    "verdict": "pass"
  },
  {
    "id": "proof-provenance-and-qa-guidance",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "7ef2977aef16a3c9212b7c3d66da33222d5354a9cfd8f41522713da13d46e180",
    "observed": "Local proofs remain explicitly simulated and QA guidance preserves the required UI and adversarial-review criteria.",
    "resolution": "Reran after the linked system design clarified normalized document identity. Capability probes, bounded contention recovery, provenance and harness guidance remain passing.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/control-tests.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/control-tests.txt": "2faa69a7e8b1b1cc588cd7d7a38b75a580ead2fa1dc98734b41ead4f90b5f645",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "safe-capabilities-and-contention-recovery",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "f7ea6229127749fc9e51ac77fac5ec6e767e5d6e380aebd22c85eb5fb4f9e132",
    "observed": "Capability reporting remains credential-safe; bounded contention recovery preserves the first failure and excludes non-retryable errors.",
    "resolution": "Reran the exact control test suite after the linked design correction; all 17 tests pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/control-suite-final-3.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/control-suite-final-3.txt": "a2a4efc57ae8538fbc45b6f5cc8893811733fd9ca579abd30fcfdf660fb2d553"
    },
    "verdict": "pass"
  },
  {
    "id": "proof-provenance-and-qa-guidance",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "f7ea6229127749fc9e51ac77fac5ec6e767e5d6e380aebd22c85eb5fb4f9e132",
    "observed": "Local proof provenance remains explicitly simulated and QA guidance preserves UI and adversarial-review criteria; harness lint passes.",
    "resolution": "Reran control tests with the full harness lint after the shared design correction.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/control-guidance-final-3.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-2/control-guidance-final-3.txt": "c64a463acf8169729eda6230b6afe88eeac588f9ed10754e12a015c52c7891f0"
    },
    "verdict": "pass"
  },
  {
    "id": "safe-capabilities-and-contention-recovery",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "f3a3efb48c6bee6a335a937133789519596d5a39b782c69a9c4f167fc4016379",
    "observed": "Local capability reporting remains credential-safe; bounded contention recovery preserves the first failure and excludes non-retryable errors.",
    "resolution": "Reran after the package-scoped Review readiness correction and linked system-design update; prior findings and stale design-bound proofs are retained in earlier attempts and round-5 logs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/control-suite.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/control-suite.txt": "97b8e1624fb0d28c31b3de77453894f79ce2509ebf25dc9fb356fad1bd946fe2"
    },
    "verdict": "pass"
  },
  {
    "id": "proof-provenance-and-qa-guidance",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "f3a3efb48c6bee6a335a937133789519596d5a39b782c69a9c4f167fc4016379",
    "observed": "Local proof provenance remains explicitly simulated and QA guidance preserves simplicity, visual quality, accessibility and adversarial-review requirements; all harness files pass lint.",
    "resolution": "Reran after the package-scoped Review readiness correction and linked system-design update; prior findings and stale design-bound proofs are retained in earlier attempts and round-5 logs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/control-suite.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/control-suite.txt": "97b8e1624fb0d28c31b3de77453894f79ce2509ebf25dc9fb356fad1bd946fe2",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-5/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "safe-capabilities-and-contention-recovery",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "0eb54e19fb11ba397b1c525c25a0e643d2ae8190c2e4c57878dda2d693219210",
    "observed": "Local capability reporting remains credential-safe; bounded contention recovery preserves the first failure and excludes non-retryable errors.",
    "resolution": "Reran the exact checks after sanitizing identity-bound Decisions attribution; prior attempts and the pre-refresh stale output are retained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/control-suite.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/control-suite.txt": "5bfb0c2e548179f463c0eb1cf3081c1446e167d8fd9796cca56bdf5454fb784f"
    },
    "verdict": "pass"
  },
  {
    "id": "proof-provenance-and-qa-guidance",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f (branch-cgm; working tree changes present)",
    "digest": "0eb54e19fb11ba397b1c525c25a0e643d2ae8190c2e4c57878dda2d693219210",
    "observed": "Local proof provenance remains explicitly simulated and QA guidance preserves simplicity, visual quality, accessibility and adversarial-review requirements; all harness files pass lint.",
    "resolution": "Reran the exact checks after sanitizing identity-bound Decisions attribution; prior attempts and the pre-refresh stale output are retained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/control-suite.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/control-suite.txt": "5bfb0c2e548179f463c0eb1cf3081c1446e167d8fd9796cca56bdf5454fb784f",
      "/root/.cache/kdev-control/runs/phased-verification-gates/review-corrections/round-7/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "safe-capabilities-and-contention-recovery",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "d760bc853ad007fda27babf32ad212c951fb507bca42c7368511c8423155c66b",
    "observed": "Capability, provenance and contention tests and harness lint passed.",
    "resolution": "Revalidated after package scheduling, compact context and skill updates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/control.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/control.txt": "23f936780f388c889b8787e87d7130901fcb1484a5a4281c8ce24fab8e95fbab",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "proof-provenance-and-qa-guidance",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "d760bc853ad007fda27babf32ad212c951fb507bca42c7368511c8423155c66b",
    "observed": "Capability, provenance and contention tests and harness lint passed.",
    "resolution": "Revalidated after package scheduling, compact context and skill updates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/control.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/control.txt": "23f936780f388c889b8787e87d7130901fcb1484a5a4281c8ce24fab8e95fbab",
      "/root/.cache/kdev-control/runs/phased-verification-gates/package/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "safe-capabilities-and-contention-recovery",
    "attempt": 7,
    "revision": "ab7a81a598becba089b94daf112a3f10cc7d8a2f",
    "digest": "8c5cce94f71645eaa0fca768e697cdef607f8c63b268df8619b605391b514b72",
    "observed": "Capability, provenance and contention tests and harness lint passed.",
    "resolution": "Rechecked after waiting-state, delivery probe and asynchronous maintenance corrections.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/control.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/control.txt": "c924049a9d0a8c8cbc3f8f1e4a7480a744fb6389976435f42acf0d079f46a9f8",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "proof-provenance-and-qa-guidance",
    "attempt": 7,
    "revision": "ab7a81a598becba089b94daf112a3f10cc7d8a2f",
    "digest": "8c5cce94f71645eaa0fca768e697cdef607f8c63b268df8619b605391b514b72",
    "observed": "Capability, provenance and contention tests and harness lint passed.",
    "resolution": "Rechecked after waiting-state, delivery probe and asynchronous maintenance corrections.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/control.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/control.txt": "c924049a9d0a8c8cbc3f8f1e4a7480a744fb6389976435f42acf0d079f46a9f8",
      "/root/.cache/kdev-control/runs/phased-verification-gates/feedback/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "safe-capabilities-and-contention-recovery",
    "attempt": 8,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "bc22f709aecf6615c31b39e1748d8cabf439da33f597770f587ac4a73652abcb",
    "observed": "Capability, provenance and contention tests and harness lint passed.",
    "resolution": "Rechecked report-aware closure, dependency validation, scoped retries and streamlined guidance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/control.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/control.txt": "18892be515477c5976dc69297a067191d234997b63c4f5f91d11dd5eff71a9f9",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  },
  {
    "id": "proof-provenance-and-qa-guidance",
    "attempt": 8,
    "revision": "2f48b00b95d84c5e3bae21fef4ccc64ca0858a44",
    "digest": "bc22f709aecf6615c31b39e1748d8cabf439da33f597770f587ac4a73652abcb",
    "observed": "Capability, provenance and contention tests and harness lint passed.",
    "resolution": "Rechecked report-aware closure, dependency validation, scoped retries and streamlined guidance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/control.txt",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/harness-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/control.txt": "18892be515477c5976dc69297a067191d234997b63c4f5f91d11dd5eff71a9f9",
      "/root/.cache/kdev-control/runs/phased-verification-gates/fixup/harness-lint.txt": "17d822440aaea2f41d669c68cff2d826fc34e1ad567f6917b17b3fecf23d3939"
    },
    "verdict": "pass"
  }
]
```
