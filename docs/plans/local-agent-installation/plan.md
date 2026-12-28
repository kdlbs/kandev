---
created: 2026-12-27
status: implemented
requirements:
  - REQ-AGENTS-LOCAL-INSTALL-001
  - REQ-AGENTS-LOCAL-INSTALL-002
  - REQ-AGENTS-ANTIGRAVITY-ACP-009
  - REQ-AGENTS-ANTIGRAVITY-ACP-015
system_design:
  - ../../specs/agents/system-design/local-agent-installation.md
  - ../../specs/agents/system-design/antigravity-acp-agent.md
legacy_specs: []
---

# Local agent installation

## Overview

Deliver the [catalog and Claude requirements](../../specs/agents/requirements/local-agent-installation.md)
and [Antigravity setup](../../specs/agents/requirements/antigravity-acp-agent.md)
together. Verify the executable selected by the host before connecting the catalog.

## Scope

Include local installation, discovery, retry, ranking, onboarding, translations
and agent setup documentation. Exclude usage telemetry, remote bootstrap
changes, provider removal and session migration.

## Technical approach

Reuse agent_install.go and its authorized EnqueueAction path. Adapt the
grok_install.go pattern for fixed vendor downloads. Keep the existing DTO.
Share eligibility in install-agent-card.tsx and ranking between
AgentInstallCatalog and step-agents.tsx.

| Provider | Local command and identity | Failure and evidence |
| --- | --- | --- |
| Claude | Native claude for discovery, managed ACP bridge for chat | Verify effective version and bridge argv in host-install |
| Antigravity | agy acp with CLI login, saved standalone keeps its own login | Reject incompatible CLI, verify saved binding in host-install |
| Gemini and Cursor | Existing profiles and transports | Hide missing offers in browse |
| Others | Existing scripts or typed actions | Keep platform checks and tool ordering in browse |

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

## Tests

In agents/local_cli_install_test.go add TestLocalCLIInstall for the host-install
scenario. Extend agent_install_test.go with TestLocalInstallRouting for local
versus remote selection. Cover LOCAL-INSTALL-001 in agent-install-catalog.test.ts
with “orders eligible agents and respects hints”. Update the standalone label
case in antigravity-runtime-setup.test.tsx for ANTIGRAVITY-ACP-015.4.

## E2E tests

The browse scenario maps all listed criteria to settings/antigravity-runtime-setup.spec.ts
on chromium and settings/mobile-antigravity-runtime-setup.spec.ts on mobile-chrome.
Keep existing standalone consent coverage.

## Work orders

- [x] [Task 01 Local agent setup](task-01-local-install.md)

## Verification results

The original routing and label checks reproduced global npm and standalone setup.
Focused Go checks passed in four packages after correcting the simulated help
output to include the Flags section. All 23 web unit tests passed. After a
build was invalidated by a concurrent test edit, the stable build passed two
desktop and three mobile Playwright cases. Phone onboarding is hidden by design,
so the touch onboarding capture uses tablet width. Type, changed-file lint,
locale, public docs and whitespace checks passed. Vendor downloads and login
were simulated. Windows and macOS were not exercised on a live host.

Review fixes passed the four focused Go packages, 24 web tests and five
browser cases. With Cursor installed, administrators could open Browse from
onboarding. Each install and retry awaited its own POST. The Windows test
checked the PowerShell arguments on Linux.

The final regression reproduced a failing Claude command that printed a
Node.js version. Requiring a successful exit fixed the false positive. Both
browser projects also waited for the catalog refresh after successful installs.

## Risks

A successful vendor script can leave an older executable first on PATH.
A curated order approximates popularity and requires manual adjustment.
