The first focused package invocation used the Sprite's default Go build cache:

```sh
GOMEMLIMIT=4GiB GOMAXPROCS=2 GOGC=50 go test -p 1 -trimpath -tags fts5 \
  ./internal/system/metrics \
  -run 'Test(RemoteMachineFacts|CollectorMachineFactsReadsProcSelfStatus)' \
  -count=1 -v
```

After about seven minutes, the Go command had produced no test output and one
thread was waiting on a cache-file page read. The command was interrupted with
exit 130. Its empty stdout/stderr file is preserved at
`/home/sprite/.cache/kdev-control/runs/remote-review-1218/fix-linux-machine-facts/red.log`.
This was an infrastructure stall, not a test result. The same test was retried
with `GOCACHE=/tmp/remote-review-go-build`; that run completed and recorded the
expected pre-fix failures in `01-red-regression.log`.
