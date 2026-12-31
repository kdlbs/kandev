# ADR-2026-12-30-resource-history-cache: Cache 15 minutes of resource history in backend memory

**Status:** proposed
**Date:** 2026-12-30
**Area:** platform, backend

## Context

Trends lived only in browser memory, so a newly opened or reloaded page showed nothing until enough samples arrived. The database already has write contention and keeps growing.

## Decision

This replaces the viewer-only session sampling of [ADR-2026-12-29-session-resource-interest](2026-12-29-session-resource-interest.md). The backend collects the host and every running session at the configured frequency, and faster only for what a viewer is inspecting. It keeps a bounded 15 minute ring per source in an in-process LRU: the host and 100 other sources. Nothing is written to the database or to disk. Command lines are read only for open details. A per-user setting, on by default, limits that user's sessions to the focused task. The background set is the union over users.

## Consequences

Trends are ready when a view opens and survive reloads, reconnects and new browsers. A backend restart or upgrade empties them. Kandev now does work with nobody watching. On Linux with 350 processes a process table scan measured about 5 ms per pass and each session tree under 1 ms; macOS and Windows are unmeasured. Each remote session adds one request per interval. Sample data stays under 400 KiB. The per-user Off choice hides meters but does not stop collection; the collection setting does, unless another user with access keeps it on. The host is always collected.

## Alternatives Considered

Sampling only viewed sessions is cheaper but leaves gaps in exactly the history a user opens the view to see. Database rows survive restarts but add writes and size to a database that has problems with both. A snapshot file survives clean restarts at the cost of a file format to maintain. Browser storage is per device and empty on a new one.
