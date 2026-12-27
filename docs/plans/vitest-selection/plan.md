---
created: 2026-12-26
status: draft
requirements:
  - REQ-PLATFORM-VITEST-SELECTION-001
  - REQ-PLATFORM-VITEST-SELECTION-002
system_design:
  - ../../specs/platform/system-design/vitest-selection.md
legacy_specs: []
---

# P0.3 · Frontend unit selection and runtime

## Overview

Keep both full jobs. First make an unsafe empty selection observable in a
small offline regression. Then decide feasibility before any selection timing. The
[requirements](../../specs/platform/requirements/vitest-selection.md) and
[design](../../specs/platform/system-design/vitest-selection.md) extend
[A4](../affected-vitest/plan.md). Admission, Go and E2E remain separate.

## Analysis evidence

Checked HEAD, origin/main and live main at
`ef59da173a93c5c780fdd418a3f34b3362bebd6e`. The
[final replay](../affected-vitest/evidence/12-review3-replay-summary.txt)
records 3,862 modules, 36,042 cases and 1,701 runner seconds for the
reference only. The scorer, ANSI and test controls returned 267, 101 and 1
raw related matches. Only the computed plugin import blocked those.
Shared setup and config controls also produced empty sets. All five retained
full. Those numbers do not measure CLI changed execution.

Compared each recorded merge with its verified first parent using
`git diff --name-status --no-renames`. Each merge's
`apps/web/scripts/vitest-project-selection.ts` excludes e2e/**/*.spec.ts.
A4's TEST_FILE includes spec suffixes. The counts below provide a hypothesis only.
Attribution is unresolved. Join each private mismatch reason to its exact
normalized changed path and both revisions’ project rules and catalogs.
Check both set differences and duplicates. Leave unmatched paths unknown
and retain full even for verified Playwright exclusions.

| PR and tested merge | Excluded specs versus mismatch count | Additional causes beside host | Analysis seconds |
| --- | --- | --- | --- |
| 6079 a75af3afc2 | 3 / 3 | Claude monitor E2E helper | 153.59 |
| 6063 ce158d849d | 4 / 4 | Workflow and Python contract, three E2E helpers, locale inputs and pseudo output, wide union | 141.41 |
| 6085 3dd0ec7037 | 2 / 2 | Backend and package paths, new sources and fixture, locale inputs and pseudo output, wide union | 131.49 |

Wide means at least 25 modules and 25% of a catalog larger than 25.
Do not attribute that union to one file without per-input evidence.
All three retained both jobs. Modeled net across these replays is
−426.49 seconds (−7.11 runner-minutes), charging analysis once. No observed
queue benefit or measured speedup follows. Removing only host ambiguity
would leave every real fallback. resolvePluginUrl passes caller strings
through when the base is absent or the path is not root-relative.

### Focused diagnostic

Disposable Git repository, Node 24.16.0, installed Vitest 4.1.11, one thread,
retry 1, three Node files. Used the installed CLI entry directly, verified
committed base SHA and a single working edit. A test imported a re-export,
another read fixture.txt via fs and one was unrelated. Both run --changed
and related --run selected the transitive failing file and caught a top-level
throw with zero cases. Both returned exit 0 with zero files for the changed
runtime fixture while full failed. With configDefaults.forceRerunTriggers
plus **/fixture.txt and explicit passWithNoTests false, both ran all three
and failed as full did. Isolate the flag from the trigger in the regression.
The separate default reporter import probe printed Self and Total.
This checks flag support only. No project benchmark or leak trial ran.

## Feasibility decision after order 01

**Current verdict is no-go for paired selection benchmarks.** All real
samples fell back, the host target remains unbounded and no trusted
mandatory IDs were supplied. Raw control subsets cannot qualify. Apply
the [feasibility criteria](../../specs/platform/system-design/vitest-selection.md#selection-feasibility--req-platform-vitest-selection-001)
to at least one real reviewed PR before timing any narrowed arm. Retain
the exact post-policy identity difference, input and report provenance,
per-path reasons and cost attribution. If none qualify, record the no-go
and stop selection timing. Order 02 can still assess fixed costs offline
and independently profile a full suite for avoidable setup or import work.

The smallest next technical proof is to trace one host-only control from
all test and setup entry points to the default importer in both revisions.
First try proving no reachable call can use the default. If reachable,
require an exhaustive set of resolved targets whose dependency closures
are disjoint from the changed inputs. A successful control proof would
clear only that edge. Repeat for a real candidate and obtain trusted
mandatory identities before reconsidering the decision.

### Plugin URL proof

For each revision enumerate all reachable loadPlugins callers from every
project, setup, mock and fixture. Trace bundleUrl from active-plugin.ts
and caller-supplied records through resolvePluginUrl to the actual importer.
Record where defaultImporter is omitted, injected or reachable. Check empty
and populated API origins, path normalization, encoded segments, relative,
root-relative and file URLs against the actual Node and Vite resolution
rules, aliases and plugin transforms. Include dependencies of resolved
targets. In a disposable checkout point a reachable caller at a harmless
local sentinel module and observe default import execution without network.
A hit disproves separation. A miss alone proves nothing. Require exhaustive
caller and target bounds in both trees or retain full. Report host-only,
overlapping, proven disjoint and unassessed separately.

## Scope and technical approach

Adapt [changed](https://perf.voidzero.dev/prompts/vitest-changed.md),
[phases](https://perf.voidzero.dev/prompts/vitest-phases.md) and
[imports](https://perf.voidzero.dev/prompts/vitest-imports.md) to pnpm.
Use only available 4.1.11 diagnostics. Skip the Vitest 5 prerequisite,
migration, Vite 8 or Oxlint changes, new dependencies and permanent tuning.
Extend the A4 script and private report. No workflow, settings, publication,
new hosted runs, runner allocation, trusted policy or UI changes. No previews.
P0.1 owns the [shared CI contract](../../specs/ci/requirements/review-first-verification.md)
and admission. The parent supplies mandatory policy. Until supplied, evaluate
fixtures only and keep real proposals full.

## Tests

In .github/scripts/affected-vitest.test.mjs extend native-candidate and
broad-fallback for 001.1, seeded-misses for 001.2, feasibility for 001.3 and replay-cost for 002.1.
Order 02 owns paired full observations and profiling for 002.2.
The existing frontend workflow checks both shards but cannot prove selector
recall or paired timings. Keep those checks local and coordinated.

## Work orders

- [x] [01 · Compare native selection safely](task-01-compare.md)
- [x] [02 · Measure the decision](task-02-measure.md)

## Risks

A successful empty run can hide a runtime failure. Private A4 artifacts,
trusted policy and a reserved local window may be unavailable. Missing
inputs block the affected measurement. Never populate gaps from controls.

## Verification results

Implementation on 661c9e0d3f plus local scripts, tests and this package.
Frozen install, the order 01 Node group (10), frontend workflow contract
(16), replay cost and promotion (2), and frontend timing tests (9) passed.
Private receipts live under ~/.cache/kdev-control/runs/vs.LV8EQX.
No rendered surface. Both full jobs remain required.

### Runtime and feasibility

The first comparison lacked a changed query, a separate failure ledger and
a feasibility predicate. Version 2 uses separate Vitest processes, checks
Git paths and project membership, and records the union before fallback.
The CLI has no trusted mandatory policy. It retains full execution.
The positive predicate fixture supplies trusted inputs directly.

On Node 24.16.0 and Vitest 4.1.11 with passWithNoTests false and one retry,
the empty changed run exited 1 and related exited 0. Both exited 0 with
only the unrelated passing test when it also changed. Full failed on the
filesystem read. A wildcard missed the hidden cache directory. An absolute
fixture trigger restored three files, one failing case and exit 1 in both
arms. The transitive failure retried once, collection failed with zero
cases in its module, and the recovery passed on retry. The disposable
config retained defaults, setup and a configured trigger. Explicit absolute
paths also selected all files for the sensitive inputs in the regression.
No production trigger list was changed.

Verified all 12 ZIP hashes against their existing Actions artifact digests.
Read JSON only, using the local timing parser and shard reconciler. The
reference and three PRs in analysis order reproduced 36,042, 36,042,
36,041 and 36,046 cases with four skips each and no retries. The reviewed
project selector and Vitest configuration matched byte for byte in all
six trees. Reconstructing membership from each Git tree and its reviewed
lists matched all 3,862 assigned project/path identities in both directions.
These are the complete changed test differences under apps/web/e2e/tests,
with the .spec.ts suffix omitted.

- 6079 · chat/mobile-clarification, chat/mobile-composer-focus-after-send,
  chat/mobile-copilot-interrupted-tool-notice.
- 6063 · chat/mermaid-fit, chat/mobile-cancel-turn-availability,
  chat/mobile-composer-focus-after-send, review/walkthrough.
- 6085 · task/mobile-opencode-background-work, task/opencode-background-work.

All nine occurrences match the explicit Playwright exclusion. This
reconstructs the paths independently. The original private A4 reason rows
were unavailable for a direct join. The shared union remains unattributed
to any individual input.

In each tree the host, boot, settings action, active-plugin builder,
payload parser and three setups match the local sources. The host tests
inject importers. Settings tests mock the host. The direct boot tests pass
grouping data without bundles. The bridge and settings action can omit
the importer. Boot accepts caller strings, while settings interpolates
the record ID and encodes the version. An empty origin passes every URL
through and a populated origin still passes file URLs. The disposable
boot probe loaded a local dependency via relative, file, alias, root,
encoded and normalized paths. This establishes capability under controlled
inputs. It cannot establish that an existing unit case loaded those URLs.
No exhaustive target bound follows. Keep the three host-only controls,
two concurrent controls and three concurrent real fallbacks distinct.
Only the bounded synthetic control establishes separation.

No real candidate qualifies. No selection pairs launched. Obtain trusted
policy, producer bindings, bounded dependencies and a reconciled strict
manifest for a real candidate before revisiting selection.

### Full runtime observations

Existing job logs for runs 51066229181, 51045927085, 51007929180 and
51069845267 provide eight full shard observations. Imports were the largest
cumulative phase in seven. For the reference, shards 1 and 2 respectively
reported wall 606.74/928.20 s, transform 195.23/397.51 s, setup
400.54/583.12 s, import 483.46/716.30 s, tests 435.35/645.18 s and
environment 295.91/525.31 s. The phases overlap. The timing JSON combines
multiple phases per module. Neither source identifies expensive import
initializers. The reference has 156 fixed seconds across both jobs. Adding
10 synthetic seconds gives 1,711 occupied seconds and a projected loss of
10/60 runner-minutes. Eligibility and measured savings remain unknown.

On a dedicated Debian VM with 16 vCPUs, the isolated-source integration
found 268 independent matches. The test now compares exact identities with
the graph closure. All 22 combined tests and 16 workflow checks passed.
Three HTTP Git fixture failures on the first full run required a working
Docker bridge. The following full runs used the same generated hashes,
Node 24.16.0 and pnpm 9.15.9 on 661c9e0d3f plus the repaired scripts.

| Run | Wall (s) | Transform (s) | Setup (s) | Import (s) | Tests (s) | Environment (s) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Ordinary, 3 workers | 845.94 | 178.89 | 516.35 | 635.85 | 658.51 | 443.82 |
| Import diagnostics, 3 workers | 847.15 | 167.29 | 516.96 | 638.63 | 657.21 | 444.55 |
| VM experiment, 8 workers | 388.93 | 359.13 | 640.40 | 802.93 | 793.70 | 532.88 |

The settings route module recorded 206 ms Self and 4.99 s Total.
The SPA route module recorded 59 ms Self and 5.16 s Total. The routing
test imports both modules and the office routes. Its 9 ms Self and 4.82 s
Total do not isolate the cost of any one route key. A narrower settings
import alone has no demonstrated full-suite benefit.

Disposable probes passed opposing orders and seeds 17 and 83. The
intentionally shared environment exposed state, timer, environment and
DOM leaks. Per-file isolation stayed enabled for every full run. Each passed
36,501 cases with four skipped across the same 3,903 project/file entries
and counts. Eight workers reduced elapsed time in one run while consuming
more CPU seconds. Cache order, case names, coverage and hosted shard
parity remain unverified. Keep repository defaults and both full jobs.

### Isolated routing import trial

The guarded Debian runs used e26a97c8b1 plus the tested
comparison changes. They used eight workers, isolation and matching saved
Vitest caches. The scratch edit preserved the settings route export and
imported the existing path helper without loading the settings renderer
directly from the routing test. Office and SPA route imports still loaded
their rendering dependencies.

The separate full profiles matched 3,903 project and file entries.
Their case identity, outcome and retry records matched for all
36,508 cases. Each profile passed 36,504 cases
and skipped 4. Routing test collection fell from 6.62 s to
5.92 s in the profiled runs. Supervised profile wall times were 403.01 s and
403.19 s. The settings route import accounted for 20 ms Self and 627 ms Total
within the baseline routing test.

| Pair and order | Baseline wall (s) | Trial wall (s) | Trial minus baseline (s) |
| --- | ---: | ---: | ---: |
| 1, baseline first | 401.39 | 402.03 | 0.64 |
| 2, trial first | 402.19 | 402.13 | -0.06 |
| 3, baseline first | 403.02 | 402.83 | -0.19 |
| Medians | 402.19 | 402.13 | -0.06 |

| Cumulative phase | Baseline median (s) | Trial median (s) |
| --- | ---: | ---: |
| Transform | 211.85 | 210.51 |
| Setup | 651.87 | 653.11 |
| Import | 832.91 | 830.49 |
| Tests | 785.30 | 785.79 |
| Environment | 543.40 | 543.75 |

The paired deltas ranged from -0.19 s to 0.64 s.
All six plain runs passed with matching project, file and test counts.

Reject the scratch change. The 0.06 s median paired saving is smaller than
the spread across repetitions. The local case comparison establishes
matching results for the tested inputs. Code coverage parity and hosted
shard savings remain unverified. The scratch tree was restored, and the
candidate retains both original shards and the repository worker cap.
The tested frontend inputs also match the updated base at 16fee8a347.

## Decisions

2026-12-26 · Parent Analysis feedback clarified the measurement sequence.
Previously cost verification proceeded directly from comparison to paired
runs. AC-PLATFORM-VITEST-SELECTION-001.3 and scenario feasibility now
require a decision first. Scenario cost under AC-PLATFORM-VITEST-SELECTION-002.1
checks no-go without launching paired selection runs. Scenario profile
remains independent of that outcome. Recheck exact path attribution,
policy, host reachability and shard provenance before changing the verdict.
No implementation attempts exist.
