---
status: current
system: agents
requirements:
  - REQ-AGENTS-ORDERED-TIERS-001
---

# Ordered profile tier design

## Feature and storage boundary

Ordered tiers are part of dynamic agent routing; the retired
`features.dynamicProfileTiers` / `KANDEV_FEATURES_DYNAMIC_PROFILE_TIERS`
identity remains inert in the runtime flag registry and persisted override rows
are retained. Disabled routing prevents tier editing, runtime selection and
usage refresh. A profile's persisted `dynamic_agent_profiles.tiers_activation`
decision is `active`, `dormant`, `unknown` or `legacy`. Upgrade startup reads the
last effective retired tiers setting (explicit environment over the retained
override row over the selected YAML configuration file over the shipped profile
default) and classifies only undecided
rows: tier metadata with a prior on setting becomes active, prior off becomes
dormant, and unknown prior state becomes `unknown`; profiles without tier
metadata become legacy. The decision is stored on the existing profile and is
not recalculated on later restarts. Active chains and saved selection
subdocuments, including unknown metadata, are never rewritten.

Settings retain stored selection on every path. For dormant or unreviewed
profiles the runtime uses legacy flat traversal and the editor preserves saved
metadata while rejecting tier-owned edits until the user clicks **Activate
saved tiers** (dormant) or the review action (unknown); the save persists
`activate_tiers` on the existing profile. Legacy profiles may add tiers normally
and become active on save. A profile without tier metadata keeps legacy flat
traversal even when active. While dormant, a save may reorder intact tiers and
edit ordinary fields, but rejects changes to tier-owned fields
(`join_previous`, `tier`) and row changes that leave a retained joined candidate
outside its saved tier.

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
tier (or the next tier for `next_tier`) and excludes tried IDs. When the last
selected candidate is gone from saved order, the route waits. Earlier tried
candidates may belong to tiers the chain already left. A manual Retry of a
waiting route without a current candidate starts a fresh chain. Verified
current output/effects end a chain through a separate generation-fenced method,
never the failure-counter helper. The narrow unclassified successor path uses the
same ordered search.

## Round-robin

Round-robin reads committed positive `selection_ordinal` values per history
profile. The attempt preserves its `logical_profile_id`. A nullable
`history_profile_id` lets an Office route share the source profile's history.
The history index and queries use `COALESCE(history_profile_id, logical_profile_id)`.
The decision transaction allocates
profile-local MAX+1 after a successful CAS (PostgreSQL takes a transaction
advisory lock first); failed transactions and stale CAS consume nothing. All
new committed choices get an ordinal, whatever their mode. The history is read
lazily, only for a reached round-robin tier with an eligible row, so a read
failure cannot block an earlier tier. Independent backends can rank the same
observation before committing; cross-backend unique choice is not claimed.

## Native route owners

With dynamic routing enabled, utility calls create their real call record before
selection and route as `native:utility-call:<id>`; taskless Office runs route as
`native:office-run-session:<id>`. `dynamic_route_states` and
`dynamic_route_attempts` gain a nullable `route_id`; each row carries either the
original task-session FK or a native route key, never both, and the logical key
is `COALESCE(route_id, session_id)`. The migration copies legacy rows in one
transaction. A native decision verifies its owner row inside the transaction;
unknown owner kinds (including review runs) fail closed. Task-only startup and
delayed recovery ignore native rows. Flat legacy profiles keep their existing
candidate order and fallback behavior.

## Pace

The resolver attaches usage to candidates only for a profile with a pace tier.
`backendapp.tierUsageSnapshot` is the lookup: `Lookup` records the profile as
requested and returns the last reading without I/O. A one-minute background
refresher reads requested profiles through the existing subscription usage
adapter (`usageProviderAdapter`, shared with Office when Office is enabled),
whose cache bounds provider calls to one per credential per five minutes.
Profiles not looked up for 30 minutes are dropped. Profiles without a usage API
(no subscription client) stay unknown, so their tier keeps saved order.

A reading keeps the most constraining current window, its utilization, proved
reset and fetch time. A window whose proved reset passed by fetch time is
ignored. A reading becomes unknown when its proved reset passes or after ten
minutes. The bucket is the concrete profile because the cache lacks credential
identity. A rate needs two different readings of the same window with an
unchanged proved reset. The pace score is remaining / (rate x hours to reset).
If any eligible candidate with measured remaining capacity lacks a comparable
score, rank all eligible candidates with measured remaining capacity by
percentage. Groups rank available, then unknown, then exhausted.
A pace decision logs one `dynamic tier selection` line with candidate, tier,
mode, remaining, rate, reset and pace score.

## Editor

Existing candidate rows keep their policy editors and actions. For active or
legacy profiles, `=` joins a row to the previous tier, rows show derived tier
numbers and each tier head shows mode and failure-direction selects. A stored
unsupported value is shown as such rather than silently replaced. Shared draft
mutations preserve source blocks on move/delete. Dormant profiles show the
**Activate saved tiers** action and unknown profiles show a review prompt;
until activated they keep the flat controls and preserve stored metadata across
save/reload. Disabled routing shows the existing disabled-editor notice with no
tier controls or selection refresh.

If the WebSocket delivers the saved revision before the PATCH response, the
matching response settles the draft. Edits made while the save is pending
remain local.

## Requirement mapping

AC-001.1/.4: storage and editor. AC-001.2/.3: runtime and chain. AC-001.5:
modes and round-robin. AC-001.6: native route owners. AC-001.7: pace.
