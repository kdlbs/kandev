---
status: draft
system: costs
created: 2026-12-02
owners:
  - kandev
---

# Provider usage limits

## Overview

Subscription and free provider accounts (Claude and Codex subscriptions, OpenCode Go, OpenCode Zen free models, OpenRouter free keys) run out of their windows. Today Kandev only reacts after a prompt fails: the dynamic routing failure circuit suspends the candidate that just failed. This feature lets Kandev know an account is exhausted before it sends the prompt. It extends [subscription usage tracking](subscription-usage.md) and is opt-in behind `features.providerUsageLimits`, off by default.

## Requirements

### REQ-COSTS-PROVIDER-USAGE-LIMITS-001: Usage from the running execution

**Intent:** A profile's host default login is not proof of the account a running execution uses. Usage is read from the provider account established by the execution's own environment.

#### Acceptance criteria

- **AC-COSTS-PROVIDER-USAGE-LIMITS-001.1:** With the feature off, configure requests, prompts and utility prompts keep their existing payloads and Kandev reads no credential for this feature.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-001.2:** With the feature on, agentctl binds a local Claude or Codex execution to the provider account named by that execution's final environment (`CLAUDE_CONFIG_DIR` or `CLAUDE_CODE_OAUTH_TOKEN`, `CODEX_HOME`, or the home directory) when it starts. An API key, a custom base URL, a provider gateway, a shell wrapper, a provider-selecting flag or settings file, or a remote executor leaves the source unknown.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-001.3:** A new prompt or profile utility prompt is refused with the routing quota error (`quota_limited`, fallback allowed) only when a provider window of the bound account that applies to the prompt's model reports at least 100% utilization. The error carries the reported reset when it is in the future and is otherwise not auto-retryable.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-001.4:** Unknown usage admits the prompt: an unknown source, a missing credential, a failed read, a helper without the usage endpoint, or a login that changed after the process started.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-001.5:** `GET /api/v1/agent-profiles/:id/usage` returns the reports of that profile's running executions with provider, account reference, plan and per-window utilization and reset provenance. It never starts an execution and never returns a token, credential path or environment value. It returns 404 while the feature is off.

## Exclusions

Configured per-provider limits, learned allowances, candidate admission in dynamic routing and the settings screen are delivered by later requirements in this file.
