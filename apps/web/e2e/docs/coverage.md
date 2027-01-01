# Playwright source coverage

### Playwright source coverage observations

Source coverage is an observational extension of the E2E harness. It is
disabled by default, never changes test assertions, shard plans, retries,
worker limits or required gates, and is not read by timing, retry or selection
tools. Full `main` pushes still generate and verify the private lookup.
CI sets `E2E_SOURCE_COVERAGE=0` for both normal and container shards, so it
skips profiling, coverage compaction, index generation and index upload.
Ordinary and release builds are unchanged.

For a local comparison, request hidden source maps with source content
excluded and build the pseudo-locale E2E bundle:

```bash
export KANDEV_E2E_SOURCE_MAPS=1
make build-web-e2e
test -z "$(find apps/web/dist -name '*.map' -print -quit)"
```

The build consumes the maps before writing `dist`, writes a private
`apps/web/source-map-lookup.json` keyed by generated asset path and SHA-256 of
the final JS bytes, removes map assets and `sourceMappingURL` comments, and
verifies the result against the final bytes. Only proven empty facade or
virtual chunks may omit maps; an application chunk without a map fails
instrumentation. On instrumentation failure it discards incomplete output and
reruns the ordinary build with observation disabled; ordinary build failures
remain fatal, and an ordinary rebuild removes any stale lookup before building.
The lookup is bounded to 64 MiB and contains only generated UTF-16 offsets,
source IDs, the normalized tracked TS/TSX path dictionary, byte lengths and
build identity. Untrusted paths, symlinks, traversal, protocols and ambiguous
encodings are rejected or classified as vendor, virtual, generated or excluded.
The standalone build verifies the lookup. The managed runner checks separate
build receipts and may rebuild the bundle on its first invocation. Prime the
receipt with an untimed `--list` invocation, then verify both samples reuse the
web build and its lookup digest. Only `E2E_SOURCE_COVERAGE=1` enables profiling.

```bash
sample=$(mktemp -d)
E2E_SOURCE_COVERAGE=0 pnpm --dir apps/web e2e:run --host --reuse-build \
  --project chromium tests/system/storage-analysis-bars.spec.ts -- --list
for mode in 0 1; do
  time E2E_SOURCE_COVERAGE=$mode E2E_SOURCE_OUTPUT="$sample/$mode" \
    scripts/run-quiet e2e --summary -- \
    pnpm --dir apps/web e2e:run --host --reuse-build --project chromium \
    tests/system/storage-analysis-bars.spec.ts \
    tests/task/task-create-workflow-step-previews.spec.ts \
    tests/plugins/sidebar-plugin-write-ordering.spec.ts \
    -- --grep "Storage analysis bars|loads every workflow preview|concurrent overwrite transfers"
done
E2E_SOURCE_COVERAGE=1 E2E_SOURCE_OUTPUT="$sample/mobile" \
  scripts/run-quiet e2e --summary -- \
  pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome \
  tests/system/mobile-storage-analysis-bars.spec.ts
(cd apps/web && pnpm exec tsx e2e/scripts/source-index.ts --local "$sample")
```

Collection is test-scoped and shared through `backendFixture` with
independent 20-second fixture slots for arming, flushing, finalization and
each owned page fixture; disabled collection keeps the ordinary test budget.
Each owned blank page is armed before setup or navigation (Chromium CDP
precise block coverage), flushed before close, and finalized once per attempt.
Context tracking installs the `newPage`, `close` and page-listener hooks before
any page is armed; `sourceCoverage.newPage(context)` awaits arming and
`flushContext(context)` flushes every page before context close. The browser
fixture hook tracks built-in Playwright `context`/`page` fixtures and
test-created `browser.newContext()` contexts before their first page loads,
flushes closed contexts before close, and leaves API-only tests browser-free
while keeping their zero-page, zero-execution records valid. Internal raw
fixtures bypass auto-arming so their work stays in independent observation
slots. Direct browser launches that cannot be observed are conservatively
marked unknown, while each `Debugger.scriptParsed` event revalidates script
bytes by script ID so reloads cannot reuse stale path data. Late pages,
crashes, unclosed boundaries, unsupported browsers, missing or mismatched
lookups, unknown scripts and invalid offsets produce fixed reason codes and an
unknown attempt; CDP session detach is bounded by the recorder deadline.
Nested zero counts exclude uncalled code inside positive parents; script
evaluation is tracked separately from positive function/block activity;
loaded-only code contributes only to loaded counts. Raw URLs, source text,
range payloads and error messages are discarded immediately.

With profiling enabled, planned shards pass cohort, shard, partition and
attempt to children and write
atomic attempt records into a private per-invocation scratch outside report
and test output directories. Scratch allocation, partition directory and
cleanup failures disable or skip only coverage and never alter test launch or
the shard exit code. After child exit the supervisor compacts them into one
optional `coverage-{cohort}-{shard}-metadata.json` beside shard metadata and
removes the scratch. Metadata stores a sorted path dictionary plus compacted
postings instead of raw envelopes and binds each partition to the SHA-256 of
its ZIP report; the report job matches that digest to the downloaded ZIP.
Records are bounded: attempt 256 KiB, shard 8 MiB, lookup 64 MiB and final index
16 MiB uncompressed. Malformed or overflowing input becomes unknown with a
preserved diagnostic rather than truncated valid data; impossible
`counts.pages = 0` records with executed units, loaded sources or postings are
rejected instead of becoming eligible. The report job validates
the native catalog snapshot and ungrouped ZIP observations before
retry-summary deduplication, reading only original ZIPs (JSONL copies from
`merge-reports` are ignored), and requires matching manifests, shard counts,
exit status, partition ZIP digests, producer/catalog/build/run attempts,
project/file/native test IDs, contiguous retries, attempt statuses, tracked
source paths, consistent counts/postings, build digest and revision. Explicit
expected skips without a coverage envelope remain complete, non-primary
unknowns; missing passing evidence keeps the index partial.

If automatic profiling resumes, only a trusted, successful full `main` push
with collection enabled can write an attempt-qualified
`e2e-source-coverage-index-{run_id}-{attempt}` artifact (7-day retention).
Draft, ready, merge-group, dispatch and selected runs cannot publish, and
partial reruns retain identities for diagnostics only. The publish step runs
after mandatory gates with a 2-minute step timeout and an internal deadline
derived from the workflow's seconds-form report start; it removes any stale
candidate before running. Upload requires successful publish output and a
fresh index file, and is itself `continue-on-error`. Build and shard lookup
verification share one tested script that checks producer identity, revision,
digest, asset bytes and absence of raw maps. Failed mandatory evidence,
cancelled jobs and collection faults leave the required gate and test outputs
unchanged. Consumers must independently confirm the run is a successfully
completed `E2E Tests` workflow on `refs/heads/main`, with exact run ID, attempt,
revision and build digest, and reject expired, unavailable, partial, mismatched
or unknown index versions as unknown. The index never carries older edges
forward or feeds planner inputs.

Index v1 records state (`complete` or `partial`), source lineage, sorted
producers, cases, sources and metrics. Cases are sorted by project, owning
file and native test ID and list their producer, ordered attempts with retry,
status, completeness, fixed reasons and counts. Only complete first-try passes
contribute primary startup, post-load and loaded postings; skips, failures,
recovered retries and incomplete observations remain identifiable unknowns
with separate reason counts, and never union failed attempts into a passing
retry. Sources are sorted repository paths with sorted unique zero-based case
indexes for startup and post-load plus a loaded count; each case index set is
encoded as the shorter of a compact run list or bitset in base64 so the full
catalog stays bounded. Metrics report eligible versus expected cases,
mapped/unmapped/excluded/total executed UTF-16 units, mapped fraction
(unknown when the denominator is zero), lookup/shard/index bytes, collection
and merge time, per-project shared frequency (ubiquitous paths are listed
separately at >= 80% of eligible cases), and loaded/post-load intersections,
differences and Jaccard overlap across distinct journeys after removing common
startup; an empty union is `null`, disjoint non-empty sets are `0`, at most 24
journeys (276 pairs) per project are compared deterministically, and sampling
is reported honestly. Local readback is always labeled untrusted and never
grants release trust; it reports project overlap, per-journey set sizes and
pairwise loaded/post-load metrics after removing common startup instead of
unioned sample-wide sets. Hosted wall time, artifact transfer cost and
whole-catalog completeness are unmeasured until observed in a hosted run.
