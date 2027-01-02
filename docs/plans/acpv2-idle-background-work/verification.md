# ACP v2 idle-accounting verification

Revision: base `e1792bef62` plus the branch production, test, and documentation
changes, including execution-rotation, identity-less, work-ID-alias,
pre-registration, and publication regression cases.

## Focused scenario checks

From the repository root. All commands exited 0.

```text
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^TestACPv2TerminalShellObservationAllowsIdleSuspension$' -count=1)
ok  	github.com/kandev/kandev/internal/orchestrator	1.322s

(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^(TestACPv2TerminalObservationRetiresOnlyMatchingWork|TestACPv2TerminalObservationPublishesActivityAndSubagentCount|TestACPv2TerminalObservationMatchesSourceCallWhenWorkIDDiffers)$' -count=1)
ok  	github.com/kandev/kandev/internal/orchestrator	1.092s

(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^(TestACPv2TerminalObservationClearsAccountingWhenRecordUnchanged|TestACPv2TerminalObservationRespectsExecutionScope|TestACPv2TerminalObservationWithoutIdentityDoesNotRetireOldest|TestACPv2TerminalObservationBeforeLaunchCompletionDoesNotStick|TestACPv2CompletionIdentityDoesNotBlockSuccessorExecution|TestACPv2TerminalObservationBeforeLaunchRegistrationBlocksWorkID|TestACPv2MatchedCompletionAllowsNewRunWithReusedWorkID)$' -count=1)
ok  	github.com/kandev/kandev/internal/orchestrator	1.112s

(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^(TestCodexACPv2ReplayShellExitClearsBackgroundAccounting|TestACPv2UnknownSubagentObservationKeepsAccounting)$' -count=1)
ok  	github.com/kandev/kandev/internal/orchestrator	1.090s

(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^(TestClaudeBackgroundTerminalExitRetiresExactAccounting|TestBackgroundCompletion_.*|TestCodexReplayExitDelivery)$' -count=1)
ok  	github.com/kandev/kandev/internal/orchestrator	1.135s
```

Before the production change, the new ACP v2 regression cases failed because
the terminal observation did not clear the in-memory registration.

## Package and race checks

- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -count=1)`
  passed after the production change (`ok 308.006s`).
- `(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/orchestrator -count=1)`
  passed after the production change (`ok 389.788s`).
- `(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/orchestrator -run 'TestACPv2Terminal|TestACPv2Unknown|TestCodexACPv2Replay' -count=1)`
  passed after the final regression additions (`ok 2.958s`).
- `(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agentctl/server/adapter/transport/acpv2 -run 'TestWire.*Background|TestWireClaudeExitBeforeListing|TestWireTerminalExit' -count=1)`
  passed (`ok 2.417s`).

## Static and documentation checks

- `bash scripts/lint-go-changed` on the changed Go files with golangci-lint
  v2.9.0: `0 issues.`
- `python3 scripts/list-docs.py validate`: validated 554 decisions and 2621
  specifications.
- `python3 scripts/lint-spec-files.py --all`: all specification files passed.
- `git diff --check`: passed.

## Limits

- The full `internal/agent/runtime/lifecycle` package suite was attempted on
  macOS but hit the default 10-minute timeout (`601.224s`). Its production code
  does not import `internal/orchestrator`, and its test suite only imports the
  unchanged `internal/orchestrator/messagequeue` package; no lifecycle files
  changed in this PR.
- No live ACP server or desktop UI was exercised; the assertions cover the
  provider-observation-to-orchestrator accounting and publication path.
