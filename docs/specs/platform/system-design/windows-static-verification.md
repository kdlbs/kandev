---
status: current
system: platform
created: 2026-12-22
requirements:
  - REQ-PLATFORM-WINDOWS-VET-001
  - REQ-PLATFORM-WINDOWS-VET-002
  - REQ-PLATFORM-WINDOWS-VET-003
---

# Windows static verification system design

## Purpose and boundaries

This design covers the `Vet` step of the `compile` member of `test-windows` in
`.github/workflows/backend-tests.yml`, and the orchestrator test doubles that
determine its cost. `go build ./...`, the other Windows suites, the Linux jobs,
and the required aggregate keep their current behavior.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-PLATFORM-WINDOWS-VET-001` | [Invocation](#invocation), [Cached results](#cached-results) |
| `REQ-PLATFORM-WINDOWS-VET-002` | [Invocation](#invocation), [Repository doubles](#repository-doubles) |
| `REQ-PLATFORM-WINDOWS-VET-003` | [Observability](#observability) |

## Cost model

Vet analysis is cheap. Compiling test variants dominates. The compiler creates
forwarding methods for every type that embeds another type. The task repository
has 1,023 methods, so each embedding type costs about 150 MB of compiler memory.
Orchestrator tests held 90 such types in one package.

## Components and responsibilities

### Invocation

The step runs one command over the whole module, with `GOTMPDIR` on the runner
temporary drive and `GOGC=50`:

```bash
go vet -p=2 \
  -gcflags="github.com/kandev/kandev/...=-N -l -dwarf=false" \
  -debug-actiongraph="$RUNNER_TEMP/vet-actions.json" \
  ./...
```

The compiler flags drop optimization, inlining, and debug information from
module packages. Vet reads source and type information, so its checks and build
constraints do not change. Third-party packages keep the build cache entries of
`go build ./...`.

### Cached results

Go 1.26.0 replays a dependency-only vet result for a later direct analysis of
the same package ([golang/go#81757](https://github.com/golang/go/issues/81757),
fixed in Go 1.26.9). A dependency-only result holds no findings. Therefore:

- Name every module package in one invocation, so none is dependency-only.
- Do not split Vet into package batches while the toolchain is older than
  1.26.9.
- The compiler flags change the cache identity of every module package, so
  results written by earlier batched runs are never replayed.

### Repository doubles

`internal/orchestrator` test files declare one type, `repoDouble`, that embeds
the task repository. It forwards each overridable method to an override value
when that value implements the method, and to the repository otherwise.

Each former double is a plain struct that holds the repository in a named field
and declares only its own methods. Its method set stays private to the
override. `repoDouble` exposes the complete repository method set, so optional
capability probes on the service repository behave as before.

The constructor rejects an override whose exported method is absent from
`repoDouble` or has a different signature. Without this check, a renamed method
would silently stop being injected.

A test parses the package test files and fails when any struct other than
`repoDouble` embeds the concrete repository. Doubles that embed a narrow
repository interface remain allowed, because their cost is small.

## Data and contracts

No runtime model, API, or persisted data changes. The job name, step name,
matrix, cache key layout, and aggregate `needs` list are unchanged.

## Control flow

1. Print the runner resource line.
2. Start the background sampler.
3. Run Vet.
4. Stop the sampler, print the timing summary, and return the Vet exit status.

## Failure and recovery

A Vet finding or compile error fails the step with its original status. Sampler
and summary errors are reported as warnings only. A cancelled step keeps the
samples already written to the log.

## Persistence

The existing daily Windows compile cache now also holds the unoptimized module
packages. No migration is needed. The first run after adoption compiles them.

## Security

The step needs no new permissions or secrets. The action graph stays on the
runner and is not uploaded, because it contains command lines and paths.

## Observability

`.github/scripts/ci-windows-vet-sample.ps1` prints one line per minute: free
physical memory, page file use, free space per drive, and the largest compiler
process with its package. `.github/scripts/ci-go-action-timings.py` reads the
action graph and prints the slowest packages. It prints the count of packages
analyzed only after a successful Vet, because Go also records times for actions
that a failure skipped. Both names match the existing `.github/scripts/ci-*` change filter.

## Alternatives considered

| Alternative | Reason not chosen |
| --- | --- |
| Tune batch size or `-p` | The slowdown predates batching, and batching drops findings. |
| Vet on Linux with `GOOS=windows` | Linux runners have the same memory, so the cost must be fixed first. It also needs a cgo cross compiler and an equivalence proof. |
| Compiler flags only | Peak memory stays near 10 GiB and grows with each new double. |
| Split the orchestrator package | Production code alone compiles in 0.9 GiB, and tests without the embeddings in 4.4 GiB. A split would export internals for little gain. |
| Upgrade Go only | Go 1.27.5 fixes the cached findings but uses about the same memory. It also changes the linter, images and releases, so it is a separate change. |
| Remove Windows Vet as redundant | Linux lint covers changed lines with Linux constraints, and `go test` runs a subset of checks. Neither covers Windows files fully. |

## Related decisions

None. The embedding rule is local to the orchestrator test package.
