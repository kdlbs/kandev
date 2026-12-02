---
status: draft
system: costs
requirements:
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-001
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-002
---

# Provider usage limits design

## Requirement mapping

| Requirement                          | Design                         |
| ------------------------------------ | ------------------------------ |
| REQ-COSTS-PROVIDER-USAGE-LIMITS-001  | Execution usage observation    |
| REQ-COSTS-PROVIDER-USAGE-LIMITS-002  | Limit computation              |

## Execution usage observation

The backend owns the switch. `lifecycle.Manager` attaches a `usage.ExecutionUsagePolicy` (profile, agent, executor type) to the context of the configure request only while `features.providerUsageLimits` is on; `agentctl.Client.configureAgent` copies it into the `usage_policy` field. Profile utility prompts carry the same policy on `PromptRequest.UsagePolicy`. A nil policy is the legacy payload.

agentctl owns the binding. `process.Manager.bindExecutionUsage` runs after the final child command and environment are composed. `usage.ExecutionInputFromEnvironment` keeps only home, Claude, Anthropic, OpenAI and Codex variables of that environment. `usage.NativeProviderSelectionKnown` rejects wrappers, provider-selecting flags and settings files that could select another provider. `UsageService.BindExecutionUsage` reads the account identity (Codex `account_id`, Claude OAuth profile account and organization) and pins it on the execution.

`GET /api/v1/agent/usage` on the instance router returns a `usage.ExecutionUsageReport`: the current and previous sample of the pinned account, window provenance, and `limited` when an observed window that applies to the current model is at 100%. Samples are cached per provider account; a different account in the credential file reports `binding_changed` and no sample.

`SessionManager.checkExecutionUsage` reads the report before a prompt or steer. `agentctl.ExecutionUsageAdmissionError` maps `limited` to `routingerr.CodeQuotaLimited` so the existing dynamic routing fallback and failure circuit handle it. Every other outcome, including read failures and `binding_changed`, admits the prompt. The utility executor applies the same check to its one-shot child environment.

The settings handler exposes `GET /api/v1/agent-profiles/:id/usage` over `lifecycle.Manager.ReadProfileExecutionUsage`, which lists tracked executions and never starts one. When Office is enabled, its utilization endpoint reads the same execution reports instead of the host default login.

## Limit computation

`agent/usage` holds limits as data and evaluates them with pure functions, so admission, learning and the settings API share one definition.

`AccountTierConfig` stores per-account `free`, `subscription` and `paid` `TierLimits`, an optional subscription plan, purchased-credit flag and per-profile tier override. `TierLimits` has request rates, a daily allowance with a `HH:MM zone` reset, a short request window, `LimitBudget` windows (`5h`, `day`, `week`, `month`; unit `usd`, `tokens`, `percent`, `requests`, `turns`; reset `rolling`, `utc`, `provider`, `anchor`) and `RequestScope`s. Nil inherits and never limits; zero disables.

`MergeTierLimits(MergeTierLimits(defaults, learned), owner)` gives the effective limits; per-field learned markers keep a 5% admission reserve only on learned values. `EvaluateTierLimits` and `EvaluateScopeLimits` return the first exhausted dimension with its retry time. `LearnTierLimits` and `LearnScope` fill only unknown values from naturally observed refusals; `ProvisionalGroupFor` proposes a group when several ungrouped models of one account fail in the same minute.

`limit_catalog.json` is embedded data with provenance labels (`published`, `measured`, `approximate`). It is validated on load and only supplies defaults below learned and owner values.

`OpenCodeGoUsageClient` reads the Go subscription windows and `OpenRouterUsageClient` the key endpoint's free-model daily counter, each from the local credential file, without following redirects and with bounded `UsageReadError` reasons. `UsageService.RefreshUsage` re-reads one registered account after a classified limit.
