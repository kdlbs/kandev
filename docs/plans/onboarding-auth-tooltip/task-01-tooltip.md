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

Extend the onboarding suite to cover the fallback on hover and Tab focus, row expansion
with Enter, CLI sign-in guidance, supplied error details, and tapping on a supported
touch viewport.

## Results

From `apps/web`:

- `pnpm e2e:run --host --no-build --project chromium -- tests/settings/onboarding-agent-setup.spec.ts` passed all nine Chromium cases after `pnpm run build:e2e`. The local runner bound the backend to loopback and used the host's Chromium shared libraries.
- `pnpm exec vitest run components/onboarding/agent-setup-fields.test.tsx` passed all 13 unit tests.
- `pnpm exec tsrs --noEmit --fast` passed.
- `pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/onboarding/step-agents.tsx components/onboarding/agent-setup-fields.tsx e2e/tests/settings/onboarding-agent-setup.spec.ts` passed.

- `pnpm e2e:run --host --no-build --project mobile-chrome -- tests/settings/mobile-agent-page-options.spec.ts --grep 'saves the preference' --retries=0 --repeat-each=3` passed three runs using the failed CI run's build artifacts. The existing scroll assertion now targets the settings card and exercises the drawer while a release toast has its own scroll container. This changes test coverage only.

From the repository root:

- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed.
- `node --test scripts/validate-public-docs.test.mjs` passed all 63 cases.
- `git diff --check` passed.
