# Linux memory evidence, 2026-12-29

Sanitized results from a disposable instance on a user-provided shared Linux VM
(16 cores, Go 1.26.0, baseline `d21a0236f1`). Raw profiles stay outside the repo.

## Method and limits

Backend and agentctl ran with pprof and the mock agent only, with their own home
and ports. A scratch-only signal handler wrote heap profiles and memory statistics.
The repository was a copy of this tree (about 42,000 files), one worktree per
session. Each turn sent six 300-row shell results and one 100-row message.
Sessions ran turns one at a time. The host carried other live work (load 7-13),
so timings are indicative and this is not acceptance evidence. The mock agent is
not a real agent. No profile was taken from the user's live instance.

## Memory by phase (anonymous MiB)

| Phase | Backend | Agentctl |
| --- | --- | --- |
| Started, no sessions | 134 | 19 |
| One session | 87 | 86 |
| Eight sessions, fresh | 128 | 277 |
| After 8 turns per session | 209 | 337 |
| Two minutes idle | 185 | 187 |

This is one run. The user's live instance showed the same order of magnitude
(backend about 516 MiB resident, agentctl about 765 MiB with about 16 shells),
but its memory is not attributed.

## Retained heap after turns, eight sessions

| Process and owner | MiB | Note |
| --- | --- | --- |
| Backend total | 68 | |
| `newStreamEventProcessor` | 46 | 4096-slot value channel, about 5.8 MiB per session |
| Agentctl total | 141 | |
| Workspace file lists (`getFileListClass`, `filterFileList`) | 59 | about 7 MiB per session; two slices per tracker |
| ACP SDK `newConnection` | 24 | notification queue, about 3 MiB per session |
| ACP adapter `NewAdapter` | 8 | notification queue |
| tiktoken vocabulary | 5 | once per process |

## Allocation churn over 64 turns

- Agentctl allocated 13.2 GiB, about 200 MiB per turn. `bytes.growSlice` while
  capturing subprocess output was 4.8 GiB. Turn checkpoint capture
  (`safeTurnCheckpointPath`, `missingTurnCheckpointIndexEntry`,
  `turnCheckpointOutputWithInput`) was the largest application path.
- Backend allocated 4.6 GiB. `unmarshalSessionJSON` was 1.3 GiB (29%), reached
  through many `GetTaskSession` callers on turn and stream events.
- Backend startup allocates 64 MiB in `auth.NewService` to hash a fixed
  timing-equalizer password.
- Idle allocation over two minutes was about 7 MiB in agentctl: no idle churn
  in this unfocused workload.

## Checkpoint parsing benchmark, real 42,000-file index

| Operation | Time | Allocations |
| --- | --- | --- |
| `turnCheckpointFlaggedPaths` | 11-12 ms | 83,255 |
| `preserveMissingTurnCheckpointEntries` | 14-15 ms | 167,405 |
| `safeTurnCheckpointPath` over all entries | 11 ms | 83,254 |
| Allocation-free prototype check | 1.1 ms | 0 |
| `git ls-files -v -z` | 9 ms | 8 MiB output |
| `git ls-files -v --stage -z` | 16 ms | 17 MiB output |

The prototype is not equivalent: it rejects any `..` segment and ignores Windows
separators. It shows the available gain, not the implementation.

## Streaming workload, CPU profile

Second run on the same VM: four sessions, six turns each, 300 small messages and
five shell results per turn, small repository. 60 s profiles; host load 5-14.
The turns took 15 s. Backend used 14.1 CPU seconds, agentctl 6.

- 27% of backend CPU was `sqlite3_prepare_v2`, combining reads and writes. This
  is an upper bound on the opportunity, not a measured cache saving. About half
  of backend CPU was in SQLite paths.
- The bus published about 3,700 events across 186 subscription patterns.
  Text chunks coalesce before reaching it. `session_mcp_status.updated.*` was the
  largest non-stream family (600); whether those are redundant is not examined.
- Queue hand-off did not appear among the significant CPU costs.

## Statement reuse

| SELECT experiment | Baseline | Reused |
| --- | --- | --- |
| Real session query on VM, go-sqlite3 v1.14.33, `db.QueryContext` versus `db.Prepare` | 63-83 us, 236 allocs | 23-27 us, 234 allocs |
| Synthetic four-table join on macOS, v1.14.55 driver cache 0 versus 128 | 45-47 us, 74 allocs | 4.5 us, 8 allocs |

The first uses an explicit prepared handle, not the driver's cache. Its benchmark
was on the test database at `~/.cache/kandev-perf-ceb6d8b4/scripts/zz_stmt_bench_test.go`.
The second is a synthetic SELECT in a deleted standalone module with foreign keys
unset; it is not Kandev's schema or DSN. Size 128 was arbitrary. Neither demonstrates
writer benefit. v1.14.55 caches read-only statements; it caches write statements only
while foreign keys are off. Kandev enables foreign keys for both pools. v1.14.33 bundles SQLite 3.51.1 and v1.14.55 bundles SQLite 3.55.0, according
to their bundled headers. The upgrade, its engine behavior changes, and cache sizing
have not been validated in Kandev.

## Queue and publish microbenchmarks, VM

| Design | Per event | Allocations | Per-session setup |
| --- | --- | --- | --- |
| Stream hand-off today (value channel, `accepted` channel) | 171-178 ns | 112 B, 1 | 6.1 MB, 130-320 us |
| Value channel, no `accepted` channel | 117-124 ns | 0 | 6.1 MB |
| Pointer channel | 320-356 ns | 1,536 B, 1 | 33 KB, 1.4 us |
| Pooled pointer model without admission handshake | 112-117 ns | 0 | 33 KB, 1.4 us |
| ACP notification channel, 131,072 slots | 44-45 ns | 0 | 3.1 MB, 55-195 us |
| Bounded queue that grows on demand | 24-27 ns | 0 | small, not measured |
| Bus publish today | 4.5-5.1 us | 416 B, 6 | |
| Exact-subject index plus wildcard list | 0.34-0.37 us | 0 | |

One producer and one consumer, no consumer work. The pooled pointer model omits
the admission handshake, tracker, cancellation and close handling; it does not
preserve current accounting and is not comparable to the current hand-off. The
growable ACP model is a standalone sketch without byte budgets, draining, shutdown
or close semantics; it has not been tested with the pinned SDK, and no fork change
or version exists. A plain pointer change was slower in this model.

A later standalone Mac model retained the admission handshake using a pooled
slot with a buffered token. Across eight noisy runs the current model took
363-544 ns and the pooled-token model 400-721 ns per event, with allocations
falling from 114 B to 2 B per event. This uses a stand-in tracker and event, not
the real processor, and does not test a full queue, cancellation or close. It
does not establish a speed gain or rule out a regression. Pointer-slot construction
indicated about 33 KB instead of 6.1 MB for the idle stream queue; retained pool
memory remains unmeasured. At the observed publish rate the bus index would save
about 0.1% of backend CPU.
