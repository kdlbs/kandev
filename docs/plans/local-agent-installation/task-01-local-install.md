---
id: "01-local-install"
specification_version: 1
title: "Local agent setup"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-LOCAL-INSTALL-001
  - REQ-AGENTS-LOCAL-INSTALL-002
  - REQ-AGENTS-ANTIGRAVITY-ACP-009
  - REQ-AGENTS-ANTIGRAVITY-ACP-015
system_design:
  - ../../specs/agents/system-design/local-agent-installation.md
  - ../../specs/agents/system-design/antigravity-acp-agent.md
acceptance_criteria:
  - AC-AGENTS-LOCAL-INSTALL-001.1
  - AC-AGENTS-LOCAL-INSTALL-001.2
  - AC-AGENTS-LOCAL-INSTALL-002.1
  - AC-AGENTS-LOCAL-INSTALL-002.2
  - AC-AGENTS-ANTIGRAVITY-ACP-009.1
  - AC-AGENTS-ANTIGRAVITY-ACP-009.2
  - AC-AGENTS-ANTIGRAVITY-ACP-015.4
---

# Task 01 Local agent setup

## Summary

Make the host install action deliver a discoverable CLI. Surface current agents
consistently in Settings and onboarding.

## In scope

- Verify host selection first. Reuse typed jobs, isolate local and remote commands and retain saved runtime resolution.
- Share filtered ordering, update setup links and labels in every locale, and update public agent guidance.

## Out of scope

Remote installer changes, profile migration and usage collection.

## Acceptance

1. Claude installs without global npm and uses the managed bridge.
2. Antigravity installs and qualifies agy. Existing standalone sessions retain their runtime.
3. Both layouts show the curated choices and recover from failed installs.

## ASCII UI preview

### UI-01 Settings > Agents > Browse, before and after

```text
Before (excerpt)
Claude [npm install -g ...]    Cursor [Install]
Antigravity [Install standalone ACP server]

Desktop after (three columns)
Claude             Codex             OpenCode
[Install]          [Install]         [Install]
GitHub Copilot     Antigravity       Grok
[Install]          CLI setup guide   [Install]
                   [Install Antigravity CLI]

Phone after (scrolling)
Claude
[Install             ]
Codex
[Install             ]
...
Antigravity
CLI setup guide
[Install Antigravity CLI]
Grok
[Install             ]
```

### UI-02 Installation states on both layouts

```text
Claude   [Installing...]     -> Download failed [Retry]
Installed agents > Claude    -> [Sign in]
Installed agents > Antigravity CLI  [Sign in]
```

UI-01 covers LOCAL-INSTALL-001 and ANTIGRAVITY-ACP-015.4. Onboarding uses
the same ordering with its existing Browse link. UI-02 covers LOCAL-INSTALL-002
and ANTIGRAVITY-ACP-009. The page scrolls vertically. Preserve order and
accessible actions across widths, wrap errors and use 44px phone targets.
Example shows one eligible Codex variant. Column count and wording are illustrative.

See the [combined preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6319.json",
    "apps/backend/internal/agent/agents/claude_acp.go",
    "apps/backend/internal/agent/agents/claude_acp_test.go",
    "apps/backend/internal/agent/agents/antigravity_acp.go",
    "apps/backend/internal/agent/agents/antigravity_acp_test.go",
    "apps/backend/internal/agent/agents/grok_install.go",
    "apps/backend/internal/agent/agents/local_cli_install.go",
    "apps/backend/internal/agent/agents/local_cli_install_test.go",
    "apps/backend/internal/agent/antigravityruntime/local.go",
    "apps/backend/internal/agent/antigravityruntime/local_test.go",
    "apps/backend/internal/agent/settings/controller/agent_install.go",
    "apps/backend/internal/agent/settings/controller/agent_install_test.go",
    "apps/backend/internal/agent/settings/controller/agent_discovery.go",
    "apps/backend/internal/agent/settings/controller/install_job.go",
    "apps/web/components/onboarding/step-agents.tsx",
    "apps/web/components/settings/agents/agent-install-catalog.tsx",
    "apps/web/components/settings/agents/agent-install-catalog.test.ts",
    "apps/web/components/settings/install-agent-card.tsx",
    "apps/web/components/settings/installed-agent-card.tsx",
    "apps/web/components/settings/profile-status-panels.tsx",
    "apps/web/components/settings/antigravity-runtime-setup.test.tsx",
    "apps/web/hooks/domains/settings/use-agent-page-state.ts",
    "apps/web/e2e/tests/settings/antigravity-runtime-setup-helpers.ts",
    "apps/web/e2e/tests/settings/antigravity-runtime-setup.spec.ts",
    "apps/web/e2e/tests/settings/mobile-antigravity-runtime-setup.spec.ts",
    "apps/web/src/locales/pt-pt/agents.json",
    "apps/web/src/locales/ja/agents.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/pseudo/agents.json",
    "apps/web/src/locales/ko/agents.json",
    "apps/web/src/locales/zh-cn/agents.json",
    "apps/web/src/locales/fr/agents.json",
    "apps/web/src/locales/zh-tw/agents.json",
    "docs/public/agents-and-profiles.md",
    "README.md",
    "apps/backend/internal/agent/agents/grok_install_test.go",
    "apps/backend/internal/agent/antigravityruntime/artifacts.go",
    "apps/backend/internal/agent/antigravityruntime/install_test.go",
    "apps/backend/internal/agent/settings/handlers/agent_settings_org_scope_test.go",
    "apps/web/components/settings/agents/agent-admin-gating.test.tsx",
    "apps/web/components/onboarding/agent-setup-fields.test.tsx"
  ],
  "scenarios": [
    {
      "id": "host-install",
      "ac": [
        "AC-AGENTS-LOCAL-INSTALL-002.1",
        "AC-AGENTS-LOCAL-INSTALL-002.2",
        "AC-AGENTS-ANTIGRAVITY-ACP-009.1",
        "AC-AGENTS-ANTIGRAVITY-ACP-009.2"
      ],
      "owner": "01-local-install",
      "risk": "high",
      "cadence": "early",
      "setup": "Isolated service account, read-only global npm, user bin absent from PATH, fake vendor downloads, prior standalone session.",
      "action": "Enqueue both installs, force partial download, cancel, retry and restart discovery. Repeat with an older shadowing agy.",
      "expected": "No global write or standalone fetch. Failure and cancellation preserve prior runtime. Only verified CLIs succeed. New work uses agy acp, old session resumes standalone. Claude launches through managed bridge.",
      "check": "Run focused Go command and inspect captured installer calls, job snapshots, resolved argv and reloaded discovery. Include unsupported host and rejected non-admin.",
      "surfaces": []
    },
    {
      "id": "browse",
      "ac": [
        "AC-AGENTS-LOCAL-INSTALL-001.1",
        "AC-AGENTS-LOCAL-INSTALL-001.2",
        "AC-AGENTS-LOCAL-INSTALL-002.1",
        "AC-AGENTS-LOCAL-INSTALL-002.2",
        "AC-AGENTS-ANTIGRAVITY-ACP-009.1",
        "AC-AGENTS-ANTIGRAVITY-ACP-009.2",
        "AC-AGENTS-ANTIGRAVITY-ACP-015.4"
      ],
      "owner": "01-local-install",
      "cadence": "focused",
      "setup": "Seed mixed missing agents in shuffled order and installed legacy profiles in separate runs. Use fixture jobs on desktop and phone.",
      "action": "Open onboarding and Browse, try Gemini and Grok hints, install Claude, reload during failure, retry, then install Antigravity and reopen Settings.",
      "expected": "UI-01 ordered without retired offers, Grok hint promoted once, legacy profiles accessible. UI-02 recovers to installed and CLI login. No standalone action or global npm. No prompt when only retired choices remain.",
      "check": "Run both Playwright commands. Inspect DOM order, job requests, refreshed installed list, keyboard focus, 44px actions and captures for overflow against UI-01 and UI-02. Phone onboarding is hidden by design. Verify its absence and resize to tablet width to check the touch layout.",
      "surfaces": [
        "desktop/browse",
        "phone/browse",
        "desktop/retry",
        "phone/retry",
        "desktop/installed",
        "phone/installed",
        "desktop/onboarding",
        "tablet/onboarding"
      ]
    }
  ],
  "deleted": [
    "apps/backend/internal/agent/antigravityruntime/install.go"
  ]
}
```

## Verification

Run host-install first. Catch false success by returning exit zero with no
executable and with an incompatible executable. Retain sanitized job and argv
evidence. Run browse on stable inputs and retain the listed captures and traces.
Fixtures prove routing and recovery only. Record live vendor availability separately.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/agents ./internal/agent/settings/controller ./internal/agent/antigravityruntime ./internal/agent/settings/handlers -run 'AgentSettingsMutationsRequireOrgConfigManage|EnqueueInstall|InstallAction|GrokLocalInstall|ResolveLocal|ResolveSaved|LocalCLIInstall|LocalInstallRouting|ClaudeACP|Antigravity|InstallScript' -count=1)
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps --filter @kandev/web exec vitest run components/settings/agents/agent-install-catalog.test.ts components/settings/antigravity-runtime-setup.test.tsx components/onboarding/agent-setup-fields.test.tsx components/settings/agents/agent-admin-gating.test.tsx
CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --reuse-build --project chromium tests/settings/antigravity-runtime-setup.spec.ts
CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome tests/settings/mobile-antigravity-runtime-setup.spec.ts
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

See scenario inputs for the full paths. Start with claude_acp.go,
antigravity_acp.go, agent_install.go, agent-install-catalog.tsx and step-agents.tsx.

## Dependencies

None.

## Risks

An old PATH entry can hide the new binary. Empty script fields can hide valid
local actions in onboarding. Verify both before marking the order done.

## Parallelism

sequential

## Inputs

Use the linked designs and the Grok local installer pattern.

## Results

```json
[
  {
    "id": "host-install",
    "attempt": 1,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd + local changes",
    "digest": "a3013c0cfd420bc357a96f907b7eb9061b52f34b71bd73bdd28bfa322aa54a88",
    "observed": "Focused Go checks passed with isolated vendor scripts, including rejected partial and empty installs, CLI verification, PATH shadowing, cancellation, managed Claude launch, saved standalone selection, job failure and authorization.",
    "evidence": [
      "~/.cache/kdev-control/runs/local-agents-1acb323f/host.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/local-agents-1acb323f/host.log": "c95ec22859773748b6ac581a388342a2c7168c962030dde0cdab2e21e9bddf39"
    }
  },
  {
    "id": "browse",
    "attempt": 1,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd + local changes",
    "digest": "a3013c0cfd420bc357a96f907b7eb9061b52f34b71bd73bdd28bfa322aa54a88",
    "observed": "23 Vitest checks and five Playwright cases passed. Reload retained the failed job. Both successful jobs removed their cards. The separate installed fixture showed sign-in. Phone onboarding stayed hidden until tablet width.",
    "evidence": [
      "~/.cache/kdev-control/runs/local-agents-1acb323f/desktop.log",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/phone.log",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/web.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/browse": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-desktop-browse.png",
        "simplicity_verdict": "pass",
        "simplicity": "The CLI action sits next to its guide. Retired agents are absent.",
        "visual_verdict": "pass",
        "visual": "All labels fit the cards and the install actions are aligned."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores setup on the original card after reload.",
        "visual_verdict": "pass",
        "visual": "The error is readable directly beneath Retry."
      },
      "desktop/installed": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-desktop-installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sign-in is available from the installed agent.",
        "visual_verdict": "pass",
        "visual": "The lock and profile controls fit the row."
      },
      "desktop/onboarding": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-desktop-onboarding.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single install link precedes the ordered choices.",
        "visual_verdict": "pass",
        "visual": "All six rows are legible with room for navigation."
      },
      "phone/browse": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-phone-browse.png",
        "simplicity_verdict": "pass",
        "simplicity": "The CLI action sits next to its guide. Retired agents are absent.",
        "visual_verdict": "pass",
        "visual": "All labels fit the cards and the install actions are aligned."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores setup on the original card after reload.",
        "visual_verdict": "pass",
        "visual": "The error is readable directly beneath Retry."
      },
      "phone/installed": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-phone-installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sign-in is available from the installed agent.",
        "visual_verdict": "pass",
        "visual": "The lock and profile controls fit the row."
      },
      "tablet/onboarding": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-phone-onboarding.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single install link precedes the ordered choices.",
        "visual_verdict": "pass",
        "visual": "All six rows are legible with room for navigation."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/local-agents-1acb323f/desktop.log": "95d795b3f1c1b750616539ffdf37d03ad7b480ae87f94937b6d9242ab48c08c7",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/phone.log": "9f8ad3d35455d190cf841d7ec414e37f25f5e87b9c17f2208b91ecf20d9afa80",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/web.log": "80720c2c813b24492c2ef80440ac61936bd11273f0fe75bffcc9fdea2cbd12dc",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-desktop-browse.png": "14c67ced986bd3fcabf67dd5a17bcfb5ea8952eba2f73af44ccc5ffb0f59434d",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-desktop-retry.png": "ecef6e5932f806fdbb2716fe87c20864e2e6a78ee7382ed8defc2ccf0292882b",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-desktop-installed.png": "e792ee99de21a812a453679168aedd816ca0f194c8c87147662470a55bbab4f7",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-desktop-onboarding.png": "f31375d7478a227cc9ba753e2847a687323ec2fe3b0c3e9652e1ee6b007979dd",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-phone-browse.png": "3aba93f8b9b39ff9a0bbe7a7b8f5205b56f5e97d08a1a01205051e6ddf19dd32",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-phone-retry.png": "4bf24ee92d7afe528b77e4a4fff139447f25020fbc5a3c2eea540241bfd26070",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-phone-installed.png": "411f1604a1e65c10e1bcd66f67fab3039c77cf34acd0eecf2938e6b54098c4c8",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/catalog-phone-onboarding.png": "8f0638351d6a229bf1384988e1e88a9408a2e883263d4c02f708b91b69052205"
    }
  },
  {
    "id": "host-install",
    "attempt": 2,
    "revision": "035693961a813b24f083bb3c0ae1586033b32d0c + work order update",
    "digest": "8549e706b8c95a76300ce9649d4a9d246ebceb2e868fb582212dda1b682d3351",
    "observed": "Focused Go checks passed with isolated vendor scripts, including rejected partial and empty installs, CLI verification, PATH shadowing, cancellation, managed Claude launch, saved standalone selection, job failure and authorization.",
    "evidence": [
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/host.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/host.log": "9efb44db1393ce24be354f93cf4c100eb01908a03fea416f49a6d49fc15253a4"
    },
    "resolution": "Repeated the focused checks after adding the PR release highlight to the package."
  },
  {
    "id": "browse",
    "attempt": 2,
    "revision": "035693961a813b24f083bb3c0ae1586033b32d0c + work order update",
    "digest": "8549e706b8c95a76300ce9649d4a9d246ebceb2e868fb582212dda1b682d3351",
    "observed": "23 Vitest checks and five Playwright cases passed. Reload retained the failed job. Both successful jobs removed their cards. The separate installed fixture showed sign-in. Phone onboarding stayed hidden until tablet width.",
    "evidence": [
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/desktop.log",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/phone.log",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/web.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/browse": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-desktop-browse.png",
        "simplicity_verdict": "pass",
        "simplicity": "The CLI action sits next to its guide. Retired agents are absent.",
        "visual_verdict": "pass",
        "visual": "All labels fit the cards and the install actions are aligned."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores setup on the original card after reload.",
        "visual_verdict": "pass",
        "visual": "The error is readable directly beneath Retry."
      },
      "desktop/installed": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-desktop-installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sign-in is available from the installed agent.",
        "visual_verdict": "pass",
        "visual": "The lock and profile controls fit the row."
      },
      "desktop/onboarding": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-desktop-onboarding.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single install link precedes the ordered choices.",
        "visual_verdict": "pass",
        "visual": "All six rows are legible with room for navigation."
      },
      "phone/browse": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-phone-browse.png",
        "simplicity_verdict": "pass",
        "simplicity": "The CLI action sits next to its guide. Retired agents are absent.",
        "visual_verdict": "pass",
        "visual": "All labels fit the cards and the install actions are aligned."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores setup on the original card after reload.",
        "visual_verdict": "pass",
        "visual": "The error is readable directly beneath Retry."
      },
      "phone/installed": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-phone-installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sign-in is available from the installed agent.",
        "visual_verdict": "pass",
        "visual": "The lock and profile controls fit the row."
      },
      "tablet/onboarding": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-phone-onboarding.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single install link precedes the ordered choices.",
        "visual_verdict": "pass",
        "visual": "All six rows are legible with room for navigation."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/desktop.log": "fb1ef8cba3e76a4ddea9bc7fbbf0dfeeefd9a494ba7f80b09cc076ae5e3588bd",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/phone.log": "ecdd0b0a988e1366d754d396cff6ed0707dbc24f38c6027ae1967c363cc304a0",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/web.log": "116abb88e2027ce536e8c6cbc15a2c3aa4d613656fb127ddd6f4aa82c1f1a3fb",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-desktop-browse.png": "14c67ced986bd3fcabf67dd5a17bcfb5ea8952eba2f73af44ccc5ffb0f59434d",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-desktop-retry.png": "8c7629fb7bbcc60f1fa0d59c5557973aeb7fce5ef352bba8b971579d922160c1",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-desktop-installed.png": "e792ee99de21a812a453679168aedd816ca0f194c8c87147662470a55bbab4f7",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-desktop-onboarding.png": "f31375d7478a227cc9ba753e2847a687323ec2fe3b0c3e9652e1ee6b007979dd",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-phone-browse.png": "3aba93f8b9b39ff9a0bbe7a7b8f5205b56f5e97d08a1a01205051e6ddf19dd32",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-phone-retry.png": "4bf24ee92d7afe528b77e4a4fff139447f25020fbc5a3c2eea540241bfd26070",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-phone-installed.png": "411f1604a1e65c10e1bcd66f67fab3039c77cf34acd0eecf2938e6b54098c4c8",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/release/catalog-phone-onboarding.png": "8f0638351d6a229bf1384988e1e88a9408a2e883263d4c02f708b91b69052205"
    },
    "resolution": "Repeated the focused checks after adding the PR release highlight to the package."
  },
  {
    "id": "host-install",
    "attempt": 3,
    "revision": "4e7481fb03fc6303c53a3ee1a53ec33d26ae4595 + review fixes",
    "digest": "a0e283202b54cc414debb8010012f2a4652e09d646255e3a4cbf5e7705aae45b",
    "observed": "Focused Go checks passed with isolated vendor scripts, including rejected partial and empty installs, CLI verification, PATH shadowing, cancellation, managed Claude launch, saved standalone selection, job failure and authorization. The Windows command test verified process-scoped RemoteSigned arguments on Linux.",
    "evidence": [
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/host.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/host.log": "61903e6c12a5b75b7abc5c8fae892e70ba628006b12e7eb60b07b15ff77905b8"
    },
    "resolution": "Repeated the focused checks after fixing the Windows command, onboarding link and browser test synchronization."
  },
  {
    "id": "browse",
    "attempt": 3,
    "revision": "4e7481fb03fc6303c53a3ee1a53ec33d26ae4595 + review fixes",
    "digest": "a0e283202b54cc414debb8010012f2a4652e09d646255e3a4cbf5e7705aae45b",
    "observed": "24 Vitest checks and five Playwright cases passed. Reload retained the failed job. Both successful jobs removed their cards. The separate installed fixture showed sign-in. Phone onboarding stayed hidden until tablet width. With Cursor installed, the administrator opened Browse from onboarding. Install and retry each sent their expected POST.",
    "evidence": [
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/desktop.log",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/phone.log",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/web.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/browse": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-desktop-browse.png",
        "simplicity_verdict": "pass",
        "simplicity": "The CLI action sits next to its guide. Retired agents are absent.",
        "visual_verdict": "pass",
        "visual": "All labels fit the cards and the install actions are aligned."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores setup on the original card after reload.",
        "visual_verdict": "pass",
        "visual": "The error is readable directly beneath Retry."
      },
      "desktop/installed": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-desktop-installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sign-in is available from the installed agent.",
        "visual_verdict": "pass",
        "visual": "The lock and profile controls fit the row."
      },
      "desktop/onboarding": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-desktop-onboarding.png",
        "simplicity_verdict": "pass",
        "simplicity": "Installed Cursor stays visible above the action for adding more agents.",
        "visual_verdict": "pass",
        "visual": "Install agents fits beside the section heading and the control is clickable."
      },
      "phone/browse": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-phone-browse.png",
        "simplicity_verdict": "pass",
        "simplicity": "The CLI action sits next to its guide. Retired agents are absent.",
        "visual_verdict": "pass",
        "visual": "All labels fit the cards and the install actions are aligned."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores setup on the original card after reload.",
        "visual_verdict": "pass",
        "visual": "The error is readable directly beneath Retry."
      },
      "phone/installed": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-phone-installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sign-in is available from the installed agent.",
        "visual_verdict": "pass",
        "visual": "The lock and profile controls fit the row."
      },
      "tablet/onboarding": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-phone-onboarding.png",
        "simplicity_verdict": "pass",
        "simplicity": "Installed Cursor stays visible above the action for adding more agents.",
        "visual_verdict": "pass",
        "visual": "Install agents fits beside the section heading and the control is clickable."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/desktop.log": "05f27286d988a9260545ac124ba80489a17489a5f5aa77729cd446867f42fff8",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/phone.log": "b5b7d4563e127e79505db7938b281ba20d9b46e94f6752f746c4e9606c4e031f",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/web.log": "742ab60dd5707f7e0dcd4433ec22dcb294ef6803de31eb146a28f0b99da3ea58",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-desktop-browse.png": "b30d077ca21eeecf94e6103449ad21f5e3f3b631a7812e28f58a937c34d8ef74",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-desktop-retry.png": "8c7629fb7bbcc60f1fa0d59c5557973aeb7fce5ef352bba8b971579d922160c1",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-desktop-installed.png": "e792ee99de21a812a453679168aedd816ca0f194c8c87147662470a55bbab4f7",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-desktop-onboarding.png": "378223f8499a4d3fc612bbe948d856d2db4dd057936fbfba2fedfc1882a01361",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-phone-browse.png": "3aba93f8b9b39ff9a0bbe7a7b8f5205b56f5e97d08a1a01205051e6ddf19dd32",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-phone-retry.png": "4bf24ee92d7afe528b77e4a4fff139447f25020fbc5a3c2eea540241bfd26070",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-phone-installed.png": "411f1604a1e65c10e1bcd66f67fab3039c77cf34acd0eecf2938e6b54098c4c8",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/fixup/catalog-phone-onboarding.png": "de61cac0605839a8b2f46bbf102cf42a6d5e06fb8e9da0f22d6f43abb7512e80"
    },
    "resolution": "Repeated the focused checks after fixing the Windows command, onboarding link and browser test synchronization."
  },
  {
    "id": "host-install",
    "attempt": 4,
    "revision": "7a2eabb191c971f36e26ea41af9a6162d9da76ef + CI and review fixes",
    "digest": "d0be751b62da53e0fd8438c72d90c06d40cf7e255f0aa7cb3fa21d4429843017",
    "observed": "Focused Go checks passed with isolated vendor scripts, including rejected partial and empty installs, CLI verification, PATH shadowing, cancellation, managed Claude launch, saved standalone selection, job failure and authorization. The Windows command test verified process-scoped RemoteSigned arguments on Linux. A failing Claude shim printing a Node.js version was rejected.",
    "evidence": [
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/host.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/host.log": "021a0d4a29208ad5d7899dae2e454c2c7d94765889aacb0720a7c2e5fc950a65"
    },
    "resolution": "Made temporary directory cleanup explicitly best effort, required a successful Claude version probe and verified the availability refresh after successful installs."
  },
  {
    "id": "browse",
    "attempt": 4,
    "revision": "7a2eabb191c971f36e26ea41af9a6162d9da76ef + CI and review fixes",
    "digest": "d0be751b62da53e0fd8438c72d90c06d40cf7e255f0aa7cb3fa21d4429843017",
    "observed": "24 Vitest checks and five Playwright cases passed. Reload retained the failed job. Both successful jobs removed their cards. The separate installed fixture showed sign-in. Phone onboarding stayed hidden until tablet width. With Cursor installed, the administrator opened Browse from onboarding. Install and retry each sent their expected POST.",
    "evidence": [
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/desktop.log",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/phone.log",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/web.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/browse": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-desktop-browse.png",
        "simplicity_verdict": "pass",
        "simplicity": "The CLI action sits next to its guide. Retired agents are absent.",
        "visual_verdict": "pass",
        "visual": "All labels fit the cards and the install actions are aligned."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores setup on the original card after reload.",
        "visual_verdict": "pass",
        "visual": "The error is readable directly beneath Retry."
      },
      "desktop/installed": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-desktop-installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sign-in is available from the installed agent.",
        "visual_verdict": "pass",
        "visual": "The lock and profile controls fit the row."
      },
      "desktop/onboarding": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-desktop-onboarding.png",
        "simplicity_verdict": "pass",
        "simplicity": "Installed Cursor stays visible above the action for adding more agents.",
        "visual_verdict": "pass",
        "visual": "Install agents fits beside the section heading and the control is clickable."
      },
      "phone/browse": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-phone-browse.png",
        "simplicity_verdict": "pass",
        "simplicity": "The CLI action sits next to its guide. Retired agents are absent.",
        "visual_verdict": "pass",
        "visual": "All labels fit the cards and the install actions are aligned."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores setup on the original card after reload.",
        "visual_verdict": "pass",
        "visual": "The error is readable directly beneath Retry."
      },
      "phone/installed": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-phone-installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sign-in is available from the installed agent.",
        "visual_verdict": "pass",
        "visual": "The lock and profile controls fit the row."
      },
      "tablet/onboarding": {
        "capture": "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-phone-onboarding.png",
        "simplicity_verdict": "pass",
        "simplicity": "Installed Cursor stays visible above the action for adding more agents.",
        "visual_verdict": "pass",
        "visual": "Install agents fits beside the section heading and the control is clickable."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/desktop.log": "dfd42abdf0aec0f67b9d5e53f1a26a891f923130721e5250fdfdf2d4c1f71d79",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/phone.log": "c07830b9d18a08054b5a694738aa5146550c2fc12a47aba792f9ba8d046d493f",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/web.log": "63085a70607655e5e2664c68195b162e9cf8e1cadd570b7df5f6ea5f8234c001",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-desktop-browse.png": "b30d077ca21eeecf94e6103449ad21f5e3f3b631a7812e28f58a937c34d8ef74",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-desktop-retry.png": "8c7629fb7bbcc60f1fa0d59c5557973aeb7fce5ef352bba8b971579d922160c1",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-desktop-installed.png": "e792ee99de21a812a453679168aedd816ca0f194c8c87147662470a55bbab4f7",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-desktop-onboarding.png": "378223f8499a4d3fc612bbe948d856d2db4dd057936fbfba2fedfc1882a01361",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-phone-browse.png": "3aba93f8b9b39ff9a0bbe7a7b8f5205b56f5e97d08a1a01205051e6ddf19dd32",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-phone-retry.png": "4bf24ee92d7afe528b77e4a4fff139447f25020fbc5a3c2eea540241bfd26070",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-phone-installed.png": "411f1604a1e65c10e1bcd66f67fab3039c77cf34acd0eecf2938e6b54098c4c8",
      "~/.cache/kdev-control/runs/local-agents-1acb323f/verified/catalog-phone-onboarding.png": "de61cac0605839a8b2f46bbf102cf42a6d5e06fb8e9da0f22d6f43abb7512e80"
    },
    "resolution": "Made temporary directory cleanup explicitly best effort, required a successful Claude version probe and verified the availability refresh after successful installs."
  }
]
```
