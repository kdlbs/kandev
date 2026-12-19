---
id: "03-fixtures"
specification_version: 1
title: "Select E2E fixtures"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-003
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-003.8
system_design:
  - ../../specs/platform/system-design/ci-performance.md
---

# Task 03: Select E2E fixtures

## Summary

Remove needless compilation of specialized Go test packages during focused browser runs.

## In scope

Share the fixture dependency decision across host, container and global setup. Keep CI artifact consumers and raw runs conservative. Cover both delivery and send-now fixtures. Use clean isolated build directories and compare identical selections, toolchains and cache states.

## Out of scope

Changing the shard algorithm, worker limits or which tests run.

## Acceptance

1. Independent selection runs the same tests without requesting either unrelated fixture.
2. Required builds and freshness checks remain, unknowns default to full, and selected test IDs remain identical.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/Makefile",
    "apps/web/e2e/scripts/run-e2e.sh",
    "apps/web/e2e/scripts/run-e2e.test.ts",
    "apps/web/e2e/scripts/fixture-selection.cjs",
    "apps/web/e2e/global-setup.ts",
    "apps/web/e2e/global-setup.test.ts",
    "apps/web/e2e/helpers/send-now-not-delivered.ts",
    "apps/web/e2e/helpers/delivery-record-recovery.ts",
    "apps/web/e2e/helpers/repeated-native-resume.ts",
    "apps/web/e2e/tests/chat/send-now-not-delivered.spec.ts",
    "apps/web/e2e/tests/chat/mobile-send-now-not-delivered.spec.ts",
    "apps/web/e2e/tests/task/task-create-composition.spec.ts",
    "apps/web/e2e/tests/session/durable-record-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-durable-record-recovery.spec.ts",
    "apps/web/e2e/tests/session/repeated-native-resume.spec.ts",
    "apps/web/e2e/tests/session/mobile-repeated-native-resume.spec.ts",
    "apps/web/e2e/README.md"
  ],
  "scenarios": [
    {
      "id": "focused",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-003.8"
      ],
      "owner": "03-fixtures",
      "setup": "Cold host and Docker selection of task-create-composition.",
      "action": "Run the focused case and repeat with a warm cache.",
      "expected": "Independent selection runs the same tests without requesting either unrelated fixture.",
      "check": "Vitest command trace and Chromium report with target list, test IDs, peak memory and duration.",
      "surfaces": []
    },
    {
      "id": "dependent",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-003.8"
      ],
      "owner": "03-fixtures",
      "setup": "Select send-now, delivery, mixed, full, glob and unknown input cases, including a literal `test` value after `--output`.",
      "action": "Run fixture selection and invalidate one required artifact before global setup.",
      "expected": "Required builds and freshness checks remain, unknowns default to full, and selected test IDs remain identical when an output-directory value is `test`.",
      "check": "Vitest host and container matrix plus runner/global-setup parity. Prove the mixed Send Now and task-create selection retains the Send Now fixture and that forced stale failure occurs before launch.",
      "surfaces": []
    }
  ]
}
```

## Verification

Start with the failing focused case. A missing binary can hide behind a warm cache. Start cold, then repeat with a stale dependent binary and inspect selected IDs and make calls. Save the before and after results and the independent observations named in each scenario. Require executed assertions and record any skipped prerequisite as a gap.

```bash
node apps/web/e2e/scripts/fixture-selection.cjs tests/chat/send-now-not-delivered.spec.ts --output test tests/task/task-create-composition.spec.ts
(cd apps/web && pnpm exec vitest run e2e/scripts/run-e2e.test.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/task-create-composition.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/send-now-not-delivered.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/task-create-composition.spec.ts tests/chat/send-now-not-delivered.spec.ts)
git diff --check
```

## Files likely touched

- `apps/backend/Makefile`
- `apps/web/e2e/scripts/run-e2e.sh`
- `apps/web/e2e/scripts/run-e2e.test.ts`
- `apps/web/e2e/global-setup.ts`
- `apps/web/e2e/helpers/send-now-not-delivered.ts`
- `apps/web/e2e/tests/chat/send-now-not-delivered.spec.ts`
- `apps/web/e2e/tests/task/task-create-composition.spec.ts`
- `apps/web/e2e/README.md`

## Dependencies

None.

## Risks

A missing binary can hide behind a warm cache. Start cold, then repeat with a stale dependent binary and inspect selected IDs and make calls.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/platform/requirements/ci-performance.md), [system design](../../specs/platform/system-design/ci-performance.md), [provider preflight](preflight.md) and the existing fixtures listed above. Include any additional touched sources and tests in the scenario inputs before recording evidence.

## Results

The focused and dependent selector boundaries are implemented and verified.
The cold managed composition run built only `build-dev` plus the plugin package;
its initial Playwright setup failed because Playwright loaded the shared `.mjs`
helper as CommonJS. The helper is now CommonJS and the warm rerun passed with
both specialized fixture binaries absent. A separate `/usr/bin/time` attempt
exited 127 because that utility is unavailable; the reruns used a private
process-tree RSS sampler. Its memory figures are estimates from summed `VmRSS`
and may count shared pages more than once.

Verification:

- `(cd apps/web && pnpm exec vitest run e2e/scripts/run-e2e.test.ts)` passed:
  38 tests.
- `(cd apps/web && pnpm exec vitest run e2e/global-setup.test.ts)` passed:
  35 tests, including both selected-fixture prerequisite checks, unknown/glob
  fallback despite an environment override, and the existing stale-source
  freshness rejection.
- The focused composition managed run passed 2 tests with no specialized
  fixtures present. Its cold and warm Make traces both selected only
  `build-dev` and the plugin package.
- The Send Now managed run passed 1 test and selected only
  `build-e2e-send-now-fixture`. The delivery fixture remained absent.
- The delivery recovery managed run passed its fixture-dependent test and
  selected only `build-e2e-delivery-fixture`.
- The combined composition and Send Now managed run passed 3 tests. Its test
  IDs are the exact union of the 2 standalone composition IDs and the 1
  standalone Send Now ID; its Make trace requested only the Send Now fixture.
- The Docker host-build and build-image fallback selections are covered by the
  runner's fake Docker test. A real Docker E2E run was not performed because
  this workspace has no E2E runtime/build image.
- No user-facing UI changed, so viewport and visual review do not apply.

Toolchains were Node v24.16.0, pnpm 9.15.9, Go 1.26.0 linux/amd64, and the
installed Chromium project. Managed builds shared the same isolated Go cache
at `~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-gocache`.
The measured command durations were 100.6 s for warm composition, 561.6 s for
Send Now, 59.9 s for the mixed run, and 125.9 s for delivery recovery. Their
process-tree peak RSS estimates were 5.3, 15.1, 5.5, and 5.3 GiB respectively.
The Send Now build overlapped unrelated Go builds using the host's serialized
compiler lock.



Current review-fix verification on 2026-12-19: cold/warm task creation and the mixed Send Now + task-create command with `--output test` pass. The Send Now fixture remains selected in both runner and global setup.


Current-main refresh on the staged tree `b8c0657324725a09ca4cd5fdc0f7920b4375373d` (2026-12-19): runner/global-setup tests pass; the mixed `--output test` selector retains the Send Now fixture. Existing cold/warm and mixed browser receipts are retained for the unchanged selected test sets. The focused 8-file web batch passed 152/152.
```json
[{"id":"focused","attempt":1,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"20cd86e074e1c07cab53f67a2040e03354906e52886ab889c127fbe9f14ff32c","observed":"The cold managed runner selected build-dev and the plugin package only, but Playwright setup failed before test discovery because the imported .mjs resolver was evaluated as CommonJS. No test ID was produced.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-focused-cold.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-focused-cold-make.txt"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-focused-cold.txt":"4766e86f0282118cea6377277c23933b1b4701565280590652696660fd96b5fa","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-focused-cold-make.txt":"6559d8a91b62d53c84640207653c349714d3455b88015ec707e47735f40a8e4a"},"verdict":"fail","resolution":"Changed the shared resolver to CommonJS, retained both specialized artifacts as absent, and repeated the same managed selection with the same isolated Go cache."},{"id":"focused","attempt":2,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"8d83ed9f9bb1aaaecffe0b31608ac2c07a53b0a5aec59ffc9c9c79403d4ce8d5","observed":"The warm managed composition run passed both selected tests: the ordinary chord and legacy 229 composition cases. Neither specialized fixture binary existed before or after the run. The Make trace was identical to the cold attempt: build-dev and the plugin package only.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-focused-warm.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-focused-warm-make.txt"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-focused-warm.txt":"988197b252509ea25bff6dc0542449cdff4155543eb257777d822ebe3a4de547","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-focused-warm-make.txt":"6559d8a91b62d53c84640207653c349714d3455b88015ec707e47735f40a8e4a"},"verdict":"pass","resolution":"Exact independent selection, unchanged test IDs and no specialized fixture prerequisites were verified through the managed host runner and global setup."},{"id":"dependent","attempt":1,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"20cd86e074e1c07cab53f67a2040e03354906e52886ab889c127fbe9f14ff32c","observed":"The new runner matrix failed 5 assertions: host and Docker selection still requested delivery and Send Now fixtures for the independent spec, Send Now selection requested delivery too, and Docker host build selection remained unconditional.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-runner-red-iteration-1.txt"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-runner-red-iteration-1.txt":"73f257160264f4fe87872c283aae63d6e7f0d13cfa5185dc8852b4c92a7ef9d1"},"verdict":"fail"},{"id":"dependent","attempt":2,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"20cd86e074e1c07cab53f67a2040e03354906e52886ab889c127fbe9f14ff32c","observed":"A follow-up Vitest run had one harness failure because an existing fake repository copied run-e2e.sh but not the new resolver. Product selection assertions passed; the fixture copy list was updated.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-runner-green-iteration-1.txt"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-runner-green-iteration-1.txt":"e26c82ab0d16db7cac04cc28cbbe071579f89a056ca63e1ed21678515c1c4c54"},"verdict":"fail","resolution":"The fake host runner now copies the shared CommonJS resolver into its isolated repository."},{"id":"dependent","attempt":3,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"8d83ed9f9bb1aaaecffe0b31608ac2c07a53b0a5aec59ffc9c9c79403d4ce8d5","observed":"The runner suite passed 38 tests; global setup passed 35. Exact Send Now selection passed 1 test with only the Send Now target. Exact delivery selection passed its fixture-dependent recovery test with only the delivery target. The mixed managed run passed 3 tests whose IDs exactly equal the standalone union and selected only Send Now. Unknown globs and full runs select both fixtures; an arbitrary KANDEV_E2E_FIXTURES value cannot override this. Selected artifact presence and stale-source freshness checks remain enforced. The fake Docker test verified both host-built and build-image fallback target selection.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-vitest-runner-final.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-vitest-global-setup-final.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-send-now.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-send-now-make.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-combined.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-combined-make.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-delivery.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-delivery-make.txt"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-vitest-runner-final.txt":"2829f175a395dc890b369cf7a1461d6030c305ae72e3fe3a2dbb02e45fcadac8","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-vitest-global-setup-final.txt":"1efa216ca073b18a36309e202ae3a64913b00bf211d74e42ffed5941d09921bc","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-send-now.txt":"de0a7932cec7ce6883433a90f7e4a36b6ad2188a4efa1b6488524a70638cbf50","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-send-now-make.txt":"dd528637f3722881ffb6866275d5873249c9abd0582a6b9bb36bbe59457a269a","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-combined.txt":"f63859353182a6d0244b3deccaed2fe0ce8fb720cfbd785bfd3cc6a677189792","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-combined-make.txt":"dd528637f3722881ffb6866275d5873249c9abd0582a6b9bb36bbe59457a269a","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-delivery.txt":"3b9caa50397b1677446b609db44bd08606c3fac879411cabbac604e32afb569a","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-delivery-make.txt":"63cd5fcc865dbd9c09a9f47b3896081c668c1338e7832ba740f1b76eaeabafc5"},"verdict":"pass","resolution":"Exact audited fixture dependencies are shared by managed host builds, Docker builds and Playwright global setup. All unlisted selection forms keep the conservative fixture set."},{"id":"focused","attempt":3,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"8860efdaec1d4b4e9d6527b7868de61e50fdb7a95814d0670e22c3442790ed0c","observed":"Current-input selector tests passed 38 cases, global setup passed 35, and the managed production Chromium composition run passed both selected cases. Earlier cold-run failure and warm-run recovery remain preserved in attempts 1 and 2.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-vitest-runner-lint-fix-resume-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-vitest-global-setup-lint-fix-resume-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-managed-composition-lint-fix-resume-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-06-diffcheck-lint-fix-resume-iteration-1.txt"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-vitest-runner-lint-fix-resume-iteration-1.txt":"5235b0d97c68fcf4fca3351d072076c62ef0624cbae2c34118d196d580230b6c","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-vitest-global-setup-lint-fix-resume-iteration-1.txt":"7cb433bd269dfdf7ffe2d8149bb64714868103810b0581bf845de1560b49dc97","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-managed-composition-lint-fix-resume-iteration-1.txt":"c70797ee0f8993bf0423dbe60b1e621044ea62f4506a0bee2fad57e01c11171b","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-06-diffcheck-lint-fix-resume-iteration-1.txt":"93db54478ec5920dbb9dee4d658e7d3d4bd4b78c68444f122059211d26fe2f2f"},"verdict":"pass","resolution":"Re-ran exact helper and global-setup tests and a managed current-input production run; prior cold/warm evidence remains available."},{"id":"dependent","attempt":4,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"8860efdaec1d4b4e9d6527b7868de61e50fdb7a95814d0670e22c3442790ed0c","observed":"Current-input selector and global setup suites passed 38 and 35 cases; the managed mixed composition plus Send Now run passed 3 tests and delivery recovery passed 2. Test assertions cover unknown/glob/full fallback, Docker target selection, selected artifact freshness and stale-source rejection.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-vitest-runner-lint-fix-resume-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-vitest-global-setup-lint-fix-resume-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-managed-composition-send-now-lint-fix-resume-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-managed-delivery-lint-fix-resume-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-06-diffcheck-lint-fix-resume-iteration-1.txt"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-vitest-runner-lint-fix-resume-iteration-1.txt":"5235b0d97c68fcf4fca3351d072076c62ef0624cbae2c34118d196d580230b6c","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-vitest-global-setup-lint-fix-resume-iteration-1.txt":"7cb433bd269dfdf7ffe2d8149bb64714868103810b0581bf845de1560b49dc97","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-managed-composition-send-now-lint-fix-resume-iteration-1.txt":"bf61e5d40582690c34208c95dbe98cfaa46dc6e823a622b79bd9b54b1d5bd5a0","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-managed-delivery-lint-fix-resume-iteration-1.txt":"5049f4833f0073161cedc6951f850637022f138c8415fd63e12ac0289ab1dc88","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-06-diffcheck-lint-fix-resume-iteration-1.txt":"93db54478ec5920dbb9dee4d658e7d3d4bd4b78c68444f122059211d26fe2f2f"},"verdict":"pass","resolution":"Re-ran helper tests and managed production runs for the mixed Send Now path and delivery recovery. The shared build contention delay is retained in the delivery transcript."},{"id":"focused","attempt":4,"revision":"a3301a9d5de01eee93e3a5a4c4568cebd2449b3e","digest":"777a36f007f0e09e6ab3801bd8187ab812e488c00a0ada71b3b642a360069b41","observed":"The fixture selector and global setup ran in the integrated frontend suite. The focused case excludes unrelated fixture builds.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-unit.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-types.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-i18n.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-fixture.log"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-unit.log":"ab41f9368ad946920e3e6c61c7ab478d71d35a8e00061bbdfcc56101ef6ca220","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-types.log":"dd4fa2daa88b7a28cc4cef30e14a052e147005c8a266581a80da7803587410e4","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-i18n.log":"86f15f8386affed10d0041764ad3651d63851e0782407e5fe24445d1f62398c9","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-fixture.log":"15c16f2dbd42cf7002073cf4f214a3cbbd861e8f3bb7616153677fc5573b94f8"},"verdict":"pass","resolution":"Verified on the integrated branch on 2026-12-19."},{"id":"dependent","attempt":5,"revision":"a3301a9d5de01eee93e3a5a4c4568cebd2449b3e","digest":"777a36f007f0e09e6ab3801bd8187ab812e488c00a0ada71b3b642a360069b41","observed":"The selector and setup tests checked dependent and mixed selections. The combined task creation and send-now browser run passed with the rebuilt artifacts.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-unit.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-types.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-i18n.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-fixture.log"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-unit.log":"ab41f9368ad946920e3e6c61c7ab478d71d35a8e00061bbdfcc56101ef6ca220","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-types.log":"dd4fa2daa88b7a28cc4cef30e14a052e147005c8a266581a80da7803587410e4","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-i18n.log":"86f15f8386affed10d0041764ad3651d63851e0782407e5fe24445d1f62398c9","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-fixture.log":"15c16f2dbd42cf7002073cf4f214a3cbbd861e8f3bb7616153677fc5573b94f8"},"verdict":"pass","resolution":"Verified on the integrated branch on 2026-12-19."},{"id":"focused","verdict":"pass","observed":"Cold and warm host task-create composition runs pass. Focused runner and global-setup tests pass in the current 89-test suite.","evidence":["~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-focused-host-e2e.log","~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-focused-host-warm-e2e.log","~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-11-web-focused-final.log"],"resolution":"The unchanged exact-spec selection still avoids both unrelated fixtures.","attempt":5,"revision":"7aab11e36bb67b05e086e009ccb27e1d0df7064a","digest":"886c20b765e416dfcfc998bf104bb1c7233cc45346daa8ea9f9a8e46b03207bf","sha256":{"~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-focused-host-e2e.log":"7dc93d764e829f3a9694f7ba688b425a52867595897e870f1589d1717c58a81e","~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-focused-host-warm-e2e.log":"c8e5f2514f3354d2137d263033f3e97b41737c4c02f048fd94eb6eb7ff772eb5","~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-11-web-focused-final.log":"b90f853ee7e1f580fa0ae2f6ec8a5868f27aecea084b25473d8cc8ad2ac6ef7c"}},{"id":"dependent","verdict":"pass","observed":"The mixed runner invocation with `--output test` retains the Send Now fixture and executes Send Now plus task-create tests 4/4. Runner resolution, global-setup parity and targeted fixture tests pass.","evidence":["~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-selection-exact-args.log","~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-mixed-runner-exact-e2e.log","~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-11-web-focused-final.log"],"resolution":"The option value is consumed at the caller boundary; earlier arguments are preserved.","attempt":6,"revision":"7aab11e36bb67b05e086e009ccb27e1d0df7064a","digest":"886c20b765e416dfcfc998bf104bb1c7233cc45346daa8ea9f9a8e46b03207bf","sha256":{"~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-selection-exact-args.log":"6ab4a553c4aacf753df01bff8be44e98359ab3836d1b80d2f67966c9b2b7785d","~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-mixed-runner-exact-e2e.log":"91a04e3aebeff8b0a788b2f1f22481b4cd9a29b26eed4bd08ba7df517114b1b6","~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-11-web-focused-final.log":"b90f853ee7e1f580fa0ae2f6ec8a5868f27aecea084b25473d8cc8ad2ac6ef7c"}},{"id":"focused","attempt":6,"revision":"tree:b8c0657324725a09ca4cd5fdc0f7920b4375373d","digest":"ac7f77b811aa56dfb0ade4892d9bd1eb09e7cfa921494ce016458a171c0843d0","observed":"The current runner and Playwright global-setup tests pass as part of the final 8-file Vitest run (152/152); the previous isolated cold and warm managed task-create runs still cover the same selected test IDs and build set. The current runner regression tests cover empty fixture arrays and the changed option parsing.","evidence":["/root/.cache/kdev-control/runs/review-6011-main-merge/fixture-runner-current.log","/root/.cache/kdev-control/runs/review-6011-main-merge/final-0eb/web-focused.log","/root/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-focused-host-e2e.log","/root/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-focused-host-warm-e2e.log"],"resolution":"Refreshed current inputs after the main integration. Existing cold/warm browser proof remains applicable to the nonempty build selection; current runner/global-setup tests validate the refreshed shell and option-handling paths.","sha256":{"/root/.cache/kdev-control/runs/review-6011-main-merge/fixture-runner-current.log":"36e6d97ec5dfe7a177d375807e86de544582365681b500d533a7476b40366e69","/root/.cache/kdev-control/runs/review-6011-main-merge/final-0eb/web-focused.log":"ba4481cdd1fb040ab5144d758c9da4ca59d5d574e371d129cacfd4d7694102a6","/root/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-focused-host-e2e.log":"7dc93d764e829f3a9694f7ba688b425a52867595897e870f1589d1717c58a81e","/root/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-focused-host-warm-e2e.log":"c8e5f2514f3354d2137d263033f3e97b41737c4c02f048fd94eb6eb7ff772eb5"},"verdict":"pass"},{"id":"dependent","attempt":7,"revision":"tree:b8c0657324725a09ca4cd5fdc0f7920b4375373d","digest":"ac7f77b811aa56dfb0ade4892d9bd1eb09e7cfa921494ce016458a171c0843d0","observed":"The current runner/global-setup regression suite passes, and the exact mixed selector invocation with `--output test` returns `build-e2e-send-now-fixture`. The recorded managed mixed-browser run passed 4/4 with the same Send Now and task-create test selection.","evidence":["/root/.cache/kdev-control/runs/review-6011-main-merge/fixture-runner-current.log","/root/.cache/kdev-control/runs/review-6011-main-merge/final-0eb/web-focused.log","/root/.cache/kdev-control/runs/review-6011-main-merge/final-0eb/fixture-selector-exact-args.log","/root/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-mixed-runner-exact-e2e.log"],"resolution":"The current runner preserves arguments before the Playwright option boundary, and global setup chooses the same fixture as the shell runner.","sha256":{"/root/.cache/kdev-control/runs/review-6011-main-merge/fixture-runner-current.log":"36e6d97ec5dfe7a177d375807e86de544582365681b500d533a7476b40366e69","/root/.cache/kdev-control/runs/review-6011-main-merge/final-0eb/web-focused.log":"ba4481cdd1fb040ab5144d758c9da4ca59d5d574e371d129cacfd4d7694102a6","/root/.cache/kdev-control/runs/review-6011-main-merge/final-0eb/fixture-selector-exact-args.log":"6ab4a553c4aacf753df01bff8be44e98359ab3836d1b80d2f67966c9b2b7785d","/root/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-mixed-runner-exact-e2e.log":"91a04e3aebeff8b0a788b2f1f22481b4cd9a29b26eed4bd08ba7df517114b1b6"},"verdict":"pass"},{"id":"focused","attempt":7,"revision":"3b8d40914d81b25b9e0985bdd294b4aac635a84a","digest":"4841faeea4f8b2e2230baa6e70588b89cc07512a338bb3488283d8352e839faa","observed":"The merged runner, fixture-command and global setup suites passed 80 tests. Focused selection keeps unrelated fixtures out of the build. The earlier browser logs cover unchanged spec files and were not rerun.","evidence":["/root/.cache/kdev-control/runs/fix6011-2208/merge-web","/root/.cache/kdev-control/runs/fix6011-2208/select","/root/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-focused-host-e2e.log","/root/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-focused-host-warm-e2e.log"],"resolution":"Merged runtime-specific rebuild targets with the existing Playwright fixture selection and checked both paths.","sha256":{"/root/.cache/kdev-control/runs/fix6011-2208/merge-web":"9d49a4eb2b10c6ec7ced7e48e380f980e7d0a9b10d7df24b0986403fe9b8c72f","/root/.cache/kdev-control/runs/fix6011-2208/select":"6ab4a553c4aacf753df01bff8be44e98359ab3836d1b80d2f67966c9b2b7785d","/root/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-focused-host-e2e.log":"7dc93d764e829f3a9694f7ba688b425a52867595897e870f1589d1717c58a81e","/root/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-focused-host-warm-e2e.log":"c8e5f2514f3354d2137d263033f3e97b41737c4c02f048fd94eb6eb7ff772eb5"},"verdict":"pass"},{"id":"dependent","attempt":8,"revision":"3b8d40914d81b25b9e0985bdd294b4aac635a84a","digest":"4841faeea4f8b2e2230baa6e70588b89cc07512a338bb3488283d8352e839faa","observed":"The merged runner, fixture-command and global setup suites passed 80 tests. The mixed selection with --output test retained build-e2e-send-now-fixture. The earlier browser logs cover unchanged spec files and were not rerun.","evidence":["/root/.cache/kdev-control/runs/fix6011-2208/merge-web","/root/.cache/kdev-control/runs/fix6011-2208/select","/root/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-mixed-runner-exact-e2e.log"],"resolution":"Merged runtime-specific rebuild targets with the existing Playwright fixture selection and checked both paths.","sha256":{"/root/.cache/kdev-control/runs/fix6011-2208/merge-web":"9d49a4eb2b10c6ec7ced7e48e380f980e7d0a9b10d7df24b0986403fe9b8c72f","/root/.cache/kdev-control/runs/fix6011-2208/select":"6ab4a553c4aacf753df01bff8be44e98359ab3836d1b80d2f67966c9b2b7785d","/root/.cache/kdev-control/runs/review-6011-7d0d/fix-round-10/fixture-mixed-runner-exact-e2e.log":"91a04e3aebeff8b0a788b2f1f22481b4cd9a29b26eed4bd08ba7df517114b1b6"},"verdict":"pass"}]
```
