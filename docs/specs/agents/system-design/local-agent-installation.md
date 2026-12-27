---
status: current
system: agents
requirements:
  - REQ-AGENTS-LOCAL-INSTALL-001
  - REQ-AGENTS-LOCAL-INSTALL-002
---

# Local agent installation system design

## Purpose and boundaries

Agents owns local discovery and installation. Keep the existing provider registry,
install jobs, authorization and [host CLI separation](../../../decisions/2026-09-25-host-cli-as-model-and-version-source.md).
[Antigravity](antigravity-acp-agent.md#installation) shares the job flow.

## REQ-AGENTS-LOCAL-INSTALL-001: Catalog projection

Use one pure web selector for AgentInstallCatalog and onboarding. Apply
canInstallAgent to missing entries, excluding gemini and cursor-acp by ID.
Use that eligibility for setup links, empty states and hints. Keep installed
rows and the underlying available-agent response intact. Stable-sort a copy
by claude-acp, codex-acp, codex-app-server, opencode-acp, copilot-acp,
antigravity-acp and grok-acp. Preserve both Codex variants when eligible.
Move a matching hint to the front after filtering. Keep companion tools separate.

Render the existing grid in DOM order and stack on phones. Show localized
CLI guidance for typed installers even without a copyable script. Keep the
setup link, keyboard access, 44px phone actions, live status and wrapped
retry errors. Omit misleading global npm commands from local surfaces.

## REQ-AGENTS-LOCAL-INSTALL-002: Local Claude setup

Implement LocalInstallAgent on ClaudeACP using the Grok installer pattern.
Keep InstallScript for remote bootstrap. In agent_install.go and the Settings
projection give the local action precedence and suppress the remote script
even on unsupported hosts. Offer vendor guidance there. Keep existing
operator checks, deduplication, maintenance exclusion and job cancellation.

Use Anthropic's [native installer](https://code.claude.com/docs/en/setup)
as the service user. Download the fixed vendor script into a private temporary
directory with bounded transfer and timeout, require successful download before
execution, and clean up on every exit. Use Bash on Linux/macOS and the documented
PowerShell installer on Windows. Accept only the agent ID from clients.
Report sanitized stage and exit status through existing job events.

Resolve claude on PATH then in the vendor user bin directory, including
the Windows suffix. Use the same path for version verification, discovery,
host CLI metadata and login. Check the effective binary before success,
including when a stale PATH entry shadows the install. Retain the selected
managed npm bridge for ACP. Refresh discovery and capabilities on success.
Keep failed jobs retryable and distinguish CLI presence from credentials.
The CLI persists in the user's home. No database or protocol change.
