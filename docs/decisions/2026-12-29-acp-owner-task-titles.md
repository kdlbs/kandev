# ADR-2026-12-29-acp-owner-task-titles: Prefer Native Owner Titles for Pending Tasks

**Status:** proposed
**Date:** 2026-12-29
**Area:** backend, protocol

## Context

The [July decision](2026-07-31-agent-generated-task-titles.md) and [August ownership decision](2026-08-02-single-owner-agent-task-titles.md) use a prompt and tool. ACP can supply a title independently. No negotiated capability promises a live title for the first prompt.

## Decision

Qualify eligibility before the existing atomic owner check. Until qualified, Codex, Antigravity and Grok use only the tool for automatic naming. Their ACP titles can describe injected context or copy the raw prompt. Reject system-tag text and prompt-prefix copies regardless of source. Keep paired prompt and tool fallback for unverified agents and passthrough. For qualified routes accept a valid live owner title directly without waiting for a tool. Preserve human edits, provisional labels and the shared branch policy.

## Consequences

Claude Agent ACP from 0.120.1 and OpenCode from 2.6.7 are enabled beside the prompt and tool. Suppression is not enabled for any agent. Before suppressing the tool, test [stable instruction routing](../plans/acp-schema-upgrade/task-16-context-routing.md) with fresh owner sessions, synthetic prompts, inline and append controls, dynamic context, load and resume. Verify instruction adherence and transcript privacy alongside title quality. Suppression requires a separate positive decision for the same version and route. Missing or degraded evidence restores the paired fallback. See the [title design](../specs/tasks/system-design/agent-generated-titles.md) and [audit](../plans/acp-schema-upgrade/audit.md#6-local-evidence-and-limits).
