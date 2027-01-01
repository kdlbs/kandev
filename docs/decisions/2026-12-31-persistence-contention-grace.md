# ADR-2026-12-31-persistence-contention-grace: Keep persistence available through a bounded writer delay

**Status:** accepted
**Date:** 2026-12-31
**Area:** backend

## Context

The [confirmation decision](2026-11-25-confirm-contention-health-failures.md)
checks once more after three seconds before a deadline failure makes SQLite
persistence unhealthy. On December 31, 2026 a writer delay outlasted both checks.
Every stateful request returned `503 persistence_unavailable` for about eight
seconds. A settings save that had already waited 7.8 seconds was stored, but the
read after it was rejected, so the page reported a failure. Three later saves
were rejected before their handler ran. Nearby commits were slow. The holder of
the writer was not identified.

A deadline shows that the writer is occupied. It does not show that data cannot
be read or written. Requests can wait for the writer, as that first save did.

## Decision

For a healthy SQLite store, periodic failures that are only deadline expiries
do not change health until they have continued for 60 seconds without a
successful check. Checks keep their 15 second interval and two second deadline.
Every other failure, startup, a store that is already unhealthy, and PostgreSQL
are recorded immediately, as before. When accepted, this replaces the single
confirmation check of the November decision.

## Consequences

- A short writer delay slows requests that need the writer. Reads and other
  pages keep working.
- A database that hangs without any error is reported up to about 60 seconds
  later. During that time requests can wait instead of failing at once.
- Real database errors are reported as quickly as before.
- The cause of slow writes remains separate performance work.

## Alternatives considered

- **More confirmation checks within a few seconds:** the observed delay already
  exceeded them.
- **Longer probe deadline:** holds the maintenance lease longer and still turns
  the next longer delay into an outage.
- **Reject only writes:** needs a reliable read and write classification for
  every route, and waiting is still better than rejecting.
- **Browser retries only:** help one form, not other pages and agents.
