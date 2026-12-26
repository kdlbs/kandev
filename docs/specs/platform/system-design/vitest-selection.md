---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-VITEST-SELECTION-001
  - REQ-PLATFORM-VITEST-SELECTION-002
---

# Vitest selection experiments

## Candidate boundary · REQ-PLATFORM-VITEST-SELECTION-001

Extend the private, versioned JSON from the [A4 replay](change-aware-ci.md#discovery-and-proposal).
The [shared CI contract](../../ci/requirements/review-first-verification.md)
and [admission design](../../ci/system-design/review-first-verification.md)
own review and admission for draft and ready PRs. Any future selector runs
only inside an admitted PR suite. Preserve the native labeled PR caller,
full_suite inputs, six quick and three full terminal names and applicable
SSO. Selector output can never authorize a successful gate. Accept trusted repository, PR, base, head, tested merge,
event name and action, caller and child workflow IDs and paths, run ID,
attempt, force-full flag and a versioned mandatory project/path set.
Return those identities, policy digest, catalog digest, raw sets, conservative
set, reasons with paths, evidence status and costs as observations only.
Never consume candidate output as a trusted scheduling instruction. Missing
policy or an absent mandatory identity blocks narrowing. Leave main and
merge groups full, 60 hosted slots unchanged and external bursts manual.

Use verifyCumulativeCandidate and verifyCheckoutInput in
`.github/scripts/affected-vitest.mjs`. Verify merge parents, unique merge
base and complete history in a clean disposable checkout. Compare base to
tested merge, retaining both sides of moves and deleted inputs. Vitest 4.1.11
uses a triple-dot diff plus staged and working changes. Require the supplied
base to equal the merge base of base and tested merge. Independently compare
its paths with the verified diff. Reject dirty or shallow inputs, unsafe
names, missing objects or divergent paths. Never substitute HEAD~1.
Run candidate code without credentials, network or write access to trusted
inputs. Keep evidence outside the checkout.

Use fresh Vitest contexts for changed and related because filterTestsBySource
fills config.related from Git only when unset. For changed set config.changed
to the verified SHA and cross-check with CLI execution in the disposable
fixture. For related reuse collectNativeQueries with absolute paths. Never
pass filename filters to getRelevantTestSpecifications. Compare each raw
set before union to buildCatalog and the independent base and candidate
closure. Key by project (node, browser, browser-locales), web-relative path
for selection. Validate the content hash separately. Compare project assignments across trees.
Reject duplicate identities, unexplained project drift and missing tests.
An E2E spec demonstrably excluded by both revisions' project definitions gets
a distinct out-of-scope reason and still forces full. Never suppress all
e2e paths since helper unit tests can belong to Vitest.

Retain analyzeCandidate safeguards and every concurrent reason. Union both
raw sets, changed instances, both closures and mandatory identities. Force
full on any uncertainty including timeout or unexplained zero even with a
successful exit. Failed discovery means unknown inventory and full execution.
An unchanged defaultImporter in lib/plugins/host.ts accepts a computed URL.
Apply the [two-tree proof](change-aware-ci.md#discovery-and-proposal) to
all callers, aliases, setup and transitive targets. An injected importer,
URL prefix or unchanged hash alone cannot clear this reason.

In disposable config extend configDefaults.forceRerunTriggers and configured
entries, preserving resolved setup, serializer and diff triggers. Test actual
absolute Git paths against root triggers for fixtures, generated outputs and
inputs (including CHANGELOG.md, generators and src/locales), vitest.setup*,
project lists, Vite/Vitest/TS configuration, manifests and workspace lock.
Inventory runtime code reads too, e.g. lib/settings-discovery/catalog.test.ts
reads src/settings-routes.tsx. Unknown readers or targets require full.
Project setup inheritance alone cannot demonstrate root matching. Keep
independent policy fallback for every sensitive path regardless of glob match.

Bind each shard to its qualified job, job ID, producing attempt, artifact
digest and timing snapshot. For a partial rerun resolve the latest attempt
containing each job from trusted history. Retain the successful untouched
sibling's original provenance. Never relabel it with the latest run attempt.
A4 rejects mixed attempts. Keep such comparisons diagnostic only and require
a complete coherent pair for narrowing, even when CI accepts a sibling.
Reject wrong event, workflow, run or merge and superseded artifacts.
Each trusted shard receipt binds the timing and native JSON files. Hash the raw
bytes of each file, then hash the UTF-8 JSON array of those two SHA-256 hex
digests in timing, native order. Require the job and artifact receipts for both
shards to match the report pairs loaded by the comparison.

The CLI is diagnostic and retains full coverage. The offline feasibility
API can evaluate a standalone frontend workflow with independently verified
producer receipts, mandatory policy and an exact project and path manifest
provided by a trusted caller. Review-first runs use the labeled
`full-ci.yml` caller and its `Frontend full suite` child. The evaluator
recognizes the child's qualified job names for diagnostics. Admission and
the exact reusable workflow producer are unverified by this replay path,
so those runs retain full coverage.

Use analyzeShardReports for both native and timing pairs. Compare cases by
exact project, normalized path and full test name with multiplicity. Attach
outcomes and retry history to that identity. Keep collection errors at
module level. Preserve assignment,
attempt and hash validation, repeated names, skips, todo, suite errors without
cases, failures and recovered retries. Compare each arm independently against
the full multiset. A fallback cannot erase a raw miss. Missing, stale, mixed
or cancelled reports remain inconclusive. Rerun against complete matching
inputs after correction. Keep full coverage obligations, reporters, timing
snapshot writers and gate names unchanged.

## Selection feasibility · REQ-PLATFORM-VITEST-SELECTION-001

Decide per real candidate after offline comparison and before reserving
benchmark resources. Record the input digests and the exact selected and
excluded project/path sets. Require all of the following for a go.

- Verified candidate, matching full catalog and complete attributable
  reports for both shards, including case outcomes, retries and timings.
- Trusted versioned mandatory policy with every required identity resolved
  and retained. The final union is nonempty and strictly contained in the
  full catalog. Each exclusion has a reason and each retained identity has
  a selection source. No unresolved path, runtime edge, fallback reason,
  missed failure or lost recovery remains.
- A reproducible execution manifest for the union with exact project and
  path membership. Verify assignments before timing and reconcile observed
  membership afterward. Filename filtering or raw query counts alone cannot
  establish what ran.

Otherwise record no-go, the smallest missing proof and unknown measured
savings. Keep fallback costs in the cohort using existing observations
and clearly labeled projections. Never run two identical full arms to
estimate selection benefit. Recompute on any identity or policy change.
A go permits comparison only. Full-suite profiling is independent.

## Cost boundary · REQ-PLATFORM-VITEST-SELECTION-002

Measure monotonic wall time from input validation through final report,
including checkout preparation, cache I/O, discovery, queries, graph scans,
comparison, serialization and recovery. Record incremental worker CPU and
peak memory where available. Distinguish total experiment overhead from each
deployable arm. Charge shared work once and duplicated per-shard work twice.
Keep projectCosts projections separate from observed paired job durations.
For two retained shards charge both fixed setup intervals even if one has
little work. Scale only the variable test step by retained timing weight.
Show a one-job estimate separately only when A4 capacity rules permit it.
For each attempt measure eligible-to-start queue separately from start-to-end
runner occupancy. Separate review wait and dependency wait. When eligibility
is unavailable label creation-to-start as combined wait. Compare completion
of the last required shard from admission, never sum parallel wall times.
Net runner-minutes equal full occupied seconds less proposed occupied seconds
including setup, mandatory work, selection, cache, retries, fallback and
shutdown, divided by 60. Include any separate selector job. Never add nested
steps twice. Unknown provenance or timing prevents a savings claim.

Alternate at least three matched unprofiled pairs per arm and cache state on
the same toolchain, snapshot, worker budget and load. Show samples, medians,
spread and fallback rate by real and synthetic group. Keep failures in the
ledger. Require positive median paired net minutes beyond observed noise
and no median feedback regression on representative real candidates including
fallbacks. Reject any unexplained miss, recovery loss or evidence gap.
Controls alone cannot justify promotion. Report no change when evidence fails.

Profile separately under [ADR 0037](../../../decisions/0037-resource-aware-frontend-unit-tests.md).
Record transform, setup, import, tests and environment alongside wall time.
These phases overlap across workers. Trace high Self to module initialization
and high Total to dependencies. Trial one narrower import or deferred fixture
only in scratch, preserving side effects, mocks and APIs. Reprofile and
repeat normal full pairs with identical outcomes and coverage. Keep threads,
Monaco stub, resource cap and per-file isolation. Any exploratory worker or
isolation comparison requires a proven stateless subset, one-worker opposing
orders, fixed shuffles and sentinels for module, mock, timer, environment and
DOM leakage. Reject any contamination or order sensitivity. No configuration
change follows automatically.
