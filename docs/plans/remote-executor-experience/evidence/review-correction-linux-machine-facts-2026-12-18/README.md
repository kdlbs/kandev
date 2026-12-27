# Linux machine facts review correction

Finding AC-PLATFORM-REMOTE-METRICS-001.3: the Linux collector read
`/proc/status` instead of `/proc/self/status`, and it discarded `cpuinfo`
entirely when the file exceeded 64 KiB.

The correction reads the current process status and parses a bounded 64 KiB
prefix of `cpuinfo`. Regression fixtures use `proc/self/status`; coverage checks
8 visible CPUs, a tighter `cpu.max` quota of 1.5 CPUs, and retained processor
identity from an oversized `cpuinfo` prefix.

## Checks

The focused package check ran from `apps/backend` with a temporary local Go
cache because the first default-cache attempt stalled in filesystem page I/O.
That first attempt was interrupted after about seven minutes, produced no test
output, and is not a test result. The local-cache red run then failed on the
expected zero CPU counts and missing CPU identity. The green run passed all
four machine fact tests.

```sh
GOCACHE=/tmp/remote-review-go-build GOMEMLIMIT=4GiB GOMAXPROCS=2 GOGC=50 \
  go test -p 1 -trimpath -tags fts5 ./internal/system/metrics \
  -run 'Test(RemoteMachineFacts|CollectorMachineFactsReadsProcSelfStatus)' \
  -count=1 -v
```

`live-collector-probe.go` was run from `apps/backend` with `go run` and the same
resource limits. It printed `Cpus_allowed_list: 0-7` and
`LogicalCPUCount:8`. The host's `/sys/fs/cgroup/cpu.max` was `max 100000`, so
there is no tighter live quota on this Sprite. The 1.5 CPU quota path is covered
by the isolated procfs/cgroup fixture.

## Artifacts

- `00-default-cache-stall.md`: stalled first attempt and its classification.
- `01-red-regression.log`: expected pre-fix failures.
- `02-green-regression.log`: passing focused tests.
- `03-live-linux-collector.log`: actual Sprite collector output.
- `04-go-lint.log`: lint attempt blocked because `golangci-lint` is unavailable.
- `05-gofmt.log`: formatting check and temporary probe cleanup.
- `live-collector-probe.go`: reproducible collector probe source.
