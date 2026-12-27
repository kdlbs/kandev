---
id: "01-discovery"
specification_version: 1
title: "Discovery continuity"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-AGENTS-PROFILE-EXPERIENCE-001
acceptance_criteria:
  - AC-AGENTS-PROFILE-EXPERIENCE-001.1
  - AC-AGENTS-PROFILE-EXPERIENCE-001.2
  - AC-AGENTS-PROFILE-EXPERIENCE-001.3
system_design:
  - ../../specs/agents/system-design/profile-creation-experience.md
---

# Discovery continuity

## Summary

Implement the corresponding discovery or composition section of the paired design.

## In scope

Owned criteria listed above, existing regressions, localized recovery and responsive proof.

## Out of scope

Permission changes, provider installation, dynamic routing and unrelated settings.

## Acceptance

- All owned criteria have passing targeted evidence.
- Preserve existing selection, save/discard and authority boundaries.
- Capture and inspect declared desktop and phone states.

## ASCII UI preview

UI-01 desktop: creation/editing, ready

```text
Grok / New profile                    Enabled
Profile name [                         ]
Model [                    v]  Mode [v] [Refresh]
Permissions [existing warning and switch]
> Fallback settings
> Advanced options
Existing settings actions: Discard / Save
```

UI-02 phone: same route and draft

```text
Grok / New profile
Enabled [switch]
Profile name [             ]
Model [               ] [R]
Mode  [                  v]
Permissions [switch]
> Fallback
> Advanced
Existing Discard / Save
```

UI-03 states: initial `[Loading models...]`; refresh keeps actual selection;
failure shows `[selected model]` with visible Retry/login; stale says Refresh.
The page scrolls; no new fixed region. Structure is required, wording illustrative.

See [combined preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/plans/agent-profile-experience/review-fixes.md",
    "apps/web/hooks/domains/settings/use-profile-capability-discovery.ts",
    "apps/web/components/settings/profile-capability-helpers.tsx",
    "apps/web/hooks/domains/settings/use-profile-capability-discovery.test.tsx",
    "apps/backend/internal/agent/settings/controller/profile_discovery.go",
    "apps/backend/internal/agent/hostutility/profile_capability_cache.go",
    "apps/backend/internal/agent/hostutility/profile_probe.go",
    "apps/backend/internal/agent/hostutility/types.go",
    "apps/backend/internal/agent/hostutility/profile_reuse_test.go",
    "apps/backend/internal/agent/settings/controller/profile_discovery_test.go",
    "apps/web/hooks/domains/settings/use-profile-model-capabilities.test.tsx",
    "apps/web/e2e/tests/settings/first-profile-capability-discovery.spec.ts",
    "apps/web/e2e/tests/settings/mobile-first-profile-capability-discovery.spec.ts",
    "apps/web/e2e/helpers/first-profile-capability-discovery.ts",
    "apps/web/e2e/helpers/profile-capability-discovery.ts",
    "apps/web/e2e/tests/settings/profile-capability-discovery.spec.ts",
    "apps/web/e2e/tests/settings/mobile-profile-capability-discovery.spec.ts"
  ],
  "scenarios": [
    {
      "id": "discovery-1",
      "ac": ["AC-AGENTS-PROFILE-EXPERIENCE-001.1"],
      "owner": "01-discovery",
      "setup": "Concrete dynamic provider with deterministic discovery; empty and saved profiles",
      "action": "Open draft; save; duplicate; refresh; change context during delayed response",
      "expected": "Satisfies AC-AGENTS-PROFILE-EXPERIENCE-001.1; preserve draft and exact selected model",
      "check": "(cd apps && pnpm install --frozen-lockfile)\n(cd apps/web && pnpm exec vitest run hooks/domains/settings/use-profile-capability-discovery.test.tsx)\n(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/settings/controller ./internal/agent/hostutility -run Profile)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/settings/profile-capability-discovery.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome tests/settings/mobile-profile-capability-discovery.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project first-profile-capability tests/settings/first-profile-capability-discovery.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-first-profile-capability tests/settings/mobile-first-profile-capability-discovery.spec.ts)",
      "surfaces": ["desktop/ready", "phone/ready"]
    },
    {
      "id": "discovery-2",
      "ac": ["AC-AGENTS-PROFILE-EXPERIENCE-001.2"],
      "owner": "01-discovery",
      "setup": "Concrete dynamic provider with deterministic discovery; empty and saved profiles",
      "action": "Open draft; save; duplicate; refresh; change context during delayed response",
      "expected": "Satisfies AC-AGENTS-PROFILE-EXPERIENCE-001.2; preserve draft and exact selected model",
      "check": "(cd apps && pnpm install --frozen-lockfile)\n(cd apps/web && pnpm exec vitest run hooks/domains/settings/use-profile-capability-discovery.test.tsx)\n(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/settings/controller ./internal/agent/hostutility -run Profile)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/settings/profile-capability-discovery.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome tests/settings/mobile-profile-capability-discovery.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project first-profile-capability tests/settings/first-profile-capability-discovery.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-first-profile-capability tests/settings/mobile-first-profile-capability-discovery.spec.ts)",
      "surfaces": []
    },
    {
      "id": "discovery-3",
      "ac": ["AC-AGENTS-PROFILE-EXPERIENCE-001.3"],
      "owner": "01-discovery",
      "setup": "Concrete dynamic provider with deterministic discovery; empty and saved profiles",
      "action": "Open draft; save; duplicate; refresh; change context during delayed response",
      "expected": "Satisfies AC-AGENTS-PROFILE-EXPERIENCE-001.3; preserve draft and exact selected model",
      "check": "(cd apps && pnpm install --frozen-lockfile)\n(cd apps/web && pnpm exec vitest run hooks/domains/settings/use-profile-capability-discovery.test.tsx)\n(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/settings/controller ./internal/agent/hostutility -run Profile)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/settings/profile-capability-discovery.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome tests/settings/mobile-profile-capability-discovery.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project first-profile-capability tests/settings/first-profile-capability-discovery.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-first-profile-capability tests/settings/mobile-first-profile-capability-discovery.spec.ts)",
      "surfaces": ["desktop/loading", "phone/error"]
    }
  ]
}
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run hooks/domains/settings/use-profile-capability-discovery.test.tsx)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/settings/controller ./internal/agent/hostutility -run Profile)
(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/settings/profile-capability-discovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome tests/settings/mobile-profile-capability-discovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --project first-profile-capability tests/settings/first-profile-capability-discovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-first-profile-capability tests/settings/mobile-first-profile-capability-discovery.spec.ts)
```

Highest risk: duplicate reuses a foreign revision or old secret context. Expose it by
changing secret/runtime between saves, counting utility executions and checking exact
selection after independent reload. Extend scenario inputs with all changed fixtures/tests
before recording evidence. Managed E2E builds current inputs; never test stale bundles.

## Files likely touched

- `apps/web/hooks/domains/settings/use-profile-capability-discovery.ts`
- `apps/web/hooks/domains/settings/use-profile-capability-discovery.test.tsx`
- `apps/backend/internal/agent/settings/controller/profile_discovery.go`
- `apps/backend/internal/agent/hostutility/profile_capability_cache.go`

## Dependencies

None.

## Risks

Unavailable browser or provider is a blocked check, never a pass.

## Parallelism

sequential

## Inputs

Paired requirement and design; existing first-draft and profile capability fixtures.

## Review status

Review corrections are implemented and verified; see [review correction evidence](review-fixes.md).
Attempt 1 describes the earlier candidate and remains historical. Attempt 2
reconciles the passing correction checks with retained unaffected evidence.
The assigned reviewer passed the corrected code; QA was executed by implementation.

## Results

```json
[
  {
    "id": "discovery-1",
    "attempt": 1,
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000",
    "digest": "6f6154caff52a5a425276f3a321c09cf6e5f1c4d9e0752f2cbaf9ece2eac3322",
    "observed": "Owned behavior verified by focused regressions and managed browser journeys; see verification report for commands, results, reuse and limits.",
    "evidence": [
      "apps/web/.pr-assets/agent-profile-experience/verification.md"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-profile-experience/verification.md": "ca050e852d31baf7235f94e011138f152b2a2eb924bada0186686ab2fca64b45",
      "apps/web/.pr-assets/agent-profile-experience/desktop.png": "02e3c8206485274284fc83ce63447aadefc7dee6db9c2fd85997fd94151e3644",
      "apps/web/.pr-assets/agent-profile-experience/phone.png": "2c352963784a84835c1872a4c997d6fde32aeb4eced436e8b0db57a8ccff0cfd"
    },
    "verdict": "pass",
    "review": {
      "desktop/ready": {
        "capture": "apps/web/.pr-assets/agent-profile-experience/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Primary fields and recovery remain directly reachable without redundant creation framing.",
        "visual_verdict": "pass",
        "visual": "Compact header separation, contained controls and legible state feedback inspected in the actual capture."
      },
      "phone/ready": {
        "capture": "apps/web/.pr-assets/agent-profile-experience/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Primary fields and recovery remain directly reachable without redundant creation framing.",
        "visual_verdict": "pass",
        "visual": "Compact header separation, contained controls and legible state feedback inspected in the actual capture."
      }
    }
  },
  {
    "id": "discovery-2",
    "attempt": 1,
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000",
    "digest": "6f6154caff52a5a425276f3a321c09cf6e5f1c4d9e0752f2cbaf9ece2eac3322",
    "observed": "Owned behavior verified by focused regressions and managed browser journeys; see verification report for commands, results, reuse and limits.",
    "evidence": [
      "apps/web/.pr-assets/agent-profile-experience/verification.md"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-profile-experience/verification.md": "ca050e852d31baf7235f94e011138f152b2a2eb924bada0186686ab2fca64b45"
    },
    "verdict": "pass"
  },
  {
    "id": "discovery-3",
    "attempt": 1,
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000",
    "digest": "6f6154caff52a5a425276f3a321c09cf6e5f1c4d9e0752f2cbaf9ece2eac3322",
    "observed": "Owned behavior verified by focused regressions and managed browser journeys; see verification report for commands, results, reuse and limits.",
    "evidence": [
      "apps/web/.pr-assets/agent-profile-experience/verification.md"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-profile-experience/verification.md": "ca050e852d31baf7235f94e011138f152b2a2eb924bada0186686ab2fca64b45",
      "apps/web/.pr-assets/agent-profile-experience/desktop-loading.png": "027e5ec5cca55ac751271d1289077a3ee066b66f13f9752a71de068ca81c2eed",
      "apps/web/.pr-assets/agent-profile-experience/phone-error.png": "e29429d48f2bf2fe554e7ade58ea8791f4977fe69cfb5ceade2329bb39f1228a"
    },
    "verdict": "pass",
    "review": {
      "desktop/loading": {
        "capture": "apps/web/.pr-assets/agent-profile-experience/desktop-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Primary fields and recovery remain directly reachable without redundant creation framing.",
        "visual_verdict": "pass",
        "visual": "Compact header separation, contained controls and legible state feedback inspected in the actual capture."
      },
      "phone/error": {
        "capture": "apps/web/.pr-assets/agent-profile-experience/phone-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Primary fields and recovery remain directly reachable without redundant creation framing.",
        "visual_verdict": "pass",
        "visual": "Compact header separation, contained controls and legible state feedback inspected in the actual capture."
      }
    }
  },
  {
    "id": "discovery-1",
    "attempt": 2,
    "resolution": "Resolved B1-B3, S1-S4 and R1; refreshed affected checks and reconciled retained evidence in review-fixes.md. Reviewer passed corrected code.",
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000",
    "digest": "7a73ed40235d4b6b5ec16efcaf6b1edbfb8340081e07e6ae33aac2b09ccc3c2e",
    "observed": "Correction checks passed and independent code review passed. Retained unaffected browser/controller evidence and captures are reconciled explicitly in review-fixes.md; no independent QA or live-provider certification claimed.",
    "evidence": [
      "apps/web/.pr-assets/agent-profile-experience/verification.md",
      "docs/plans/agent-profile-experience/review-fixes.md"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-profile-experience/verification.md": "ca050e852d31baf7235f94e011138f152b2a2eb924bada0186686ab2fca64b45",
      "apps/web/.pr-assets/agent-profile-experience/desktop.png": "02e3c8206485274284fc83ce63447aadefc7dee6db9c2fd85997fd94151e3644",
      "apps/web/.pr-assets/agent-profile-experience/phone.png": "2c352963784a84835c1872a4c997d6fde32aeb4eced436e8b0db57a8ccff0cfd",
      "docs/plans/agent-profile-experience/review-fixes.md": "46a472f5f029b993119c4b8eb5dfc65efd07c7f8cffff2d697608d5fadffaec5"
    },
    "verdict": "pass",
    "review": {
      "desktop/ready": {
        "capture": "apps/web/.pr-assets/agent-profile-experience/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Primary fields and recovery remain directly reachable without redundant creation framing.",
        "visual_verdict": "pass",
        "visual": "Compact header separation, contained controls and legible state feedback inspected in the actual capture."
      },
      "phone/ready": {
        "capture": "apps/web/.pr-assets/agent-profile-experience/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Primary fields and recovery remain directly reachable without redundant creation framing.",
        "visual_verdict": "pass",
        "visual": "Compact header separation, contained controls and legible state feedback inspected in the actual capture."
      }
    }
  },
  {
    "id": "discovery-2",
    "attempt": 2,
    "resolution": "Resolved B1-B3, S1-S4 and R1; refreshed affected checks and reconciled retained evidence in review-fixes.md. Reviewer passed corrected code.",
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000",
    "digest": "7a73ed40235d4b6b5ec16efcaf6b1edbfb8340081e07e6ae33aac2b09ccc3c2e",
    "observed": "Correction checks passed and independent code review passed. Retained unaffected browser/controller evidence and captures are reconciled explicitly in review-fixes.md; no independent QA or live-provider certification claimed.",
    "evidence": [
      "apps/web/.pr-assets/agent-profile-experience/verification.md",
      "docs/plans/agent-profile-experience/review-fixes.md"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-profile-experience/verification.md": "ca050e852d31baf7235f94e011138f152b2a2eb924bada0186686ab2fca64b45",
      "docs/plans/agent-profile-experience/review-fixes.md": "46a472f5f029b993119c4b8eb5dfc65efd07c7f8cffff2d697608d5fadffaec5"
    },
    "verdict": "pass"
  },
  {
    "id": "discovery-3",
    "attempt": 2,
    "resolution": "Resolved B1-B3, S1-S4 and R1; refreshed affected checks and reconciled retained evidence in review-fixes.md. Reviewer passed corrected code.",
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000",
    "digest": "7a73ed40235d4b6b5ec16efcaf6b1edbfb8340081e07e6ae33aac2b09ccc3c2e",
    "observed": "Correction checks passed and independent code review passed. Retained unaffected browser/controller evidence and captures are reconciled explicitly in review-fixes.md; no independent QA or live-provider certification claimed.",
    "evidence": [
      "apps/web/.pr-assets/agent-profile-experience/verification.md",
      "docs/plans/agent-profile-experience/review-fixes.md"
    ],
    "sha256": {
      "apps/web/.pr-assets/agent-profile-experience/verification.md": "ca050e852d31baf7235f94e011138f152b2a2eb924bada0186686ab2fca64b45",
      "apps/web/.pr-assets/agent-profile-experience/desktop-loading.png": "027e5ec5cca55ac751271d1289077a3ee066b66f13f9752a71de068ca81c2eed",
      "apps/web/.pr-assets/agent-profile-experience/phone-error.png": "e29429d48f2bf2fe554e7ade58ea8791f4977fe69cfb5ceade2329bb39f1228a",
      "docs/plans/agent-profile-experience/review-fixes.md": "46a472f5f029b993119c4b8eb5dfc65efd07c7f8cffff2d697608d5fadffaec5"
    },
    "verdict": "pass",
    "review": {
      "desktop/loading": {
        "capture": "apps/web/.pr-assets/agent-profile-experience/desktop-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Primary fields and recovery remain directly reachable without redundant creation framing.",
        "visual_verdict": "pass",
        "visual": "Compact header separation, contained controls and legible state feedback inspected in the actual capture."
      },
      "phone/error": {
        "capture": "apps/web/.pr-assets/agent-profile-experience/phone-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Primary fields and recovery remain directly reachable without redundant creation framing.",
        "visual_verdict": "pass",
        "visual": "Compact header separation, contained controls and legible state feedback inspected in the actual capture."
      }
    }
  },
  {
    "id": "discovery-1",
    "attempt": 3,
    "resolution": "Closed the current PR review findings and refreshed the affected regressions.",
    "revision": "c13eb436f548ad90086b961acb46d330b912c7c1",
    "digest": "fe80d5995d470f8b1c7de283a241f841c0f3d3d98a1530213c766becad704459",
    "observed": "Automatic first-draft discovery, fresh migration probing, and desktop/phone creation journeys passed.",
    "evidence": [
      "docs/plans/agent-profile-experience/review-fixes.md",
      "docs/plans/agent-profile-experience/visual-evidence.md"
    ],
    "sha256": {
      "docs/plans/agent-profile-experience/review-fixes.md": "ca5bc6c293d820eab6da311c31289b7652fb0bee537800a8d7a06039721be70c",
      "docs/plans/agent-profile-experience/visual-evidence.md": "dbc8fc22f6cb9eda32a65b43e245be1f407eafdd1b769d28cabb02f94f33b417"
    },
    "verdict": "pass",
    "review": {
      "desktop/ready": {
        "capture": "docs/plans/agent-profile-experience/visual-evidence.md",
        "simplicity_verdict": "pass",
        "simplicity": "Primary profile fields and recovery actions remain directly reachable without redundant framing.",
        "visual_verdict": "pass",
        "visual": "Desktop and phone captures are linked in visual-evidence.md; saved-editor geometry checks passed."
      },
      "phone/ready": {
        "capture": "docs/plans/agent-profile-experience/visual-evidence.md",
        "simplicity_verdict": "pass",
        "simplicity": "Primary profile fields and recovery actions remain directly reachable without redundant framing.",
        "visual_verdict": "pass",
        "visual": "Desktop and phone captures are linked in visual-evidence.md; saved-editor geometry checks passed."
      }
    }
  },
  {
    "id": "discovery-2",
    "attempt": 3,
    "resolution": "Closed the current PR review findings and refreshed the affected regressions.",
    "revision": "c13eb436f548ad90086b961acb46d330b912c7c1",
    "digest": "fe80d5995d470f8b1c7de283a241f841c0f3d3d98a1530213c766becad704459",
    "observed": "Cross-profile baseline reuse preserved isolated revisions and did not promote borrowed results into local caches.",
    "evidence": [
      "docs/plans/agent-profile-experience/review-fixes.md",
      "docs/plans/agent-profile-experience/visual-evidence.md"
    ],
    "sha256": {
      "docs/plans/agent-profile-experience/review-fixes.md": "ca5bc6c293d820eab6da311c31289b7652fb0bee537800a8d7a06039721be70c",
      "docs/plans/agent-profile-experience/visual-evidence.md": "dbc8fc22f6cb9eda32a65b43e245be1f407eafdd1b769d28cabb02f94f33b417"
    },
    "verdict": "pass"
  },
  {
    "id": "discovery-3",
    "attempt": 3,
    "resolution": "Closed the current PR review findings and refreshed the affected regressions.",
    "revision": "c13eb436f548ad90086b961acb46d330b912c7c1",
    "digest": "fe80d5995d470f8b1c7de283a241f841c0f3d3d98a1530213c766becad704459",
    "observed": "Refresh, failure recovery, draft edits, and abandoned-request state settled in the focused hook and browser checks.",
    "evidence": [
      "docs/plans/agent-profile-experience/review-fixes.md",
      "docs/plans/agent-profile-experience/visual-evidence.md"
    ],
    "sha256": {
      "docs/plans/agent-profile-experience/review-fixes.md": "ca5bc6c293d820eab6da311c31289b7652fb0bee537800a8d7a06039721be70c",
      "docs/plans/agent-profile-experience/visual-evidence.md": "dbc8fc22f6cb9eda32a65b43e245be1f407eafdd1b769d28cabb02f94f33b417"
    },
    "verdict": "pass",
    "review": {
      "desktop/loading": {
        "capture": "docs/plans/agent-profile-experience/visual-evidence.md",
        "simplicity_verdict": "pass",
        "simplicity": "The form remains understandable while loading and recovery messages stay visible.",
        "visual_verdict": "pass",
        "visual": "Browser checks asserted these transient states; ready-state screenshots document the page composition."
      },
      "phone/error": {
        "capture": "docs/plans/agent-profile-experience/visual-evidence.md",
        "simplicity_verdict": "pass",
        "simplicity": "The form remains understandable while loading and recovery messages stay visible.",
        "visual_verdict": "pass",
        "visual": "Browser checks asserted these transient states; ready-state screenshots document the page composition."
      }
    }
  }
]
```
