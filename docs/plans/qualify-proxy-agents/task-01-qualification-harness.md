---
id: "01-qualification-harness"
title: "Build the isolated qualification harness"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
  - AC-AGENTS-DURABLE-STATE-001.2
  - AC-AGENTS-DURABLE-STATE-001.4
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
---

# Task 01. Build the isolated qualification harness

## Summary

Add a reusable real-process harness behind `KANDEV_PROXY_QUALIFY=1`. Its
fixture and scanner self-tests run without any vendor installation.

## In scope

- Add the `e2e`-tagged `llm_proxy_qualification_test.go` and small fixture
  helpers. Reuse adapter/e2e workspace and process setup. Use
  `process.Manager.SetLLMProxy`, `StartWithGeneration`,
  `InitializeAdapter`, and the production adapter's session and prompt
  methods. Consume normalized events continuously. Synchronize on the
  first text update and terminal event with bounded contexts.
- Construct a trusted typed intent and use the worker-side proxy binding
  seam. Reuse the Core `httptest` pattern with a fixture-only root CA and
  an explicitly scoped test route/dial target. Leave both production route
  registries and destination controls in force. Reuse the authenticated
  A2 hairpin tests for shared transport evidence.
- Add `scripts/qualify-proxy-agents.mjs`. Its `--case <id>` selector
  runs an individual required row. With no selector it attempts the
  matrix and emits per-row outcomes. Prepare vendors and compile the test
  binary before running offline. Prefer npm candidates from the existing
  catalogue or an explicitly staged catalogue. Record the installed
  package and actual executable versions. Use disposable runtime roots,
  bounded timeouts, and Linux namespace isolation or an equivalent
  loopback-only sandbox. Isolate writable roots and keep host logins out
  of the sandbox. Report an unmet isolation prerequisite as incomplete.
- Use a unique upstream key and the actual Hop 1 nonce for each
  generation. For example, read `AgentPID()`'s process environment from
  `/proc` in the same Linux namespace and keep the values in memory.
  Verify that the upstream key stays out of the child process tree.
  Assert the old nonce is rejected by the replacement before upstream
  egress. Keep the fixture's test keys out of fixture frames and logs.
- Inventory all writable roots and scan raw bytes, file names, known
  encoded forms, and records in SQLite and other known stores. Include
  active WAL/SHM or rollback journals before exit, agentctl journals when
  exercised, and raw/normalized debug logs in an enabled debug case.
  Cover native MCP auth locations and check that any credential store
  created by the run stays out of retained state. Report an unreadable
  store or escaped write as incomplete. Scan old home generations before
  removal and require overlay cleanup on normal exit and failed setup.
- Exercise the scanner with synthetic leaks in files and paths, a
  SQLite/WAL fixture, and a nested auth store. Exercise the TLS fixture
  with wrong auth and wrong path as controls. Evidence output includes
  per-stage counts, sanitized failures, and provenance. Raw frames,
  runtime logs, and databases stay in disposable storage.

## Out of scope

- Vendor-specific response behavior, production gate changes, and workflow
  publication.

## Acceptance

- The harness uses the production manager, proxy, and adapters with closed
  backend qualification gates. The fixture accepts only bound routes and
  expected provider requests over trusted TLS.
- The scanner and fixtures reject the leak controls, stale credentials,
  wrong routes, and missing evidence. Setup and cleanup account for each
  writable root and process generation.
- The opt-in runner can use staged vendor inputs without provider access.
  Required skips and incomplete audits produce a failing exit status.

## Verification

```bash
node --check scripts/qualify-proxy-agents.mjs
(cd apps/backend && go test -trimpath -tags 'fts5 e2e' ./internal/agentctl/server/adapter/e2e -run '^TestLLMProxyQualificationHarness$' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agentctl/llmproxy ./internal/agent/llmproxy ./internal/agentctl/types/llmproxy -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/e2e/llm_proxy_qualification_test.go`
- Small sibling fixture/scanner test files under `server/adapter/e2e/`
- `scripts/qualify-proxy-agents.mjs`

## Dependencies

None.

## Risks

The existing harness sleeps while draining events. Use fixture signals and
contexts for the stream and teardown barriers. A scan performed only after
teardown can miss transient writes and truncated WAL files.

## Parallelism

`sequential`

## Inputs

- [Wave 4 qualification evidence](../wire-proxy-agents/plan.md#qualification-evidence)
- `server/adapter/e2e/harness.go`, `server/process/manager.go`, and
  `llmproxy/{restart_integration_test,stream_test,loopback_test}.go`
- `internal/agent/llmproxy/hairpin_test.go` and
  `runtime/lifecycle/agent_state_qualification_test.go`

## Results

Implemented on 2026-12-06.

- Added `server/adapter/e2e/llm_proxy_qualification_test.go`,
  `llm_proxy_qualification_run_test.go`,
  `llm_proxy_qualification_layers_test.go`,
  `llm_proxy_qualification_fixture_test.go`, and
  `llm_proxy_qualification_scan_test.go`.
- `TestLLMProxyQualificationHarness` passed. It installs a trusted
  `ModeA1Static` binding against a TLS fixture, proves the upstream key and
  path, rejects a wrong nonce and an unbound route before upstream egress,
  fences a superseded nonce across a replacement generation, and runs the
  scanner control.
- `TestLLMProxyQualificationScanner` and
  `TestLLMProxyQualificationScannerSQLite` passed. Raw, base64, path-name,
  SQLite table, and live WAL leaks were detected; a clean root passed; a
  missing root made the audit incomplete.
- Added `scripts/qualify-proxy-agents.mjs`. It installs catalogue candidates
  in a fresh owned scratch tree with a minimal vendor environment, compiles
  the e2e binary, runs each selected vendor case under `unshare -Urn` with
  `lo` enabled, and requires this run's exact route count, checks, and audit
  records. `--no-isolate` is limited to fixture controls.
- Streaming is fail-closed: terminal frames require the active prompt marker,
  and a missing completion event fails. Buffered-text and missing-completion
  controls were added.
- The scanner follows symlinks, fails on broken or unreadable native stores,
  reports incomplete SQLite/WAL reads, and covers the delivery journal and
  nested MCP auth stores.
- The runner owns only a new scratch subdirectory and writes evidence under a
  new run ID. Pre-existing scratch paths and stale evidence are regression
  tests. Its mount namespace binds `/tmp`, `/var/tmp`, and `/dev/shm` to the
  audited case temp root; a confined-write control proves absolute temp writes
  remain auditable.
- SQLite scans fail the audit on snapshot, table-list, column, row, and
  iteration errors; a corrupt-store control covers the incomplete read.
- Proxy forwarding rejects `HTTP(S)_PROXY` values with embedded userinfo in
  both the runner and the Go child environment; credential-free proxy settings
  still pass. Scratch removal runs in `finally`, so isolation and compile
  failures leave no scratch tree behind.
- Verification:
  - `node --check scripts/qualify-proxy-agents.mjs` passed.
  - `go test -tags 'fts5 e2e' ./internal/agentctl/server/adapter/e2e
    -run 'TestLLMProxyQualification(Harness|Scanner|ScannerSQLite|StreamingControls|BufferedTextFailsClosed)'`
    passed.
  - `KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs
    --case harness` passed under loopback-only isolation.
