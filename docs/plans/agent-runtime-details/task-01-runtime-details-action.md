---
id: "01-runtime-details-action"
title: "Move runtime details behind the info action"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-RUNTIME-IDENTITY-001
  - REQ-AGENTS-CODEX-SETTINGS-001
  - REQ-AGENTS-HOST-CLI-001
acceptance_criteria:
  - AC-AGENTS-RUNTIME-IDENTITY-001.1
  - AC-AGENTS-RUNTIME-IDENTITY-001.2
  - AC-AGENTS-RUNTIME-IDENTITY-001.3
  - AC-AGENTS-RUNTIME-IDENTITY-001.4
  - AC-AGENTS-RUNTIME-IDENTITY-001.5
  - AC-AGENTS-RUNTIME-IDENTITY-001.6
  - AC-AGENTS-RUNTIME-IDENTITY-001.7
  - AC-AGENTS-CODEX-SETTINGS-001.1
  - AC-AGENTS-HOST-CLI-001.1
system_design:
  - ../../specs/agents/system-design/runtime-identity-display.md
  - ../../specs/agents/system-design/codex-settings-labels.md
  - ../../specs/agents/system-design/host-cli-model-discovery.md
---

# Task 01 Move runtime details behind the info action

## Summary

Render a compact header on each installed agent card. Its Runtime details
action gives access to session runtime metadata and local diagnostics in one
step on desktop and phone.

## In scope

- Move the runtime body and Diagnostics into a click-open popover or touch
  drawer. Use a single shared read-only body fed by the current card props.
- Put the Antigravity CLI setup link outside the disclosure in applicable
  states. Preserve existing status and controls on the card.
- Localize the trigger, panel title, and related copy in all shipped locales.
  Document the entry point in the Agents and profiles reference. Update
  existing desktop and mobile cases that depend on the card's presentation.

## Out of scope

Launch and update logic, request and persistence contracts, the install
catalog, and the model selector.

## Acceptance

1. On first render the header shows the info icon alongside its normal actions.
   Runtime and diagnostic text is available through that one button on an
   expanded or collapsed card. The Antigravity CLI setup link stays direct.
2. Opening details preserves exact package, effective version, applicable
   runtime source, host CLI evidence, and unknown states. The Codex bridge
   and host CLI version are distinct. Opening and closing reads existing data.
3. Enter opens the desktop popover and Escape returns focus. Tap opens the
   phone drawer and Close returns focus. Long values wrap, the body uses
   available height, and phone and coarse-pointer buttons measure at least
   44px in both dimensions.

## ASCII UI preview

See [the full preview](plan.md#ascii-ui-preview). Both views map to
AC-AGENTS-RUNTIME-IDENTITY-001.1 through .7.

### UI-01 Compact card and open popover

```text
Pi [MCP] [Configured]        [i] [Updates] [Collapse] [New profile]

                             +----------------------+
                             | Pi runtime details   |
                             | For new sessions     |
                             | Managed by Kandev    |
                             | pi-acp / 0.0.35      |
                             +----------------------+
```

### UI-02 Phone card and open drawer

```text
Codex [MCP] [Configured]
[i] [Updates] [Collapse] [New profile]

+------------------------------------------+
| Codex runtime details                    |
| For new sessions                         |
| ACP bridge / 2.14.0                      |
| Managed by Kandev                        |
| @agentclientprotocol/codex-acp           |
|                                          |
| Diagnostics                              |
| /opt/homebrew/bin/codex                  |
| Local CLI: Codex 0.177.1                 |
|                                          |
| [                Close                 ] |
+------------------------------------------+
```

The drawer title and Close action stay in view while the content scrolls.
Use the normal 28px icon size on fine-pointer desktop and 44px on phone and
coarse-pointer layouts.

## Verification

Run the following from the repository root. Inspect the rendered default
card, desktop popover, and phone drawer with the existing screenshot
fixture. The desktop command builds the test app. The phone command reuses
those assets from the same checkout.

```bash
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm exec vitest run lib/agent-runtime-identity.test.ts components/settings/installed-agent-card.test.tsx components/settings/agent-runtime-summary.test.tsx components/settings/antigravity-runtime-setup.test.tsx)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium tests/settings/agent-runtime-identity.spec.ts tests/settings/agent-host-cli.spec.ts tests/settings/antigravity-runtime-setup.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --project mobile-chrome tests/settings/mobile-agent-runtime-identity.spec.ts tests/settings/mobile-agent-host-cli.spec.ts tests/settings/mobile-antigravity-runtime-setup.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/settings/installed-agent-card.tsx` and `agent-runtime-summary.tsx`
- The corresponding component tests and the existing identity and host CLI
  specs and fixtures under `apps/web/e2e/tests/settings/`
- `apps/web/src/locales/*/agents.json`
- `docs/public/agents-and-profiles.md`

## Dependencies

None.

## Risks

Desktop popup dismissal and phone drawer closure need separate focus
verification. Keep the setup guide outside the Antigravity details. Use
existing error reasons and separate selected from detected versions.

## Parallelism

Sequential.

## Inputs

- [Runtime identity requirements](../../specs/agents/requirements/runtime-identity-display.md)
- [Runtime identity design](../../specs/agents/system-design/runtime-identity-display.md)
- [Combined preview and test mapping](plan.md)
- `SettingsInfo` in `apps/web/components/settings/settings-info.tsx`

## Results

- Typecheck, changed-file Oxlint, and localization checks passed.
- All 38 focused Vitest tests passed. The tests cover the compact header,
  runtime selection, unknown-version evidence, and agent setup.
- All seven Chromium and seven Mobile Chrome cases passed. The final runs
  reused the fresh managed build after adjusting the Antigravity tests to
  inspect runtime details through the info button. Browser checks cover
  keyboard and touch dismissal, focus return, a narrow fine-pointer viewport,
  wrapped paths, and distinct Codex bridge and local CLI versions.
- Inspected dark-theme captures of the compact card, desktop popover and
  phone drawer. Public documentation, specification validation and lint,
  and whitespace checks passed.

### Pull request fixup

The desktop info trigger now supplies the tooltip provider used by the
shared settings info control. This keeps standalone card renders and the
Agents index test fixtures usable. The dialog layout and runtime identity
contract carry through the fixup.

The two CI test files reproduced all seven failures locally. The two
files and their neighboring card tests passed together after the fix,
with 28 passed and retries disabled.

```bash
(cd apps/web && pnpm exec vitest run --retry 0 app/settings/agents/custom-tui-mcp-mount.test.tsx app/settings/agents/page.agent-list-snapshot.test.tsx components/settings/installed-agent-card.test.tsx components/settings/agent-runtime-summary.test.tsx)
```
