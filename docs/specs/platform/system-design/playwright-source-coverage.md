---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-PLAYWRIGHT-COVERAGE-001
---

# Playwright source coverage design

Platform owns this observational extension of [change-aware CI](change-aware-ci.md).
Keep the [selection boundary](../../../decisions/2026-12-21-change-aware-ci.md)
and [main timing profile](../../../decisions/2026-08-10-duration-aware-e2e-sharding.md)
independent. The sections below map to REQ-PLATFORM-PLAYWRIGHT-COVERAGE-001.

## Paused automatic collection (criteria 3 to 6)

Keep one fixed workflow environment value of `E2E_SOURCE_COVERAGE: "0"`
in e2e-tests.yml. Remove both job-level main-push overrides. Neither a valid
lookup nor a successful run enables profiling. The fixture and planned child
processes already require the literal string `1`. Without it they bypass
recording, scratch allocation and coverage compaction. Preserve shard metadata
and the existing lookup checks. A failed shard lookup may still clear the flag.

Require `env.E2E_SOURCE_COVERAGE == '1'` on both candidate generation and
upload, before inspecting any candidate file. Keep all existing event,
lineage, outcome and budget checks. No CI input, repository variable or new
job enables collection. Leave required evidence, comparison, timing and retry
reporting independent. The transport and publication rules below apply only
when profiling is enabled. Explicit local opt-in remains untrusted.

## Matching web assets (criteria 1, 2 and 4)

Generate maps only for local measurement and full main pushes in e2e-tests.yml.
Use the existing pseudo-locale build. In apps/web/vite.config.ts request hidden
maps with source content excluded for this E2E build only. In the output hook
consume the maps before writing dist. Emit a private lookup outside dist keyed
by exact generated relative asset path and SHA-256 of JS bytes. Keep only
generated UTF-16 offsets and source IDs, path dictionary, length and build
identity. Remove map assets and references. Check final output against the
lookup before packaging. Never serve or tar raw maps. On instrumentation
failure discard incomplete output and run the ordinary build with observation
disabled. Ordinary build failures remain fatal. Keep release outputs unchanged.

Decode segments with the lockfile's @jridgewell/trace-mapping as an explicit
web development dependency. Resolve relative to the actual map directory and
source root. Permit legitimate relative parents within the checkout. Require
canonical tracked regular .ts or .tsx under apps/web or apps/packages, repo
relative with forward slashes. Reject traversal outside allowed roots, symlinks,
absolute paths, protocols, ambiguous encodings and control characters. Classify
vendor, virtual and generated code separately. Do not extend a mapping across
an unmapped segment or line end. Bind the sorted lookup digest to revision,
build producer and asset hashes via a build job output. Include the bounded
lookup as a sibling of dist in web-dist.tar when valid. Verify after extraction.
A stale local lookup fails the same byte checks.

## Attempt lifecycle (criteria 1 and 2)

Use a test-scoped collector shared through backendFixture. Await arming on
each owned blank page immediately after creation and before setupPage or use,
including alternate desktop, tablet and container fixtures. Flush in finally
before context.close, then finalize once per TestInfo attempt. Observe context
page creation to detect extra tabs. Provide an awaited helper for explicitly
created pages. Late popup attachment, early close, crash, lost targets and
unobserved contexts invalidate completeness. Audit direct browser/context
creation and flag bypassing cases conservatively, including cases with no
fixture record. Never create a browser for API-only tests.

Evaluate Playwright startJSCoverage with resetOnNavigation false and
stopJSCoverage against reload, full navigation and second-page controls.
Require a unique pre-navigation hit to survive. Where document destruction
loses samples, mark the affected attempt unknown. For precise startup splits
prefer Chromium CDP Profiler precise block coverage with call counts, taking
deltas at first document load and teardown, retaining script identities and
bytes in memory before contexts disappear. Use one profiler per page, never
both. Verify snapshot ordering against feature actions. Label overlapping or
missing phase boundaries unknown. The load boundary approximates startup,
so retain shared post-load activity separately. No extra navigation, sleeps
or changed assertions. Bound profiler setup and teardown with independent
fixture deadlines, remove listeners and detach sessions on all exits.

Accept only expected frontend-origin scripts matching build paths and bytes.
Intersect half-open UTF-16 ranges with all mapped spans, splitting at nested
boundaries. Innermost zero counts exclude uncalled code inside positive parents.
Track script evaluation separately from positive function or block activity.
Bundle membership alone contributes only to loaded counts. Deduplicate per
phase and case across pages. Keep both startup and later hits on the same
source. Record mapped, unmapped, excluded and total executed units separately.
Unknown app scripts, ambiguous offsets or missing maps degrade the attempt.
Discard raw URLs, source, range payloads and error messages immediately.

## Transport and trust (criteria 3 and 4)

In planned-processes.ts pass cohort, parent shard and partition to each child.
Write isolated atomic records in private per-invocation scratch outside report
and test output directories. Key by TestInfo project, testId, repeat index
and retry. Resolve owning file through the unique native catalog match, since
a declaration helper can differ from its owning spec. Keep the actual shard
producer attempt separate from KANDEV_E2E_CATALOG_PRODUCER_ATTEMPT and the
report attempt. Compact after child exits into one optional
coverage-{cohort}-{shard}-metadata.json alongside shard metadata. This fits
download-e2e-blobs.py and stays outside findShardMetadataFiles. Never add
attachments to retry summaries. Clean scratch on exit. Use fixed reason codes
and strict schemas. Limit lookup to 64 MiB, attempt to 256 KiB, shard to 8 MiB
and final JSON to 16 MiB uncompressed. Check lengths, counts, integer bounds,
unique keys and references before allocation or expansion. Stream one shard
at a time. Overflow or malformed input yields unknown without truncating into
valid data. No generic directory uploads or raw exception logging.

After required evidence and comparison steps, run an optional report command.
Validate readCatalogSnapshot and assertCatalogCoverage against ungrouped
e2e-timings.ts blob observations before retry-summary.ts deduplication.
Read only the original ZIPs, excluding JSONL copies created by merge-reports.
Match manifest assignments, shard counts, exit status, partition zip names
and hashes, project/file/testId, contiguous retries and per-attempt status.
Require the expected repository kdlbs/kandev, workflow, push to refs/heads/main,
full unselected inventory, successful dependencies and gates, matching run ID,
checkout SHA and build digest. Never trust a producer's own eligibility flag.
For v1 require all build, catalog and shard attempts equal the report attempt.
Partial reruns retain identities for diagnostics only. A complete fresh run
restores eligibility. Missing whole shards, wrong provenance, conflicting or
duplicate records invalidate the index. Missing individual observations in
a fully accounted inventory produce explicit unknown rows and partial state.
A PR, dispatch, merge group or local sample cannot publish trusted evidence.

## Index v1 and interpretation (criteria 3 to 5)

Publish an attempt-qualified candidate artifact for seven days using existing
read permissions. Consumers must independently confirm successful completed
workflow and exact run, attempt, revision and build before use. Reject expired,
unavailable, partial, mismatched and unknown versions as unknown. Do not carry
forward older edges or update any planner input.

- Header fields are version, state (complete, partial or unknown), source
  (repository, workflow, sha, runId, reportAttempt, catalogAttempt, buildAttempt,
  buildDigest, catalogDigest), producers (cohort, shard, partition, attempt,
  blobDigest), cases, sources and metrics.
- Sort cases by native project, owning file and testId. Each stores producer
  reference, ordered attempts with retry, status, completeness, reason codes
  and counts. Keep repeats distinct or reject unsupported repeats. Only complete
  first-try passes contribute primary postings. Skips, failed or recovered
  cases and incomplete observations remain identifiable unknowns with separate
  diagnostic counts. Never union failed attempts into a passing retry.
  Complete describes accounting for every expected outcome. Explicit skips
  and known retry outcomes do not imply missing records. Lost coverage for
  an eligible passing case makes the index partial.
- Sort sources by repository path. Each lists sorted unique zero-based case
  indexes for startup and postLoad plus loaded count. Derive shared frequency
  per project over eligible cases. Report ubiquitous paths separately and
  preserve all positive edges. A missing edge conveys no negative evidence.
- Report eligible versus expected cases, reason counts, mapped versus total
  executed UTF-16 units, excluded units, lookup/shard/index bytes, collection
  and merge time. Zero denominators are unknown. Compare loaded and post-load
  intersections, differences and Jaccard overlap across distinct journeys
  after removing common startup. Report weak separation honestly. Keep local
  paired timings separate from hosted wall time and transfer costs.

Observation failures never alter mandatory step exits, shard plans, retries,
worker limits or branch policy. Keep runtime opt-in independent of
map generation. No timing, retry or selection reader depends on this index.
