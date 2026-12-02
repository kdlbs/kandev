---
status: draft
system: costs
requirements:
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-001
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-002
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-003
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-004
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-005
---

# Provider usage limits design

## Requirement mapping

| Requirement                          | Design                         |
| ------------------------------------ | ------------------------------ |
| REQ-COSTS-PROVIDER-USAGE-LIMITS-001  | Execution usage observation    |
| REQ-COSTS-PROVIDER-USAGE-LIMITS-002  | Limit computation              |
| REQ-COSTS-PROVIDER-USAGE-LIMITS-003  | Provider limits API            |
| REQ-COSTS-PROVIDER-USAGE-LIMITS-004  | Allowance admission            |
| REQ-COSTS-PROVIDER-USAGE-LIMITS-005  | Settings card                  |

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

## Provider limits API

`wireProviderLimits` runs only while the flag is on. It installs `providerLimitService` on the settings controller and the task repository as the dynamic resolver's `ProviderLimitReader`.

Storage is two task-repository tables. `dynamic_provider_limits` holds a provider's monthly reset occurrence, its time zone and a manual block. `provider_account_limits` holds an account key with separate `config_json` (owner) and `learned_json` columns, so learning can never overwrite an owner edit.

`usageProviderAdapter.bindingFor` maps a concrete profile to its account key: the host Claude or Codex credential file, or, for OpenCode, the model's provider plus the OpenCode credential file (Go and Zen are separate keys). Profiles with a command prefix, gateway, remote executor, relocated home, own key or base URL, or Claude provider selector are not bound. `accountIdentityFor` derives the client-safe account ID. While the flag is on, `usageProviderAdapter.GetUsage` reads only a proved binding, and also reads OpenRouter and OpenCode Go paid-model usage.

`providerTierLimitService.contextFor` resolves a profile's account, tier (owner profile override, model class from the catalog and plan, then agent type) and `MergeTierLimits(MergeTierLimits(defaults, learned), owner)`. Subscription defaults add a 100% budget for each window the provider reports. `ListAccounts` groups bound profiles by account; `UpdateAccount` strips learned markers and provenance, validates, and checks profile tier overrides belong to the account.

`ProfileExecutionResolver.applyResourceLimits` sets `Candidate.SuspendedUntil` from a future manual block of the candidate's provider, and `Engine.candidateSelectable` skips it. A settings read failure returns no limits, so it never makes a candidate unselectable.

## Allowance admission

`wireProviderLimits` also installs `tierLimitAdapter` on the dynamic resolver and subscribes `providerTierLimitService` to the agent stream.

Admission runs while the dynamic profile loads, before the engine takes its selection lock. `ProfileExecutionResolver.applyResourceLimits` calls `LimitChecker.CheckLimit` for each enabled candidate and moves `Candidate.SuspendedUntil` to the retry time of an exhausted limit; the engine already skips a suspended candidate. A check error admits.

`providerTierLimitService.Check` resolves the account context (including `ids`, the profiles of the same account and tier) and `readUsage`: active turns from `task_sessions` and starting dynamic routes (`CountLimitActiveTurns`, excluding the session), request counts as the larger of the usage ledger (`GetManualWindowUsageForProfiles`, attributed through `task_session_turns.execution_profile_id`) and response boundaries recorded from the agent stream, per-model counts from `GetManualModelWindowUsageForProfiles`, budget amounts by unit, and percent budgets from the provider windows that apply to the model. A model attribution failure is returned after account-wide usage is read; `provenAccountLimit` then applies only account-wide evidence.

Failures reach the engine as before. `Engine.ApplyFailureContext` and `RecordFailureCircuit` ask `LimitFailureResolver` for a refined failure and its `LimitSuspension` scope, open a provider- or model-scoped circuit key for a scoped reset (probed together with the binding key), otherwise the existing binding circuit, and notify `LimitObserver`. The adapter's observer records a `usage_limit_observations` row and learns off the routing path with its own timeout; learning runs under one lock per service so same-minute model refusals see each other.

## Settings card

`ProviderLimitsCard` (`apps/web/components/settings/provider-limits-card.tsx`) renders only when `useFeature("providerUsageLimits")` is true. `useProviderLimits` loads `GET /api/v1/provider-limits` and saves one provider through `updateProviderLimit`. Each provider row registers a contributor with the page's `SettingsSaveProvider`, so the shared Save, Reset and navigation warning own its monthly reset and block drafts; `datetime-local` values convert to UTC instants with the browser's IANA zone. `ProviderAccountSummary` shows each account's tiers, effective limits, scopes and counted usage without edit controls. The agents page shows every provider; the profile page passes the provider of the profile's model.
