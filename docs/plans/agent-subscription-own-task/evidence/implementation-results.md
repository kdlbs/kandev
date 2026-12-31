# Implementation evidence

Candidate base: `a26fdb844b` with the work-order changes in the working tree.

## no-self-wake

- Before the implementation edit, the focused race test failed: a watcher turn
  changed the admitted cycle, the next sibling cycle was blocked, and own-task
  input and failure events produced four wakes instead of two.
- After the implementation edit,
  `go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run
  'AgentSubscriptionOwnTask|AgentSubscriptionTaskTargetSettledCyclesAndBlockers'`
  passed. It covers watcher turns, a subsequent sibling cycle, admission
  baselines, self events, and the existing external watcher case.
- `go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run
  'AgentSubscription'`: passed.
- After the final test-only additions for existing `needs_input` and `failed`
  admission baselines, `go test -trimpath -tags fts5 -race -count=1
  ./internal/orchestrator -run 'AgentSubscriptionOwnTask'`: passed.
- `bash scripts/lint-go-changed` with all five changed Go files: 0 issues.
- `gofmt -l` on the changed Go files and `git diff --check`: passed.
- `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all`: passed.
- `python3 scripts/plan.py handoff docs/plans/agent-subscription-own-task
  --phase implement --base origin/main --check-format --summary`: action
  `complete`, no diagnostics.

The evaluator excludes a same-task subscriber session when calculating settled
cycles and admission baselines. Task-target event fan-out ignores events from
that subscriber session; other-task and session-target subscriptions retain
their existing behavior.
