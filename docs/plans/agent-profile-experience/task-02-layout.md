---
id: "02-layout"
specification_version: 1
title: "Compact profile forms"
status: done
wave: 2
depends_on: []
finishes_after: ["01-discovery"]
plan: plan.md
requirements:
  - REQ-AGENTS-PROFILE-EXPERIENCE-001
acceptance_criteria:
  - AC-AGENTS-PROFILE-EXPERIENCE-001.4
  - AC-AGENTS-PROFILE-EXPERIENCE-001.5
  - AC-AGENTS-PROFILE-EXPERIENCE-001.6
system_design:
  - ../../specs/agents/system-design/profile-creation-experience.md
---

# Compact profile forms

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
    "apps/web/components/settings/agent-profile-page.tsx",
    "apps/web/app/settings/agents/[agentId]/page.tsx",
    "apps/web/app/settings/agents/[agentId]/agent-setup-parts.tsx",
    "apps/web/e2e/tests/settings/agent-profile-layout.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-profile-layout.spec.ts",
    "apps/web/components/settings/profile-form-fields.tsx",
    "docs/public/agents-and-profiles.md",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/fr/agents.json",
    "apps/web/src/locales/ja/agents.json",
    "apps/web/src/locales/ko/agents.json",
    "apps/web/src/locales/pseudo/agents.json",
    "apps/web/src/locales/pt-pt/agents.json",
    "apps/web/src/locales/zh-cn/agents.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-tw/agents.json",
    "apps/web/e2e/tests/settings/agent-profile-duplicate.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-profile-duplicate.spec.ts",
    "apps/web/e2e/helpers/first-profile-capability-discovery.ts",
    "apps/web/e2e/helpers/profile-capability-discovery.ts",
    "apps/web/e2e/tests/settings/profile-capability-discovery.spec.ts",
    "apps/web/e2e/tests/settings/mobile-profile-capability-discovery.spec.ts"
  ],
  "scenarios": [
    {
      "id": "layout-1",
      "ac": ["AC-AGENTS-PROFILE-EXPERIENCE-001.4"],
      "owner": "02-layout",
      "setup": "Concrete dynamic provider with deterministic discovery; empty and saved profiles",
      "action": "Open create/edit, resize, use keyboard and save/reload",
      "expected": "Satisfies AC-AGENTS-PROFILE-EXPERIENCE-001.4; preserve draft and exact selected model",
      "check": "(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/settings/agent-profile-layout.spec.ts tests/settings/agent-profile-duplicate.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome tests/settings/mobile-agent-profile-layout.spec.ts tests/settings/mobile-agent-profile-duplicate.spec.ts)\n(cd apps/web && pnpm run i18n:check)",
      "surfaces": ["desktop/ready", "phone/ready"]
    },
    {
      "id": "layout-2",
      "ac": ["AC-AGENTS-PROFILE-EXPERIENCE-001.5"],
      "owner": "02-layout",
      "setup": "Concrete dynamic provider with deterministic discovery; empty and saved profiles",
      "action": "Open create/edit, resize, use keyboard and save/reload",
      "expected": "Satisfies AC-AGENTS-PROFILE-EXPERIENCE-001.5; preserve draft and exact selected model",
      "check": "(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/settings/agent-profile-layout.spec.ts tests/settings/agent-profile-duplicate.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome tests/settings/mobile-agent-profile-layout.spec.ts tests/settings/mobile-agent-profile-duplicate.spec.ts)\n(cd apps/web && pnpm run i18n:check)",
      "surfaces": ["desktop/ready", "phone/ready"]
    },
    {
      "id": "layout-3",
      "ac": ["AC-AGENTS-PROFILE-EXPERIENCE-001.6"],
      "owner": "02-layout",
      "setup": "Concrete dynamic provider with deterministic discovery; empty and saved profiles",
      "action": "Open create/edit, resize, use keyboard and save/reload",
      "expected": "Satisfies AC-AGENTS-PROFILE-EXPERIENCE-001.6; preserve draft and exact selected model",
      "check": "(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/settings/agent-profile-layout.spec.ts tests/settings/agent-profile-duplicate.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome tests/settings/mobile-agent-profile-layout.spec.ts tests/settings/mobile-agent-profile-duplicate.spec.ts)\n(cd apps/web && pnpm run i18n:check)",
      "surfaces": ["desktop/ready", "phone/ready"]
    }
  ]
}
```

## Verification

```bash
(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/settings/agent-profile-layout.spec.ts tests/settings/agent-profile-duplicate.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome tests/settings/mobile-agent-profile-layout.spec.ts tests/settings/mobile-agent-profile-duplicate.spec.ts)
(cd apps/web && pnpm run i18n:check)
```

Highest risk: duplicate reuses a foreign revision or old secret context. Expose it by
changing secret/runtime between saves, counting utility executions and checking exact
selection after independent reload. Extend scenario inputs with all changed fixtures/tests
before recording evidence. Managed E2E builds current inputs; never test stale bundles.

## Files likely touched

- `apps/web/components/settings/agent-profile-page.tsx`
- `apps/web/app/settings/agents/[agentId]/page.tsx`
- `apps/web/app/settings/agents/[agentId]/agent-setup-parts.tsx`
- `apps/web/e2e/tests/settings/agent-profile-layout.spec.ts`
- `apps/web/e2e/tests/settings/mobile-agent-profile-layout.spec.ts`

## Dependencies

Task 01 for integrated discovery and layout proof.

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
    "id": "layout-1",
    "attempt": 1,
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000",
    "digest": "124a8f23cc5c10cda10fb5c56821ba691ca6fe5182132502a544fc8c3891a80f",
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
    "id": "layout-2",
    "attempt": 1,
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000",
    "digest": "124a8f23cc5c10cda10fb5c56821ba691ca6fe5182132502a544fc8c3891a80f",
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
    "id": "layout-3",
    "attempt": 1,
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000",
    "digest": "124a8f23cc5c10cda10fb5c56821ba691ca6fe5182132502a544fc8c3891a80f",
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
    "id": "layout-1",
    "attempt": 2,
    "resolution": "Resolved B1-B3, S1-S4 and R1; refreshed affected checks and reconciled retained evidence in review-fixes.md. Reviewer passed corrected code.",
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000",
    "digest": "8d1da30685d0e3208dc3a719d9d88e4a2fe5d2fdcc6a57e584dc746a6d5071db",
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
    "id": "layout-2",
    "attempt": 2,
    "resolution": "Resolved B1-B3, S1-S4 and R1; refreshed affected checks and reconciled retained evidence in review-fixes.md. Reviewer passed corrected code.",
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000",
    "digest": "8d1da30685d0e3208dc3a719d9d88e4a2fe5d2fdcc6a57e584dc746a6d5071db",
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
    "id": "layout-3",
    "attempt": 2,
    "resolution": "Resolved B1-B3, S1-S4 and R1; refreshed affected checks and reconciled retained evidence in review-fixes.md. Reviewer passed corrected code.",
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000",
    "digest": "8d1da30685d0e3208dc3a719d9d88e4a2fe5d2fdcc6a57e584dc746a6d5071db",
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
    "id": "layout-1",
    "attempt": 3,
    "resolution": "Closed the current PR review findings and refreshed the affected regressions.",
    "revision": "c13eb436f548ad90086b961acb46d330b912c7c1",
    "digest": "fdbaed3f28b4e4d514eb132071fb0e4a4d1f531bed7a7df92a8dc08f1f402466",
    "observed": "Desktop and phone saved-editor header gaps remained within 32px; keyboard Add profile moved focus into the new name field.",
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
    "id": "layout-2",
    "attempt": 3,
    "resolution": "Closed the current PR review findings and refreshed the affected regressions.",
    "revision": "c13eb436f548ad90086b961acb46d330b912c7c1",
    "digest": "fdbaed3f28b4e4d514eb132071fb0e4a4d1f531bed7a7df92a8dc08f1f402466",
    "observed": "Phone layout, duplication, and model settings journeys passed without horizontal overflow.",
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
    "id": "layout-3",
    "attempt": 3,
    "resolution": "Closed the current PR review findings and refreshed the affected regressions.",
    "revision": "c13eb436f548ad90086b961acb46d330b912c7c1",
    "digest": "fdbaed3f28b4e4d514eb132071fb0e4a4d1f531bed7a7df92a8dc08f1f402466",
    "observed": "Desktop and phone duplication journeys passed; profile-local cache behavior is covered by the backend regression.",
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
  }
]
```
