# ADR-2026-12-31-detected-go-cache-default: Offer Go's own cache when management is turned on

**Status:** accepted
**Date:** 2026-12-31
**Area:** backend, web

## Context

Turning on Go cache management starts an empty Kandev cache. The cache that
fills the disk, normally `~/.cache/go-build`, stays unmanaged until an operator
finds the path, types it under Advanced options and confirms it with `ADOPT`.
The path differs between machines and Go can be configured to use another one.
The [direct deletion decision](2026-10-02-direct-go-cache-reclamation.md) requires
explicit adoption because other programs can use that cache.

## Decision

When management is off and no cache was selected before, turning it on selects
the cache that Go already uses. The page shows the path and what will be deleted
before Save. Saving with that exact path is the explicit adoption. The server
detects the path again and refuses the save if it differs. A separate Kandev
cache is one click away. Every other external path keeps the typed confirmation.

Nothing is selected by viewing, upgrading, presets, schedules or agent tools.
Management stays off by default and existing selections do not change.

## Consequences

- New tasks reuse a warm cache, and cleanup acts on the folder that is large.
- Cleanup can slow or break Go builds outside Kandev that use this cache. The
  page states this before saving.
- Operators who relied on the empty Kandev cache as the default must choose it.
- Cleanup deletes eligible regular files under the detected cache directory.
  It relies on `GOCACHE` naming disposable Go build data; do not point it at a
  directory that also contains source, module or other user data.

## Alternatives considered

- **Only fill in the adoption field:** keeps three steps for the usual case.
- **Require `ADOPT` for the detected path:** typing adds no information when the
  server supplied and verifies the path.
- **Enable or adopt automatically:** deletes shared data without a choice.
- **Run `go env GOCACHE`:** needs Go in the service path and starts a process on
  a settings read.
