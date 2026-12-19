---
id: "06-pressure"
specification_version: 1
title: "Detect resource pressure"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-005.4
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---

# Task 06: Detect resource pressure

## Summary

Attach timestamped, optional pressure evidence to the current session metrics and slow background Git reads only during sustained pressure.

## In scope

Reuse existing sampling. Compare finite cgroup limits, pressure or reclaim trends and boot-scoped OOM deltas. Preserve availability flags and timestamps. Inject a clock for throttling, recovery and missing telemetry. Task 07 owns user-facing proof.

## Out of scope

Killing processes, increasing polling, changing offline budgets or showing new UI in this order.

## Acceptance

1. Sustained pressure and OOM evidence remain distinct. Missing inputs and isolated high usage cause no false kill report.
2. Only affected periodic reads slow down. Manual refresh and status probes remain available and polling recovers.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/metrics/collector.go",
    "apps/backend/internal/system/metrics/collector_linux.go",
    "apps/backend/internal/system/metrics/collector_linux_test.go",
    "apps/backend/internal/system/metrics/collector_darwin.go",
    "apps/backend/internal/system/metrics/collector_darwin_nocgo.go",
    "apps/backend/internal/system/metrics/collector_windows.go",
    "apps/backend/internal/system/metrics/collector_other.go",
    "apps/backend/internal/system/metrics/types.go",
    "apps/backend/internal/system/metrics/service.go",
    "apps/backend/internal/system/metrics/service_test.go",
    "apps/web/lib/types/system.ts",
    "apps/web/lib/state/session-read-coordinator.ts",
    "apps/web/hooks/domains/session/session-git-pressure.ts",
    "apps/web/hooks/domains/session/use-session-commits.ts",
    "apps/web/hooks/domains/session/use-cumulative-diff.ts",
    "apps/web/hooks/domains/session/use-session-git-reads.test.ts",
    "apps/backend/internal/system/metrics/collector_linux_unknown_streak_test.go",
    "apps/web/lib/state/session-read-coordinator.test.ts"
  ],
  "scenarios": [
    {
      "id": "pressure-signals",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-005.4"
      ],
      "owner": "06-pressure",
      "setup": "Feed sustained stalls and low memory, then recovery, missing PSI, an idle high percentage, unavailable samples between high and healthy readings, and a reboot.",
      "action": "Advance the collector one sample at a time.",
      "expected": "Sustained pressure and OOM evidence remain distinct. Missing inputs and isolated high usage cause no false kill report; unavailable readings break pending high and healthy streaks without treating unknown as healthy.",
      "check": "Go metrics tests compare timestamps, boot resets, stale state, unknown gaps and all transitions.",
      "surfaces": []
    },
    {
      "id": "polling",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-005.4"
      ],
      "owner": "06-pressure",
      "setup": "Two visible sessions with periodic Git reads and only one under pressure.",
      "action": "Advance timers, manually refresh, disconnect and recover.",
      "expected": "Only affected periodic reads slow down. Manual refresh and status probes remain available and polling recovers.",
      "check": "Vitest fake clock verifies request counts, session switch and stale responses.",
      "surfaces": []
    }
  ]
}
```

## Verification

Start with the failing pressure-signals case. Replay the idle Sprite 2 readings alongside a real pressure sequence to expose false alarms and confirm recovery traffic still runs. Save the before and after results and the independent observations named in each scenario. Require executed assertions and record any skipped prerequisite as a gap.

```bash
(cd apps/backend && go test -trimpath -race ./internal/system/metrics -count=1)
(cd apps/web && pnpm exec vitest run hooks/domains/session/use-session-git-reads.test.ts)
git diff --check
```

## Files likely touched

- `apps/backend/internal/system/metrics/collector_linux.go`
- `apps/backend/internal/system/metrics/types.go`
- `apps/backend/internal/system/metrics/service.go`
- `apps/backend/internal/system/metrics/service_test.go`
- `apps/web/hooks/domains/session/use-session-commits.ts`
- `apps/web/hooks/domains/session/use-session-git-reads.test.ts`

## Dependencies

None.

## Risks

Replay the idle Sprite 2 readings alongside a real pressure sequence to expose false alarms and confirm recovery traffic still runs.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/platform/requirements/remote-executor-continuity.md), [system design](../../specs/platform/system-design/remote-executor-continuity.md), [provider preflight](preflight.md) and the existing fixtures listed above. Include any additional touched sources and tests in the scenario inputs before recording evidence.

## Results

The collector now emits optional, timestamped pressure evidence for each execution source. Linux uses finite `memory.max`/`memory.high` limits, cgroup memory usage, PSI `some avg10`, reclaim counters and boot-scoped `oom_kill` deltas. Three consecutive constrained samples with corroborating pressure activate the signal; three healthy samples clear it. Missing or unlimited measurements remain unknown, and boot changes, counter resets and stale sampling gaps do not carry the trend forward. Other platforms return unavailable evidence.

The service preserves the pressure evidence on the matching execution session. The Changes panel applies a bounded delay only to background commits and diff reads for that exact session when the sample is fresh, available and sustained. Initial reads, readiness retries, manual refetches and liveness traffic stay immediate. Pressure recovery schedules the pending read promptly; stale samples and disconnects cancel delayed work. The user-facing pressure notice is owned by Task 07, so viewport review does not apply to this order.

Verification passed:

- `(cd apps/backend && go test -trimpath -race ./internal/system/metrics -count=1)` passed, including the recorded idle Sprite reading (51,052,544 bytes, unlimited cgroup limits, no PSI) and pressure, recovery, OOM, missing-signal, boot-reset and stale-sample cases.
- `(cd apps/web && pnpm exec vitest run hooks/domains/session/use-session-git-reads.test.ts)` passed all 18 tests, including per-session request counts, immediate readiness/manual reads, recovery and disconnect behavior.
- `(cd apps/web && pnpm run typecheck)` passed.
- Scoped changed-Go lint passed with 0 issues; `git diff --check` passed.
- The Windows metrics test package cross-compiled. The Darwin no-cgo production metrics package built successfully.

Failed attempts remain in the private evidence directory. The first pressure Go run stopped at compilation because its new evidence types were not implemented yet; it did not execute assertions (`06-pressure-red.txt`, SHA-256 `ded93cb55354a5d48fbfc4a3434c2162567f894187e04c0b5a58f515f1c8718b`). The first web run exposed two polling assertions before the change (`06-polling-red.txt`, `ed8ac06027bb06148c3ec8b667bd72981f1358d82d16b1f2a5077f9f5be591a7`). An intermediate web run exposed a stale test sample at the 30-second boundary; the test was corrected to refresh its sample and the final run passed (`06-polling-iteration-1.txt`, `ceef251fcdf4436d1ddf60c960f87a94508281af1886ed7142d1cdcfb88a1eb7`). The first Go lint run found excessive collector complexity and an unchecked PSI file close; helpers and explicit close handling fixed both (`06-go-lint.txt`, `35e0877dabd4e476ceacfa1149b317c9194c0092e09602503467b20a5a84606a`). An additional Darwin no-cgo test-binary build remains blocked by existing test references to cgo-only helpers; the production package build passes (`06-metrics-darwin-build.txt`, `3a96cf9e4a5d10290b1640471f3b7cc09090e6609f52e719177ea3ab3f69827e`).



Current review-fix verification on 2026-12-19: the metrics race suite passes, and the exact Git-read polling fake-clock suite passes 18/18.


Current-main refresh on staged tree `b8c0657324725a09ca4cd5fdc0f7920b4375373d` (2026-12-19): the metrics race suite and focused web batch passed. The coordinator keeps the 100 ms invalidation burst bounded; prior exact 18/18 polling evidence matches the unchanged polling inputs.
```json
[{"id":"pressure-signals","attempt":1,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"9e8e358e753589d1868a19f7ea9149cfaa8dbdff19b0588b443e1748fce8db4a","observed":"The Linux metrics race suite passed. The captured idle Sprite sample remains unknown rather than reporting pressure or an OOM kill; three corroborated constrained samples activate pressure, three healthy samples clear it, and OOM deltas remain separate. Missing PSI with no reclaim change, boot changes, counter resets and stale sampling gaps do not create a false sustained signal. Windows cross-compilation, Darwin no-cgo production build and scoped Go lint passed.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-pressure-go-final.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-go-lint-final.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-cross-platform-builds.txt"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-pressure-go-final.txt":"ad843a295501b068fa60d504cfe11c611aa44fc37900faa02bec7a6d84aa00c2","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-go-lint-final.txt":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-cross-platform-builds.txt":"ae12b183dbf8ab0caf890889868056ae90657c7ea9d9d05944d6d390ec18e51d"},"verdict":"pass"},{"id":"polling","attempt":1,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"9e8e358e753589d1868a19f7ea9149cfaa8dbdff19b0588b443e1748fce8db4a","observed":"All 18 focused Vitest cases passed. Only the pressured session's periodic commits and diff reads are delayed; initial and readiness reads, idle sibling requests, explicit refresh, stale-pressure handling, disconnect cancellation and recovery retain the expected request timing. Web typecheck passed.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-polling-final.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-web-typecheck.txt"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-polling-final.txt":"89fadada8445b30b1cd5bc91bf348d2026ce834e659230fcd2d92f13ddf17a07","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-web-typecheck.txt":"dd4fa2daa88b7a28cc4cef30e14a052e147005c8a266581a80da7803587410e4"},"verdict":"pass"},{"id":"pressure-signals","attempt":2,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"1167dc0366e45c0380075562fb38243cf10cdb4c7f81e4be15c86b1e4029e029","observed":"The current-input metrics race suite passed against the shared pressure and recovery changes. Timestamped pressure and OOM remain separate, missing or stale inputs do not infer a kill, and constrained/healthy transitions are covered. The web typecheck, cross-platform builds, scoped Go lint and diff check passed.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-pressure-go-refresh-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-web-typecheck-refresh-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-go-lint-final.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-cross-platform-builds.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-diffcheck-refresh-iteration-1.txt"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-pressure-go-refresh-iteration-1.txt":"e9b6223e63f6ee3ff26cdff167c8e13034754fecc1392803c368b3f2ba3ff340","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-web-typecheck-refresh-iteration-1.txt":"dd4fa2daa88b7a28cc4cef30e14a052e147005c8a266581a80da7803587410e4","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-go-lint-final.txt":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-cross-platform-builds.txt":"ae12b183dbf8ab0caf890889868056ae90657c7ea9d9d05944d6d390ec18e51d","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-diffcheck-refresh-iteration-1.txt":"f60c6598443dc839f82abf6314275242dd93670e12326097e2fe1dccac837615"},"verdict":"pass","resolution":"The prior passing attempt became stale after the shared UI pressure model changed. Re-ran the metrics race suite and web typecheck against the current declared inputs; the exact polling suite was refreshed separately."},{"id":"polling","attempt":2,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"1167dc0366e45c0380075562fb38243cf10cdb4c7f81e4be15c86b1e4029e029","observed":"All 18 current-input polling tests passed. Only the exact pressured session's periodic reads are delayed; manual reads and liveness stay available, a stale sample is ignored, a disconnect cancels delayed work, and recovery resumes reads promptly. Web typecheck and diff check passed.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-polling-refresh-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-web-typecheck-refresh-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-diffcheck-refresh-iteration-1.txt"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-polling-refresh-iteration-1.txt":"1dd140d95a65dff9658a1be0918bc5b227d4dba31d5da0cc041f705bfacbd9ee","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-web-typecheck-refresh-iteration-1.txt":"dd4fa2daa88b7a28cc4cef30e14a052e147005c8a266581a80da7803587410e4","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-diffcheck-refresh-iteration-1.txt":"f60c6598443dc839f82abf6314275242dd93670e12326097e2fe1dccac837615"},"verdict":"pass","resolution":"The previous polling result was stale after shared pressure-hook changes. The exact focused test and typecheck now pass against the current declared inputs."},{"id":"pressure-signals","attempt":3,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"d688e219e0c0449bf3abe80f4b4b81772ca681f40ba16044c282fb9488f3ed5c","observed":"The current-input Linux metrics race suite passed. Idle Sprite readings remain unavailable and do not infer pressure or OOM; corroborated pressure, healthy recovery, boot reset, counter reset, missing PSI and stale samples retain separate outcomes. After Prettier, the TypeScript printer produced identical output for all three formatted files and the focused 96 web tests passed.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-metrics-race-lint-fix-resume-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-06-diffcheck-lint-fix-resume-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/pr-publication/prettier-equivalence.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/pr-publication/web-tests.log"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-metrics-race-lint-fix-resume-iteration-1.txt":"b0b94f466145d008d1f2296a573026b2981b7768b5d3eaed0f72a4a0fcb49693","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-06-diffcheck-lint-fix-resume-iteration-1.txt":"93db54478ec5920dbb9dee4d658e7d3d4bd4b78c68444f122059211d26fe2f2f","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/pr-publication/prettier-equivalence.txt":"5d56996bf8969bcb38f4a2f04dfc555bea6aad69c08bc8e5f52aa70e32e94981","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/pr-publication/web-tests.log":"c32f9deba030f18af0d942418cc7de150bb5044f56c22e4a027e96e5dc1cebde"},"verdict":"pass","resolution":"Re-ran the exact race suite against current metrics and lifecycle inputs; no provider credentials are needed."},{"id":"polling","attempt":3,"revision":"ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66","digest":"d688e219e0c0449bf3abe80f4b4b81772ca681f40ba16044c282fb9488f3ed5c","observed":"All 18 current-input polling tests passed. Only the exact pressured session delays periodic Git reads; manual refresh and liveness stay available, stale pressure is ignored, disconnect cancels delayed work and recovery resumes reads. After Prettier, the TypeScript printer produced identical output for all three formatted files and the focused 96 web tests passed.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-polling-vitest-lint-fix-resume-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-06-diffcheck-lint-fix-resume-iteration-1.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/pr-publication/prettier-equivalence.txt","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/pr-publication/web-tests.log"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/06-polling-vitest-lint-fix-resume-iteration-1.txt":"b0fc2d02200ff09e0d8a3321f664317228e9edf070c32c1c67483632b13823f3","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/03-06-diffcheck-lint-fix-resume-iteration-1.txt":"93db54478ec5920dbb9dee4d658e7d3d4bd4b78c68444f122059211d26fe2f2f","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/pr-publication/prettier-equivalence.txt":"5d56996bf8969bcb38f4a2f04dfc555bea6aad69c08bc8e5f52aa70e32e94981","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/pr-publication/web-tests.log":"c32f9deba030f18af0d942418cc7de150bb5044f56c22e4a027e96e5dc1cebde"},"verdict":"pass","resolution":"Re-ran the exact polling suite after the lint-only test organization change; no assertions were weakened."},{"id":"pressure-signals","attempt":4,"revision":"9ffec25f4c98fa0ccdd432fc6e3709f52fbb792c","digest":"d69756c5fa9c5395cc99efd3928906555a83cb1d83849a1d9a4116c6ac9183dd","observed":"The metrics race suite passed for the integrated version, including unavailable readings, sustained pressure and recovery.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-fix-metrics.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-red.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-green.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-fix-type.log"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-fix-metrics.log":"a02239bde9dbcd84c9d5044ce852eba301c4fedfe2b43965f2079b435111548c","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-red.log":"be41f5daa56e974e36790550aadb59e36aca6a89dd26bc40438fb399356317b2","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-green.log":"e5aa7de48a2531a39f8178161ac129257caf94aaa558c631db5ad7fb38fac5e1","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-fix-type.log":"dd4fa2daa88b7a28cc4cef30e14a052e147005c8a266581a80da7803587410e4"},"verdict":"pass","resolution":"Verified on the integrated branch on 2026-12-19."},{"id":"polling","attempt":4,"revision":"9ffec25f4c98fa0ccdd432fc6e3709f52fbb792c","digest":"d69756c5fa9c5395cc99efd3928906555a83cb1d83849a1d9a4116c6ac9183dd","observed":"The six frontend failures reproduced before the fix. All 89 tests then passed across the chat composer, Git pressure, commit snapshots, cumulative diff and read coordinator suites. Zero-delay retries run once the active request clears.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-fix-metrics.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-red.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-green.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-fix-type.log"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-fix-metrics.log":"a02239bde9dbcd84c9d5044ce852eba301c4fedfe2b43965f2079b435111548c","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-red.log":"be41f5daa56e974e36790550aadb59e36aca6a89dd26bc40438fb399356317b2","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-green.log":"e5aa7de48a2531a39f8178161ac129257caf94aaa558c631db5ad7fb38fac5e1","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-fix-type.log":"dd4fa2daa88b7a28cc4cef30e14a052e147005c8a266581a80da7803587410e4"},"verdict":"pass","resolution":"Verified on the integrated branch on 2026-12-19."},{"id":"pressure-signals","attempt":5,"revision":"a3301a9d5de01eee93e3a5a4c4568cebd2449b3e","digest":"c1e630db74ef51264775e1e11947c55c46805e9ba4c0f081af2a0a797485f05e","observed":"The Linux metrics race suite verified pressure assessment, stale samples, missing readings and recovery.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-unit.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-types.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-i18n.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-fix-metrics.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-red.log"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-unit.log":"ab41f9368ad946920e3e6c61c7ab478d71d35a8e00061bbdfcc56101ef6ca220","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-types.log":"dd4fa2daa88b7a28cc4cef30e14a052e147005c8a266581a80da7803587410e4","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-i18n.log":"86f15f8386affed10d0041764ad3651d63851e0782407e5fe24445d1f62398c9","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-fix-metrics.log":"a02239bde9dbcd84c9d5044ce852eba301c4fedfe2b43965f2079b435111548c","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-red.log":"be41f5daa56e974e36790550aadb59e36aca6a89dd26bc40438fb399356317b2"},"verdict":"pass","resolution":"Verified on the integrated branch on 2026-12-19."},{"id":"polling","attempt":5,"revision":"a3301a9d5de01eee93e3a5a4c4568cebd2449b3e","digest":"c1e630db74ef51264775e1e11947c55c46805e9ba4c0f081af2a0a797485f05e","observed":"The merged Git and chat suites passed, including retries after overlapping live commits and pressure-scoped delays.","evidence":["~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-unit.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-types.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-i18n.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-fix-metrics.log","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-red.log"],"sha256":{"~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-unit.log":"ab41f9368ad946920e3e6c61c7ab478d71d35a8e00061bbdfcc56101ef6ca220","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-types.log":"dd4fa2daa88b7a28cc4cef30e14a052e147005c8a266581a80da7803587410e4","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/merge-i18n.log":"86f15f8386affed10d0041764ad3651d63851e0782407e5fe24445d1f62398c9","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-fix-metrics.log":"a02239bde9dbcd84c9d5044ce852eba301c4fedfe2b43965f2079b435111548c","~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/web-red.log":"be41f5daa56e974e36790550aadb59e36aca6a89dd26bc40438fb399356317b2"},"verdict":"pass","resolution":"Verified on the integrated branch on 2026-12-19."},{"id":"pressure-signals","verdict":"pass","observed":"The full metrics package passes with race detection. Regression coverage proves unavailable samples break pending-high and healthy streaks while preserving already-sustained pressure as unknown rather than healthy.","evidence":["~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-11-metrics-race.log"],"resolution":"Unknown readings reset streak counters without clearing measured sustained pressure.","attempt":6,"revision":"7aab11e36bb67b05e086e009ccb27e1d0df7064a","digest":"8eae3647c4bce4a89a7754603f83b8fcd7d380b434b243bb538508c338eb86ba","sha256":{"~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-11-metrics-race.log":"e9c7209672a9ca0c69920bb42d09931eb8b55061caf826c9eebdc5cb9f333059"}},{"id":"polling","verdict":"pass","observed":"The exact fake-clock session Git-read polling suite passes 18/18, including session switching, manual refresh, stale-response ownership and recovery.","evidence":["~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-11-session-git-reads.log"],"resolution":"Session-scoped throttling remains independent of manual refresh and status probes.","attempt":6,"revision":"7aab11e36bb67b05e086e009ccb27e1d0df7064a","digest":"8eae3647c4bce4a89a7754603f83b8fcd7d380b434b243bb538508c338eb86ba","sha256":{"~/.cache/kdev-control/runs/review-6011-7d0d/fix-round-11-session-git-reads.log":"b2736d62aaa79033819328ffda778f361e1729c68844a9ff4f8ac29fec722ac5"}},{"id":"pressure-signals","attempt":7,"revision":"5f5b311004b7cf61fc29aaca75b2e3462d373b8c","digest":"19c355e9d04b2fd5bcb697a909733c7d9d5bdc5adf05951cf7a1827a8fe74454","observed":"The current Linux metrics race suite passes. Missing/unavailable samples break pending-high and healthy streaks; the existing unknown-pressure and recovery assertions remain intact.","evidence":["~/.cache/kdev-control/runs/review-6011-09ba/fix-round-1/plan-06-metrics-final.log"],"sha256":{"~/.cache/kdev-control/runs/review-6011-09ba/fix-round-1/plan-06-metrics-final.log":"b5a6556a92837a41f99b846f1e02fbc68388605fa3b7c901a81f3718902872f0"},"verdict":"pass","resolution":"Unavailable samples reset the in-progress streaks without fabricating a healthy reading."},{"id":"polling","attempt":7,"revision":"5f5b311004b7cf61fc29aaca75b2e3462d373b8c","digest":"19c355e9d04b2fd5bcb697a909733c7d9d5bdc5adf05951cf7a1827a8fe74454","observed":"The polling hook passes 18/18 tests. The coordinator regression also passes continuous five-second invalidations across 90 seconds, preserves the first deadline during an in-flight read, and keeps manual refresh immediate.","evidence":["~/.cache/kdev-control/runs/review-6011-09ba/fix-round-1/plan-06-polling-final.log","~/.cache/kdev-control/runs/review-6011-09ba/fix-round-1/web-green-final.log"],"sha256":{"~/.cache/kdev-control/runs/review-6011-09ba/fix-round-1/plan-06-polling-final.log":"af588602d5602058844b495640a25b03a71cff4197495b0333dbef3d96711df6","~/.cache/kdev-control/runs/review-6011-09ba/fix-round-1/web-green-final.log":"3fd00c7225129d2e5ee211d6fb88106282f92846fef04c928801cb658f19fd63"},"verdict":"pass","resolution":"Background invalidation churn cannot move the bounded refresh deadline; explicit refresh remains immediate."},{"id":"pressure-signals","attempt":8,"revision":"tree:b8c0657324725a09ca4cd5fdc0f7920b4375373d","digest":"a06b2a74403915125509518c42e9217c3dffe8555652b463787acdee3ddb1437","observed":"The current metrics package race suite passes. It exercises missing and unavailable readings, sustained pressure, recovery, OOM deltas, and unknown-sample streak resets.","evidence":["/root/.cache/kdev-control/runs/review-6011-main-merge/final-0eb/metrics-race.log"],"resolution":"Refreshed the pressure signal proof after the Linux collector helper lint correction; the correction only names the shared `max` token and the current race run passes.","sha256":{"/root/.cache/kdev-control/runs/review-6011-main-merge/final-0eb/metrics-race.log":"910da5e43d9cff6901bebafc92d9207af3add32029e0e6a04030071b3af0d9a0"},"verdict":"pass"},{"id":"polling","attempt":8,"revision":"tree:b8c0657324725a09ca4cd5fdc0f7920b4375373d","digest":"a06b2a74403915125509518c42e9217c3dffe8555652b463787acdee3ddb1437","observed":"The current 8-file Vitest run passes 152/152 and includes the pressure hooks, session Git reads, and coordinator tests. The exact polling suite also passed 18/18 on the same coordinator inputs; 100 ms invalidation bursts still refresh at the bounded 30-second deadline, and manual refresh remains immediate.","evidence":["/root/.cache/kdev-control/runs/review-6011-main-merge/final-0eb/web-focused.log","/root/.cache/kdev-control/runs/review-6011-staged8b1d/polling.log"],"resolution":"The current-tree focused web suite and matching polling regression receipt refresh the stale work-order digest; the later main merge did not change these polling inputs.","sha256":{"/root/.cache/kdev-control/runs/review-6011-main-merge/final-0eb/web-focused.log":"ba4481cdd1fb040ab5144d758c9da4ca59d5d574e371d129cacfd4d7694102a6","/root/.cache/kdev-control/runs/review-6011-staged8b1d/polling.log":"eefa32bbbc8911989d38c28b84c8b47970474428b83d9d1dc0419cdb814d8a81"},"verdict":"pass"}]
```

## Resume

```json
{"progress":"The PR fixup binds pressure to the current execution, expires stalled samples and refreshes user-selected comparisons immediately. The focused web suite passed 82 tests. Desktop Chromium and emulated mobile Chrome each passed both targeted recovery and pressure cases with the CI backend.","files":"session-git-pressure.ts, session-read-coordinator.ts, use-session-commits.ts, base-branch-picker.tsx and the recovery consumers and tests","evidence":"Private fix6011-2208 run logs vit-current, test-chromium and test-mobile-chrome. Earlier results below the Results heading apply only to their recorded inputs.","remaining":"Refresh pressure and polling receipts together once the collector timestamp fix is integrated. The shared Go compilation queue prevented a local race result.","next":"Check the backend race job and focused polling assertions against the integrated revision."}
```
