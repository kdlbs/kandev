---
id: "02-idle-helpers"
specification_version: 1
title: "Ignore idle OMP helpers"
status: done
wave: 2
depends_on: ["01-negotiated-version"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-APPLY-001
acceptance_criteria:
  - AC-AGENTS-MCP-APPLY-001.2
  - AC-AGENTS-MCP-APPLY-001.3
  - AC-AGENTS-MCP-APPLY-001.6
  - AC-AGENTS-MCP-APPLY-001.7
  - AC-AGENTS-MCP-APPLY-001.9
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
  - ../../specs/agents/system-design/omp-idle-helpers.md
---

# Task 02: Ignore idle OMP helpers

## Summary

The provider workload probe ignores the Python runner, JavaScript eval process and daemon that OMP keeps between
turns. Commands and services started through them still defer an MCP package change.

## In scope

- `ProbeOMPWorkloads` and its use for `omp-acp` on Linux and macOS.
- A native test that runs a real OMP binary when one is supplied.
- One sentence about lost interpreter variables in the public OMP documentation.

## Out of scope

- Windows, other agents and the turn-level background probe.
- OMP job tracking in the ACP adapter.

## Additional PR fixup

This PR also includes a test-only CI fix unrelated to OMP in
`apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request_test.go`. The fixture now matches
the GitHub review baseline used by the evaluator and asserts that an unchanged observation does not create a
wake. The test intermittently failed on `main`; this correction keeps that existing CI flake from blocking the
OMP PR and does not change product behavior.

## Acceptance

- Each helper alone gives `settled`. A lookalike command or an eval process below another child
  gives `live`.
- A child of a helper, a reparented member of an eval process group, and a marked daemon service give `live`.
- With real OMP, a change applies after a Python, a JavaScript and a `bash` call, in the same conversation.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agentctl/server/process/probe/omp.go","apps/backend/internal/agentctl/server/process/probe/omp_test.go","apps/backend/internal/agentctl/server/process/probe/provider.go","apps/backend/internal/agentctl/server/process/probe/provider_test.go","apps/backend/internal/agentctl/server/process/probe/probe.go","apps/backend/internal/agentctl/server/process/provider_workloads.go","apps/backend/internal/agentctl/server/process/provider_workloads_linux.go","apps/backend/internal/agentctl/server/process/provider_workloads_common.go","apps/backend/internal/agentctl/server/process/provider_environment.go","apps/backend/internal/agentctl/server/api/provider_omp_conformance_test.go","apps/backend/internal/agentctl/server/api/provider_conformance_test.go","apps/backend/internal/agentctl/server/api/provider_native_peer_test.go","apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request_test.go","docs/public/agents-and-profiles.md",".changelog/pr-6566.json"],"scenarios":[{"id":"helper-shapes","ac":["AC-AGENTS-MCP-APPLY-001.6","AC-AGENTS-MCP-APPLY-001.9"],"owner":"02-idle-helpers","setup":"Build process tables with each helper, lookalikes, children, a reparented group member, a daemon service and unreadable arguments","action":"Probe with the recorded settlement start","expected":"Only exact idle helpers settle and every other in-window process is live","check":"TestOMPWorkloads table cases","surfaces":[],"risk":"high","cadence":"early"},{"id":"native-omp","ac":["AC-AGENTS-MCP-APPLY-001.2","AC-AGENTS-MCP-APPLY-001.3","AC-AGENTS-MCP-APPLY-001.7","AC-AGENTS-MCP-APPLY-001.9"],"owner":"02-idle-helpers","setup":"Start real OMP in an isolated home with v2 preferred, tool approvals off and a scripted local model, then complete one Python, JavaScript or bash call","action":"Replace the MCP packages, and repeat after a cell and a named service that leave a command running","expected":"Idle sessions resume the same conversation with no extra session prompt and running commands keep blocking","check":"TestProviderReplacementOMP with KANDEV_OMP_MCP_CONFORMANCE_BIN set, a skipped run is not proof","prerequisites":["OMP 19.8.14 native binary","Python 3.8 or later"],"surfaces":[]}]}
```

## Verification

The most consequential failure is hidden running work, because replacement ends it. The table cases and the two
blocking native cases expose it. Set `KANDEV_OMP_MCP_CONFORMANCE_BIN` to a verified OMP 19.8.14 release binary.

```bash
: "${KANDEV_OMP_MCP_CONFORMANCE_BIN:?set the OMP binary path}"
export KANDEV_OMP_MCP_CONFORMANCE_BIN
(cd apps/backend && go test -trimpath ./internal/agentctl/server/process/probe -count=1)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/process -run 'TestProviderReplacement' -count=1)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/api -run 'TestProviderReplacementOMP' -count=1 -v)
(cd apps/backend && GOOS=darwin GOARCH=arm64 go vet ./internal/agentctl/server/process/probe)
(cd apps/backend && GOOS=windows GOARCH=amd64 go vet ./internal/agentctl/server/process/probe)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/probe/omp.go`
- `apps/backend/internal/agentctl/server/process/probe/omp_test.go`
- `apps/backend/internal/agentctl/server/process/provider_workloads.go`
- `apps/backend/internal/agentctl/server/process/provider_workloads_linux.go`
- `apps/backend/internal/agentctl/server/api/provider_omp_conformance_test.go`
- `docs/public/agents-and-profiles.md`
- `apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request_test.go` (test-only CI fix unrelated to OMP)

## Dependencies

[Task 01](task-01-negotiated-version.md). Without it, a change that no longer waits stops the agent and fails.

## Risks

- OMP can ask for `bash` approval, which correctly blocks replacement. Set `tools.approvalMode: yolo` in the
  fixture's `config.yml`.
- OMP sends extra model requests for titles and routing hints. Answer the tool call only in a request that
  offers the tool, and do not count all model requests.
- The daemon outlives the provider. The fixture must end it.

## Parallelism

`sequential`

## Inputs

- [Recognized helpers](../../specs/agents/system-design/omp-idle-helpers.md#recognized-helpers) and
  [work that still counts](../../specs/agents/system-design/omp-idle-helpers.md#work-that-still-counts)
- `process/probe/cursor_linux.go`: `probeCursorProcess`, the matcher pattern to follow.
- `process/probe/groups.go`: the interface that declares `ReadCommandLine`.
- `process/probe/provider_test.go`: `fakeProviderProcessReader`, to extend with arguments.
- `api/provider_acp_conformance_test.go`: `checkClaudeReplacement`, the native test pattern.
- `api/provider_conformance_test.go`: `replaceConformancePackages` and `awaitConformanceTurn`.
- `docs/public/agents-and-profiles.md`: the Oh My Pi part of "Inspect agent background work".

## Results

```json
[
  {
    "id": "helper-shapes",
    "attempt": 1,
    "revision": "a26fdb844b+dirty",
    "digest": "6d7dba1a94be7dcca5ef6f9ff270f93fcd477e64a10d675c3d6fc21c254a3a67",
    "observed": "The OMP process table cases passed for idle Python, JavaScript and daemon helpers, lookalikes, nested helpers, descendants, a reparented eval group member, a marked daemon service and unreadable arguments.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/helper-shapes.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/helper-shapes.txt": "4f87a245e504bb69df597896f6f600fc9b2de16cc545f75a7e2956fe2da41a71"},
    "verdict": "pass"
  },
  {
    "id": "native-omp",
    "attempt": 1,
    "revision": "a26fdb844b+dirty",
    "digest": "6d7dba1a94be7dcca5ef6f9ff270f93fcd477e64a10d675c3d6fc21c254a3a67",
    "observed": "With verified OMP 19.8.14 and Python 3.13, the native test selected ACP v1 after v2 preference, applied package changes after Python, JavaScript and Bash calls, retained the same session and prompt history, and rejected replacement while a named service was live. The API provider replacement suite passed.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/native-omp-focused.txt", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/native-omp.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/native-omp-focused.txt": "88ac28fc2522d7dbe8e780a95d5488eb1abaf29e84b1de7c543b9773219cc7d2", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/native-omp.txt": "2f92e29c03dee2cf0f5d87bfd7604d1ffe39cc1eb6029a72b5555b225fc89005"},
    "verdict": "pass"
  },
  {
    "id": "helper-shapes",
    "attempt": 2,
    "revision": "f121e7c8b0+dirty",
    "digest": "6b8ec54b5c2586864c183648a751867b89940028e1f1d2dada22cf6a364aec69",
    "observed": "All table cases passed. The new reparented Python process-group case returned settled before the correction and live after it.",
    "resolution": "The probe also treats live members of the Python runner process group as provider work.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/review/helper-shapes-2.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/review/helper-shapes-2.txt": "7c2e8a2ab8a8e4c0bc76262d4db3aa14a31f07894e47897fd662ce76246eb074"
    },
    "verdict": "pass"
  },
  {
    "id": "native-omp",
    "attempt": 2,
    "revision": "f121e7c8b0+dirty",
    "digest": "6b8ec54b5c2586864c183648a751867b89940028e1f1d2dada22cf6a364aec69",
    "observed": "Three consecutive runs with verified OMP 19.8.14 passed. A background command from a Python cell and a named service each rejected replacement, and the change applied after the background command ended.",
    "resolution": "The probe also treats live members of the Python runner process group as provider work.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/review/native-omp-2.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/review/native-omp-2.txt": "038c8912d911527e8a025b654eb919e1048c7e62d5ea6b8cde0eb9092aaf4343"
    },
    "verdict": "pass"
  },
  {
    "id": "helper-shapes",
    "attempt": 3,
    "revision": "7f0d6efb3120f79aa925b79ac58f4113536364aa",
    "digest": "268a50f647c3e47832fc4f1414a36f3708479b7e65380fa04a07def6975fa996",
    "observed": "The complete probe package passed with the Python runner filename lookalike remaining live. Darwin/arm64 and Windows/amd64 vet checks also passed.",
    "resolution": "The Python runner predicate now requires its directory prefix and runner filename prefix and suffix.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-02-probe.txt", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-02-vet-darwin.txt", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-02-vet-windows.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-02-probe.txt": "0bc524cf144b03b2e1256b402610f1f0062fb01862fb9433173380377dd27d5f", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-02-vet-darwin.txt": "daee31efd370e5069eb11270b578b4b3b0fdf05c40059c7a65a9e192da732eb2", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-02-vet-windows.txt": "151eef06ababe9ee938ef5d1908a47b9619bdd20b4247f740d03b010eee4af71"},
    "verdict": "pass"
  },
  {
    "id": "native-omp",
    "attempt": 3,
    "revision": "7f0d6efb3120f79aa925b79ac58f4113536364aa",
    "digest": "268a50f647c3e47832fc4f1414a36f3708479b7e65380fa04a07def6975fa996",
    "observed": "With OMP 19.8.14, the native test preserved the conversation and verified package refresh through OMP bash commands. After a diagnostics-only replacement, diagnostics returned 0 and configuration returned 127; after a configuration-only replacement, configuration returned 0 and diagnostics returned 127. Live background work and a named service continued to block replacement.",
    "resolution": "The native test now checks the included and excluded package commands after both replacement directions.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-01-api.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-01-api.txt": "4316c272c773044f84c9389672cbffc80241dd8a9ff5ef8ca6fc000dd272a59d"},
    "verdict": "pass"
  },
  {
    "id": "helper-shapes",
    "attempt": 4,
    "revision": "885718df074408da41b6cffa072343a5ed862caa",
    "digest": "04f1a4c4d3bb2d6514d8744bd54ffdbfdfa32949605470949b3c544a654669a4",
    "observed": "The current probe package, changed-file lint and Darwin/arm64 and Windows/amd64 vet checks passed after extracting the Linux platform token to a constant.",
    "resolution": "The ompLinuxOS constant resolves the CI goconst finding without changing helper matching.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/linux-runtime-lint.txt", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/probe-after-linux-runtime-constant.txt", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/vet-darwin-after-linux-runtime-constant.txt", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/vet-windows-after-linux-runtime-constant.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/linux-runtime-lint.txt": "51b929d88fca4a9b02da7afcca3f3530d66a9187668d0da86fa588d5e6b10634", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/probe-after-linux-runtime-constant.txt": "bead3494de9682426869d58e951a11e7e35c64291a1b52933598c4cec5d07253", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/vet-darwin-after-linux-runtime-constant.txt": "a7faba0d02d1fad862e01f3d074e1f305e1c5d1235abe4751e4300b5b13f00a5", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/vet-windows-after-linux-runtime-constant.txt": "bc270a5cc4f09794c3484428de00d1b40af917fb75dd1936163ceca993b1e7ab"},
    "verdict": "pass"
  },
  {
    "id": "native-omp",
    "attempt": 4,
    "revision": "885718df074408da41b6cffa072343a5ed862caa",
    "digest": "04f1a4c4d3bb2d6514d8744bd54ffdbfdfa32949605470949b3c544a654669a4",
    "observed": "The native OMP 19.8.14 conformance test passed with both included and excluded package commands checked after replacement. Background commands and the named service remained blockers.",
    "resolution": "Reran native OMP conformance against the current code after the lint-only platform constant correction.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/native-omp-after-linux-runtime-constant.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/native-omp-after-linux-runtime-constant.txt": "0f308afa733a6267dae85d69fc60747d72f9932959f9606db22c3ca254dabb6d"},
    "verdict": "pass"
  },
  {
    "id": "helper-shapes",
    "attempt": 5,
    "revision": "3caee91843+dirty",
    "digest": "e973bd2b3772f970e071dae8f3106d96cbf6b0f4ad9251c770f423d78f81e968",
    "observed": "The Windows failure at the previous head came from filepath.IsAbs rejecting OMP's POSIX-absolute runner path. With path.IsAbs, the full probe package passed under race, the Windows/amd64 test binary compiled, and changed-file lint reported zero issues. Windows tests were not run natively here.",
    "resolution": "Use POSIX path semantics for OMP runner arguments on every build platform.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-02-windows-path-fix.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-02-windows-path-fix.txt": "5be42ab4af36e059f628aad7e469e2a0bff799790136952324f68de56a92d08a"},
    "verdict": "pass"
  },
  {
    "id": "native-omp",
    "attempt": 5,
    "revision": "3caee91843+dirty",
    "digest": "e973bd2b3772f970e071dae8f3106d96cbf6b0f4ad9251c770f423d78f81e968",
    "observed": "The native OMP 19.8.14 provider replacement conformance test passed with the updated process matcher.",
    "resolution": "Reran native OMP conformance after correcting POSIX runner path recognition.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-02-windows-path-fix.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-02-windows-path-fix.txt": "5be42ab4af36e059f628aad7e469e2a0bff799790136952324f68de56a92d08a"},
    "verdict": "pass"
  },
  {
    "id": "helper-shapes",
    "attempt": 6,
    "revision": "37492e09d396a6d93660fa562d4f06ff6b88edc3+dirty",
    "digest": "cba99af8893bf16d399f38ea162b6c7b5bc1f61f91f0f405e31b7844bbadb169",
    "observed": "The complete probe package passed against the current OMP matcher after the unrelated orchestrator test input was declared.",
    "resolution": "Reran the probe table cases against the refreshed work-order digest.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2027-01-01-plan/omp-probe.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2027-01-01-plan/omp-probe.txt": "a3cabcf4f7643203ea2fef0362595db677603703619c3c108ad331803d1980da"},
    "verdict": "pass"
  },
  {
    "id": "native-omp",
    "attempt": 6,
    "revision": "37492e09d396a6d93660fa562d4f06ff6b88edc3+dirty",
    "digest": "cba99af8893bf16d399f38ea162b6c7b5bc1f61f91f0f405e31b7844bbadb169",
    "observed": "Native OMP 19.8.14 conformance passed on Linux amd64 with the current helper matcher and both package replacement directions.",
    "resolution": "Reran native OMP conformance against the refreshed work-order digest.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2027-01-01-plan/native-omp.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2027-01-01-plan/native-omp.txt": "cccc7d82a8fe4e8e1ee4eb9e14217f41e686cdf29f915240a1765b5093a4a24f"},
    "verdict": "pass"
  }
]
```

Separate, unrelated CI-fix validation: `GOMAXPROCS=4 go test -race -tags fts5 ./internal/orchestrator -run '^TestAgentSubscriptionRepeatedObservationDoesNotBumpRevision$' -count=100` passed. This test-only fix removes the spurious wake from an unchanged review baseline and does not change OMP behavior. Evidence: `/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2027-01-01-plan/orchestrator-observation-race.txt` (SHA-256 `b8b1654e6b2533efc3fda20f3da594c8052ccda333abeb46856a3612b313585f`).
