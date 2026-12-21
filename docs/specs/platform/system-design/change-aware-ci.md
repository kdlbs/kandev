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
