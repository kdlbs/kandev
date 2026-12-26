---
id: "05-settings-journey"
specification_version: 1
title: "Verify Grok setup through session recovery"
status: done
wave: 4
depends_on: ["01-runtime", "03-terminal", "04-profiles"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-GROK-001
  - REQ-AGENTS-GROK-002
  - REQ-AGENTS-GROK-003
acceptance_criteria:
  - AC-AGENTS-GROK-001.1
  - AC-AGENTS-GROK-001.2
  - AC-AGENTS-GROK-002.1
  - AC-AGENTS-GROK-002.2
  - AC-AGENTS-GROK-003.2
system_design:
  - ../../specs/agents/system-design/unified-grok.md
---

# Verify Grok setup through session recovery

## Summary

Each layout shows one Grok entry, recovered version, persisted safe profile, correct reply and history, working terminal tools and an unchanged original Cursor profile.

## In scope

Exercise the concrete create route, manual retry, sign-in before save and return to the original Cursor profile. Cover both typed and legacy responses in fixtures. Keep contributor inputs for evidence invalidation only.

Add the two Playwright journeys. Retry update checks and login, cancel then save migration, reload Settings, switch model and mode, send a chat, reopen it and launch a terminal. Use the linked design and expand scenario inputs for any additional touched files before collecting proof.

## Out of scope

Automatic upgrades, copying secrets and unrelated provider behavior.

## Acceptance

- Each layout shows one Grok entry, recovered version, persisted safe profile, correct reply and history, working terminal tools and an unchanged original Cursor profile.
- Exercise the failure and recovery case described under Risks.

## ASCII UI preview

UI-01. Setup and Settings > Agents. Desktop and phone use the same vertical order. On phone stack actions, keep the body scrollable and the save action reachable. Reuse localized controls. Labels and spacing are illustrative. Keep the warning before Save and automatic approval off by default.

```text
Grok (recommended)      [Set up]
  Update guidance
  Checking... / 2.0.25 current / Unknown [Retry]
  Update available      [View instructions]
Cursor (legacy)         [Create Grok profile]

New Grok profile (separate page)
  Account               [Sign in]
  Model                 [grok-4.7 v]
  Reasoning             [High v]
  Fast                  [ ]
  CLI passthrough       [ ]
  Always approve tools  [ ]
  Review omitted Cursor settings
  [Cancel]              [Save profile]
```

Show only the applicable status, authentication and supported option rows. When a model is unavailable show a labelled replacement selector and disable save until valid. Verify in the integrated settings journey.

[Combined preview](plan.md#ascii-ui-preview) covers AC-AGENTS-GROK-001.1, AC-AGENTS-GROK-001.2, AC-AGENTS-GROK-002.1, AC-AGENTS-GROK-002.2, AC-AGENTS-GROK-003.2.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/launcher/local_agent_path_test.go",
    "apps/backend/internal/agent/acpdbg/ops.go",
    "apps/backend/internal/agent/acpdbg/ops_mcp_grok_test.go",
    "apps/backend/internal/agent/acpdbg/ops_test.go",
    "apps/backend/internal/agent/acpdbg/ops_v2.go",
    "apps/backend/internal/agent/acpdbg/registry.go",
    "apps/backend/internal/agent/agents/agent.go",
    "apps/backend/internal/agent/agents/cursor_acp.go",
    "apps/backend/internal/agent/agents/cursor_acp_test.go",
    "apps/backend/internal/agent/agents/detect.go",
    "apps/backend/internal/agent/agents/executor_launch.go",
    "apps/backend/internal/agent/agents/executor_launch_test.go",
    "apps/backend/internal/agent/agents/grok_acp.go",
    "apps/backend/internal/agent/agents/grok_acp_test.go",
    "apps/backend/internal/agent/agents/grok_install.go",
    "apps/backend/internal/agent/agents/grok_install_test.go",
    "apps/backend/internal/agent/agents/grok_update_check.go",
    "apps/backend/internal/agent/agents/grok_update_check_test.go",
    "apps/backend/internal/agent/agents/helpers.go",
    "apps/backend/internal/agent/agents/native_update_check.go",
    "apps/backend/internal/agent/agents/runtime_update_sources.go",
    "apps/backend/internal/agent/discovery/host_cli.go",
    "apps/backend/internal/agent/hostcli/spec.go",
    "apps/backend/internal/agent/hostcli/version.go",
    "apps/backend/internal/agent/hostutility/manager_test.go",
    "apps/backend/internal/agent/hostutility/profile_probe.go",
    "apps/backend/internal/agent/hostutility/profile_probe_test.go",
    "apps/backend/internal/agent/hostutility/public.go",
    "apps/backend/internal/agent/mcpconfig/passthrough.go",
    "apps/backend/internal/agent/mcpconfig/passthrough_grok.go",
    "apps/backend/internal/agent/mcpconfig/passthrough_test.go",
    "apps/backend/internal/agent/registry/runtime_update_coverage_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/command.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_passthrough.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_passthrough_mcpfiles_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_file_identity_unix.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_file_identity_windows.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_grok.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_grok_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_mcp_ownership.go",
    "apps/backend/internal/agent/runtime/lifecycle/passthrough_remote_mcp.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/utility.go",
    "apps/backend/internal/agent/runtime/lifecycle/utility_test.go",
    "apps/backend/internal/agent/settings/controller/agent_install.go",
    "apps/backend/internal/agent/settings/controller/agent_runtime_coverage_test.go",
    "apps/backend/internal/agent/settings/controller/agent_update_native_check_cache_test.go",
    "apps/backend/internal/agent/settings/controller/agent_update_native_check_test.go",
    "apps/backend/internal/agent/settings/controller/host_cli_models.go",
    "apps/backend/internal/agent/settings/controller/host_cli_models_test.go",
    "apps/backend/internal/agent/settings/controller/native_update_check_runner.go",
    "apps/backend/internal/agent/settings/controller/native_update_check_status.go",
    "apps/backend/internal/agent/settings/handlers/agent_settings_org_scope_test.go",
    "apps/backend/internal/agent/settings/handlers/agent_update_handlers_test.go",
    "apps/backend/internal/agent/settings/handlers/handlers.go",
    "apps/backend/internal/agent/settings/handlers/interim_settings_interlock_test.go",
    "apps/backend/internal/agentctl/acpcompat/grok.go",
    "apps/backend/internal/agentctl/acpcompat/grok_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_advertised_options.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok_typed_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/meta_convert.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/model_apply_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/manager_launch_verify_test.go",
    "apps/backend/internal/agentctl/server/utility/acp_executor.go",
    "apps/backend/internal/agentctl/server/utility/acp_executor_test.go",
    "apps/backend/internal/agentctl/server/utility/acp_probe_legacy_grok_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/web/app/settings/agents/[agentId]/agent-draft.ts",
    "apps/web/app/settings/agents/[agentId]/agent-save-helpers.ts",
    "apps/web/app/settings/agents/[agentId]/agent-setup-parts.tsx",
    "apps/web/app/settings/agents/[agentId]/page.tsx",
    "apps/web/app/settings/agents/page.tsx",
    "apps/web/components/onboarding/step-agents.tsx",
    "apps/web/components/settings/agent-lifecycle-badge.tsx",
    "apps/web/components/settings/agent-profile-page.tsx",
    "apps/web/components/settings/agent-runtime-policies.test.tsx",
    "apps/web/components/settings/agent-runtime-policies.tsx",
    "apps/web/components/settings/agent-runtime-update-guidance-surface.tsx",
    "apps/web/components/settings/agent-runtime-update-manager.tsx",
    "apps/web/components/settings/agents/agent-profiles-section.tsx",
    "apps/web/components/settings/grok-migration-panel.test.tsx",
    "apps/web/components/settings/grok-migration-panel.tsx",
    "apps/web/components/settings/grok-profile-migration.test.ts",
    "apps/web/components/settings/grok-profile-migration.ts",
    "apps/web/components/settings/installed-agent-card.tsx",
    "apps/web/components/settings/profile-capabilities-row.tsx",
    "apps/web/components/settings/profile-capability-helpers.tsx",
    "apps/web/components/settings/profile-form-fields.tsx",
    "apps/web/components/settings/profile-model-fields.test.tsx",
    "apps/web/components/settings/profile-model-fields.tsx",
    "apps/web/e2e/helpers/grok-acp-fixture.mjs",
    "apps/web/e2e/helpers/profile-capability-discovery.ts",
    "apps/web/e2e/tests/settings/agent-runtime-update-helpers.ts",
    "apps/web/e2e/tests/settings/mobile-unified-grok.spec.ts",
    "apps/web/e2e/tests/settings/unified-grok-helpers.ts",
    "apps/web/e2e/tests/settings/unified-grok.spec.ts",
    "apps/web/hooks/domains/settings/use-grok-selection.ts",
    "apps/web/lib/api/domains/agent-update-api.test.ts",
    "apps/web/lib/api/domains/agent-update-api.ts",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/fr/agents.json",
    "apps/web/src/locales/ja/agents.json",
    "apps/web/src/locales/ko/agents.json",
    "apps/web/src/locales/pseudo/agents.json",
    "apps/web/src/locales/pt-pt/agents.json",
    "apps/web/src/locales/zh-cn/agents.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-tw/agents.json",
    "docs/decisions/0014-passthrough-mcp-injection-strategies.md",
    "docs/public/agents-and-profiles.md"
  ],
  "scenarios": [
    {
      "id": "settings-journey",
      "ac": [
        "AC-AGENTS-GROK-001.1",
        "AC-AGENTS-GROK-001.2",
        "AC-AGENTS-GROK-002.1",
        "AC-AGENTS-GROK-002.2",
        "AC-AGENTS-GROK-003.2"
      ],
      "owner": "05-settings-journey",
      "setup": "Use isolated E2E fixtures for legacy and unified runtimes, failed checks, expired auth and two model catalogs.",
      "action": "Add the two Playwright journeys. Retry update checks and login, cancel then save migration, reload Settings, switch model and mode, send a chat, reopen it and launch a terminal. Exercise the concrete create route, manual retry, sign-in before save and return to the original Cursor profile. Cover both typed and legacy responses in fixtures. Keep contributor inputs for evidence invalidation only.",
      "expected": "Each layout shows one Grok entry, recovered version, persisted safe profile, correct reply and history, working terminal tools and an unchanged original Cursor profile.",
      "check": "(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/unified-grok.spec.ts)\n(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-unified-grok.spec.ts) Inspect labelled focus, clipping, target sizes and recovery against UI-01. Retain sanitized captures per state and test output.",
      "surfaces": [
        "desktop/setup",
        "desktop/error",
        "desktop/recovered",
        "desktop/draft",
        "desktop/saved",
        "desktop/chat",
        "desktop/terminal",
        "phone/setup",
        "phone/error",
        "phone/recovered",
        "phone/draft",
        "phone/saved",
        "phone/chat",
        "phone/terminal"
      ],
      "cadence": "integrated",
      "risk": "standard"
    }
  ]
}
```

## Verification

Use isolated E2E fixtures for legacy and unified runtimes, failed checks, expired auth and two model catalogs. Add the two Playwright journeys. Retry update checks and login, cancel then save migration, reload Settings, switch model and mode, send a chat, reopen it and launch a terminal. Each layout shows one Grok entry, recovered version, persisted safe profile, correct reply and history, working terminal tools and an unchanged original Cursor profile. Preserve evidence of both outcomes including the failure described below.

```bash
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/unified-grok.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-unified-grok.spec.ts)
```

## Files likely touched

- `apps/web/e2e/tests/settings/unified-grok.spec.ts`
- `apps/web/e2e/tests/settings/mobile-unified-grok.spec.ts`
- `apps/web/e2e/tests/settings/unified-grok-helpers.ts`
- `apps/web/e2e/helpers/grok-acp-fixture.mjs`
- `apps/web/components/settings/grok-migration-panel.tsx`
- `apps/web/components/settings/grok-migration-panel.test.tsx`
- `apps/web/components/settings/installed-agent-card.tsx`
- `apps/web/components/settings/profile-capability-helpers.tsx`

## Dependencies

01-runtime, 03-terminal, 04-profiles

## Risks

A silently replaced Cursor profile could appear valid. Read back both IDs and reopen the preexisting session after reload. Inspect recorded terminal args with approval off and on.

## Parallelism

sequential

## Inputs

Use the linked design, the scenario fixtures and existing adjacent tests.

## Results

Desktop (`chromium`) and phone (`mobile-chrome`) Playwright journeys passed against the rebuilt production web and host backend bundles using the deterministic unified Grok 2.x + legacy Cursor CLI fixture (`apps/web/e2e/helpers/grok-acp-fixture.mjs`).

E2E verification uncovered and fixed three product defects during Task 05:
- `grok-migration-panel.tsx`: **Cancel** now bypasses the settings unsaved-changes guard so canceling a migration draft returns straight to `/settings/agents` (regression test added in `grok-migration-panel.test.tsx`).
- `installed-agent-card.tsx`: added `grok-acp` to `refreshModelsOnDone` so completing device-auth login refreshes cached `auth_required` status and models.
- `profile-capability-helpers.tsx`: added a one-shot draft auto-probe for migration drafts (`Boolean(onCatalogChange) && !context.profileId`) so `GrokMigrationPanel` receives the authenticated model list without requiring a manual refresh click.

Verified checks:
- `cd apps/web && pnpm exec oxlint e2e/tests/settings/unified-grok.spec.ts e2e/tests/settings/mobile-unified-grok.spec.ts e2e/tests/settings/unified-grok-helpers.ts components/settings/grok-migration-panel.tsx components/settings/grok-migration-panel.test.tsx components/settings/installed-agent-card.tsx components/settings/profile-capability-helpers.tsx` — 0 warnings, 0 errors.
- `cd apps/web && pnpm exec oxlint -c oxlint.e2e-sleeps.config.mjs --deny-warnings e2e/tests/settings/unified-grok.spec.ts e2e/tests/settings/mobile-unified-grok.spec.ts e2e/tests/settings/unified-grok-helpers.ts` — 0 warnings, 0 errors.
- `cd apps/web && pnpm run typecheck` — passed.
- `cd apps/web && pnpm exec vitest run components/settings/grok-migration-panel.test.tsx components/settings/profile-capability-status.test.tsx` — 9/9 passed.
- `cd apps/web && pnpm e2e:run --host --no-build --shards 1 --project chromium tests/settings/unified-grok.spec.ts` — 2 passed (49.2s).
- `cd apps/web && pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/settings/mobile-unified-grok.spec.ts` — 1 passed (44.6s).
- Note: the unsafe non-worktree refusal path was also observed directly during testing (`"the Grok terminal needs its own local worktree; use chat or start a task with a new worktree"`).

```json
[
  {
    "id": "settings-journey",
    "attempt": 1,
    "revision": "e26a97c8b120 with initial replacement case",
    "digest": "Earlier working tree before binding correction",
    "observed": "The first new browser case failed before exercising the app state because a test helper had no local click/tap binding.",
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/e2e-desktop-first.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/e2e-desktop-first.log": "5c71289d281d188f27dceee4fc955124c703ef91ac8e2870c082c3104eec3dff"
    }
  },
  {
    "id": "settings-journey",
    "attempt": 2,
    "revision": "e26a97c8b120 with working tree inputs",
    "digest": "230f067ce57031e881766dff0a844e6bbdd39a0580ecaf17aeb7f4ee15328af0",
    "observed": "Chromium passed both journeys and mobile Chrome passed the phone journey. The fixture verified retry, sign-in, migration persistence, replaced and legacy option shapes, reopened chat, terminal connection and explicit approval.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop.log",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop.log": "9215ccd31ac4847316b3cad31373971233596cc57544afc421b9e6e86d4830ba",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone.log": "60444bf5b0f496a5c2d9b6d3d2c7ae5f685a3161a9d604ba6a3e052b49f06134",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--setup.png": "73e2da771539b529a5deb5daf8f4a18087d536f4a491a749c45b4c1b4a36c07d",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--error.png": "194ecf6316e2fc62cb99e0ef7ef258c9f26b7675c713b082237fe467dd3c2fee",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--recovered.png": "69eed4f9cca92a188a7d920a13110acaf370b3d993c429b08e5bce03025120f0",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--draft.png": "c91bf18524eafef772b050b3c59e5f237911533d2762293716c44ceeb5acab7a",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--saved.png": "6c633d15f3c70bc92a8a2a2d72507f92d400537b39a27158188ba58838684dcc",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--chat.png": "0053c925357d707439ad50ca1aa9a591ee2611f486943bea13046d6aefb6ee65",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--terminal.png": "843b52c383c1b3e91389f7fb1550d233584f88e21f727298c3a8b49688713c0d",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--setup.png": "1f72ce33c9cfb0d5bf8a43e746ae493313173039617d098c1cd4f12616b6a2a7",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--error.png": "943dd184a98130a385c74fa8c986e6a3541a7e8b3cbacc08a31a56a1a23264d2",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--recovered.png": "4433c2c46d2ec054c1054490a75cbf90ad92565df46ca25e5797b9b82fee50d2",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--draft.png": "c5bc570c36ed4b8ecb65f4360ac598f2e7d3db6ab0867f99dc06ae54f513cbfe",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--saved.png": "7f1dbe33fe0650e96625fa148482011162cc5162d44530d1d568ff30936d9991",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--chat.png": "99f0f38b933990354813092be5b13c00656e56dc70275a0d0fe83285643d628b",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--terminal.png": "8a3c30c199c49f5a671f03a701508a55409fbeba02938b941a43136e208acab2"
    },
    "review": {
      "desktop/setup": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--setup.png",
        "simplicity": "The recommended and legacy badges distinguish migration direction at the provider cards.",
        "visual": "The provider badges sit with the agent names and are legible at the captured width.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--error.png",
        "simplicity": "The update detail places Retry beside the unknown status and offers manual guidance.",
        "visual": "Retry, instructions and dismiss controls remain visible in the detail surface.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/recovered": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--recovered.png",
        "simplicity": "The result replaces Retry with the detected release guidance.",
        "visual": "The latest version and manual instructions are readable without overlapping controls.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--draft.png",
        "simplicity": "The draft explains the omitted settings and offers cancellation before saving.",
        "visual": "The warning and form are stacked, and the footer remains distinct from the scrollable body.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/saved": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--saved.png",
        "simplicity": "The journey read both persisted profile IDs after reload. The original profile remains available.",
        "visual": "The list uses the usual profile rows and their actions remain within the card.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/chat": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--chat.png",
        "simplicity": "Reload restores the Grok reply in the conversation.",
        "visual": "The reply and composer fit in the viewport without overlapping.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/terminal": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--terminal.png",
        "simplicity": "The terminal connected after the isolated launch. The fixture recorded the selected model and explicit approval setting.",
        "visual": "The connected terminal occupies the session pane and the terminal output fits the available width.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/setup": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--setup.png",
        "simplicity": "The recommended and legacy badges distinguish migration direction at the provider cards.",
        "visual": "The provider badges sit with the agent names and are legible at the captured width.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--error.png",
        "simplicity": "The update detail places Retry beside the unknown status and offers manual guidance.",
        "visual": "Retry, instructions and dismiss controls remain visible in the detail surface.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/recovered": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--recovered.png",
        "simplicity": "The result replaces Retry with the detected release guidance.",
        "visual": "The latest version and manual instructions are readable without overlapping controls.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--draft.png",
        "simplicity": "The draft explains the omitted settings and offers cancellation before saving.",
        "visual": "The warning and form are stacked, and the footer remains distinct from the scrollable body.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/saved": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--saved.png",
        "simplicity": "The journey read both persisted profile IDs after reload. The original profile remains available.",
        "visual": "The list uses the usual profile rows and their actions remain within the card.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/chat": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--chat.png",
        "simplicity": "Reload restores the Grok reply in the conversation.",
        "visual": "The reply and composer fit in the viewport without overlapping.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/terminal": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--terminal.png",
        "simplicity": "The terminal connected after the isolated launch. The fixture recorded the selected model and explicit approval setting.",
        "visual": "The connected terminal occupies the session pane and the terminal output fits the available width.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Bound the replacement case to its desktop click or mobile tap helper. Waited for the visible terminal to connect before capturing it."
  },
  {
    "id": "settings-journey",
    "attempt": 3,
    "revision": "97e2816cd455",
    "digest": "4134e8e930ea61d9e57cc36825bd5409ae339ec79855d6bf3bebaf510101e62f",
    "observed": "Chromium passed both journeys and mobile Chrome passed the phone journey, including explicit replacement of an unavailable model and MCP tool discovery from the terminal.",
    "verdict": "pass",
    "resolution": "Rechecked after the PR 6282 review fixes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop.log",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone.log",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--setup.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--error.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--recovered.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--saved.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--chat.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--terminal.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--setup.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--error.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--recovered.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--saved.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--chat.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--terminal.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop.log": "f5d31cb78bb819a198110224d1b3a2a3be52016d632c9a8f23dde3f6c3dfc92f",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone.log": "69f7a89eac02494ff95fd7ba200b379a75d86105be6af550b3e8b04d16d4ad14",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--setup.png": "00ea071ad11de200b0f1f63164f147bc4d2fdf14b2cf19970b428b3b218461ab",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--error.png": "194ecf6316e2fc62cb99e0ef7ef258c9f26b7675c713b082237fe467dd3c2fee",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--recovered.png": "c38f4878c124580cffa94b443c45cb979f463b885bf2261e0ff8cbaf7f6c9a31",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png": "2553d4428792beb83d4c426986fd3ab8516b0d533f88ad77b1e93dafb8d537c6",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--saved.png": "d656a5829e8b1b279b83841a1e3c068315a6deb4f82e5fdddc207bcc8db12c98",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--chat.png": "c9ce9e7c3c62d01ecf2ba83b3a60cdd863adaae9c99bf7b5112d161ec6400034",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--terminal.png": "c6f41490076baa81156539616c28c46fbc67933d1b429af3342959a584003e5a",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--setup.png": "884980fe5ba93981342deca42e1a6d12cc1ed322a0c127df3f9babbb6813819f",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--error.png": "943dd184a98130a385c74fa8c986e6a3541a7e8b3cbacc08a31a56a1a23264d2",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--recovered.png": "24e4144432a43dd1507a67be7740c36909706fd115798df0ef86e0068d3eb9b8",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png": "251150d1250c89cd54665f48f49b84bdc21756c9d92e2bda78032adbc4c6d1c1",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--saved.png": "7f1dbe33fe0650e96625fa148482011162cc5162d44530d1d568ff30936d9991",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--chat.png": "99f0f38b933990354813092be5b13c00656e56dc70275a0d0fe83285643d628b",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--terminal.png": "8a3c30c199c49f5a671f03a701508a55409fbeba02938b941a43136e208acab2"
    },
    "review": {
      "desktop/setup": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--setup.png",
        "simplicity": "Recommended and legacy badges mark the migration direction.",
        "visual": "Badges sit beside the agent names. The unchanged Not installed badge also shows on every card in this fixture, although discovery reports Grok and Cursor available.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--error.png",
        "simplicity": "Retry sits beside the unknown status with manual guidance.",
        "visual": "Retry, guidance and Close are visible and unclipped.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/recovered": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--recovered.png",
        "simplicity": "The checked version 2.0.25, channel and manual command replace Retry. Observed stays Unknown.",
        "visual": "The recovery lines are readable and do not overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png",
        "simplicity": "The draft lists omitted settings and offers Cancel. Model choice waits for sign-in.",
        "visual": "The blank picker shows a placeholder. The floating save bar is separate from Cancel.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/saved": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--saved.png",
        "simplicity": "Both profiles persist after reload.",
        "visual": "Rows and actions fit the cards. The unchanged Not installed badge remains as on setup.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/chat": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--chat.png",
        "simplicity": "Reload restores the reply from the migrated model.",
        "visual": "Reply and composer fit without overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/terminal": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--terminal.png",
        "simplicity": "The terminal connected with the chosen model and explicit approval flag, and listed the Kandev MCP tools.",
        "visual": "Terminal output fits the session pane.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/setup": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--setup.png",
        "simplicity": "Recommended and legacy badges mark the migration direction.",
        "visual": "Cards stack without horizontal overflow. The unchanged Not installed badge also shows on every card in this fixture.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--error.png",
        "simplicity": "The drawer offers Retry and manual guidance.",
        "visual": "Targets are touch sized and the drawer is contained.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/recovered": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--recovered.png",
        "simplicity": "The checked version 2.0.25, channel and manual command replace Retry.",
        "visual": "The text wraps inside the drawer without overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png",
        "simplicity": "The draft lists omitted settings and offers Cancel.",
        "visual": "The sticky save bar covers the lower edge of Cancel until the page scrolls. Cancel stayed tappable.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/saved": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--saved.png",
        "simplicity": "Both profiles persist after reload.",
        "visual": "Rows and actions stay inside the cards.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/chat": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--chat.png",
        "simplicity": "Reload restores the Grok reply.",
        "visual": "Reply and composer fit the viewport.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/terminal": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--terminal.png",
        "simplicity": "The terminal connected with the chosen model and explicit approval flag.",
        "visual": "Output wraps and the key bar scrolls inside its row.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "settings-journey",
    "attempt": 4,
    "revision": "0b9c625a5085 plus the launcher test fixture correction",
    "digest": "97c5a678be6917950cb004c05a0569e9f465889eac34779df05ddbe376e30c13",
    "observed": "The candidate comparison showed only a Go launcher test fixture changed. Desktop and phone journey binaries, fixture scripts, and UI sources remained byte-identical. The previously passing browser journeys and captures still apply.",
    "verdict": "pass",
    "resolution": "Corrected the launcher test fixture. Compared the executable sources and reused unaffected evidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop.log",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone.log",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--setup.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--error.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--recovered.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--saved.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--chat.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--terminal.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--setup.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--error.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--recovered.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--saved.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--chat.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--terminal.png",
      "/root/.cache/kdev-control/runs/review6282-0b9/delivery-fixture-delta.log",
      "/root/.cache/kdev-control/runs/review6282-0b9/delivery-launcher-green.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop.log": "f5d31cb78bb819a198110224d1b3a2a3be52016d632c9a8f23dde3f6c3dfc92f",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone.log": "69f7a89eac02494ff95fd7ba200b379a75d86105be6af550b3e8b04d16d4ad14",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--setup.png": "00ea071ad11de200b0f1f63164f147bc4d2fdf14b2cf19970b428b3b218461ab",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--error.png": "194ecf6316e2fc62cb99e0ef7ef258c9f26b7675c713b082237fe467dd3c2fee",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--recovered.png": "c38f4878c124580cffa94b443c45cb979f463b885bf2261e0ff8cbaf7f6c9a31",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png": "2553d4428792beb83d4c426986fd3ab8516b0d533f88ad77b1e93dafb8d537c6",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--saved.png": "d656a5829e8b1b279b83841a1e3c068315a6deb4f82e5fdddc207bcc8db12c98",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--chat.png": "c9ce9e7c3c62d01ecf2ba83b3a60cdd863adaae9c99bf7b5112d161ec6400034",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--terminal.png": "c6f41490076baa81156539616c28c46fbc67933d1b429af3342959a584003e5a",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--setup.png": "884980fe5ba93981342deca42e1a6d12cc1ed322a0c127df3f9babbb6813819f",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--error.png": "943dd184a98130a385c74fa8c986e6a3541a7e8b3cbacc08a31a56a1a23264d2",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--recovered.png": "24e4144432a43dd1507a67be7740c36909706fd115798df0ef86e0068d3eb9b8",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png": "251150d1250c89cd54665f48f49b84bdc21756c9d92e2bda78032adbc4c6d1c1",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--saved.png": "7f1dbe33fe0650e96625fa148482011162cc5162d44530d1d568ff30936d9991",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--chat.png": "99f0f38b933990354813092be5b13c00656e56dc70275a0d0fe83285643d628b",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--terminal.png": "8a3c30c199c49f5a671f03a701508a55409fbeba02938b941a43136e208acab2",
      "/root/.cache/kdev-control/runs/review6282-0b9/delivery-fixture-delta.log": "064ca60e58c72873e9c76e4ab543a51b895d0cc9c685852c9f55e912aee9c62c",
      "/root/.cache/kdev-control/runs/review6282-0b9/delivery-launcher-green.log": "d57446d1e60b5f99b9df9eb43b18504312917b5206c10171fd85806bcb6243e8"
    },
    "review": {
      "desktop/setup": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--setup.png",
        "simplicity": "Recommended and legacy badges mark the migration direction.",
        "visual": "Badges sit beside the agent names. The unchanged Not installed badge also shows on every card in this fixture, although discovery reports Grok and Cursor available.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--error.png",
        "simplicity": "Retry sits beside the unknown status with manual guidance.",
        "visual": "Retry, guidance and Close are visible and unclipped.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/recovered": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--recovered.png",
        "simplicity": "The checked version 2.0.25, channel and manual command replace Retry. Observed stays Unknown.",
        "visual": "The recovery lines are readable and do not overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png",
        "simplicity": "The draft lists omitted settings and offers Cancel. Model choice waits for sign-in.",
        "visual": "The blank picker shows a placeholder. The floating save bar is separate from Cancel.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/saved": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--saved.png",
        "simplicity": "Both profiles persist after reload.",
        "visual": "Rows and actions fit the cards. The unchanged Not installed badge remains as on setup.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/chat": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--chat.png",
        "simplicity": "Reload restores the reply from the migrated model.",
        "visual": "Reply and composer fit without overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/terminal": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--terminal.png",
        "simplicity": "The terminal connected with the chosen model and explicit approval flag, and listed the Kandev MCP tools.",
        "visual": "Terminal output fits the session pane.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/setup": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--setup.png",
        "simplicity": "Recommended and legacy badges mark the migration direction.",
        "visual": "Cards stack without horizontal overflow. The unchanged Not installed badge also shows on every card in this fixture.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--error.png",
        "simplicity": "The drawer offers Retry and manual guidance.",
        "visual": "Targets are touch sized and the drawer is contained.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/recovered": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--recovered.png",
        "simplicity": "The checked version 2.0.25, channel and manual command replace Retry.",
        "visual": "The text wraps inside the drawer without overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png",
        "simplicity": "The draft lists omitted settings and offers Cancel.",
        "visual": "The sticky save bar covers the lower edge of Cancel until the page scrolls. Cancel stayed tappable.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/saved": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--saved.png",
        "simplicity": "Both profiles persist after reload.",
        "visual": "Rows and actions stay inside the cards.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/chat": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--chat.png",
        "simplicity": "Reload restores the Grok reply.",
        "visual": "Reply and composer fit the viewport.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/terminal": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--terminal.png",
        "simplicity": "The terminal connected with the chosen model and explicit approval flag.",
        "visual": "Output wraps and the key bar scrolls inside its row.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "settings-journey",
    "attempt": 5,
    "revision": "92b75e6c71ef",
    "digest": "0006be21f2cadce1908de6db4081cef7f768ed66722dc94e63905ccca7058f99",
    "observed": "Desktop and phone journeys passed on the rebased tree.",
    "verdict": "pass",
    "resolution": "Rechecked after rebasing onto main, which changed backend inputs. Kept the earlier visual review: its captures predate the rebase and no web input changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/desktop.log",
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/mobile.log",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--setup.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--error.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--recovered.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--saved.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--chat.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--terminal.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--setup.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--error.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--recovered.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--saved.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--chat.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--terminal.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/desktop.log": "605f1e836c2ed85412a56463c69508c81b88871d93546cda30f773eb8c386ff1",
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/mobile.log": "ce522135ce23b7a6ae4e15e1c4b7e293c4fcef072ba0222b25571e8c25bb36c3",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--setup.png": "00ea071ad11de200b0f1f63164f147bc4d2fdf14b2cf19970b428b3b218461ab",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--error.png": "194ecf6316e2fc62cb99e0ef7ef258c9f26b7675c713b082237fe467dd3c2fee",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--recovered.png": "c38f4878c124580cffa94b443c45cb979f463b885bf2261e0ff8cbaf7f6c9a31",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png": "2553d4428792beb83d4c426986fd3ab8516b0d533f88ad77b1e93dafb8d537c6",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--saved.png": "d656a5829e8b1b279b83841a1e3c068315a6deb4f82e5fdddc207bcc8db12c98",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--chat.png": "c9ce9e7c3c62d01ecf2ba83b3a60cdd863adaae9c99bf7b5112d161ec6400034",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--terminal.png": "c6f41490076baa81156539616c28c46fbc67933d1b429af3342959a584003e5a",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--setup.png": "884980fe5ba93981342deca42e1a6d12cc1ed322a0c127df3f9babbb6813819f",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--error.png": "943dd184a98130a385c74fa8c986e6a3541a7e8b3cbacc08a31a56a1a23264d2",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--recovered.png": "24e4144432a43dd1507a67be7740c36909706fd115798df0ef86e0068d3eb9b8",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png": "251150d1250c89cd54665f48f49b84bdc21756c9d92e2bda78032adbc4c6d1c1",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--saved.png": "7f1dbe33fe0650e96625fa148482011162cc5162d44530d1d568ff30936d9991",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--chat.png": "99f0f38b933990354813092be5b13c00656e56dc70275a0d0fe83285643d628b",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--terminal.png": "8a3c30c199c49f5a671f03a701508a55409fbeba02938b941a43136e208acab2"
    },
    "review": {
      "desktop/setup": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--setup.png",
        "simplicity": "Recommended and legacy badges mark the migration direction.",
        "visual": "Badges sit beside the agent names. The unchanged Not installed badge also shows on every card in this fixture, although discovery reports Grok and Cursor available.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--error.png",
        "simplicity": "Retry sits beside the unknown status with manual guidance.",
        "visual": "Retry, guidance and Close are visible and unclipped.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/recovered": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--recovered.png",
        "simplicity": "The checked version 2.0.25, channel and manual command replace Retry. Observed stays Unknown.",
        "visual": "The recovery lines are readable and do not overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png",
        "simplicity": "The draft lists omitted settings and offers Cancel. Model choice waits for sign-in.",
        "visual": "The blank picker shows a placeholder. The floating save bar is separate from Cancel.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/saved": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--saved.png",
        "simplicity": "Both profiles persist after reload.",
        "visual": "Rows and actions fit the cards. The unchanged Not installed badge remains as on setup.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/chat": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--chat.png",
        "simplicity": "Reload restores the reply from the migrated model.",
        "visual": "Reply and composer fit without overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/terminal": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--terminal.png",
        "simplicity": "The terminal connected with the chosen model and explicit approval flag, and listed the Kandev MCP tools.",
        "visual": "Terminal output fits the session pane.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/setup": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--setup.png",
        "simplicity": "Recommended and legacy badges mark the migration direction.",
        "visual": "Cards stack without horizontal overflow. The unchanged Not installed badge also shows on every card in this fixture.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--error.png",
        "simplicity": "The drawer offers Retry and manual guidance.",
        "visual": "Targets are touch sized and the drawer is contained.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/recovered": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--recovered.png",
        "simplicity": "The checked version 2.0.25, channel and manual command replace Retry.",
        "visual": "The text wraps inside the drawer without overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png",
        "simplicity": "The draft lists omitted settings and offers Cancel.",
        "visual": "The sticky save bar covers the lower edge of Cancel until the page scrolls. Cancel stayed tappable.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/saved": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--saved.png",
        "simplicity": "Both profiles persist after reload.",
        "visual": "Rows and actions stay inside the cards.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/chat": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--chat.png",
        "simplicity": "Reload restores the Grok reply.",
        "visual": "Reply and composer fit the viewport.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/terminal": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--terminal.png",
        "simplicity": "The terminal connected with the chosen model and explicit approval flag.",
        "visual": "Output wraps and the key bar scrolls inside its row.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  }
]
```
