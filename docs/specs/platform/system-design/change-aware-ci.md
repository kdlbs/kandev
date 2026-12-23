---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-013
---

# Change-aware CI

Platform owns the selection of repository verification work. The
[existing performance design](ci-performance.md) governs cache publication,
required command exits and test-only exemptions. Contributor approvals and
[burst placement](external-e2e-runner-capacity.md) stay with their existing owners.

## Candidate and dependencies

For REQ-PLATFORM-CI-PERFORMANCE-013, criteria 1 and 5, use one deterministic
planner in the existing change jobs. Keep outer relevance filters, including
the verified independent Go test exemption. For applicable pull requests
compare the event base tree with the tested merge tree after verifying both
parents against the event base and head. Never rely on the previous push.
Read raw NUL-delimited Git changes with rename detection disabled so moves
contribute both paths. Preserve deletes, old dependency edges and non-ASCII
names. Reject malformed records, absent trees, ambiguous modes and unexpected
event identities. Unknown impact selects the existing full path. A failed
mandatory change detector still fails its gate.

Use versioned, reviewed rules from the base revision. Candidate changes to
rules, workflows, discovery, dependency manifests, shared fixtures, generated
inputs, auth, migrations, core lifecycle or shared rendering keep full coverage.
No candidate artifact may grant its own exclusion. A maintainer full override
wins over selection and evidence reuse. Manual dispatch runs full on the chosen
ref. Keep existing main and merge-group selection. Apply identical PR rules to
drafts and ready PRs, preserving fork permissions and approval holds.

A proposed selection records version, workflow and checkout identities, base,
head, merge tree, policy digest, mode, reasons, changed areas, dependent targets,
mandatory smoke units and explicit exclusions. Treat paths as data. Emit bounded
JSON summaries and upload detailed inventories with existing read-only jobs.
Every consumer verifies identity and version. Do not execute PR code in a
privileged workflow or change cache write permissions.

- Start with isolated storage settings leaves. Include system storage journeys
  across desktop and phone, shared settings interactions, all changed specs,
  related end-to-end consumers and a reviewed minimum covering application
  boot, task creation and persistence. Audit routes and shared imports before
  allowing a rule. A change to the shared settings control in PR 6051 makes
  the combined example broad even if a storage leaf alone qualifies.
- Union dependencies across both trees. For web, use the configured TypeScript
  resolver and Vitest project discovery, retaining all environments. For Go,
  use module-scoped go list with test dependencies, tags and supported platform
  variants. Traverse reverse imports to a fixed point, including test imports,
  embedded assets and external tests. Unresolved dynamic imports, incomplete
  platform graphs, reflection or unclassified runtime consumers retain the
  affected full suite. Keep full lint, typecheck, Windows, race flags, database
  and other special contracts. Preserve exact tests required by delivery plans.
- Use explicit owner rules for Docker, SSH, Kubernetes, helper binaries and
  desktop. Omit a family only with positive proof of independence across
  all paths. Shared runtime changes propagate to every consumer. If discovery
  differs from the reviewed inventory, include new tests and broaden before
  scheduling. Never infer independence from a lack of historical failures.

## Shadow comparison and activation

For criteria 2 and 5 default to shadow mode. Execute today's full applicable
jobs once. Join proposed IDs to actual per-project results, Go package/test
events and specialized job outcomes. Report excluded failures including
retry recoveries, unknown results, proposed jobs, actual job minutes, delays
and cache transfer costs. Keep estimates separate from measured savings.
Use the existing ci-efficiency.py attempt model, with verified dependency
graphs for ready delays. Never attribute all waiting to the 60-job cap.

Promotion is per rule by reviewed base-policy change. Require a dependency
audit, negative fixtures and complete matching shadow comparisons for the
rule, including changed dependencies and a seeded fault outside the direct
path. Reject missed failures, unmapped outcomes and incomplete comparisons.
Keep full main runs as a backstop. Record misses against the implicated rule,
disable it and repeat full verification. A repository-wide full override
restores the original execution path without changing branch protection.
Keep the existing successful-main timing baseline independent of PR estimates.

## Scheduling and completeness

For criteria 3 and 5 the E2E build resolves the current native catalog and
intersects validated selections with it. Preserve project/file/title identity
and file-level isolation. Apply existing timing estimates and deterministic
fallbacks to selected units. For a narrow nonempty cohort use the smaller of
its unit count, current cap (28 normal, six container) and predicted seconds
divided by 600 rounded up, with a floor of one. Use the existing count fallback
bounded by available units when predictions are unavailable. Keep full matrices
for broad runs. Validate dedicated worker placement, including the one-shard
case. Preserve one Playwright worker and existing retries.

Generate matrix outputs from the same validated manifests before shard jobs
expand. Apply runner-plan.py to final eligible normal instances, preserving
the operator percentage, tier fallback and hosted-only service jobs. A zero
cohort needs a recorded exclusion and a job condition before matrix expansion.
Ignore no selected prerequisite. Propagate actual counts to names, environment,
manifest downloads, retries, blob collection, summary and gates. Preserve
catalog producer identity across partial reruns. Check all expected identities
against actual outputs, rejecting duplicates, omissions and wrong attempts.
Retries belong to their original case. An invalid committed plan fails the
gate. Before commitment, uncertainty can safely restore full execution.

## Compatible reuse

For criterion 4 keep current Go and pnpm caches. Record restore, save, size,
hit and cold execution separately, using unknown for missing observations.
Fingerprint backend and web inputs independently, including transitive source,
fixtures, generators, lockfiles, flags, platform, compiler, image digest, base,
policy and embedded version. The current backend embeds GITHUB_SHA, so a new
SHA requires fresh linking even for a CSS edit. Reuse compatible compilation
units and independently reproducible web outputs only after validating their
producer, successful completion, input identity, integrity and scope. Preserve
the E2E pseudo locale. Untrusted, partial, missing or expired inputs run cold.

Use native deterministic unit-test caching only where a current invocation
checks all inputs and exposes cache provenance. Keep live execution for
environment-sensitive suites and exact execution obligations. Do not import
prior green jobs as current results. Preserve the existing shared snapshot
writer and branch boundaries. If provenance cannot be established, rerun.
A cancelled producer cannot publish proof. Other attempts proceed independently.

## Decisions

- [Selection and limits](../../../decisions/2026-12-21-change-aware-ci.md)
- [Duration-aware planning](../../../decisions/2026-08-10-duration-aware-e2e-sharding.md)
- [Burst prerequisites](../../../decisions/2026-12-19-ci-burst-prerequisites.md)

## E2E tool installation

For criterion AC-PLATFORM-CI-PERFORMANCE-013.6, install pnpm under the runner temporary directory. Concurrent runner slots on the same host can share a home directory, where the installer would otherwise delete and recreate the same installation. Keep dependency caching keyed to the store resolved by each job.

## Frontend unit evaluation

For AC-PLATFORM-CI-PERFORMANCE-013.1, .2 and .7, replay existing
`frontend-tests.yml` artifacts offline in an isolated checkout with the
tested source and frozen dependencies. Keep download credentials outside
the replay. Read only bounded JSON data from the expected artifacts.
Never run downloaded scripts. Do not feed output into job conditions,
the timing cache, the required gate or a test command. Keep both full
shards, retries, worker limits and integration runs unchanged.

### Discovery and proposal

Validate the cumulative comparison above independently of the storage
allowlist. Record both paths of moves. Discover the entire tested web
catalog once with Vitest's `globTestSpecifications()` without shard or
name filters. Key by project and normalized web-relative path, hash the
contents and reject collisions. Set Vitest `config.related` to absolute changed
source paths from the verified diff. Call `getRelevantTestSpecifications()`
with no arguments. Vitest 4.1.11 applies arguments as filename filters
before dependency analysis. Prohibit preselection by project, test name
or expected file. Compare the raw result against independently established
consumers and unrelated controls before any union or fallback. Bound wall time
and memory in a child process. Record native matches separately even
when policy broadens. Never run a second suite to obtain the proposal.

Union native matches with every current project instance of added or
modified tests and the configured TypeScript reverse closure over base
and candidate sources. Include re-exports, literal dynamic imports and
resolved aliases. Check both resolutions for changed edges. Use the
existing `consumers` traversal with complete inputs. Its storage-specific
graph builder cannot establish completeness for arbitrary web changes.
Retain removed paths in diagnostics. Fall back to the full catalog for
deletes, moves, shared infrastructure or widely shared dependencies,
setup, project definitions, config, manifests, lockfiles, generated files
or their inputs, unsupported paths or changes in discovery beyond known
test additions. Unresolved aliases, nonliteral imports with unbounded
targets (including unchanged importers), missing base edges, graph errors,
unmapped changes, empty results or exhausted budgets mean full with
reasons. If discovery itself fails, mark the inventory unknown. Keep raw
matches distinct from the conservative proposal and actual execution.

Scan unchanged importers in both trees. In particular,
`apps/web/lib/plugins/host.ts` passes a computed URL to its default
importer. `resolvePluginUrl` can return the caller's string unchanged.
Neither `@vite-ignore` nor a fake importer in one test proves separation.
For each ambiguous edge record its source, affected projects and evidence
for any boundary. Require proof across all reachable callers and setup
paths in both revisions that the default import cannot run or that all
possible resolved targets are disjoint from the change. Include transitive
dependencies and aliases. Otherwise record full coverage, even when the
importer itself did not change.

Count each candidate once per sample group. Record every fallback reason
even when an earlier reason already forces full. Distinguish the host
import as sole reason, concurrent reason, proven disjoint or unassessed.
Report full and narrower counts over all attempted candidates, plus
inconclusive counts and reason frequencies with explicit denominators.
Keep real PRs and controlled edits separate. A missing scan is unknown.
If no conservative proposal reduces work, or costs erase the benefit,
state that no meaningful reduction was found for that sample. If evidence
is insufficient, state that savings remain unknown.

### Comparison and cost

Join both `frontend-test-results-{shard}` pairs of native and timing
JSON to the discovery set. Verify run, source, attempt, snapshot producer,
plan digest, assignment and completed hashes. Reuse `reconcileShardReports`
for successful runs. Independently retain attributable failures even if
success validation fails. Compare native and timing cases as multisets
by project, path and full name with multiplicity. Project file membership
onto all reported cases and label that expansion as observed after the run.
Keep skipped and todo distinct. Count failed modules without cases too.
Report excluded terminal failures and excluded passes with positive
`retryCount` or `flaky` separately for native and conservative proposals.
Flag inconsistent diagnostics. Missing or duplicate shards, stale or
mixed attempts, cancellations, unhandled errors and unmatched cases
leave explicit unknowns. Never turn partial evidence into zero misses.
Repeat with a complete matching attempt to resolve uncertainty.

Write versioned local JSON with input identities, changed paths, reasons,
inventories, discrepancies and elapsed milliseconds for discovery,
resolution and comparison. Include peak memory when available. Report
actual job starts, ends, runner class and cache evidence separately.
Model one job only if selected module weight fits one existing shard's
average full workload under the same worker budget. Otherwise model two.
Report two minus modeled jobs, with zero reduction for full fallback and
unknown for incomplete timing. Sum module diagnostics only as relative
weights since workers overlap. For runner-time projections scale observed
test-step seconds by retained weight per shard, retain fixed setup per
modeled job using the observed mean and add analysis once. Show assumptions,
negative savings and missing inputs. No modeled reduction changes scheduling
or proves faster feedback.
