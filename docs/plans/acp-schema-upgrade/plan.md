---
created: 2026-12-29
status: in_progress
requirements:
  - REQ-AGENTS-ACP-V2-005
  - REQ-AGENTS-ACP-SESSION-EVENTS-010
  - REQ-AGENTS-SESSION-AUTHENTICATION-002
  - REQ-AGENTS-SESSION-AUTHENTICATION-001
  - REQ-COSTS-CONVERSATION-USAGE-008
  - REQ-COSTS-TOKEN-USAGE-006
  - REQ-TASKS-AGENT-GENERATED-TITLES-002
  - REQ-TASKS-QUICK-CHAT-AGENT-TITLES-001
  - REQ-AGENTS-ACP-SESSION-EVENTS-011
  - REQ-COSTS-TOKEN-USAGE-007
  - REQ-AGENTS-ACP-SESSION-EVENTS-012
system_design:
  - ../../specs/costs/system-design/acp-v2-cost.md
  - ../../specs/costs/system-design/conversation-usage.md
  - ../../specs/costs/system-design/token-usage.md
  - ../../specs/tasks/system-design/agent-generated-titles.md
  - ../../specs/tasks/system-design/quick-chat-agent-titles.md
  - ../../specs/agents/system-design/acp-session-events.md
  - ../../specs/agents/system-design/acp-v2-preview.md
  - ../../specs/agents/system-design/session-authentication-recovery.md
legacy_specs: []
---

# Upgrade ACP v1 and v2 Preview

## Overview

Target v1.39.1 and v2.0.0-beta.9 at upstream 5ae7a2a5. See the [audit](audit.md) for wire failures and the [agents specs](../../specs/agents/README.md) for ownership.

## Scope

The 18 orders cover both schema pins, session operations, ACP v2 spend and pending task titles. [Costs](../../specs/costs/system-design/acp-v2-cost.md) owns monetary coverage. [Tasks](../../specs/tasks/system-design/agent-generated-titles.md) owns naming. Keep account storage, destructive triggers, v2 utility discovery, cumulativeUsage and other new drafts outside this delivery. Leave v1 tokenUsage unadvertised.

## Delivery and rollback

Exactly two PRs cover the entire package. The 18 work orders are review and verification units. Keep each group separately reviewable, building and passing its focused checks. Record the group SHA, dependency revision and results before advancing. Plan and spec files belong in the Kandev PR, including this manifest. No separate documentation, pin, activation or qualification PR.

### SDK PR in kdlbs/acp-go-sdk

Stay on the fork. Each row is one commit group in this PR. Maintain FORK.md with the corresponding changes and run [all eleven guarantees](compatibility.md#fork-checklist) on the final candidate.

| Group | Order | Content |
| --- | --- | --- |
| S1 | 01 | Optional usage patches and wire tests |
| S2 | 03 | v1 generator, legacy fields, schema and Go API diff. Capture Kandev group A before changing the schema. |
| S3 | 05 | beta.9 Preview client, callbacks and strict fallback |
| S4 | 12 | Tolerant draft decoder, disabled consumer by default, final fork checks |

### Kandev PR in kdlbs/kandev

| Group | Orders | Content and exit check |
| --- | --- | --- |
| A | 18 | Include plan and specs. Freeze the corpus and normalized outputs on current pin `6e5770a2bfe2`. No dependency change or local override. |
| B | 17 | Fix verified v1 accounting issues on the same pin. Retain the original expectations and explicitly approve only reproduced corrections. |
| C | 02, 04, 06 | Change go.mod and go.sum once to the complete S4 candidate. Include minimum adoption, Optional counts, replay and clear handling, callback compatibility and fallback checks. Run the baseline and B regressions. Only documented, approved differences may pass. Keep draft intake, native task titles and append routing off. |
| D | 11 | Reported spend and durable resume counters. Verify independently of estimates and titles. |
| E | 07 → 08 → 09 | Eligible probes, settings and explicit tab labels in that order. |
| F | 13 → 14 | Qualified draft intake, Codex estimates and conversation display. No additional SDK change. |
| G | 16 → 15 | Assess append routing first, then native owner titles. Record enabled, disabled or omitted per route. Failed or missing evidence leaves the feature disabled or removes it from this PR. |
| H | 10 | Qualify both complete branches, including rollback, all disabled paths, provider inventory and CI. |

Use the [compatibility contract](compatibility.md) in A, B, C and H. In a combined PR the merge base may lack the corpus. Compare against the immutable group A revision and manifest digest recorded in CI, including review of all exceptions. A and B must resolve the original SDK, independently of any development workspace.

### Merge sequence

1. Develop the Kandev PR against the SDK branch. In C use an immutable revision of S4 resolvable by CI. A temporary local override may help development but cannot substitute for proving the branch dependency in CI. Verify module resolution and record the SDK commit and Git tree.
2. Finish qualification and all review changes on both branches. Both PRs must be green before merging either. Include disabled or omitted G results and the passing fallback checks in H. Address any failure in the enabled paths before proceeding.
3. Merge only the SDK PR first. Compare the actual merged main tree with the qualified tree, including generated artifacts and module files. A squash can change the SHA. If content differs, rerun affected checks and qualify the merged content again before adoption.
4. Only the dependency pin and corresponding checksums may change after qualification. Pin the actual merged main revision, remove local overrides and verify the resolved replacement with `GOWORK=off go list -m -json github.com/coder/acp-go-sdk` in apps/backend. Preserve the fork replacement. Rerun full Kandev CI, including compatibility replay, on the final head. Record CI evidence on the PR. Any other change reopens qualification.
5. Merge Kandev only after that final run passes. Merging the SDK alone leaves existing Kandev installations on their pinned revision.

### Independent runtime controls

Use three independent internal gates for 13, 16 and 15. Key positive qualification by provider, adapter version, negotiated protocol and applicable route. Unknown versions, missing evidence and ambiguous matches retain the old behavior. Provide an operator disable override per feature, globally or for a specific route, without a code revert or user-facing setting. Denial wins over qualification. Read at process launch and document restarting affected agent processes. Never change strategy midway through a turn.

- **13 off** ignores draft deltas and retains reported USD, occupancy and legacy accounting. Never replay skipped tokens.
- **16 off** uses the existing wrapped prompt. Verify restored sessions do not duplicate retained instructions. Use a fresh attachment when necessary.
- **15 off** leaves task naming to the existing prompt and tool when eligible. Keep tab labels independent. If the context route changes, reevaluate title eligibility. Never assume a successful append probe qualifies inline titles.

An unsuccessful G experiment is a valid outcome. Test the disabled path, remove unsafe code if needed and continue H. A regression in the fallback itself must be fixed or removed. Cost delivery does not require either G feature to qualify.

### Rollback

After squash the default rollback is to revert the entire Kandev PR, restoring the old dependency pin and consumer code together. Leave the SDK merge in place. Do not rely on reverting individual order commits. First use the independent controls for isolated 13, 15 or 16 regressions.

**Data contract.** Keep the existing ledger schema, counter identity, monetary units, token columns and supported cost sources. No destructive migration, mandatory new persisted fields, incompatible enum values or rewrites of existing rows. Optional metadata must be safe to ignore. The ACP schema artifacts are SDK build inputs and require no database downgrade. Previously written usage and counters must remain readable after rollback. Older clients may omit new presentation details. A revert does not undo recorded spend, accepted titles, branch names or provider-side actions.

**Required proof before merge.** In H seed disposable SQLite and PostgreSQL stores with the old build, write representative reported, estimated, unpriced, zero and resumed records with the candidate, then reopen with the pre-PR build. Verify reads, rollups, old writes, counter continuity, metadata and reopening with the candidate without duplicate spend. Keep a disposable copy for comparison. Old-reader safety is a design requirement until this test passes. Block incompatible writes or omit their feature before release. Never delete ledger history as a rollback step.

## ASCII UI preview

Existing desktop and phone surfaces retain their layout. The [context work](task-02-context-state.md) preserves the pending display. The [settings work](task-08-settings.md) uses provider labels.

```text
20%    20 of 100 tokens
 —%     — of 100 tokens
Speed  [Standard v]
Usage  [Reported $0.15] [Estimated $0.08] [Unavailable —]
Title  [Provisional label] → [Owner title]
```

## Tests

Each work order names focused commands from the Kandev root with the SDK checkout alongside it. Record sibling revision evidence separately. Run the consumer checks with the candidate and again with the final merged revision. Require matching fixtures for v1.28.0, v1.39.1, beta.1 and beta.9 with capabilities present and absent.

## E2E tests

Use disposable chats with Claude Agent ACP 0.113.0 and Codex ACP 2.8.0 as legacy controls. Exercise reported cost and draft usage with Claude Agent ACP 0.120.1 and Codex ACP 2.18.0. Exercise v1 negotiation and accounting with Grok 2.0.25, Antigravity 1.6.4 and OpenCode 2.6.7. Prioritize Claude and OpenCode title qualification. Keep Codex, Antigravity and Grok on tool-only automatic naming until each route passes. Reject system tags and prompt-prefix copies before accepting generated names. Compare inline, append and no-context controls on both supported protocols. Verify tool adherence, second-turn changes, transcript stripping, v1 load, resume and reattachment. Use the same synthetic requests with and without injected Kandev context, with native-only and fallback-enabled variants. Compare live owner title timing and relevance against tool results for fresh tasks, subtasks and ordinary Quick Chat. Keep resumed and child controls separate. Require no lost eligible titles or injected text and no quality regression before suppressing the instruction and tool for a specific version. Until qualified keep both enabled. Test reported, estimated and unavailable conversation amounts, including reload and source replacement, on desktop and phone. Record actual protocol selection, send one prompt, observe usage, rename, resume and confirm subsequent prompt identity. Check pending and restored usage on desktop and phone with mock peers. Missing live evidence prevents qualifying the affected context or native title route. Keep the existing fallback in those cells. Regressions in enabled behavior and failed mandatory fixtures block adoption. An optional G feature can be left disabled or omitted with its fallback verified.

## Work orders

The two lists show review order within each PR. Start A before S2. C uses the complete S4 branch.

### SDK

- [x] [01 usage wire](task-01-usage-wire.md)
- [ ] [03 v1 generator](task-03-v1-generator.md)
- [ ] [05 preview wire](task-05-preview-wire.md)
- [x] [12 draft wire](task-12-draft-wire.md)

### Kandev

- [x] [18 compatibility baseline](task-18-compatibility.md)
- [x] [17 v1 accounting](task-17-v1-accounting.md)
- [x] [02 context state](task-02-context-state.md)
- [x] [04 v1 adoption](task-04-v1-adoption.md)
- [x] [06 preview adoption](task-06-preview-adoption.md)
- [x] [11 reported cost](task-11-reported-cost.md)
- [x] [07 probe](task-07-probe.md)
- [x] [08 settings](task-08-settings.md)
- [x] [09 titles](task-09-titles.md)
- [x] [13 model usage](task-13-model-usage.md)
- [x] [14 cost display](task-14-cost-display.md)
- [x] [16 context routing](task-16-context-routing.md)
- [x] [15 owner titles](task-15-owner-titles.md)
- [ ] [10 qualification](task-10-qualification.md)

## Verification results

Orders 03 and 05 await review of their source changes and checklist records, and [10 qualification](task-10-qualification.md) is open. The rest are finished. Each order records its own evidence.

| Order | Outcome |
| --- | --- |
| 08 | Initial settings omitted. They would slow launches. |
| 13 | Enabled for qualified Claude and Codex versions. |
| 15 | Enabled for qualified Claude and OpenCode versions. The tool stays for every agent. |
| 16 | Omitted. The wrapped prompt stays on every route. |

The SDK branch must be pushed before CI can resolve the pinned revision.

## Risks

Guard against silent data loss, premature filter removal, duplicate settings and stale title echoes. Keep protocol versions 1 and 2. Only the v2 token_usage path in the [draft inventory](audit.md#4-track-drafts-separately) enters this release.
