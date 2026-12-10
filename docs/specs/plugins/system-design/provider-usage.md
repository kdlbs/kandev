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

Add optional provider_usage.providers to the manifest. Register ReportProviderUsage as a unary Host write. Resolve the installed plugin instance from authenticated Host RPC context and use its manifest as the provider allowlist. Bind the RPC to the existing plugin capability interceptor and resolve report ownership exclusively from host-supplied identity.

Represent each provider observation with provider_id, opaque account_key, fetched_at, expires_at, availability_state, and windows. The window has window_id, finite utilization in [0, 1], resets_at, optional used and limit, and optional model scope. Preserve presence for optional values, including zero. Use typed timestamps on the wire and the official plugin's get_provider_usage schema as the normalization source. A malformed observation rejects the full replacement. An empty valid report removes that plugin's snapshot.

Store reports per active plugin instance in memory. Apply replacement and plugin lifecycle invalidation under the same synchronization boundary so a delayed call from a disabled instance cannot republish. Use fetched_at to choose the newest unexpired observation for a provider/account, with a stable tie-break. The Host and managed plugin run on the same machine, so a collection timestamp later than receipt makes the report invalid. Evaluate expiration against an injected Host clock. [#5638 §3](https://github.com/kdlbs/kandev/issues/5638#issuecomment-7347739245) requires a Host expiry cap. Cap expiry at 15 minutes from collection and receipt. This covers three refreshes at the official plugin's five-minute default. Verify expiry and reset independently. Restart begins with an empty store.

Use features.providerUsageLimits through the typed runtime flag registry. Start with the flag off in all shipped profiles. An old host can return the standard unimplemented integration response and a disabled host reports that the capability is unavailable. Keep SDK Host-interface compatibility for existing plugin callers and test doubles. Prefer the SDK extension pattern if a new required interface method would break these consumers. Validate manifest parsing on the previous supported host. If the declaration requires a minimum host version, use the existing min_kandev_version policy and retain the previous compatible plugin release. The runtime client can continue serving usage output where reporting is unavailable.

## Circuit integration

Use the current dynamic runtime circuit and its existing admission result, error code, fallback behavior, and circuit readback. Derive plugin suspensions from current observations at admission. Existing circuits can persist across restarts and have their own backoff and failure counts. Keep plugin-supplied quota observations ephemeral and evaluate them as a separate input within circuit resolution, so a plugin refresh, disable, or expiry cannot clear a provider-refusal incident or leave an orphaned suspension.

The dynamic admission side passes a resolved candidate and credential provenance. The existing runtime lifecycle auth-file seeding path owns whether default Host credentials are available for an executor. Reuse the actual credential selection and file-copy predicates, including credential precedence, for Phase 1 eligibility. The routing key's local executor namespace describes routing scope. Credential provenance establishes account eligibility. The plugin uses the reserved account label `default` only for an observation from the standard host login. Separately configured credentials may still supply display telemetry under another label. Where proof of the matching default account is unavailable or more than one account remains plausible, preserve normal dispatch. Model-scoped windows match only their normalized model scope. An exhausted window has utilization equal to one and a future reset; its deadline is min(reset, effective expiry). Refresh, expiration, and plugin lifecycle are observed on subsequent admission, preserving relative candidate ordering.

## Plugin rollout and compatibility

Implement data source adapters in kdlbs/kandev-plugin-provider-usage. The current source (0041e48328e2) exposes ProviderUsage and UtilizationWindow in server/usage.go and serves a shared snapshot via snapshotForRead in server/plugin.go. Report from the successful refresh owner, with snapshotForRead and the existing agent tool consuming the same normalized data. Read provider documentation and existing operating catalog evidence before mapping each window. A provider without a verified allowance may still expose availability or usage in its existing settings surface. Empty or unavailable data clears old quota evidence as required by the full-report contract. Log diagnostic context without account or credential material. Use documented SDK distribution and test one packaged plugin against a disposable host.

## Verification

Cover validate-and-replace, duplicate reports, concurrent removal and refresh, expiry, multi-plugin fallback, and restart. Test enabled and disabled RPC paths and old-host behavior. Exercise dynamic routing with default/copied credentials, explicit credentials, independent login, selection ordering, a model-scoped window, and an existing provider refusal. Validate one observed provider window through the packaged plugin and the existing circuit readback.

## Delivery

Follow the PR split in [#5638 §8](https://github.com/kdlbs/kandev/issues/5638#issuecomment-7347739245) after this contract is agreed: core SDK, manifest, and Host write; core store and routing; web dynamic profile screen; provider usage plugin reporting after each refresh. Each PR links #5638 and updates this pair if the contract changes.
