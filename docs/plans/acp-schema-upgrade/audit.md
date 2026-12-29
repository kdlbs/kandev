# ACP compatibility audit, 29 December 2026

**Fix v2 usage decoding first.** A conforming agent can send a partial update that never reaches Kandev. The v1 upgrade needs generator work before it can ship. Both clients are missing the same three new requests and one notification.

## Evidence and scope

Kandev `d21a0236f1` pins fork `6e5770a2bfe2` via the replacement in `apps/backend/go.mod`. All six checked-in JSON files matched their respective upstream tags by parsed value. I compared method metadata and schema definitions, inspected generated and handwritten code, and ran local Go probes. No live agent interoperability run was performed.

| Surface | Fork | Latest tag on 22 December | Implementation |
| --- | --- | --- | --- |
| ACP 1 | [1.28.0](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/schema/version) | [1.39.1](https://github.com/agentclientprotocol/agent-client-protocol/blob/5ae7a2a5/schema/v1/CHANGELOG.md) | Generated client and agent, including draft bindings |
| ACP 2 Preview | [2.0.0-beta.1](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/schema/v2/README.md) | [2.0.0-beta.9](https://github.com/agentclientprotocol/agent-client-protocol/blob/5ae7a2a5/schema/v2/CHANGELOG.md) | Handwritten client with callbacks, no agent implementation |

Both target tags resolve to [5ae7a2a5](https://github.com/agentclientprotocol/agent-client-protocol/tree/5ae7a2a5/schema). Wire protocol versions remain 1 and 2. Compare [v1 methods](https://github.com/agentclientprotocol/agent-client-protocol/blob/5ae7a2a5/schema/v1/meta.json) and [v2 methods](https://github.com/agentclientprotocol/agent-client-protocol/blob/5ae7a2a5/schema/v2/meta.json). Neither removed any method from the corresponding pinned non-draft file. The separate [Coder Go SDK](https://github.com/coder/acp-go-sdk/tree/35272678) pins 1.34.1 and lacks this fork's experimental v2 package. Updating from Coder alone leaves both targets outstanding.

### What the target schemas remove

A comparison of methods, definitions, property names, required fields and union tags found the following changes. Required-field comparisons refer to existing shapes. New methods and variants can have their own required fields.

| Surface | Removals and required fields |
| --- | --- |
| v1 stable 1.28.0 → 1.39.1 | No removed methods, definitions, properties or variants. No new required fields on existing shapes. |
| v1 draft 1.28.0 → 1.39.1 | No method removals. PromptResponse.usage, IdleStateUpdate.usage, PlanFile and the file variant of PlanUpdateContent disappear. |
| v2 Preview beta.1 → beta.9 | No removed methods, definitions, properties or variants. No new required fields on existing shapes. Usage counts become optional and nullable. |

This inventory does not establish type or exported Go API compatibility. [Order 03](task-03-v1-generator.md) requires both diffs. The fork combines stable and draft v1 bindings. Antigravity and OpenCode send the legacy prompt usage field today. Without a generated compatibility field JSON decoding could succeed while silently dropping ledger inputs. Preserve both optional usage fields in the generator alongside LegacyModels and assert them in TestGenerator_ForkCompatibility. Replay actual consumer fixtures through the writer in 04.

### Breadth of negotiation

The lifecycle eligibility check in apps/backend/internal/agent/runtime/lifecycle/acp_preview.go is protocol-based. Every eligible structured ACP launch can offer v2. The five live probe targets do not cover the registry. Existing acp/testdata includes Claude, Codex, Copilot and Cursor. Current local logs cover Claude, Codex and OpenCode only. [Order 18](task-18-compatibility.md) establishes the CI baseline. [Order 10](task-10-qualification.md) names unverified providers. Existing TestLegacyRestart and extension notification tests already cover selected behavior. Extend them for typed errors and exact callback contracts rather than assuming no coverage from missing symbol references.

### Delivery boundary

The [two-PR plan](plan.md#delivery-and-rollback) combines the SDK work on one branch and all Kandev documentation, baseline, adoption and behavior changes on another. Freeze A and test B at 6e5770a2bfe2. Compare C against that evidence. Qualify both complete branches before merging the SDK. Then substitute its actual merged main revision, compare trees and rerun full Kandev CI. The protocol artifacts remain independently versioned within one Go dependency.

The old reader already knows the ledger columns and counter format. The [rollback drill](plan.md#rollback) must demonstrate compatibility with candidate writes before merge. Reverting the full Kandev PR restores the old pin without reverting the SDK. Independent operational controls keep the legacy behavior for unqualified draft usage, instruction routing and native title paths. Disabled or omitted title and routing experiments do not postpone reported cost or estimates.

## 1. Fix existing traffic before adding features

### v2 usage patches, beta.6

[Upstream change #3091](https://github.com/agentclientprotocol/agent-client-protocol/pull/3091) makes both counts independently nullable and optional. In a Go probe, decoding each object into `v2.SessionUpdate` produced these results.

| Input | Current result | Required interpretation |
| --- | --- | --- |
| `{"sessionUpdate":"usage_update","used":12,"size":100}` | Accepted | Set both |
| `{"sessionUpdate":"usage_update","used":12}` | missing or null "size" | Keep previous size |
| `{"sessionUpdate":"usage_update","used":null,"size":100}` | missing or null "used" | Clear used, set size |

[updates.go](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/experimental/v2/updates.go#L126) requires both keys. [session_updates.go](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/experimental/v2/session_updates.go#L112) uses plain uint64 values. Removing the check alone conflates zero, omission and null. Use the existing Optional pattern for both counts and omit unset fields on output. Exercise zero, clear, cost-only, metadata-only and full snapshots in both directions.

Kandev paths in this section are relative to `apps/backend/internal/agentctl/server`. The v2 callback decoder rejects these messages before delivery. In `adapter/transport/acpv2/updates.go:595`, projectUsage assumes a full pair. Merge per session before projecting percentages, invalidate stale displays on clear, and isolate replay and child state. Verify the predecoder in `adapter/transport/acpv2/update_order.go` agrees with dispatch. Changing exported field types needs a coordinated consumer upgrade.

The movement of these updates matters as much as decoding. At present stageUpdate passes replay to projectEntity, which lacks a usage branch. projectUsage skips zero capacity and ignores cost even on valid frames. Stage both counts, commit once and then process live patches. Replay 12/100 followed by live used=20 should yield 20/100. Discard failed staging. Malformed optional cost must leave counts usable. Reported cost and Codex estimates now feed the existing conversation display under the [cost work orders](plan.md#work-orders).

The integer fields in streams/agent.go use omitempty, so a clear cannot rely on zero. The orchestrator can infer capacity from the catalog, and the web hook defaults missing use to zero. [Order 02](task-02-context-state.md) carries presence through lifecycle, watcher, storage, broadcast and web. Preserve the existing pending display for known zero or unknown use with capacity. Hide absent capacity.

### v1 silent loss

The fork already exposes system prompts, plan operations and subagent updates via the old draft schema. Their stabilization in 1.30 and 1.34 does not require implementing them from scratch. Two wire differences matter in [the new schema](https://github.com/agentclientprotocol/agent-client-protocol/blob/5ae7a2a5/schema/v1/schema.json).

- A `tool_call` with `content:[{"type":"session","sessionId":"child"}]` decoded without error into acp.SessionUpdate and re-encoded without content. Add SessionReference in [ToolCallContent](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/types_gen.go#L20046). It is display-only, including during replay when the child is unavailable. Never infer control rights from a reference.
- A Markdown plan with planId, content and path lost path on round trip through [PlanUpdateContent](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/types_gen.go#L11693). The new form uses optional path on markdown. The old draft file variant disappeared. Keep a legacy reader if deployed peers still send it. Test plan_update and plan_removed through Kandev's adapter as well as the older plan branch in `adapter/transport/acp/adapter_updates.go:858`.

## 2. Add the common methods on both versions

| First release, v1 / v2 | Missing support | Consumer behavior |
| --- | --- | --- |
| 1.36 / beta.5 | [auth/status and auth/status_update](https://github.com/agentclientprotocol/agent-client-protocol/pull/3071) | Gate on auth.status. Replace the whole connection snapshot, including accounts. Allow repeated snapshots and unknown states. Do not infer login support. |
| 1.37 / beta.6 | [session/set_title](https://github.com/agentclientprotocol/agent-client-protocol/pull/3090) | Gate on sessionCapabilities.title in v1 or session.title in v2. Support inactive sessions. Test unknown session errors and title reconciliation. |
| 1.39 / beta.8 | [session/options and initial configOptions](https://github.com/agentclientprotocol/agent-client-protocol/pull/3133) | Gate on sessionCapabilities.options or session.options. Query by cwd and optional sessionId without starting a session. Treat the eventual setup result as authoritative. |

The fork's v2 [capability structs](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/experimental/v2/types.go#L54) round-tripped `{"auth":{"status":{}},"session":{"options":{},"title":{}}}` as `{"auth":{},"session":{}}`. Update initialize decoding, [client methods](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/experimental/v2/client.go), [callbacks](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/experimental/v2/dispatch.go), and setup requests together. In Kandev, relative to `apps/backend/internal/agentctl/server`, v1 explicitly allowlists the advisory in `acp/connection.go:26`, while v2 consumes it in `adapter/transport/acpv2/update_order.go:217`. The trial generator directly calls a required AuthStatusUpdate handler in client_gen.go. Known methods bypass the allowlist in extensions.go. The current v2 generic notification dispatcher returns method-not-found for a nil handler. For both pins make absent handlers silent on notifications only. Test task sessions and both utility calls in utility/acp_executor.go. Keep the v2 filter until equivalence is proven.

The [existing auth decision](../acp-auth-status-notification/plan.md) stands. Kandev does not consume, log, persist or display accounts. Typed failures drive recovery. SDK subscribers receive whole snapshots with invalid accounts skipped, malformed optional lists defaulted and unfamiliar states mapped to unknown.

Initial values apply to new/load/resume in v1 and new/resume in v2, plus draft fork where supported. Preserve order and reject duplicate config IDs. Omit the field for older peers. The v1 string ID can omit type, while v2 uses explicit id or boolean and allows custom types. Test false, unsupported types and malformed values. The new speed category is advisory. v2 already reads arbitrary category strings. Add the v1 constant and check UI handling.

For Kandev the [discovery boundary](task-07-probe.md) excludes mode/model-dependent probes, legacy setup fields and ZCode checks. Utility discovery stays v1. [Lifecycle](task-08-settings.md) owns explicit settings, checks setup results and suppresses duplicate setters. Test speed in the selector. [Rename](task-09-titles.md) stays local first, including MCP spawn. Remote normalization is metadata only for tab labels. Independently, [order 15](task-15-owner-titles.md) accepts only a qualified, uncontaminated live owner title for pending tasks. No live process means no forwarding. Clearing the label never sends an empty title.

### Existing v2 Preview gaps

Two methods already in [beta.1 metadata](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/schema/v2/meta.json) have no typed client entry point. Add session/delete gated by session.delete and tool_call/cancel gated by the individual tool call's current capabilities.cancel. An accepted cancellation does not prove completion. Keep it separate from terminal/cancel, session/cancel and JSON-RPC request cancellation. Keep both operations SDK-only. Quick Chat file cleanup and terminal stop actions have different semantics. The SDK already models the tool capability in [tools.go](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/experimental/v2/tools.go#L51). Diff content is raw JSON, so method coverage alone would still overstate typed coverage.

## 3. Upgrade v1 without breaking the fork

Baseline `go test -trimpath ./...` passed at the root and separately under cmd/generate. In a temporary git archive I copied all four v1 JSON files from the target tag, changed schema/version, ran the generator, then ran the root tests. Generation completed but compilation failed.

1. [emitUnionVariantValidate](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/cmd/generate/internal/emit/types.go#L668) emits checks on v.Type for InitialSessionConfigOptionValueId, SetSessionConfigOptionValueId and UnstableInitialSessionConfigOptionValueId. Those structs have no Type field. The [1.35 schema](https://github.com/agentclientprotocol/agent-client-protocol/pull/2981) excludes boolean from the string fallback via a JSON Schema negation. Enforce that restriction against the original discriminator during decoding. Test both initial and setter values. The current fork already rejects a string payload tagged boolean in a probe.
2. Temporarily skipping only the three invalid checks exposed compilation failures in SDK tests and examples. Client now requires AuthStatusUpdate, Agent requires AuthStatus and AgentExperimental requires UnstableArchiveSession among other changes. Prefer optional interfaces for capability-gated additions or explicitly version and migrate all implementations. Keep known methods out of vendor fallback.
3. The regenerated PromptResponse loses Usage. Kandev reads resp.Usage at `apps/backend/internal/agentctl/server/adapter/transport/acp/meta_convert.go:230`. Preserve the legacy field or migrate that consumer before bumping the replacement. Test old prompt totals alongside new usage updates without double counting. Keep model shims, vendor dispatch, notification limits and ordering tests.

For future adoption use the documented SDK target in a disposable checkout. The original diagnostic used a temporary archive with JSON copied directly from the tag. The commands below are planned verification.

```bash
make update-schema SCHEMA_VERSION=1.39.1
go test -trimpath ./...
(cd cmd/generate && go test -trimpath ./...)
go build ./example/...
```

## 4. Track drafts separately

The only new draft intake in scope is v2 token_usage. Keep cumulativeUsage and the v1 capability off. The draft [usage rules](https://agentclientprotocol.com/protocol/v2/draft/prompt-lifecycle#token-usage-unstable) permit grouped model calls and idle work. A frame count cannot prove a call count.

[Draft v1](https://github.com/agentclientprotocol/agent-client-protocol/blob/5ae7a2a5/schema/v1/meta.unstable.json) and [draft v2](https://github.com/agentclientprotocol/agent-client-protocol/blob/5ae7a2a5/schema/v2/meta.unstable.json) contain optional work outside the release targets above.

- Both add session/status, archive and unarchive, archived list filtering, quota/status and quota/status_update, proxy/initialize and proxy/successor. Proxy is a separate role. Draft error codes include quota exceeded (-32003) and overloaded (-32004).
- Both include prompt suggestions, cursor updates and cursor-based fork, token_usage and cumulativeUsage. The new v1 draft removes usage from idle state and prompt results. MCP-over-ACP adds session and tool attribution. The fork already has v1 provider, MCP message and fork methods.
- The v2 client also lacks draft provider methods, mcp/message, session/fork, skill references and session/rewind with session_rewound. [Rewind was withdrawn from v1](https://github.com/agentclientprotocol/agent-client-protocol/pull/3138). Keep these opt-in.

## 5. Changes after the tags

[Main through 507bb6e5](https://github.com/agentclientprotocol/agent-client-protocol/compare/5ae7a2a5...507bb6e5) adds no method names. Test these separately from beta.9.

- [Numeric IDs](https://github.com/agentclientprotocol/agent-client-protocol/pull/3192) must be integers within ±9,007,199,254,740,991 or use strings. Cover callback IDs, responses and cancellation without changing v1 semantics.
- [Unknown variants](https://github.com/agentclientprotocol/agent-client-protocol/pull/3184) still require name on MCP servers and currentValue on config options. Preserve raw extensions. Check key presence separately from nullability.
- [Failed resume](https://github.com/agentclientprotocol/agent-client-protocol/pull/3188) preserves prior activation. A completed replay has one replay_complete before the result, even if empty. An unfinished replay has no marker. Test held live updates after failure, in-flight frames and rollback of partial state. [Retry rules](https://github.com/agentclientprotocol/agent-client-protocol/pull/3198) warrant asserting message identity on a repeated prompt key. Kandev already tracks replay markers and sends idempotency keys.

For ongoing coverage, pin both schema pairs independently, compare method metadata to dispatch and callable methods in CI, and replay representative wire fixtures through both the SDK and Kandev. Include a negative fixture for absent capabilities. Updating the root generator alone never refreshes the handwritten Preview client.

## 6. Local evidence and limits

The third review grouped retained files by native session and compared update logs with transcripts. This supersedes the earlier file-level title counts and keyword comparison. The following probe and database observations come from that review. The planning revision checked the code paths below independently without repeating live runs. Individual probes used one or two runs per condition. No private prompts, titles, transcripts or identifiers are reproduced.

### Title quality and instruction routing

Of finished sessions, 15 of 16 Claude sessions and 21 of 22 Codex sessions contained a title. Both missing cases had partial logs. Availability does not establish suitability. The reviewer found generic injected-context labels in 17 of 22 Codex sessions and none of 15 titled Claude sessions.

| Adapter | With injected context in the prompt | Append-mode setup probe |
| --- | --- | --- |
| Claude Agent ACP 0.120.1 | Relevant in 1/1 | Relevant in 1/1 on v2 |
| Codex ACP 2.18.0 | Described system instructions in 2/2 | Relevant in 2/2 on v2 |
| Grok 2.0.25 | Copied a truncated prompt including system markup in 1/1 | Unverified |
| Antigravity 1.6.4 | Described system instructions in 1/1 | Advertised on v1, untested |
| OpenCode 2.6.7 | Relevant in 1/1 | Unverified |

No production systemPrompt assignment was found in internal/agentctl. Both pinned target schemas define append support through the systemPrompt capability. [Order 16](task-16-context-routing.md) tests stable trusted instructions separately from changing turn content, verifies adherence and checks retention, fallback, transcript display and replay. No probe established these lifecycle properties. The [Codex generator](https://github.com/agentclientprotocol/codex-acp/blob/d595b1dac82bdd72432df64db27d70589d60985b/src/TitleGenerator.ts) uses initial prompt text. A different prompt route can change its output.

[Order 15](task-15-owner-titles.md) evaluates Claude and OpenCode first. Keep automatic naming tool-only for Codex, Grok, Antigravity and other unqualified routes. Never let an unsafe native event win a race with the tool. Reject system markup and prompt prefixes before changing ownership. Keep the paired fallback until omission has separate positive evidence.

### Spend and token coverage

Neither v2 completion constructor sets usage and publishPromptUsage skips absent usage. The reviewer found no Claude or Codex ledger rows in the local window beginning December 28 despite 32 Claude and 33 Codex sessions. This confirms a gap in that sample. Other history or plugin paths may still surface independent totals. Prioritize [reported cost](task-11-reported-cost.md) in group D immediately after the combined SDK adoption in group C.

A fresh-process Claude resume had no replay cost. The cumulative amount went from USD 0.093245 to USD 0.098105. Preserve the first live delta of USD 0.004860 before rounding. The existing advanceExistingUsageCounterTx in apps/backend/internal/task/repository/sqlite/usage_events_acceptance.go reads the durable high-water mark, raises the floor for a larger trusted baseline and retains interrupted-turn safeguards. A restored session with no counter row or replay baseline starts with a missing-baseline gap.

Within the logged interval the reviewer matched transcript calls and tokens for all 16 Claude and 22 Codex sessions with token_usage, including sessions with replay. Child sessions and compaction remain unverified. Provider-internal Haiku work can affect Claude cost and cumulativeUsage without a corresponding visible delta. Keep the observed counts and the reported charge. Do not treat this difference alone as an error or add cumulativeUsage.

The [Codex tracker](https://github.com/agentclientprotocol/codex-acp/blob/d595b1dac82bdd72432df64db27d70589d60985b/src/TokenCount.ts) filters unchanged totals and the [replay filter](https://github.com/agentclientprotocol/codex-acp/blob/d595b1dac82bdd72432df64db27d70589d60985b/src/AcpV2Replay.ts) excludes token_usage. The [2.18.0 bridge](https://github.com/agentclientprotocol/codex-acp/blob/d595b1dac82bdd72432df64db27d70589d60985b/src/CodexAcpServer.ts#L6695-L6703) emits one current model in quota metadata. For model-less deltas, match the idle event's _meta.quota.model_usage[].model to the same turn. Do not add its token count. Preserve unpriced counts on missing or conflicting data and known mid-turn switches. Sample agreement does not prove universal exactly-once delivery.

### Legacy dialects

All three additional adapters negotiated v1 after a v2 offer. The ledger sums token columns separately. Grok normalization currently adds reasoning detail without correcting inclusive cache input. Antigravity has existing disjoint fixtures, so do not impose an inclusive shape globally. [Order 17](task-17-v1-accounting.md) requires synthetic end-to-end reproduction first.

- Grok returns usage and model in result _meta. Of 18,814 input, 2,560 are cached. With 56 output expect 18,870 total. No ledger row confirmed the suspected overcount.
- Antigravity includes thought within 59 output. With 11,547 input expect 11,606 total. Output pricing remains unchanged. No provider cost was observed.
- OpenCode supplies disjoint counts and reported USD zero in the sample. Preserve this amount with its source. It does not establish the user's billing arrangement. A second price would risk confusing provider spend with hypothetical list rates.
