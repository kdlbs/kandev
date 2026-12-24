---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-PROVIDER-USAGE-001
  - REQ-PLUGINS-PROVIDER-USAGE-002
  - REQ-PLUGINS-PROVIDER-USAGE-003
created: 2026-12-03
owners:
  - kandev
---

# Provider Usage Reporting and Admission System Design

## Scope

Use the existing plugin-to-Host gRPC channel documented in [Plugin API](../../../plans/plugins/PLUGIN-API.md). The SDK proto and Go client now live under pluginsdk/. Host RPC composition and runtime lifecycle live in apps/backend/internal/plugins. The daemon neither polls providers nor receives provider tokens through this RPC. The provider plugin keeps its existing refresh ownership.

## Contract and lifecycle

Add optional `provider_usage.providers` to the manifest. It is the provider-specific write grant for `ReportProviderUsage`. No separate `capabilities.api_write` entry is required. Scheduled refresh uses the existing `hostCallCallerExempt` path for calls without foreground context. The per-process Host still authenticates the caller, enforces the manifest grant and rejects every undeclared provider ID. The exemption only removes the foreground caller requirement.

Resolve report ownership from the Host-assigned installation identity and process token captured when the per-process Host is constructed. Under the same synchronization boundary as replacement, check that this token still belongs to the active process. Invalidate the token and remove its snapshot on disable, uninstall, or process replacement. A delayed write from a retired process must fail even if the same installation is enabled again. Neither the installation identity nor the token comes from the report.

| Requirement | Design |
| --- | --- |
| `REQ-PLUGINS-PROVIDER-USAGE-001` | Host authorization, validation, replacement, and lifecycle |
| `REQ-PLUGINS-PROVIDER-USAGE-002` | Candidate matching, admission, and readback |
| `REQ-PLUGINS-PROVIDER-USAGE-003` | Plugin rollout and compatibility |

Represent each observation with `provider_id`, opaque `account_key`, `fetched_at`, `expires_at`, `availability_state`, and `windows`. Each window carries `window_id` and finite utilization in [0, 1]. `resets_at`, used, limit, and model scope are optional. Preserve presence, including zero. Use typed protobuf timestamps with their full precision on the wire. The plugin normalizes source values before reporting.

Accepted states are `available`, `quota_exhausted`, `unavailable`, `unknown`, and `telemetry_stale`. Only the first two may contribute a blocking window, and both still require a fresh, scoped, fully consumed window with a known future reset. The other states replace preceding observations and their windows are ignored for admission. An unrecognized state or malformed observation rejects the full replacement. An empty valid report removes that plugin's snapshot.

Store reports per active plugin instance in memory. Apply replacement and plugin lifecycle invalidation under the same synchronization boundary so a delayed call from a disabled instance cannot republish. Use `fetched_at` at full wire precision to choose the newest unexpired observation for a provider/account. For equal times use ascending stable plugin ID as the tie-break. The Host and managed plugin run on the same machine, so a collection timestamp later than receipt makes the report invalid. Evaluate expiration against an injected Host clock. [#5638 §3](https://github.com/kdlbs/kandev/issues/5638#issuecomment-7347739245) requires a Host expiry cap. Cap expiry at 15 minutes from collection and receipt. This covers three refreshes at the official plugin's five-minute default. Verify expiry and reset independently. Restart begins with an empty store.

Use features.providerUsageLimits through the typed runtime flag registry. Start with the flag off in all shipped profiles. An old host can return the standard unimplemented integration response and a disabled host reports that the capability is unavailable. Keep SDK Host-interface compatibility for existing plugin callers and test doubles. Prefer the SDK extension pattern if a new required interface method would break these consumers. Validate manifest parsing on the previous supported host. If the declaration requires a minimum host version, use the existing min_kandev_version policy and retain the previous compatible plugin release. The runtime client can continue serving usage output where reporting is unavailable.

## Circuit integration

Use the current dynamic runtime circuit and its existing admission result, error code, fallback behavior, and circuit readback. Derive plugin suspensions from current observations at admission. Existing circuits can persist across restarts and have their own backoff and failure counts. Keep plugin-supplied quota observations ephemeral and evaluate them as a separate input within circuit resolution, so a plugin refresh, disable, or expiry cannot clear a provider-refusal incident or leave an orphaned suspension.

### Candidate and credential matching

Provider IDs live in the manifest's provider namespace. Match the exact canonical ID and use the same spelling in reports. Resolve the pair from the candidate's registered agent family and selected model. The adapter or resolver owns aliases between agent-family variants and stable provider IDs. For families where the model is qualified as `provider/model`, resolve the provider segment and compare scope against the remaining model ID. Preserve case and the rest of the model ID, including embedded slashes. An empty model scope covers the matched provider only. Skip the usage check when the mapping is unknown or ambiguous. Do not infer a provider from `ProviderKind` or from telemetry labels.

The orchestrator passes the target session and resolved execution into the admission path. Resolve eligibility from the actual runtime credential selection and auth-seeding predicates for that executor, including credential precedence. Pass the resulting provenance to the resolved candidate used by the circuit. Only established local default Host credentials or the same default login supplied by the existing auth-file copy path qualify. Explicit overrides, independent remote logins, and `openai_compatible` profiles using bearer-key secrets follow normal admission. The reserved observation account key `default` refers to the standard Host login. Missing or ambiguous account evidence leaves admission to existing routing.

An exhausted window has utilization equal to one and a known future reset. Its deadline is the earlier of reset and effective expiry. Refresh, expiration, and plugin lifecycle are observed on subsequent admission without changing candidate ordering. `features.providerUsageLimits` only contributes an admission suspension in Phase 1. The existing `tierUsageSnapshot` source continues feeding `dynamic.Candidate.Usage` for pace-ranked tiers.

### Circuit readback

Record a proven plugin suspension in memory under the concrete profile when admission encounters it. `CircuitSnapshots()` combines existing circuit snapshots with still-valid observations from that readback record. Recheck freshness, current plugin contribution, and the established account and model scope. When the snapshot reader has no active dispatch or executor context, it may show a previously proven suspension while its evidence is still valid. A profile with no proven match yields no plugin suspension. Keep provider-refusal state and counters separate. Readback has no effect on routing, probe leases, or persistence.

## Plugin rollout and compatibility

Implement data source adapters in kdlbs/kandev-plugin-provider-usage. The current source (0041e48328e2) exposes ProviderUsage and UtilizationWindow in server/usage.go and serves a shared snapshot via snapshotForRead in server/plugin.go. Report from the successful refresh owner, with snapshotForRead and the existing agent tool consuming the same normalized data. Read provider documentation and existing operating catalog evidence before mapping each window. A provider without a verified allowance may still expose availability or usage in its existing settings surface. Empty or unavailable data clears old quota evidence as required by the full-report contract. Log diagnostic context without account or credential material. Use documented SDK distribution and test one packaged plugin against a disposable host.

## Verification

Cover validate-and-replace, duplicate reports, availability changes, concurrent removal and refresh, stale-process writes after re-enable, expiry, multi-plugin fallback, and restart. Test enabled and disabled RPC paths and old-host behavior. Exercise dynamic routing with default/copied credentials, explicit credentials, independent login, selection ordering, a model-scoped window, and an existing provider refusal. Validate one observed provider window through the packaged plugin and the existing circuit readback.

## Delivery

Follow the PR split in [#5638 §8](https://github.com/kdlbs/kandev/issues/5638#issuecomment-7347739245) after this contract is agreed: core SDK, manifest, and Host write; core store and routing; web dynamic profile screen; provider usage plugin reporting after each refresh. Each PR links #5638 and updates this pair if the contract changes.
