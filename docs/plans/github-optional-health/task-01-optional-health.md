---
id: "01-optional-health"
specification_version: 1
title: "Separate optional health from setup readiness"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.1
  - AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.2
  - AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.3
  - AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.4
system_design:
  - ../../specs/integrations/system-design/github-connection-health.md
---
# Task 01: Separate optional health from setup readiness

## Summary

Implement the checker and consumer as one atomic vertical correction. Preserve
configured-connection diagnostics and existing authorization.

## In scope

Health snapshot metadata, warning predicate, domain auth hook, dialog consumption,
focused regressions and integrated desktop/phone verification.

## Out of scope

Credentials, migrations, bootstrap workspace selection and unrelated layout.

## Acceptance

- Empty configuration contributes no issue while degraded configurations remain visible.
- Improve Kandev explicitly handles missing setup even with an empty issue list.
- Snapshot consistency, legacy fallback and desktop/phone recovery pass focused checks.

## ASCII UI preview

```text
UI-01: Settings > System > Status; no GitHub configured, other checks pass.
Before: Health [1 issue]  GitHub not authenticated
After:  Health [healthy] No GitHub setup issue

UI-02: Improve Kandev opened without GitHub (including skip-intro).
[Improve Kandev]
[GitHub setup guidance]
[Configure GitHub] [Cancel]
Contribution submission unavailable until setup is satisfied.
```
See [combined preview](plan.md#ascii-ui-preview). UI-01 maps to AC .1/.2/.4;
UI-02 maps to AC .3/.4. Preserve current phone composition and localized copy.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/health/checks.go",
    "apps/backend/internal/health/checks_test.go",
    "apps/backend/internal/health/service.go",
    "apps/backend/internal/health/service_test.go",
    "apps/backend/internal/health/types.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/github/store_connections.go",
    "apps/web/lib/types/health.ts",
    "apps/web/lib/api/domains/health-api.ts",
    "apps/web/components/improve-kandev-dialog.tsx",
    "apps/web/components/improve-kandev-dialog.test.tsx",
    "apps/web/hooks/domains/system/use-improve-kandev-auth.ts",
    "apps/web/e2e/tests/system-health-dialog.spec.ts",
    "apps/web/e2e/tests/improve-kandev.spec.ts",
    "apps/web/e2e/tests/mobile-system-health-dialog.spec.ts",
    "apps/web/e2e/tests/mobile-improve-kandev.spec.ts",
    "apps/web/hooks/domains/system/use-improve-kandev-auth.test.tsx",
    "apps/web/hooks/domains/system/use-improve-kandev-bootstrap.ts",
    "docs/specs/workspaces/system-design/improve-kandev.md",
    "docs/public/operations.md",
    "apps/web/src/locales/en/common.json",
    "apps/web/src/locales/fr/common.json",
    "apps/web/src/locales/ja/common.json",
    "apps/web/src/locales/ko/common.json",
    "apps/web/src/locales/pseudo/common.json",
    "apps/web/src/locales/pt-pt/common.json",
    "apps/web/src/locales/zh-cn/common.json",
    "apps/web/src/locales/zh-hk/common.json",
    "apps/web/src/locales/zh-tw/common.json",
    ".changelog/pr-6383.json"
  ],
  "scenarios": [
    {
      "id": "health-matrix",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.1",
        "AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.2",
        "AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.4"
      ],
      "owner": "01-optional-health",
      "setup": "empty, active, invalid, suspended, revoked, mixed and error snapshots",
      "action": "run checker and service regressions",
      "expected": "zero configuration produces no issue; broken remains visible; metadata agrees with one read; absent checker omits metadata; unconfigured check summary passes",
      "check": "Go command in Verification",
      "surfaces": []
    },
    {
      "id": "setup-gate",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.3",
        "AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.4"
      ],
      "owner": "01-optional-health",
      "setup": "healthy empty issues plus not_configured metadata; saved skip-intro; legacy payload; stale response; unknown with unavailable versus read-error issues; pending auth with existing dedicated workspace",
      "action": "open and reopen Improve Kandev",
      "expected": "setup prompt prevents submission; repair recovers; legacy fallback retained; pending/missing auth makes zero bootstrap calls, ok starts once; exact matrix and localized fallback fields hold; abort cannot overwrite newer state",
      "check": "Vitest command in Verification",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "integrated-health-and-setup",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.1",
        "AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.2",
        "AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.3",
        "AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.4"
      ],
      "owner": "01-optional-health",
      "setup": "local backend without connections; simulated broken and repair states",
      "action": "open Status and Improve Kandev on desktop and phone; follow setup link; reopen after repair",
      "expected": "Health has no setup issue, other issues remain; setup prompt reachable; refreshed state recovers",
      "check": "Both managed Playwright commands in Verification; inspect UI-01 and UI-02 for overflow, focus, touch targets and recovery",
      "surfaces": [
        "desktop/status",
        "desktop/improve",
        "phone/status",
        "phone/improve"
      ]
    }
  ]
}
```

## Verification

The focused regressions were run before integration: the zero-configuration
checker assertion caught the old warning, and the saved skip-intro case caught a
bootstrap request while health was still pending. Both pass after their fixes.
The integrated scenario exercised the local empty-connection backend plus the
desktop and phone setup journey. Phone capture verified the 44 CSS pixel minimum
after finite open animations settled.

From repository root, run:

```bash
(cd apps/backend && go test -trimpath ./internal/health -run 'TestGitHubChecker|TestRunChecks' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/improve-kandev-dialog.test.tsx hooks/domains/system/use-improve-kandev-auth.test.tsx)
(cd apps/web && pnpm run typecheck)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project chromium e2e/tests/system-health-dialog.spec.ts e2e/tests/improve-kandev.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome e2e/tests/mobile-system-health-dialog.spec.ts e2e/tests/mobile-improve-kandev.spec.ts
(cd apps/web && pnpm run i18n:zh-hant)
(cd apps/web && pnpm run i18n:pseudo)
(cd apps/web && pnpm run i18n:check)
python3 scripts/verification_format.py apps/backend/internal/health/checks.go apps/backend/internal/health/checks_test.go apps/backend/internal/health/service.go apps/backend/internal/health/service_test.go apps/backend/internal/health/types.go apps/web/components/improve-kandev-dialog.test.tsx apps/web/components/improve-kandev-dialog.tsx apps/web/e2e/tests/improve-kandev.spec.ts apps/web/e2e/tests/mobile-improve-kandev.spec.ts apps/web/e2e/tests/mobile-system-health-dialog.spec.ts apps/web/e2e/tests/system-health-dialog.spec.ts apps/web/hooks/domains/system/use-improve-kandev-auth.test.tsx apps/web/hooks/domains/system/use-improve-kandev-auth.ts apps/web/hooks/domains/system/use-improve-kandev-bootstrap.ts apps/web/lib/types/health.ts apps/web/src/locales/en/common.json apps/web/src/locales/fr/common.json apps/web/src/locales/ja/common.json apps/web/src/locales/ko/common.json apps/web/src/locales/pseudo/common.json apps/web/src/locales/pt-pt/common.json apps/web/src/locales/zh-cn/common.json apps/web/src/locales/zh-hk/common.json apps/web/src/locales/zh-tw/common.json docs/public/operations.md docs/specs/workspaces/system-design/improve-kandev.md docs/specs/integrations/requirements/github-connection-health.md docs/specs/integrations/system-design/github-connection-health.md docs/plans/github-optional-health/plan.md docs/plans/github-optional-health/task-01-optional-health.md
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
```

Results: focused Go test passed; Vitest passed (28 tests); frontend typecheck
passed; desktop E2E passed (21 tests); phone E2E passed (4 tests); locale
generation/checks passed; format checked 24 files; specification catalog/lint,
public-doc tests/validation and diff checks passed. Managed E2E provides the
affected runnable build path. Routine backend static analysis and broad suites
remain covered by CI. The local E2E invocation used the task-owned Go cache at
`/private/tmp/kandev-go-cache-issue6374` because the default host cache denied
access; final E2E results passed.

## Files likely touched

- `.changelog/pr-6383.json`
- `apps/backend/internal/health/checks.go`
- `apps/backend/internal/health/checks_test.go`
- `apps/backend/internal/health/service.go`
- `apps/backend/internal/health/service_test.go`
- `apps/backend/internal/health/types.go`
- `apps/web/lib/types/health.ts`
- `apps/web/components/improve-kandev-dialog.tsx`
- `apps/web/components/improve-kandev-dialog.test.tsx`
- `apps/web/hooks/domains/system/use-improve-kandev-auth.ts`
- `apps/web/e2e/tests/system-health-dialog.spec.ts`
- `apps/web/e2e/tests/improve-kandev.spec.ts`
- `apps/web/e2e/tests/mobile-system-health-dialog.spec.ts`
- `apps/web/e2e/tests/mobile-improve-kandev.spec.ts`

- `apps/web/hooks/domains/system/use-improve-kandev-auth.test.tsx`
- `apps/web/hooks/domains/system/use-improve-kandev-bootstrap.ts`
- `docs/specs/workspaces/system-design/improve-kandev.md`
- `docs/public/operations.md`
- `apps/web/src/locales/en/common.json`
- `apps/web/src/locales/fr/common.json`
- `apps/web/src/locales/ja/common.json`
- `apps/web/src/locales/ko/common.json`
- `apps/web/src/locales/pseudo/common.json`
- `apps/web/src/locales/pt-pt/common.json`
- `apps/web/src/locales/zh-cn/common.json`
- `apps/web/src/locales/zh-hk/common.json`
- `apps/web/src/locales/zh-tw/common.json`

## Read-only reference inputs

The adapter, store query and health API client are unchanged; they remain scenario
inputs because their contracts invalidate evidence. The implementation updates
operations documentation and the workspace design as described by the owning design.

## Dependencies

None. One sequential vertical slice.

## Risks

Do not mutate checker state across concurrent requests. Do not interpret aggregate
availability as permission in another workspace. Do not hide real read errors.

## Parallelism

`sequential`

## Inputs

- Paired requirement and system design, all sections.
- Existing checker/service, dialog and Health browser test patterns.

## Results

```json
[
  {
    "id": "health-matrix",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "c0a8177af0c1a81ae3f4768c996d7414c87954b3526681c58307817d300b9971",
    "observed": "The empty snapshot produces no GitHub issue and a passing GitHub check with not_configured metadata; configured degraded, mixed, active, missing-checker and read-error cases retain their intended issue/metadata behavior from one read. The new zero-snapshot regression first failed against the old unconditional warning, then passed after the checker fix. Focused Go health tests passed.",
    "evidence": [
      "apps/web/.pr-assets/health-matrix-go.txt",
      "apps/web/.pr-assets/implementation-checks.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/health-matrix-go.txt": "b7537c062edeef859b3289839b80b1a852fdac9608a4cd96fcf19360facb2187",
      "apps/web/.pr-assets/implementation-checks.txt": "1b289058e8d0f3664391f3e93c4690035afb011b0fc7f2131e02612d5e70b167"
    },
    "verdict": "pass"
  },
  {
    "id": "setup-gate",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "c0a8177af0c1a81ae3f4768c996d7414c87954b3526681c58307817d300b9971",
    "observed": "The metadata/issue precedence matrix, unknown branches, localized fallback, no-store signal handling, stale-response guards and reopened-lifetime state all pass. Saved skip-intro makes no bootstrap request while setup is missing or health is pending and starts exactly once after authReady. The regression first caught a bootstrap request before health was ready; the current-lifetime gate fixed it. Two Vitest files and 24 tests passed.",
    "evidence": [
      "apps/web/.pr-assets/setup-gate-vitest.txt",
      "apps/web/.pr-assets/implementation-checks.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/setup-gate-vitest.txt": "4ec9d0ef298d9e3a4517592ff7185f2727335a795fd1457e526915c0f041102f",
      "apps/web/.pr-assets/implementation-checks.txt": "1b289058e8d0f3664391f3e93c4690035afb011b0fc7f2131e02612d5e70b167"
    },
    "verdict": "pass"
  },
  {
    "id": "integrated-health-and-setup",
    "attempt": 1,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "c0a8177af0c1a81ae3f4768c996d7414c87954b3526681c58307817d300b9971",
    "observed": "The real local backend reports not_configured without a GitHub issue on desktop and phone; setup recovery is reachable from saved skip-intro and does not submit a contribution. Full desktop E2E passed 21 tests and phone E2E passed 4. Focused capture cases passed on both surfaces. During phone iteration the target initially measured below 44px and the opening animation caused an early 43.36px sample; the target now has a 48px minimum and the test waits for finite opening animations before checking it.",
    "evidence": [
      "apps/web/.pr-assets/integrated-e2e.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/integrated-e2e.txt": "10d260f53081c6705e610fc68b258249efd22471162379f5ba487dc88c92799d",
      "apps/web/.pr-assets/desktop-status-empty-github-health.png": "4b3d62bf1e5d8a9b2c63ffdcaeaf4408246c36e1cfec6b6317bdc84b73d65cbb",
      "apps/web/.pr-assets/desktop-improve-github-setup.png": "c3fd45a110d32ac300ccec869df71ce97293313201eae476c7ba8e28205efa0b",
      "apps/web/.pr-assets/phone-status-empty-github-health.png": "7c34935648206ead091dd6d80de8e77c1e2cb09d6ec5102c7c9a4eefb971f328",
      "apps/web/.pr-assets/phone-improve-github-setup.png": "435ce321017755de42f24530e3c66c8e3644fae42a5b7378a7779fa1a37cae19"
    },
    "verdict": "pass",
    "review": {
      "desktop/status": {
        "capture": "apps/web/.pr-assets/desktop-status-empty-github-health.png",
        "simplicity_verdict": "pass",
        "simplicity": "The health card stays focused and shows a healthy result without an optional setup row.",
        "visual_verdict": "pass",
        "visual": "Status hierarchy and other system panels remain clear with no GitHub issue or clipping."
      },
      "desktop/improve": {
        "capture": "apps/web/.pr-assets/desktop-improve-github-setup.png",
        "simplicity_verdict": "pass",
        "simplicity": "The setup guidance presents one clear Configure GitHub action and keeps contribution unavailable.",
        "visual_verdict": "pass",
        "visual": "Warning copy and actions fit inside the dialog with readable spacing and no overflow."
      },
      "phone/status": {
        "capture": "apps/web/.pr-assets/phone-status-empty-github-health.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone status card gives a clear healthy result without an optional setup row.",
        "visual_verdict": "pass",
        "visual": "The card fits the phone layout, keeps its label readable and has no GitHub issue row."
      },
      "phone/improve": {
        "capture": "apps/web/.pr-assets/phone-improve-github-setup.png",
        "simplicity_verdict": "pass",
        "simplicity": "The setup action is visible before contribution and remains the only forward action.",
        "visual_verdict": "pass",
        "visual": "Copy wraps cleanly, the Configure GitHub control meets the 44px touch minimum after opening animation, and the dialog has no horizontal overflow."
      }
    }
  },
  {
    "id": "health-matrix",
    "attempt": 2,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "a297efb4ac6e5405bb696800f74e40f2e6b004517680866f1ee51cbbd8b90a39",
    "observed": "Focused Go health tests pass on the lint-clean candidate. Empty configuration yields no GitHub issue and a passing not_configured summary; configured degradation and error paths retain the intended diagnostic issue and snapshot metadata.",
    "evidence": [
      "apps/web/.pr-assets/health-matrix-attempt2.txt",
      "apps/web/.pr-assets/implementation-checks-attempt2.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/health-matrix-attempt2.txt": "2cfebecbec01a76343a13fe5447533b8e65ab199b1389f8133627d30377174d8",
      "apps/web/.pr-assets/implementation-checks-attempt2.txt": "d5ba6ee9d234469d1bf43804a4ccbb15c6742f076d65df42f1565c7b10a9eea3"
    },
    "verdict": "pass",
    "resolution": "The prior receipt became stale after the dialog lint cleanup changed candidate inputs. Re-ran focused Go health tests on the corrected candidate and attached refreshed output and summary hashes."
  },
  {
    "id": "setup-gate",
    "attempt": 2,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "a297efb4ac6e5405bb696800f74e40f2e6b004517680866f1ee51cbbd8b90a39",
    "observed": "Both focused Vitest files pass (28 tests), and the frontend typecheck passes. Explicit and legacy metadata precedence, localized no-issue fallback, unknown error cases, abort/no-store lifetime handling, and saved skip-intro readiness gating are covered. The corrected web lint passes.",
    "evidence": [
      "apps/web/.pr-assets/setup-gate-attempt2.txt",
      "apps/web/.pr-assets/typecheck-attempt2.txt",
      "apps/web/.pr-assets/implementation-checks-attempt2.txt",
      "apps/web/.pr-assets/commit-hook-failure-attempt1.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/setup-gate-attempt2.txt": "48edbcbdebd11ccebc4a33842b5d06602529610d6a4675e680b8da0ddf215f79",
      "apps/web/.pr-assets/typecheck-attempt2.txt": "d486b605eecaaea5a2858fdcd0fe5e66df38488a2d2da8d20d21ef53ead0f3f1",
      "apps/web/.pr-assets/implementation-checks-attempt2.txt": "d5ba6ee9d234469d1bf43804a4ccbb15c6742f076d65df42f1565c7b10a9eea3",
      "apps/web/.pr-assets/commit-hook-failure-attempt1.txt": "0a6cbeac2c475e2fa20ea3c49faf715763e7be06a53db79a89bf20793210bc2a"
    },
    "verdict": "pass",
    "resolution": "Removed the unused dialog import, split the long auth test and extracted repeated fixture values to satisfy web lint. Re-ran both Vitest files and typecheck on the corrected candidate; all 28 tests pass."
  },
  {
    "id": "integrated-health-and-setup",
    "attempt": 2,
    "revision": "8054cb69aafd954ab6fe3a9929af048c7d1d2956",
    "digest": "a297efb4ac6e5405bb696800f74e40f2e6b004517680866f1ee51cbbd8b90a39",
    "observed": "Managed desktop Chromium E2E passes 21 tests and mobile-chrome passes 4 tests on the lint-clean candidate. Fresh captures confirm healthy empty-configuration status and reachable setup recovery on both surfaces; phone copy and touch targets fit after opening animation.",
    "evidence": [
      "apps/web/.pr-assets/integrated-e2e-attempt2.txt",
      "apps/web/.pr-assets/implementation-checks-attempt2.txt",
      "apps/web/.pr-assets/desktop-status-empty-github-health-attempt2.png",
      "apps/web/.pr-assets/desktop-improve-github-setup-attempt2.png",
      "apps/web/.pr-assets/phone-status-empty-github-health-attempt2.png",
      "apps/web/.pr-assets/phone-improve-github-setup-attempt2.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/integrated-e2e-attempt2.txt": "1d18baa31469973905abbdd78ac8d91a5aa171e7d004041415a035a2a5f2be7b",
      "apps/web/.pr-assets/implementation-checks-attempt2.txt": "d5ba6ee9d234469d1bf43804a4ccbb15c6742f076d65df42f1565c7b10a9eea3",
      "apps/web/.pr-assets/desktop-status-empty-github-health-attempt2.png": "27b77a89cc4edb2757e8290379c3aac2f7798fce46e084ec44174c0821fc6781",
      "apps/web/.pr-assets/desktop-improve-github-setup-attempt2.png": "c3fd45a110d32ac300ccec869df71ce97293313201eae476c7ba8e28205efa0b",
      "apps/web/.pr-assets/phone-status-empty-github-health-attempt2.png": "bff6f897fb798db80cd757fbae0a08856f2c6afda2bea091420200e2480a0fcc",
      "apps/web/.pr-assets/phone-improve-github-setup-attempt2.png": "435ce321017755de42f24530e3c66c8e3644fae42a5b7378a7779fa1a37cae19"
    },
    "verdict": "pass",
    "review": {
      "desktop/status": {
        "capture": "apps/web/.pr-assets/desktop-status-empty-github-health-attempt2.png",
        "simplicity_verdict": "pass",
        "simplicity": "The health card stays focused and shows a healthy result without an optional setup row.",
        "visual_verdict": "pass",
        "visual": "Status hierarchy and other system panels remain clear with no GitHub issue or clipping."
      },
      "desktop/improve": {
        "capture": "apps/web/.pr-assets/desktop-improve-github-setup-attempt2.png",
        "simplicity_verdict": "pass",
        "simplicity": "The setup guidance presents one clear Configure GitHub action and keeps contribution unavailable.",
        "visual_verdict": "pass",
        "visual": "Warning copy and actions fit inside the dialog with readable spacing and no overflow."
      },
      "phone/status": {
        "capture": "apps/web/.pr-assets/phone-status-empty-github-health-attempt2.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone status card gives a clear healthy result without an optional setup row.",
        "visual_verdict": "pass",
        "visual": "The card fits the phone layout, keeps its label readable and has no GitHub issue row."
      },
      "phone/improve": {
        "capture": "apps/web/.pr-assets/phone-improve-github-setup-attempt2.png",
        "simplicity_verdict": "pass",
        "simplicity": "The setup action is visible before contribution and remains the only forward action.",
        "visual_verdict": "pass",
        "visual": "Copy wraps cleanly, Configure GitHub meets the 44px touch minimum after opening animation, and the dialog has no horizontal overflow."
      }
    },
    "resolution": "The web-lint cleanup changed candidate inputs after the first capture set. Re-ran the full desktop and phone E2E targets on the corrected candidate and reviewed four fresh captures."
  },
  {
    "id": "health-matrix",
    "attempt": 3,
    "revision": "c85acd281965e609aef710bb3dbcef05f618f8fd",
    "digest": "53389ff19dbf0a1c3196faf07caf271b32b908f8cbe58b2d194f0fa5371312c4",
    "observed": "Focused Go health tests pass on the current recovery-test candidate. Empty configuration remains issue-free with not_configured metadata, while configured degradation and error paths retain their diagnostic issue and snapshot behavior.",
    "resolution": "The external review correction changes only desktop and phone E2E coverage. Re-ran the focused Go health suite and refreshed its receipt against the current work-order digest.",
    "evidence": [
      "apps/web/.pr-assets/health-matrix-attempt3.txt",
      "apps/web/.pr-assets/implementation-checks-attempt3.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/health-matrix-attempt3.txt": "92467d901b0ff3c3888a59fcbbddd078b5ca7f0ef247f227ee79e94d152b49b4",
      "apps/web/.pr-assets/implementation-checks-attempt3.txt": "4c7d5a0c1b1e813056cff83bb8ce245efb460ae5015b37b6bc880ce8d98c655d"
    },
    "verdict": "pass"
  },
  {
    "id": "setup-gate",
    "attempt": 3,
    "revision": "c85acd281965e609aef710bb3dbcef05f618f8fd",
    "digest": "53389ff19dbf0a1c3196faf07caf271b32b908f8cbe58b2d194f0fa5371312c4",
    "observed": "Both focused Vitest files pass (28 tests) and the frontend typecheck passes on the current candidate. Auth precedence, localized fallbacks, request lifetime guards and saved skip-intro readiness remain covered.",
    "resolution": "Re-ran the focused dialog/auth-hook Vitest files and frontend typecheck while refreshing all scenario receipts for the current candidate digest.",
    "evidence": [
      "apps/web/.pr-assets/setup-gate-attempt3.txt",
      "apps/web/.pr-assets/typecheck-attempt3.txt",
      "apps/web/.pr-assets/implementation-checks-attempt3.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/setup-gate-attempt3.txt": "caf2829e9dae11901e1038b11a46c68558fd75c1a8f419a0ed684dbce07de9e3",
      "apps/web/.pr-assets/typecheck-attempt3.txt": "d486b605eecaaea5a2858fdcd0fe5e66df38488a2d2da8d20d21ef53ead0f3f1",
      "apps/web/.pr-assets/implementation-checks-attempt3.txt": "4c7d5a0c1b1e813056cff83bb8ce245efb460ae5015b37b6bc880ce8d98c655d"
    },
    "verdict": "pass"
  },
  {
    "id": "integrated-health-and-setup",
    "attempt": 3,
    "revision": "c85acd281965e609aef710bb3dbcef05f618f8fd",
    "digest": "53389ff19dbf0a1c3196faf07caf271b32b908f8cbe58b2d194f0fa5371312c4",
    "observed": "Desktop Chromium passes 21 tests and mobile-chrome passes 4 tests. The saved skip-intro regressions change GitHub authentication from not_configured to available, reopen Improve Kandev, wait for bootstrap, and confirm a draft can be submitted after repair. Existing empty-health captures remain visually valid because the UI is unchanged.",
    "resolution": "Addressed the P2 recovery-coverage finding: the initial cases stopped at the settings link. Both now exercise the repaired state and reopening path; mobile bootstrap endpoints are deterministic mocks. Full desktop and phone E2E targets pass.",
    "evidence": [
      "apps/web/.pr-assets/integrated-e2e-attempt3.txt",
      "apps/web/.pr-assets/desktop-e2e-attempt3.log",
      "apps/web/.pr-assets/phone-e2e-attempt3.log",
      "apps/web/.pr-assets/implementation-checks-attempt3.txt",
      "apps/web/.pr-assets/desktop-status-empty-github-health-attempt2.png",
      "apps/web/.pr-assets/desktop-improve-github-setup-attempt2.png",
      "apps/web/.pr-assets/phone-status-empty-github-health-attempt2.png",
      "apps/web/.pr-assets/phone-improve-github-setup-attempt2.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/integrated-e2e-attempt3.txt": "3d6cd20aa3571bda6b0d33358051c4f8b55db82050949ac22d04b83b075160e4",
      "apps/web/.pr-assets/desktop-e2e-attempt3.log": "78bb80651763d29348594fdaa5d6104894460fb01a909cc9b82280a831c53e77",
      "apps/web/.pr-assets/phone-e2e-attempt3.log": "50c6623105fea523b1c220152fe5c3d01a6bf4d3352744bc84a4995fec4aaf43",
      "apps/web/.pr-assets/implementation-checks-attempt3.txt": "4c7d5a0c1b1e813056cff83bb8ce245efb460ae5015b37b6bc880ce8d98c655d",
      "apps/web/.pr-assets/desktop-status-empty-github-health-attempt2.png": "27b77a89cc4edb2757e8290379c3aac2f7798fce46e084ec44174c0821fc6781",
      "apps/web/.pr-assets/desktop-improve-github-setup-attempt2.png": "c3fd45a110d32ac300ccec869df71ce97293313201eae476c7ba8e28205efa0b",
      "apps/web/.pr-assets/phone-status-empty-github-health-attempt2.png": "bff6f897fb798db80cd757fbae0a08856f2c6afda2bea091420200e2480a0fcc",
      "apps/web/.pr-assets/phone-improve-github-setup-attempt2.png": "435ce321017755de42f24530e3c66c8e3644fae42a5b7378a7779fa1a37cae19"
    },
    "verdict": "pass",
    "review": {
      "desktop/status": {
        "capture": "apps/web/.pr-assets/desktop-status-empty-github-health-attempt2.png",
        "simplicity_verdict": "pass",
        "simplicity": "The health card stays focused and shows a healthy result without an optional setup row.",
        "visual_verdict": "pass",
        "visual": "Status hierarchy and other system panels remain clear with no GitHub issue or clipping."
      },
      "desktop/improve": {
        "capture": "apps/web/.pr-assets/desktop-improve-github-setup-attempt2.png",
        "simplicity_verdict": "pass",
        "simplicity": "The setup guidance presents one clear Configure GitHub action and keeps contribution unavailable.",
        "visual_verdict": "pass",
        "visual": "Warning copy and actions fit inside the dialog with readable spacing and no overflow."
      },
      "phone/status": {
        "capture": "apps/web/.pr-assets/phone-status-empty-github-health-attempt2.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone status card gives a clear healthy result without an optional setup row.",
        "visual_verdict": "pass",
        "visual": "The card fits the phone layout, keeps its label readable and has no GitHub issue row."
      },
      "phone/improve": {
        "capture": "apps/web/.pr-assets/phone-improve-github-setup-attempt2.png",
        "simplicity_verdict": "pass",
        "simplicity": "The setup action is visible before contribution and remains the only forward action.",
        "visual_verdict": "pass",
        "visual": "Copy wraps cleanly, Configure GitHub meets the 44px touch minimum after opening animation, and the dialog has no horizontal overflow."
      }
    }
  },
  {
    "id": "health-matrix",
    "attempt": 4,
    "revision": "7aec3bffd1d347eda8622d2c2d4a26191b1fce1f",
    "digest": "a03bf6cf3271a4cb04a652e70fa023e99888d70e837ab4aee52e605a5ad250f8",
    "observed": "Focused Go health checker and service regressions pass on the corrected worktree. Empty configuration remains issue-free with not_configured metadata and a passing GitHub summary; configured degradation and error paths retain their diagnostic behavior.",
    "evidence": [
      "apps/web/.pr-assets/health-matrix-attempt4.txt",
      "apps/web/.pr-assets/implementation-checks-attempt4.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/health-matrix-attempt4.txt": "f843b2434ae4bc8bae198f453128f378fbad912291188566c3e27ef163065f5d",
      "apps/web/.pr-assets/implementation-checks-attempt4.txt": "f4783e5bf0ba40ec2e11e914109c4476d64246ae4dc56912628dd1eaa2442504"
    },
    "verdict": "pass",
    "resolution": "The desktop and phone status regressions and rollout guidance changed the package digest. Re-ran the focused Go health checks against the refreshed digest."
  },
  {
    "id": "setup-gate",
    "attempt": 4,
    "revision": "7aec3bffd1d347eda8622d2c2d4a26191b1fce1f",
    "digest": "a03bf6cf3271a4cb04a652e70fa023e99888d70e837ab4aee52e605a5ad250f8",
    "observed": "Both focused Vitest files pass (28 tests) and frontend typecheck passes on the corrected worktree. Auth precedence, localized fallbacks, request lifetime guards and saved skip-intro readiness remain covered.",
    "evidence": [
      "apps/web/.pr-assets/setup-gate-attempt4.txt",
      "apps/web/.pr-assets/typecheck-attempt4.txt",
      "apps/web/.pr-assets/implementation-checks-attempt4.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/setup-gate-attempt4.txt": "87cb037542bf81619c925cdc99d4b98b42b3e973f069d898a55040530c0a5d69",
      "apps/web/.pr-assets/typecheck-attempt4.txt": "d486b605eecaaea5a2858fdcd0fe5e66df38488a2d2da8d20d21ef53ead0f3f1",
      "apps/web/.pr-assets/implementation-checks-attempt4.txt": "f4783e5bf0ba40ec2e11e914109c4476d64246ae4dc56912628dd1eaa2442504"
    },
    "verdict": "pass",
    "resolution": "Re-ran both focused dialog/auth-hook Vitest files and the frontend typecheck against the refreshed package digest."
  },
  {
    "id": "integrated-health-and-setup",
    "attempt": 4,
    "revision": "7aec3bffd1d347eda8622d2c2d4a26191b1fce1f",
    "digest": "a03bf6cf3271a4cb04a652e70fa023e99888d70e837ab4aee52e605a5ad250f8",
    "observed": "Managed desktop Chromium passes 21 tests and mobile-chrome passes 4 tests. Both status specs wait for the browser health response and require loaded system checks before asserting no optional GitHub row. Fresh desktop and phone status captures show the loaded healthy state; desktop and phone saved-setup recovery captures are also refreshed.",
    "evidence": [
      "apps/web/.pr-assets/integrated-e2e-attempt4.txt",
      "apps/web/.pr-assets/system-health-dialog--desktop-status-empty-github-health.png",
      "apps/web/.pr-assets/improve-kandev--skip-intro-github-setup-required.png",
      "apps/web/.pr-assets/mobile-system-health-dialog--phone-status-empty-github-health.png",
      "apps/web/.pr-assets/mobile-improve-kandev--phone-skip-intro-github-setup-required.png",
      "apps/web/.pr-assets/implementation-checks-attempt4.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/integrated-e2e-attempt4.txt": "e2cfd0e8b4f870bb2956c3c266c051ea3c66eeb2a822d0f02d1def9d901750b1",
      "apps/web/.pr-assets/system-health-dialog--desktop-status-empty-github-health.png": "3c323981e26335cafd872b508dbd4cc5fd4cbd9f962fb9c2f2b32b254981e96c",
      "apps/web/.pr-assets/improve-kandev--skip-intro-github-setup-required.png": "cf55785021e0816a320c148b6777088cce1605a6bebd6edea4909c87327183bf",
      "apps/web/.pr-assets/mobile-system-health-dialog--phone-status-empty-github-health.png": "115e80b32298c536634d22a279016ffb4c7716e2f879ebf58b04160490014c0f",
      "apps/web/.pr-assets/mobile-improve-kandev--phone-skip-intro-github-setup-required.png": "435ce321017755de42f24530e3c66c8e3644fae42a5b7378a7779fa1a37cae19",
      "apps/web/.pr-assets/implementation-checks-attempt4.txt": "f4783e5bf0ba40ec2e11e914109c4476d64246ae4dc56912628dd1eaa2442504"
    },
    "verdict": "pass",
    "review": {
      "desktop/status": {
        "capture": "apps/web/.pr-assets/system-health-dialog--desktop-status-empty-github-health.png",
        "simplicity_verdict": "pass",
        "simplicity": "The loaded status card remains focused and reports healthy without an optional GitHub issue.",
        "visual_verdict": "pass",
        "visual": "The health title, status and loaded checks control remain legible with clear spacing."
      },
      "desktop/improve": {
        "capture": "apps/web/.pr-assets/improve-kandev--skip-intro-github-setup-required.png",
        "simplicity_verdict": "pass",
        "simplicity": "The setup warning leaves one clear Configure GitHub action and a reachable Cancel action.",
        "visual_verdict": "pass",
        "visual": "The dialog and warning copy fit the desktop layout without clipping."
      },
      "phone/status": {
        "capture": "apps/web/.pr-assets/mobile-system-health-dialog--phone-status-empty-github-health.png",
        "simplicity_verdict": "pass",
        "simplicity": "The loaded phone status card reports healthy and omits the optional GitHub issue.",
        "visual_verdict": "pass",
        "visual": "The status panel, healthy label and checks control remain readable in the phone layout."
      },
      "phone/improve": {
        "capture": "apps/web/.pr-assets/mobile-improve-kandev--phone-skip-intro-github-setup-required.png",
        "simplicity_verdict": "pass",
        "simplicity": "Saved skip-intro shows the setup action and keeps contribution unavailable.",
        "visual_verdict": "pass",
        "visual": "The setup dialog fits the phone viewport, with readable wrapped copy and touch-sized controls."
      }
    },
    "resolution": "Armed the browser response wait before navigation and asserted the loaded-only checks trigger before checking issue absence. Re-ran full desktop/phone targets and the phone saved skip-intro case. CodeRabbit compatibility note is accepted as a bounded stale-tab UX limitation: public and system design now direct users to reload browser tabs after updates; no version negotiation or compatibility issue was added, and backend authorization remains authoritative. The PR base advanced to a37e69ed4f3f82a1287122364b2164970266e25d; isolated merge-tree checks for recorded and live base were conflict-free, and base/PR changes have no overlapping paths."
  }
]
```
