# ADR-2026-12-19-workflow-user-settings: Restore user choices within each conversation

**Status:** accepted
**Date:** 2026-12-19
**Area:** workflow

## Context

A task can alternate between several conversations. The [previous decision](2026-08-01-workflow-session-original-configuration.md) protected the first conversation but prevented restoration in later ones. Runtime overrides combine workflow writes with deliberate chat changes. Once a step replaces a user choice the combined value cannot explain what to restore.

## Decision

Scope conditional settings to the active ACP conversation. Keep a write-once starting configuration for each session, sparse manual choices and separate effective runtime overrides. Restore original uses only the starting configuration. Restore user settings resolves each field from manual choices first, then starting values. Provider defaults remain comparison-only. Keep routing independent.

## Consequences

Existing restore rules retain their meaning and now apply on reused tabs. Neither restore erases preferences. Existing trustworthy snapshots remain usable. Earlier edits whose origin is lost cannot be reconstructed. Preview and application must use the same resolution. Older backends reject a saved `restore_user_settings` rule as an invalid `configure_session` action, so rolling back requires replacing that rule or restoring the newer backend.

## Alternatives considered

A single task preference would leak values across profiles. Always prioritizing manual choices would disable intentional Set steps. Re-reading a profile would let later edits redefine a running conversation.
