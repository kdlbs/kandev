# Speed-first measurement protocol

> **Status:** The comparison driver (order 06) was cancelled and is not part of this change. The sections below describe the withdrawn proposal for reference. No command in this file is provided by this repository.

The user asked for a substantially shorter test. The previous five-to-eight-hour
protocol, separate calibration phase, rate pilot, multi-cell matrix, 100/s load,
10,000 observations and p99 requirement are superseded. No foreground slowdown
margin has been chosen. The following is an implementation proposal, not measured
evidence or a claim that small differences are safe.

## Integrated comparison

Order 06 owned an opt-in Linux driver and managed fixed workload; it was cancelled. Use one fixed,
scripted workload with a few mock sessions and a fixed set of turns. Record its
configuration and identity before comparing; exercise actual user-visible work and
verify ordered, exactly-once readback and errors. Do not invent per-event
acknowledgments or treat buffered chunks as independent events.

Use the same toolchain, debug settings, workload, fixtures and startup conditions
for both variants. Record the pre-change baseline revision and source digests;
include untracked candidate sources. Overlay only compatible test instrumentation
on the baseline, never candidate production code. Before candidate runs, execute
one baseline-versus-baseline pair with independently started instances and report
its differences as a noise indication, not as a calibration or proof of stability.
Then run five baseline/candidate pairs, alternating order. Preserve every result,
including failures; never retry until a favorable outcome or discard outliers.

For each run record workload completion time, backend and agentctl process CPU
seconds, peak and settled process-tree memory, readback correctness and errors.
The current fixture samples process-tree RSS every 250 ms and reports its sampled
peak; settled RSS is the sample two seconds after all turns and readback finish,
not a claim that memory has reached a long-term steady state. CPU covers the
workload and readback, excluding that fixed idle interval. Missing helper processes
or changing process identities invalidate the run.
Report each paired difference, median and range, along with the baseline-pair
variation and host load/pressure. Do not calculate p99 from these runs or equate
one observed baseline pair with a confidence interval. A small or inconsistent
difference relative to observed spread is inconclusive; a single noise pair cannot
establish a reliable bound. Report observed improvements or regressions as such,
with their limits. Any correctness failure fails the comparison. A short run cannot
establish 1% non-inferiority or justify a claim of no slowdown.

As an engineering target for the new tool, use a **30-minute hard cap**, including
builds, startup, all 12 workload runs, analysis and cleanup. This is a proposed
budget, not a user-selected time limit. Enforce per-process deadlines as well as
the overall deadline; reserve cleanup time and fail clearly if the work cannot
finish without extending the cap. A timeout, missing measurement, uneven or busy
host, or incomplete readback is not a pass. Do not automatically retry.

## Host and isolation

The user offered a Linux VM for bounded analysis while their live Kandev instance
runs. Use it only when idle enough for meaningful measurements. Acquire its
advisory lock before work; if busy, stop and report inconclusive. Use a single
owned scratch directory, separate HOME, Go cache and ports, low-priority builds,
and remove owned files afterwards. A command may signal its own newly created
process group while its unreaped session leader reserves the group ID; that group
cannot contain the existing instance. For processes that escaped the group, signal
only a rechecked pidfd whose executable is inside the owned scratch directory.
Never stop or inspect credentials of the live instance. Release the lock after cleanup. Do not record its address in
repository documents. Availability and workload authorization are not evidence of
quiet conditions. macOS cannot provide the required Linux `/proc` CPU measurements.

For host admission, the proposed driver treats one-minute load at or above 75% of
the available CPU count or Linux CPU pressure `some avg10` at or above 5% as busy.
Record both observations before and after runs; missing values or a busy host are
inconclusive. These fixed operating thresholds are not a performance acceptance
margin and cannot establish that the host is otherwise quiet.

Orders 02/03 also require a disposable PostgreSQL DSN with schema creation rights.
Reuse `openIsolatedPostgresMultiConn`, delete only owned schemas and fail explicitly
if the DSN is missing. Do not log it.

## Consumer measurements

Consumer fixtures are opt-in under `runtimeperf`, use exact selectors and bounded
contexts, and do not run in ordinary or race suites. Use five alternating pairs per
predeclared relevant cell with a brief warm-up and a fixed one-second measurement window;
record completed operations, elapsed/CPU cost, allocations and applicable SQL or
decode counters. Prefer a few minutes per fixture and enforce a five-minute internal
cap with `-timeout=7m` for cleanup. Missing minimum work or deadline expiry is
inconclusive. Do not silently extend the run or choose cells after seeing results.

Sleep and monitoring fixtures run their real consumers with real repositories and
fixed populated inventories; repository-only measurements are supplementary.
Compression starts with discovery and compares a specific candidate only when
justified. Plugin installation compares complete `InstallFromURL` pipelines with
local fixtures, validation and cleanup, not only archive extraction. Keep the
number of declared cells small enough to fit the budget; report a timeout instead
of dropping a cell. Optional GC measurements must distinguish unavailable from zero.

## Interpretation and acceptance

Report target-work, foreground workload and memory separately. No memory-only
saving justifies an observed runtime regression. The user's speed-first instruction
does not specify a numerical non-inferiority margin; do not infer one from noise or
use the formerly proposed 1%. Without a selected margin and sufficiently sensitive
measurements, do not claim formal non-inferiority or close any gate that requires
it. Correctness evidence and clearly described exploratory results can still be
recorded. A measured no-change disposition is valid only when its required trial was
actually run; missing evidence is not a passing disposition.

The withdrawn short comparison driver was never validated end to end on Linux. Its process-group cleanup, detached-process checks and resource
sampler must be verified on an idle isolated Linux host before using it against a
host with live work. Deterministic tests and a correctness-only macOS workload run
do not establish that proof. The older `runtime-efficiency.py` is unchanged.

A transient systemd user scope is a promising stronger ownership boundary for
the Linux runner: it can contain descendants that create new sessions, including
those executing system-installed tools. A peer verified that transient user scopes
and cgroup v2 are available on the offered VM. The comparison runner does not yet
use them. Before adopting this approach, verify unique scope ownership, bounded
termination and an empty cgroup after cleanup in an isolated Linux test; prohibit
workloads from launching processes through external daemons that escape the scope.
Check resource-counter availability separately. This observation does not relax
the current restriction on running the unverified comparison beside live work.

Once the Linux isolation check is complete and the operator has acquired the
appropriate VM lock, run from the repository root with a pre-change baseline and a
new output directory outside disposable scratch:

```bash
: "${RUNTIME_PERF_BASE:?Set the recorded pre-change baseline commit}"
: "${RUNTIME_PERF_OUTPUT:?Set a new private results directory}"
python3 scripts/runtime-profiling-performance.py --base "$RUNTIME_PERF_BASE" --candidate working-tree --debug --output "$RUNTIME_PERF_OUTPUT"
```

The output directory persists with measurements and sanitized failure records;
scratch is removed only after owned processes stop. The command returns a nonzero
inconclusive status even when the comparison completes, because no user-selected
non-inferiority margin exists. Its browser dependency is installed in scratch.
