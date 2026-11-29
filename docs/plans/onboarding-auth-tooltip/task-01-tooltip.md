---
id: "01-tooltip"
title: Explain missing agent authentication during onboarding
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-AGENTS-AUTH-HINT-001
acceptance_criteria:
  - AC-AGENTS-AUTH-HINT-001.1
  - AC-AGENTS-AUTH-HINT-001.2
system_design:
  - ../../specs/agents/system-design/onboarding-auth-tooltip.md
---
# Onboarding lock explanation

Implement AC-AGENTS-AUTH-HINT-001.1 and AC-AGENTS-AUTH-HINT-001.2 in apps/web/components/onboarding/step-agents.tsx following the [system design](../../specs/agents/system-design/onboarding-auth-tooltip.md). Limit changes to onboarding and its rendered checks.

## ASCII UI preview

UI-01 from the [plan](plan.md)

    [Agent name       (lock) No auth   v]
                         Authentication required

## Acceptance and verification

Extend e2e/tests/settings/onboarding-agent-setup.spec.ts to check the fallback on hover and keyboard focus, the supplied error on hover, and the explanation after tapping the row on a supported touch viewport. Verify the row still expands and collapses. From apps/web run:

    pnpm e2e:run --host --shards 1 --project chromium -- tests/settings/onboarding-agent-setup.spec.ts

## Results

The onboarding suite passed all nine Chromium cases, including the desktop hover and keyboard checks and the touch-enabled tablet check. The existing install-catalog case passed in its original position. The 13 agent setup unit tests, TypeScript check, and focused lint also passed. The PR documentation evaluator passed after the plan and work order declared their requirement and design references in frontmatter.
