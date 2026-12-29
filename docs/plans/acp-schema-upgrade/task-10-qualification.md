---
id: "10-qualification"
specification_version: 1
title: "Guard pins and qualify both versions"
status: in_progress
wave: 14
depends_on: ["15-owner-titles"]
plan: "plan.md"
requirements: ["REQ-COSTS-CONVERSATION-USAGE-008", "REQ-AGENTS-ACP-V2-005", "REQ-AGENTS-ACP-SESSION-EVENTS-010", "REQ-AGENTS-SESSION-AUTHENTICATION-002", "REQ-AGENTS-SESSION-AUTHENTICATION-001"]
acceptance_criteria: ["AC-COSTS-CONVERSATION-USAGE-008.3", "AC-AGENTS-ACP-V2-005.1", "AC-AGENTS-ACP-V2-005.2", "AC-AGENTS-ACP-V2-005.3", "AC-AGENTS-ACP-V2-005.4", "AC-AGENTS-ACP-SESSION-EVENTS-010.1", "AC-AGENTS-ACP-SESSION-EVENTS-010.2", "AC-AGENTS-ACP-SESSION-EVENTS-010.3", "AC-AGENTS-ACP-SESSION-EVENTS-010.4", "AC-AGENTS-SESSION-AUTHENTICATION-002.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.2", "AC-AGENTS-SESSION-AUTHENTICATION-001.5"]
system_design: ["../../specs/costs/system-design/acp-v2-cost.md", "../../specs/agents/system-design/acp-session-events.md", "../../specs/agents/system-design/acp-v2-preview.md", "../../specs/agents/system-design/session-authentication-recovery.md"]
---

# Guard pins and qualify both versions

## Summary

Run the release matrix, compare against pinned metadata and perform authorized live smoke checks.

## In scope

Before either merge, record both green PR heads, qualified SDK tree, baseline comparison and each gate outcome. Run the [downgrade drill](plan.md#rollback) on both database engines. Demonstrate that the previous binary reads and writes the candidate stores and the subsequent upgrade does not duplicate charges. Include restored context metadata and old-reader handling of title fields. Verify 13, 16 and 15 can each be disabled without code changes. A disabled or omitted G feature with passing fallback is a valid outcome.

Compare the merged SDK tree with the tested tree. On any content difference requalify. Otherwise change only the pin and checksums, remove overrides and require full Kandev CI. Keep post-qualification evidence on the PR.

Run the [baseline](compatibility.md) and review every approved difference by fixture. Record the exact SDK SHA and normal backend CI result.

Run the five-version matrix and record actual negotiated versions and routing. Separate accounting defects from unverified titles.

Check pinned artifact hashes, regenerated output, callable methods and callbacks in CI. Separate network release discovery. Record actual negotiated versions and smoke outcomes in Results.

### Provider evidence inventory

Reconcile this list with apps/backend/internal/agent/registry/registry.go at qualification. Report package version, negotiated protocol, fixture ID, live checks, result and remaining gaps per provider. The current 29 named ACP definitions have the following prior evidence. No candidate pin has been verified yet.

- Prior live probes only or with fixtures — claude-acp, codex-acp, grok-acp, antigravity-acp and opencode-acp. Probe coverage is specific to the tested behavior.
- Existing provider fixtures without this live matrix — copilot-acp and cursor-acp. Claude and Codex also have fixtures.
- Unverified by the current recorded fixture or live matrix — amp-acp, auggie, devin-acp, droid-acp, freehand-acp, gemini, goose-acp, hermes-acp, iflow-acp, kilocode-acp, kimi-acp, kiro-acp, maki-acp, minimax-acp, mistral-vibe-acp, muse-acp, omp-acp, pi-acp, qoder-acp, qwen-acp, trae-acp and zcode-acp.

Separately exercise custom ACP and ACP-backed TUI configurations, dynamic resolution and the mock process. A synthetic Auggie or Cursor case verifies that shape only. Never infer live compatibility for a package from a generic fixture. Add any new registry names to Results even if no live environment is available.

### Named release checks

1. **Subagent token_usage** — match direct and late child observations to their original work across parent completion and reconnect. Verify child identity, one set of token counts and no duplicate inclusive parent cost.
2. **Compaction** — compare the observed model calls and token totals around compaction, including replay. Never turn occupancy changes into billable usage. Preserve evidence of uncovered calls.
3. **Instruction adherence through systemPrompt** — run synthetic append and inline controls, require observable tool behavior, verify dynamic second-turn changes, v1 load, resume and fallback. Check transcript stripping and title contamination. Disable unqualified routes.

For each check record pass, failed or unverified against the actual version, with sanitized evidence. Keep unverified live results separate from required deterministic CI. Known regressions block release.

## Out of scope

Draft features other than the scoped v2 token_usage collector.

## Acceptance

- Before SDK merge both candidate heads, old-reader checks, re-upgrade checks, mandatory fixtures and fallback controls pass without unapproved drift.
- Every provider and named release check has an evidence status. Disabled or omitted G results with verified legacy behavior do not block F or H. No known regression remains on an enabled path.
- After SDK merge the final pin resolves to the qualified tree and full Kandev CI passes before Kandev merges. Record this confirmation externally on the PR without another documentation commit.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/go.mod", "apps/backend/go.sum", "apps/backend/cmd/mock-agent/acp_preview.go", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "qualification", "ac": ["AC-AGENTS-ACP-V2-005.1", "AC-AGENTS-ACP-V2-005.2", "AC-AGENTS-ACP-V2-005.3", "AC-AGENTS-ACP-V2-005.4", "AC-AGENTS-ACP-SESSION-EVENTS-010.1", "AC-AGENTS-ACP-SESSION-EVENTS-010.2", "AC-AGENTS-ACP-SESSION-EVENTS-010.3", "AC-AGENTS-ACP-SESSION-EVENTS-010.4", "AC-AGENTS-SESSION-AUTHENTICATION-002.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.2", "AC-AGENTS-SESSION-AUTHENTICATION-001.5"], "owner": "10-qualification", "setup": "Clean module resolution with no local replacement overrides and the manifest peer matrix. Include the version-specific v1 usage fixtures and the controlled context matrix.", "action": "Run the release matrix, compare against pinned metadata and perform authorized live smoke checks.", "expected": "Mandatory checks pass, disabled paths preserve existing behavior and missing live evidence is listed. No unexplained drift or enabled regression.", "check": "(cd ../kdlbs-acp-go-sdk && go test -trimpath ./... && (cd cmd/generate && go test -trimpath ./...) && go build ./example/...)\n(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/acp ./internal/agentctl/server/utility ./internal/agentctl/server/adapter/transport/acp)\n(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2)\n(cd apps/backend && GOWORK=off go test -trimpath ./cmd/mock-agent ./internal/agent/runtime/lifecycle ./internal/orchestrator/watcher ./internal/orchestrator)\n(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run \"ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage\")", "surfaces": []}, {"id": "rollback-readers", "owner": "10-qualification", "ac": ["AC-COSTS-CONVERSATION-USAGE-008.3"], "setup": "Disposable SQLite and PostgreSQL stores seeded by the previous Kandev build.", "action": "Write representative usage with the candidate, reopen and write with the prior build, then re-upgrade.", "expected": "Both readers agree on saved totals. No counter regression, duplicate spend or incompatible metadata.", "check": "Record the old and candidate binaries, engine versions, migration state, reads, writes and before/after rollup comparisons in H.", "surfaces": []}]}
```

## Verification

Capture the qualified SDK tree with `git -C ../kdlbs-acp-go-sdk rev-parse HEAD^{tree}`. Compare against the merged main revision using `git -C ../kdlbs-acp-go-sdk diff --exit-code "$QUALIFIED_SHA" "$MERGED_SHA" --`. Inspect `(cd apps/backend && GOWORK=off go list -m -json github.com/coder/acp-go-sdk)` on the final pin.

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd ../kdlbs-acp-go-sdk && go test -trimpath ./... && (cd cmd/generate && go test -trimpath ./...) && go build ./example/...)
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/acp ./internal/agentctl/server/utility ./internal/agentctl/server/adapter/transport/acp)
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2)
(cd apps/backend && GOWORK=off go test -trimpath ./cmd/mock-agent ./internal/agent/runtime/lifecycle ./internal/orchestrator/watcher ./internal/orchestrator)
(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run "ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage")
```

## Files likely touched

- `apps/backend/go.mod`
- `apps/backend/go.sum`
- `apps/backend/cmd/mock-agent/acp_preview.go`
- `../kdlbs-acp-go-sdk/FORK.md`
- `../kdlbs-acp-go-sdk/experimental/v2/wire_test.go`

## Dependencies

Kandev PR, group H. Requires 15-owner-titles. Accept verified fallback evidence for G. Finish candidate qualification before the SDK merge. Run full Kandev CI again after the final pin.

## Risks

A tag check alone misses handwritten omissions.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

Done:

- Compatibility replay on the original and candidate pins, with a deliberate mismatch that failed as expected.
- Rollback on SQLite and PostgreSQL 17. The candidate wrote reported, suppressed and unknown-context records. The pre-PR build read them, replayed them and added its own. The candidate then reopened the store. Spend was 100, 250 and 300 subcents at the three steps, with no duplicate row.
- One direct run each of Claude Agent ACP 0.120.1 and Codex ACP 2.18.0, without Kandev.

Open:

- Push the SDK branch. The pinned revision does not resolve from a clean module cache until then, so CI cannot build this branch.
- Run Claude, Codex, OpenCode, Grok and Antigravity through Kandev itself, on desktop and phone.
- Repin to the merged SDK revision and rerun full CI.
