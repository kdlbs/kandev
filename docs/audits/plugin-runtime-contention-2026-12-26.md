# Plugin delivery and session contention · 26 December 2026

[R16](https://github.com/kdlbs/kandev/issues/6225) for [the workbench epic](https://github.com/kdlbs/kandev/issues/6215), measured at `0170b587fcf73d23953a15ae5f0cc3ae21c82a30` with the [provisional lifecycle audit](../decisions/2026-12-25-plugin-replacement-boundaries.md).

**Investigate SQLite writer occupancy first.** With eight durable streams, task creation p95 reached 88–235 ms across three runs. An unrelated settings edit slowed too. This happened without a plugin in the workload. Separate plugin tests show where slow consumers wait, drop events or disconnect. They cannot establish agent responsiveness during a plugin stall.

## Shared writer

The [HTTP benchmark](../../apps/backend/internal/task/handlers/task_create_contention_bench_test.go) uses [temporary SQLite files and production pools](../../apps/backend/internal/task/handlers/task_create_contention_fixture_test.go). Each run warms up with five creates, then makes 300 serial requests with agent start requested and provider launch stubbed. A separate worker changes a task color every ten creates. Each session offers a synthetic “stream event” message chunk every 10 ms, projects in pairs and runs an acknowledgement worker every 20 ms. The fixture queue holds 8,192 events per stream.

Each cell is the median of three run statistics. Percentiles are per run. Creates/s is 1 billion divided by ns/op.

For eight streams, the three `create_p95_ms` values in run order were 234.9, 178.6 and 87.52 ms. The summary rounds the minimum and maximum to 88–235 ms. The table shows the median of 178.6 ms.

| Streams | Creates/s | Create p50 / p95 / p99 (ms) | Color p95 (ms) | Offered / projected per second | Projected in window |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 0 | 265.4 | 2.89 / 5.16 / 20.81 | 0.77 | 0 / 0 | N/A |
| 4 | 122.9 | 6.89 / 28.59 / 31.62 | 2.83 | 399.1 / 398.2 | 99.68% |
| 8 | 14.3 | 57.42 / 178.6 / 222.9 | 34.45 | 799.9 / 777.0 | 97.13% |

| Streams | Writer pool waits | Summed wait (s) | Allocated kB/create | Allocations/create |
| ---: | ---: | ---: | ---: | ---: |
| 0 | 50 | 0.0085 | 349 | 5,623 |
| 4 | 896 | 3.55 | 503 | 8,518 |
| 8 | 10,178 | 155.1 | 2,911 | 54,551 |

Pool wait sums concurrent callers and can exceed elapsed time. It measures connection acquisition. SQLite busy time and individual transaction duration remain unknown. Allocation totals include all concurrent work divided by creates. Slower runs admit more chunks over the same 300 requests.

All nine runs passed the original checks, including load and timely projection thresholds for active streams. No queue drops, stream, acknowledgement or color errors were reported. The slowest run projected 28,956 of 31,696 offers (91.36%) by cutoff. The remaining 2,740 missed the window. Their eventual disposition is unknown. Eight-stream throughput varied from 7.6 to 28.8 creates/s on this shared host.

A separate four-stream profile attributed 3.16 cumulative blocked seconds to `database/sql.(*DB).conn` and 1.99 seconds to the durable receive/project path. Stacks overlap. SQLite statement preparation accounted for 0.93 of 2.38 sampled CPU seconds including setup. Neither profile isolates a specific query.

## Event delivery and overload

The following rates include process startup, fixture construction, assertions and cleanup. Each row uses the median elapsed time of five processes, divided by repetitions. Different fixtures prevent a direct fan-out cost comparison. The slow handler deliberately sleeps from 5 to 0.1 ms per event in descending order.

| Package and test (omit Test prefix) | Repetitions/process | Mean time per case in median run | Cases or publishes per second |
| --- | ---: | ---: | ---: |
| events/bus · MemoryEventBus_MessageOrdering | 500 | 438 µs | 228,490 publishes (100/case) |
| events/bus · MemoryEventBus_MultipleSubscribers | 3,000 | 28.2 µs | 35,473 publishes (three callbacks each) |
| events/bus · MemoryEventBus_MessageOrderingWithSlowHandler | 3 | 161 ms | 310 publishes (50/case) |
| plugins/delivery · Deliverer_DeliversOnMatchingEvent | 1,000 | 32.7 µs | 30,619 cases |
| plugins/delivery · Deliverer_RefreshReturnsPromptlyDuringInFlightDelivery | 1,000 | 38.3 µs | 26,093 cases |
| plugins/webapp · EventHubDisconnectsSlowSubscriberWithoutBlockingPublish | 1,000 | 30.0 µs | 33,307 cases |

- The [memory bus](../../apps/backend/internal/events/bus/memory.go) releases its subscription lock before invoking handlers synchronously. A sleeping callback still delays its publisher. The [plugin deliverer](../../apps/backend/internal/plugins/delivery/deliverer.go) enqueues work for a sequential worker per plugin. Its default 100-entry live queue rejects incoming events when full by inspection. These tests did not saturate that queue.
- With fake transport, a second delivery waited through a 150 ms hold. Removal canceled the blocked attempt despite its 30 s timeout. Retry success, exhaustion and session suffix filtering passed. With a two-entry error buffer, three events yielded one eviction and ordered replay of update and delete. The separate webapp hub disconnected a subscriber on its second publish with one slot.
- Across three [disable](../../apps/backend/internal/plugins/service_test.go) and [discovery](../../apps/backend/internal/plugins/repository_provider_discovery_test.go) runs, the block profile recorded 301 ms in the dispatch write lock and 902 ms in context-aware read acquisition. The tests impose a 100 ms hold and two 150 ms deadlines per run. Disable waited for release and discovery honored cancellation and deadlines.
- Separate heap snapshots after 100 and 10,000 in-flight removal cases showed 83,640 and 203,832 live Go bytes process-wide, including 24,000 and 26,960 cumulative bytes under the worker run stack. Each case recreates the fixture. Two snapshots cannot establish leak freedom or predict retained resources across live bundle reloads.
- Agent event count and byte limits rejected excess input and dequeue restored byte capacity. [WebSocket tests](../../apps/backend/internal/gateway/websocket/client_send_queue_test.go) preserved control responses under stream backlog, kept the latest replaceable update, bounded noisy sessions and rotated sessions. Control and semantic barrier overflow closed the connection.

## Reproduction

Linux amd64, Ryzen 5 7640HS, Go 1.26.0, shared machine with other activity including compilation. Run from `apps/backend` with private scratch. Keep profiles and logs local. Use the same filesystem for SQLite when comparing runs.

```sh
umask 077
p=$(mktemp -d)
export GOMAXPROCS=2
unset KANDEV_TEST_POSTGRES_DSN
go test -trimpath -c -o "$p/task.test" ./internal/task/handlers
"$p/task.test" -test.run '^TestTaskCreateContentionFixture$'
bench='^BenchmarkTaskCreateContention$/final/start_agent=true'
"$p/task.test" -test.run '^$' -test.bench "$bench" -test.benchtime 300x -test.benchmem -test.count 3
"$p/task.test" -test.run '^$' -test.bench "$bench/sessions_4$" -test.benchtime 300x \
  -test.blockprofile="$p/dbblock" -test.cpuprofile="$p/dbcpu"
for pkg in events/bus plugins/delivery plugins/webapp plugins gateway/websocket; do
  go test -trimpath -c -o "$p/${pkg##*/}.test" "./internal/$pkg" || exit 1
done
"$p/plugins.test" -test.run '^Test(ServiceDispatchLeaseBlocksDisableUntilRequestCompletes|DiscoverRepositoryProvidersHonorsCancellationDuringDispatchLease)$' -test.count 3 -test.blockprofile="$p/locks"
"$p/delivery.test" -test.run '^TestDeliverer_(SequentialPerPlugin|RetriesOnErrorThenSucceeds|GivesUpAfterAllRetries|RingBufferOverflowDropsOldest|RefreshReturnsPromptlyDuringInFlightDelivery|WrongSessionSuffixNotDelivered)$'
"$p/websocket.test" -test.run '^TestClient_(ControlResponseIsNotBlockedByStreamBacklog|ControlOverflowClosesConnection|ReplaceableSessionMessageKeepsLatestFrame|ReplaceableQueueRoundRobinsSessions|ReplaceableQueueBoundsNoisySessionOnly|SemanticBarrierOverflowClosesConnection)$'
go test -trimpath ./internal/agent/runtime/agentctl -run '^TestAgentEventQueue' -count=1
```

For each timing row, use the package basename binary with `-test.run '^TestNAME$' -test.count N` replacing NAME and N from the table. Time each process with a monotonic clock and capture both output streams. Check exit status and PASS. For heap snapshots repeat the removal row once each at 100 and 10,000 with `-test.memprofile=FILE -test.memprofilerate=1`. Inspect with `go tool pprof -top -cum BINARY PROFILE` and select `-sample_index=inuse_space -nodefraction=0` for heap.

## Next experiments

1. Trace writer hold time and statement preparation by operation. Compare reuse of frequently prepared statements and bounded batch sizes separately against the same workload. Preserve transaction boundaries, ordering, durability barriers, readback and delivery checks. Repeat on a quiet host before setting budgets.
2. Keep slow work off the synchronous publish path. Measure per-plugin queue depth, oldest age and loss under a stalled real transport alongside task creation and agent stop/recovery. Reconcile missed durable changes from authoritative state. Coalesce only replaceable UI updates. A larger queue or external broker has no demonstrated benefit here.
3. Exercise reconnect gaps and repeated activation in one live process. Track subscriptions, heap, subprocesses and desktop and phone interaction latency. Browser rendering, real provider startup, remote execution, PostgreSQL and full lifecycle isolation remain unmeasured.
