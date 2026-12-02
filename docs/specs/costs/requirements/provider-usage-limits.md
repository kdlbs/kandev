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

### REQ-COSTS-PROVIDER-USAGE-LIMITS-002: Limit computation and provider counters

**Intent:** Limits are data evaluated by pure functions, so admission, learning and the settings API share one definition of an exhausted allowance and its reset.

#### Acceptance criteria

- **AC-COSTS-PROVIDER-USAGE-LIMITS-002.1:** A provider account has separate `free`, `subscription` and `paid` tier limits: concurrent turns, requests per minute, requests per day with a daily reset (default `00:00 UTC`), a short request window, and budgets in USD, tokens, percent, requests or turns per five-hour, day, week or month window with a rolling, UTC, provider or anchored reset and an optional time zone. Nil is unknown and never limits; an explicit zero disables that allowance.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-002.2:** Evaluation reports the first exhausted dimension and its retry time: one second for concurrency, one minute for the minute rate, the window length for the short window, the next daily reset for the daily allowance, and the provider or computed window reset for a budget.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-002.3:** A free tier supports model scopes and shared group scopes with their own daily allowance. Every scope that covers a model is checked; a model ID with a provider prefix matches its unprefixed scope entry.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-002.4:** Values merge as owner value, then learned value, then catalog default. A learned allowance is admitted with a 5% reserve. Learning never replaces an owner value, and a provisional group learned from same-minute model failures is marked provisional.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-002.5:** The embedded catalog holds installation defaults with provenance (`published`, `measured`, `approximate`) as data. Invalid catalog or owner values (negative numbers, unknown windows, units or resets, malformed anchors) are rejected.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-002.6:** The OpenRouter client reads the key endpoint's free-model daily request counter for the free-model scope; the OpenCode Go client reads the Go subscription windows. Both read the local credential file, never follow redirects, and report failures as bounded reasons without a provider body or key.

### REQ-COSTS-PROVIDER-USAGE-LIMITS-003: Provider limits API and operator block

**Intent:** Owners see and set each provider account's limits in one place, and can pause a provider by hand until a known reset.

#### Acceptance criteria

- **AC-COSTS-PROVIDER-USAGE-LIMITS-003.1:** With the feature on, `GET /api/v1/provider-limits` lists every provider that enabled profiles launch, that has saved settings, or that has a bound account. Each account shows its profiles with their billing tier and, per tier, the catalog defaults, learned values, owner overrides and effective limits. Accounts are named by a client-safe identity, never a credential path. A provider's profile count is the number of distinct profiles the entry shows, including account profiles whose model has no provider prefix. Profiles without a known provider account are grouped under the `profile` entry.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-003.2:** A profile is bound to a provider account only when it provably uses the host's own credentials (no command prefix, provider gateway, remote executor, relocated credential home, own key or base URL, or Claude provider selector). OpenCode Go and OpenCode Zen are separate accounts even when they share one credential file.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-003.3:** `PUT /api/v1/provider-limits/:provider` with `account_id` and `account_limits` replaces that account's owner overrides after validation; learned markers and provenance in the request are dropped, and a profile tier override must name a profile of that account. Without them it replaces the provider's monthly reset (any one occurrence and a time zone) and manual block. The `profile` entry has no provider reset or block, so such an update is rejected. Invalid values return 400 and store nothing.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-003.4:** The response reports the next monthly reset from the provider's own monthly window when one is reported, otherwise from the owner setting (clamped to the last day of shorter months), and the latest reset of a provider-reported exhausted window.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-003.5:** Dynamic routing does not select a candidate whose provider has a manual block in the future; an expired block has no effect and a failed settings read blocks nothing.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-003.6:** With the feature off, the routes are not wired, routing ignores saved settings and no provider usage is read for limits.

### REQ-COSTS-PROVIDER-USAGE-LIMITS-004: Allowance admission and learning

**Intent:** A candidate whose configured or learned allowance is spent is skipped before its prompt fails, and an allowance a provider never publishes is learned from its own refusals.

#### Acceptance criteria

- **AC-COSTS-PROVIDER-USAGE-LIMITS-004.1:** With the feature on, at a new turn dynamic routing skips a candidate whose account tier has an exhausted effective limit (concurrent turns excluding the session itself, requests per minute, short window, requests per day, a budget window, or a covering model or group scope) until that limit's reset. Candidate order, running turns and model choice are unchanged.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-004.2:** Usage is counted from the task usage ledger attributed to the turn's concrete execution profile, across all profiles of the same account and tier, and from response boundaries seen on the agent stream. Model scopes count each request under its recorded model. Percent budgets use the provider-reported windows that apply to the model.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-004.3:** An unknown limit, an unreadable usage, or a model whose usage cannot be attributed never blocks a candidate; only account-wide evidence that was read can still block.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-004.4:** A classified rate or quota refusal records an observation of the account's usage at that moment. A dimension the provider names (minute, account day, model day) or an exhausted provider window learns only an unknown allowance; owner values and catalog values are never replaced. A model daily refusal learns the covering model or group scope, or a provisional group when ungrouped models of one account are refused within the same minute.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-004.5:** An OpenRouter rate refusal on a free model re-reads the key counter: remaining requests mean a one-minute provider-scoped block (or the reported rate-limit reset), none remaining means a block of that model until 00:00 UTC. A quota refusal on a paid model without a reported reset waits for the provider's monthly window, a configured monthly budget, or the owner's monthly reset, scoped to that provider.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-004.6:** A provider- or model-scoped suspension opens only that provider or model on the credential binding; other providers and models on the binding stay selectable, and every other failure keeps the existing binding-wide circuit.

### REQ-COSTS-PROVIDER-USAGE-LIMITS-005: Provider limits settings card

**Intent:** Owners see each provider's limits and usage and set a monthly reset or manual block without calling the API.

#### Acceptance criteria

- **AC-COSTS-PROVIDER-USAGE-LIMITS-005.1:** With the feature on, **Settings > Agents** shows a provider limits card, and a profile page shows the card for the provider of its model. With the feature off the card is not rendered and no request is made.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-005.2:** Each provider shows its profile count, whether limits apply per model, the next monthly reset and its source (provider usage or this setting), and a provider-reported exhausted window.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-005.3:** Each account shows its profiles with their billing tier and, for each tier in use, the effective concurrent turns, requests per minute and per day, model and group scopes, and the counted usage, read-only. Profiles without a known provider account are shown last as **Other profiles**, without monthly reset or block fields, because those never apply to them.
- **AC-COSTS-PROVIDER-USAGE-LIMITS-005.4:** The monthly reset and block-until fields join the settings page's shared save: editing marks the page dirty, Save sends one `PUT /api/v1/provider-limits/:provider` with the browser time zone, Reset restores the saved values, and a failed save stays dirty.

## Exclusions

Editing per-tier account limits in the web UI is out of scope (use the API). Binding routing usage to the execution account is delivered by a later requirement in this file.
