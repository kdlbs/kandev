# ADR-2026-12-22-claude-monitor-compatibility: Claude Monitor compatibility

**Status:** accepted
**Date:** 2026-12-22
**Area:** backend

## Context

[Runtime updates](https://github.com/kdlbs/kandev/issues/6067) can advance both
the bridge and Claude Code independently of a Kandev release. An
[expiry notification](https://github.com/kdlbs/kandev/issues/6068) identifies
the task but omits both status and launch tool ID.

## Decision

Amend the [native evidence decision](2026-11-20-claude-monitor-completion-evidence.md)
on version qualification and expiry only. Accept stable official bridge
versions from 0.107.0 and stable native records from 2.1.323. Maintain
fixtures for supported record shapes and boundary tests for both floors.
Keep all origin, execution, timestamp, file and session checks.

Only a complete provider expiry notice may resolve the missing launch ID
from a unique active Monitor in that session and generation. Require the
task ID and reject conflicting fields. Report `ended` because expiry gives
no exit result. All status notifications still require both IDs.

## Consequences

Runtime updates retain coverage while the schema holds. Unknown shapes stay
open. A provider change that preserves the shape but changes its semantics
requires revisiting qualification. An unmatched expiry cannot be saved for
a future launch.

## Alternatives Considered

Exact pairs require a Kandev release for each runtime update. Matching arbitrary
events by task ID could retire a live watch on ordinary output.
