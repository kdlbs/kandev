---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-GO-DIAGNOSTICS-001
---

# Go build diagnostics

Platform owns the on-demand measurement protocol for REQ-PLATFORM-GO-DIAGNOSTICS-001. The [change-aware design](change-aware-ci.md) and [selection decision](../../../decisions/2026-12-21-change-aware-ci.md) retain authority over coverage. No scheduler consumes these observations.

## Trial isolation and recovery (criteria 1 and 4)

Use a repository Python driver and the existing wrapped Go and Make commands. Snapshot a named trusted revision in a private temporary directory with local module replacements intact. Record the tree and driver digests, verify required generated inputs and reject escaping links. Exclude live checkout edits. Use explicit private GOCACHE, GOTMPDIR and output directories. Record dependency cache availability separately and disable network fetches during measurement. Cold means empty Go build cache only. Default report output is owned by the private run; explicit publication to an existing path requires a guard, rejects symlink or hardlink aliases and preserves pre-existing or during-run edits.

Run serially in a quiet window. Check peer activity, load, free space and scripts/verify.py go_locks before admission. Do not start over active expensive work. Recheck peer activity, load, free space and shared locks at safe boundaries before expensive launches; stop on contention or failed commands and retain partial evidence. Respect wrapper limits and [queue guidance](../../../VERIFICATION.md). Require a disk budget, sample usage during expensive subprocesses and after each stage, stop on exhaustion and retain partial observations outside scratch. Check remaining scratch budget against the actual scratch filesystem while preserving the free-space reserve; do not double-count already consumed scratch. On failure or cancellation stop owned children, confirm group exit on all paths, retain uncertain scratch and remove only verified owned scratch. Preserve uncertain ownership for manual inspection. Retry with a fresh trial ID. Check original status and file hashes before and after; report root comparison and sentinel/root checks independently and unknown when unproven.

For each internal package use one fixed, anchored, non-skipping test and the same tags and flags throughout. Record exact selectors and file digests. Run go test -c -trimpath -tags fts5 with a fixed output path, then execute that binary from the package directory with -test.v, -test.count=1 and -test.run. Require a matching PASS and successful exit. Record independently:

1. Cold build and run with a new cache per package.
2. Warm rebuild after removing only the owned output and asserting it is absent before the build.
3. Unchanged repeat retaining cache and output, asserting the output is retained. Record whether Go links again.
4. Change one active production line in the snapshot, rebuild and run.
5. Restore and verify pristine bytes and reestablish the baseline output before changing one active test line only. Rebuild and run.

Use deterministic semantics-preserving edits with unique content per repeat. Save relative patches, verify exactly one line changed and mark comment-only edit scope separately from production fan-out. Keep setup outside timers. Record any retained cache entries from previous stages. Report individual samples, attempted and successful counts, median and range by matched configuration. Label single observations and contaminated trials. Never pool cold and warm or extrapolate a single sample to a fleet.

## Attribution (criteria 1 and 2)

Record monotonic command wall time, OS, CPU model and limits, RAM and limits, Go version, GOOS/GOARCH, CGO, effective sanitized flags, tags, race mode, parallelism, cache sizes and state, load and concurrent build counts at start and finish. Capture peak RSS with units and scope (for example maximum individual child RSS from GNU time, never simultaneous tree memory). Keep raw traces private and publish only allowlisted metadata.

Use a transparent Go -toolexec observer where compatible with host wrappers. Preserve tool identity probes, arguments, streams and status. Record actual compile and link intervals and package/target variants, including test main and GOOS/GOARCH/CGO target identity for link matching. Merge overlapping intervals within each class for elapsed time and label summed tool work separately. Report instrumentation overhead through an uninstrumented matched control. Do not sum overlapping durations into wall time. Use only attributable wrapper events or owned waiter observations for compiler lock delay. Flag sampled bounds, unresolved wrapper wait inside tool intervals and missing or ambiguous observations explicitly. Host lock counts alone cannot time a command. Missing instrumentation or ambiguous target matches yield unknown with a reason, never zero.

Compare observed compiler invocations with the unchanged control. List observed rebuilt packages by variant and scope, including actual edit invalidations, separately from cache misses inferred from differing inputs and potential reverse consumers. Use scripts/go-cache-variants.py parsing and variant helpers and a matching go list inventory including test imports for potential consumers. Keep export probes outside timed runs since they can compile. Follow the reverse traversal in .github/scripts/ci-dependencies.py, label host and tag boundaries, and flag incomplete graphs. A consumer outside the measured command has unknown rebuild status. A test-only edit affects the test variant without establishing production fan-out.

## Fixtures, development and CI (criterion 3)

Time make -C apps/backend build-e2e-delivery-fixture and build-e2e-send-now-fixture separately with independent cold and warm caches. Record the selected recipe and verify each output lists the intended fixture. Delivery builds lifecycle tests. Send-now selects production files, the leak guard and fixture on Unix and the package on native Windows.

Inspect build-dev with make -n and record actual helper commands by host. Compare repeated fixed BUILD_TIME builds with a warm same-timestamp repeat before a changed timestamp alone, holding revision, version, output and cache constant. Require successful commands and all expected outputs; preserve failure evidence and report missing or ambiguous link matches as unknown with reasons. Record executed links and output digests per binary. Separate native agentctl from the additional linux/amd64 helper on other hosts by target identity. Label dry runs as projections.

Use .github/scripts/ci-efficiency.py attempt semantics and verified workflow dependencies for ready-to-start delay. Keep job creation, prerequisite completion, runner start, restore, build, lint and save separate. Compare cache-go logs and go-cache-identity.mjs inputs by revision, family, exact or fallback key, toolchain, recipe, configuration and writer eligibility. Missing producer history cannot prove eviction. Preserve unavailable evidence and source links. Rank follow-ups by observed repeat cost and frequency where known, with uncertainty, risks and a falsifying experiment for each. Keep projected savings separate.
