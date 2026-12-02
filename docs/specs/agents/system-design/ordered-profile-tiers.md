---
status: current
system: agents
requirements:
  - REQ-AGENTS-ORDERED-TIERS-001
---

# Ordered profile tier design

## Feature and storage boundary

`features.dynamicProfileTiers` / `KANDEV_FEATURES_DYNAMIC_PROFILE_TIERS` is a
restart-required native flag, off in every shipped profile. It is independent of
the dynamic-routing flag. The engine receives its effective value and uses the
existing flat path when off. Settings retain stored selection on both paths;
changes to tier-owned fields (`join_previous`, `tier`) are rejected while off.

Candidate selection is an additive raw JSON subdocument of `Policies` in the
existing `DynamicAgentRoute.RulesJSON`. The controller merges fields by presence
and preserves unknown nested metadata. A tier head's `mode` must be `order`,
`round_robin` or `pace` and its `on_failure` `same_tier_next` or `next_tier`;
other values are rejected on save. No new table, policy engine or queue.

## Runtime and chain

The existing generation-CAS/probe/failure-policy pipeline owns selection.
Candidates decode join and tier mode/direction. Tiers keep saved order; inside a
tier, `order` keeps row order, `round_robin` rotates after the last committed
member and `pace` ranks by usage. Availability (disabled, account block, open
circuit, measured exhausted usage) is observed without a probe; the existing
final candidate check owns probe acquisition and generation commit.

`PolicyStateJSON.selection_chain` holds the logical profile, initial generation,
tried concrete IDs and last selected candidate. Same-candidate retries preserve
the chain. Permitted cross-candidate fallback starts at the failed candidate's
tier (or the next tier for `next_tier`) and excludes tried IDs. When the failed
candidate is gone from saved order, traversal resumes at the furthest tier that
holds a tried candidate, or at the first tier when none does. A manual Retry of
a waiting route without a current candidate starts a fresh chain. Verified
current output/effects end a chain through a separate generation-fenced method,
never the failure-counter helper. The narrow unclassified successor path uses the
same ordered search.

## Round-robin

Round-robin reads committed positive `selection_ordinal` values per logical
profile. A nullable BIGINT column on `dynamic_route_attempts` and a
profile/ordinal index are added idempotently. The decision transaction allocates
profile-local MAX+1 after a successful CAS (PostgreSQL takes a transaction
advisory lock first); failed transactions and stale CAS consume nothing. All
new committed choices get an ordinal, whatever their mode. The history is read
lazily, only for a reached round-robin tier with an eligible row, so a read
failure cannot block an earlier tier. Independent backends can rank the same
observation before committing; cross-backend unique choice is not claimed.

## Native route owners

With tiers enabled, utility calls create their real call record before selection
and route as `native:utility-call:<id>`; taskless Office runs route as
`native:office-run-session:<id>`. `dynamic_route_states` and
`dynamic_route_attempts` gain a nullable `route_id`; each row carries either the
original task-session FK or a native route key, never both, and the logical key
is `COALESCE(route_id, session_id)`. The migration copies legacy rows in one
transaction. A native decision verifies its owner row inside the transaction;
unknown owner kinds (including review runs) fail closed. Task-only startup and
delayed recovery ignore native rows. With tiers off, utility routes stay
transient as before.

## Pace

The resolver attaches usage to candidates only for a profile with a pace tier.
`backendapp.tierUsageSnapshot` is the lookup: `Lookup` records the profile as
requested and returns the last reading without I/O. A one-minute background
refresher reads requested profiles through the existing subscription usage
adapter (`usageProviderAdapter`, shared with Office when Office is enabled),
whose cache bounds provider calls to one per credential per five minutes.
Profiles not looked up for 30 minutes are dropped. Profiles without a usage API
(no subscription client) stay unknown, so their tier keeps saved order.

A reading keeps the most constraining window, its utilization, proved reset and
fetch time; the bucket is the concrete profile because the cache does not expose
a credential identity. Readings older than ten minutes are unknown. A rate needs
two different readings of the same window with an unchanged proved reset. The
pace score is remaining / (rate x hours to reset); without a rate or reset it is
the remaining percentage. Groups rank available, then unknown, then exhausted.
A pace decision logs one `dynamic tier selection` line with candidate, tier,
mode, remaining, rate, reset and pace score.

## Editor

Existing candidate rows keep their policy editors and actions. With the feature
on, `=` joins a row to the previous tier, rows show derived tier numbers and each
tier head shows mode and failure-direction selects. A stored unsupported value is
shown as such rather than silently replaced. Shared draft mutations preserve
source blocks on move/delete. Off keeps the flat controls; stored metadata
survives save/reload.

## Requirement mapping

AC-001.1/.4: storage and editor. AC-001.2/.3: runtime and chain. AC-001.5:
modes and round-robin. AC-001.6: native route owners. AC-001.7: pace.
