# Windows Vet investigation evidence

Collected 2026-12-22 at revision `9a08c8c6cb0`.

## Hosted history (measured)

Source: the `Backend (windows, compile)` job in the latest 400 Backend Tests
runs. 208 distinct Vet executions, 2026-12-19 13:28Z to 2026-12-22 18:32Z.

| Measure | Value |
| --- | --- |
| Successful Vet, median / p75 / p90 / max | 15.9 / 42.9 / 58.8 / 86.1 min |
| Successful Vet over 2 min that exceeded 30 min | 48 of 135 |
| Unsuccessful executions at 85 min or more | 11 |
| Total Vet runner time | 106.7 h |
| Time beyond 20 min per execution | 53.6 h |

- Slow runs predate the batching added by #6054 on 2026-12-21.
- All runs used image `windows-2025-vs2026` 20261213.340.1.
- Exact cache hits occur in both fast and slow runs. Cache is not the cause.
- The same commit varied by runner: run 50663108178 took 86 then 20 min, run
  51092265737 took 87 (cancelled) then 18 min, run 50617269310 took 86
  (cancelled) then 12 min.
- PR #6093: [attempt 1](https://github.com/kdlbs/kandev/actions/runs/51108521591/job/157827729195)
  was cancelled after 87 min. [Attempt 2](https://github.com/kdlbs/kandev/actions/runs/51108521591/job/157909594663)
  was cancelled after 60 min without finishing.
- PR #6084: [passed](https://github.com/kdlbs/kandev/actions/runs/51106268309/job/157820232474)
  after 63 min.
- PR #6054: [failed](https://github.com/kdlbs/kandev/actions/runs/50848291409/job/156939509349)
  with `compile: writing output: ... There is not enough space on the disk`.

## Compiler cost (measured on Linux, Go 1.26.0)

| Measurement | Peak memory | Time |
| --- | --- | --- |
| `internal/orchestrator` test compile, default flags, 4 processors | 17.5 GiB | 83 s |
| Same, `-dwarf=false` | 13.1 GiB | 75 s |
| Same, `-N -l` | 14.1 GiB | 78 s |
| Same, `-N -l -dwarf=false` | 11.9 GiB | 70 s |
| Same, `-N -l -dwarf=false`, `GOGC=50` | 9.9 GiB | 80 s |
| 80 one-line types embedding the task repository | 11.7 GiB | 66 s |
| 80 types embedding a 150-method interface | 0.6 GiB | 3 s |

The package holds 992 files and 337,571 lines, 218,059 of them in tests. The
compiler produced 452,002 functions. 91 types each carried about 2,048 method
symbols. A later source scan found 86 declarations that embed the concrete
repository, with 116 override methods under 63 names and 111 construction sites.

## Whole-module Vet (measured on a shared Linux host)

Native target, `GOMAXPROCS=4`, `-p=2`, module packages compiled fresh. The host
was loaded, so wall times are approximate.

| Configuration | Wall | Peak compile memory | Peak scratch |
| --- | --- | --- | --- |
| Current flags, one invocation | 528 s | 17.0 GiB | 2.6 GiB |
| Proposed flags and `GOGC=50` | 334 s | 9.9 GiB | 2.0 GiB |

## Effect of removing the embeddings (measured)

A throwaway copy replaced all 86 embedded repository fields with named fields
and patched call sites only until the package type-checked. The tests were not
run. Peak memory covers this compile process only, on four processors.

| Compile | Go 1.26.0 | Go 1.27.5 |
| --- | --- | --- |
| Orchestrator production code alone | 0.9 GiB, 7 s | not measured |
| Test package without the embeddings, default flags | 4.4 GiB, 29 s | 4.2 GiB, 24 s |
| Same, proposed flags and `GOGC=50` | 2.3 GiB, 21 s | not measured |
| 20 one-line types embedding the repository | 3.2 GiB, 14 s | 3.4 GiB, 14 s |

The earlier tables read peak memory from a log shared by all tasks on the host.
Values confirmed by a separate compile are 17.5 GiB and 9.9 GiB.

## Go 1.27.5 compatibility (partial)

| Check | Result |
| --- | --- |
| Vet reproduction above, without extra flags | finding reported |
| golangci-lint 2.9.0 on a Go 1.27 module | refuses to run |
| golangci-lint 2.16.0 on a small Go 1.27 module | runs |
| go-licenses 1.6.0 on `cmd/agentctl` | same 209 rows as with Go 1.26.0 |
| Whole-module vet, tests, build, desktop, release | not checked |

The CI base image publishes on pushes to `main` and on manual dispatch. A manual
dispatch also moves the shared `build-latest` tag for every pull request.

## Dropped findings (reproduced)

Module: package `a` imports package `b`, and `b` has a `printf` error.

| Sequence with an empty cache | Result |
| --- | --- |
| `go vet ./b` | fails |
| `go vet ./a`, then `go vet ./b` | both pass |
| then `go vet ./...` | passes |
| then `go vet -gcflags=<proposed> ./...` | fails |
| `go vet -gcflags=<proposed> ./a`, then `./b` | both pass |

Applying the current 24-package batch order to the Windows dependency graph
gives 71 of 476 packages whose findings are dropped. One of them,
`internal/common/filelock`, has Windows-specific source. This count is derived
from the graph and the reproduced behavior, not from injected errors.

## Not established

- No runner telemetry exists. Paging on slow runners is inferred from the
  17.5 GiB peak against 16 GiB of memory, and from the rerun variance.
- The disk failure is consistent with paging and build output on one drive,
  but the log does not show which used the space.
- No proposed configuration has run on a Windows runner.

## After the change (Linux, local)

The type checker found 90 embedding doubles, four more than the source scan.
The converted orchestrator test package compiles at a 3.88 GiB peak with default
flags (17.5 GiB before) and passes. Hosted Windows: Vet took 331 s with no compile cache (run 51172003767) and 166 s
with one (run 51185457465), against a 15.9 min median before. Free memory in the
one-minute samples stayed at 9.8 GiB or more. Samples can miss the peak.
