---
created: 2026-12-06
status: completed
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
  - REQ-AGENTS-OPENAI-COMPATIBLE-PROVIDERS-002
  - REQ-EXECUTORS-OPENCODE-AUTH-001
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
  - ../../specs/agents/system-design/openai-compatible-providers.md
  - ../../specs/executors/system-design/opencode-v2-credentials.md
legacy_specs: []
---

# Real-CLI proxy and durable-state qualification

## Overview

Qualify the existing managed proxy adapters with real vendor CLIs, local TLS
responses, and synthetic credentials. Build the shared harness first. Use it
to prove each runtime and fix incompatibilities. Enable only the deliveries
that pass, then rerun the supported matrix against candidate runtime updates.

The analysis uses `5d3549c4741860bcd9f3788fca5a2410d3056ccd`. The workspace
HEAD, local tracking ref, and live `origin/main` agreed on 2026-12-06.
This revision contains #5610, #5633, #5634, #5723, #5724, and #5750.
The [Wave 4 qualification criteria](../wire-proxy-agents/plan.md#qualification-evidence),
[Phase 1B state results](../multi-agent-durable-state/task-02-qualify-agent-state.md#results),
and [remote credential ADR](../../decisions/2026-11-30-agent-remote-credential-architecture.md)
define the evidence and compatibility boundaries.

## Scope

### In scope

- Codex ACP, Codex app-server, Claude ACP, OpenCode V1 and V2, and OMP
  through the production `llm_proxy.v1` transport and typed adapters.
- Real streaming, complete process replacement, native resume, credential
  and filesystem audit, and fixes supported by the captured failures.
- Independent proxy and durable-state qualification floors, compatibility
  regressions, a local runner, the runtime updater check, and executor docs.

### Out of scope

- New providers, routes, auth modes, profile migrations, or UI.
- Enterprise token minting, consumer OAuth proxying, and changes to secret
  handles, executor storage topology, or normal managed runtime defaults.

## Analysis findings

- All five `ProxyAdapter()` declarations in `agent_proxy_adapter.go` are
  unqualified. Codex ACP alone already qualifies direct API-key and ACP
  gateway state. App-server, Claude, and OMP have dormant direct-key state
  entries. OpenCode has a proxy declaration but no `StateSpec()`.
- The requested `server/adapter/e2e/llm_proxy_qualification_test.go` is absent
  from `origin/main`. The planned path and test names in Wave 4 are
  placeholders. `TestAgentStateQualification` checks prerequisites and versions.
  `scripts/qualify-codex-acp-auth.mjs` checks auth persistence and an unsafe
  control. Neither runs the proxied turn and replacement matrix.
- `server/process/llm_proxy_adapter.go` renders all five adapters. Activation
  happens upstream in lifecycle admission. Both state credential classifiers
  recognize only the Codex ACP proxy adapter. The launch validator receives
  only a version string, and the OpenCode descriptor names its V1 package.
  A metadata-only flip would miss other state routes and could let V2 satisfy
  the V1 floor. OMP has neither a proxy floor nor native version evidence from
  the cold-launch managed-runtime resolver.
- The runtime updater already runs the Phase 1A script before publication.
  The script compares bundled Codex to the independent app-server default
  with exact equality. Its authentication controls can stay in use while the
  two runtimes advance independently.

### Runtime inventory on this workspace

| Probe on Linux x86_64 | Observed result |
| --- | --- |
| `node`, `npm`, `npx`, `bun` | `24.16.0`, `11.13.0`, `11.13.0`, `1.3.14` |
| Go | System `1.24.4`, module `1.26.0` with automatic toolchain selection |
| CLI commands on PATH | `codex 0.167.0`, `claude 2.1.322`, `opencode 1.18.5`. `codex-acp`, `claude-agent-acp`, and `omp` absent. |
| Public npm | `npm ping --registry=https://registry.npmjs.org --fetch-retries=0 --fetch-timeout=10000` returned PONG. Public metadata lookups resolved the managed candidates below. |
| Codex ACP bridge | Main selects `@agentclientprotocol/codex-acp` (`2.12.1` catalogue, `2.13.0` npm latest). This is the sole qualification target. The registry probe for the old `@zed-industries/codex-acp` name found `0.16.0` as latest and returned E404 at `2.12.1`. [Current bridge releases](https://github.com/agentclientprotocol/codex-acp/releases). |
| Managed app-server and Claude bridge | Catalogue candidates `@openai/codex 0.172.0` and `@agentclientprotocol/claude-agent-acp 0.109.0` both exist. Registry latest returned `0.174.0` and `0.115.0`. The installed standalone Claude CLI is distinct from the bridge and bundled SDK. |
| OpenCode families | Main uses `opencode-ai` for V1 (`1.19.6` catalogue and registry latest) and `@opencode/cli` for V2 (`2.4.2` catalogue, `2.4.5` registry latest). |
| OMP distribution | `@oh-my-pi/pi-coding-agent 19.4.6` requires Bun `>=1.4.4`. The release API listed `omp-linux-x64` and a musl build. Installation and execution remain to be tested. [Official releases](https://github.com/can1357/oh-my-pi/releases). |
| Fixture isolation | `unshare -Urn` succeeded. Bringing up `lo` showed only the loopback interface and an empty external route table. |

Catalogue and registry versions are observations and candidate inputs. Every
production qualification floor must come from an executed passing version.

## Technical approach

### Shared fixture and evidence

1. Reuse `process.Manager`, its `SetLLMProxy` entry point, the real adapter,
   and `llmproxy.Server` with an in-memory A1-static binding. Install fixed
   fixture routes through the test's trusted binding and trust only the fixture
   TLS certificate. The manager consumes a typed intent at the worker boundary,
   so qualification can run with the backend gates closed. Use existing
   actual wire tests for the shared A2 path and production destination checks.
2. Provision released runtimes before starting a turn. Launch the test and
   fixture in a disposable Linux environment with loopback-only networking,
   isolated workspace, `HOME`, XDG roots, runtime/temp/log dirs, and no
   inherited provider, OAuth, or Git credentials. Read `KANDEV_PROXY_QUALIFY`
   only in the runner and tests. The mock returns bounded, protocol-correct
   chunks for only the expected endpoints. Require a normalized text update
   before releasing the terminal upstream event.
3. Use a unique synthetic upstream key and obtain the actual new Hop 1 nonce
   for each generation in memory. Assert that the child never receives the
   upstream key and that the TLS endpoint receives the exact expected auth
   kind and canary, with zero Hop 1 nonce or extra credential headers. Check
   the expected method, model, route, and version path. Stale nonces must fail
   before any upstream request.
4. Record the native conversation ID from turn one. Stop and join the process
   tree. Replace the manager and CLI with a fresh home and proxy generation
   while keeping the workspace path and relocated state. Resume the same
   native ID through the production protocol and prove access to first-turn
   history and completion of a distinct streamed follow-up. A new session,
   cached proxy response, or Kandev transcript replay fails the proof.
5. Inventory and scan the writable roots before launch, after setup, after
   each turn while live, after each exit, and after overlay cleanup. Include
   default and relocated stores, SQLite databases and live WAL/SHM or journals,
   transcripts, temp files, CLI and agentctl logs, raw debug frames, delivery
   journals, and native MCP auth stores. Detect raw and usual encoded values
   in content and paths. A seeded leak control must fail, as must incomplete
   audits. Keep only redacted results, test inputs, and provenance.

### Qualification matrix

| Case and candidate | Production adapter and routes to prove | Native resume and state evidence |
| --- | --- | --- |
| Codex ACP, `@agentclientprotocol/codex-acp` at candidate `>=2.12.1` with its bundled Codex | ACP `authenticate(gateway)`, `/openai` and one registered OpenAI-compatible `/gateway/<id>` | ACP resume/load, `CODEX_HOME` and default `.codex`. Check the ephemeral TOML setting, rollouts, SQLite, auth files, and debug logs. |
| Codex app-server, candidate `>=0.172.0` | Native app-server, `OPENAI_BASE_URL` and local bearer via `OPENAI_API_KEY`, same OpenAI and gateway cases | `thread/list`, `thread/resume`, `turn/start` and `CODEX_HOME`. Check managed settings, restored thread, and both config/auth locations. |
| Claude ACP, candidate `>=0.109.0` | Bundled Claude SDK, `/anthropic`, prefix-only `ANTHROPIC_BASE_URL` plus `ANTHROPIC_AUTH_TOKEN` | ACP resume/load, `CLAUDE_CONFIG_DIR`, default Claude state, JSONL projects, and credentials/MCP stores. Check exact Messages path and auth. |
| OpenCode V1, `opencode-ai` candidate `>=1.19.6` | `/opencode/openai` and `/opencode/anthropic`, V1 provider options and indirect env | Same-family ACP native ID, `XDG_DATA_HOME`, default data and config, SQLite and WAL. |
| OpenCode V2, `@opencode/cli` candidate `>=2.4.2` | Same route families, V2 provider settings and actual plugin composition | Same-family ACP native ID with V2 selected, independent data and auth-store audit. OAuth bootstrap keeps its own rules. |
| OMP, observed native version | `omp acp`, OpenAI and Anthropic plus one registered gateway, home-relative `PI_CONFIG_DIR` and indirect `models.yml` key | ACP resume/load, `PI_CODING_AGENT_DIR` input and effective XDG session path, isolated config overlay and default OMP stores. |

A failed or unavailable row remains gated. If one adapter flag would admit
multiple route shapes, prove each advertised shape before enabling the whole
declaration, or limit qualification to the proved shapes within the existing
route allowlist. OpenCode families need independent eligibility decisions.

For OMP on Linux x64, try the published standalone `omp-linux-x64` asset
first. The Bun package fallback requires a compatible disposable toolchain
(`>=1.4.4`, with `1.3.14` observed on this host). If a real binary cannot be
installed or started, or if the live proof or audit fails, record the exact
sanitized evidence and keep `omp-acp` at `Qualified: false`. Tasks 07–08
continue with the other proved cases.

Record each result in the owning work order. Include the command, exit
status, checkout, OS/architecture, package and observed CLI/dependency
versions, protocol, route and auth kind, and generation/identity checks.
Include the audited roots and the result at each stage. For a failed or
unavailable case include the exact failed operation and sanitized output.
The authentication-only controls and availability probes remain baseline
evidence.

### Activate from evidence

Task 07 changes `AgentProxyAdapterSpec.Qualified`, `MinRuntimeVersion`,
and `AgentStateSpec` only for rows with a passing record. Use a matching
typed intent and trusted evidence for the effective package or native binary
in both admission and state resolution. Reuse OpenCode's selected family and
package for its two floors. OMP remains gated because standalone controller evidence does not identify the worker binary.
For OpenCode, `ProxyAdapterSpecForID` reports `Qualified: true` when at
least one family qualifies. `validateLLMProxyAdapterRuntime` still checks
the selected family's own package, qualification, and inclusive floor.
Missing, mismatched, or below-floor evidence fails closed. Keep OpenCode's
version family distinct from the negotiated ACP protocol version.

Newly qualified proxy-only specs list only `StateDeliveryLLMProxy`. Codex
ACP retains its established API-key and gateway eligibility and floor,
including when new proxy evidence requires a higher floor. Add OpenCode's
`XDG_DATA_HOME` spec only if the real audit proves it. A fresh explicit
managed binding can use durable state on a supported executor with a private
plane. Existing layout pins and accepted executions govern replacement or
adoption. Ordinary launches, omitted `auth_mode`, executor-owned logins,
and consumer copy methods keep their current auth and state paths.

### Repeat against runtime updates

Use the same opt-in runner locally and on the runtime-pins workflow's staged
catalogue before publication. Install the selected candidates in scratch
storage and verify the actual process versions and bundled dependencies.
Keep the old Phase 1A control and remove its cross-catalog version equality.
In CI, a missing, skipped, failed, or unaudited required row blocks
publication. The qualification policy uses inclusive floors. The existing
catalogue provides the candidates to exercise.

## Tests

| Criteria | Planned evidence |
| --- | --- |
| Credential `003.1`, `003.2`, `003.5`, `003.7` | `TestLLMProxyQualificationHarness` and the real CLI cases below. Retain `TestLLMProxyLaunchGate`, `TestLLMProxyHeaderContainment`, `TestLLMProxyDirectDeniesUnapprovedPrivateDestination`, `TestLLMProxyOfflineRestart`, and `TestLLMProxyHairpinRestart`. |
| Credential `001.2`, `001.5` and state `001.2`–`001.4` | In `server/adapter/e2e/llm_proxy_qualification_test.go`, run `TestLLMProxyCodexACPQualification`, `TestLLMProxyCodexAppServerQualification`, `TestLLMProxyClaudeQualification`, `TestLLMProxyOpenCodeQualification` (V1 and V2), and `TestLLMProxyOMPQualification`. Check stream timing, native identity and history, permissions, and complete scans for both generations. |
| Credential `002.1`, `002.3`, `002.4` and state `001.3`, `001.5`, `001.6` | Extend the existing eligibility, lifecycle pinning, and admission cases. Exercise no binding, omitted and explicit auth modes, existing execution metadata, dynamic resolution, credential conflicts, and unsupported runtimes. |
| Provider `002.1` and OpenCode auth `001.1`, `001.4`, `001.7`, `001.9` | Keep the legacy Codex gateway handshake and Phase 1A control. Run OpenCode's existing plugin and credential-bootstrap checks alongside the mock-TLS V2 case. |
| Credential `002.6` | Validate the published executor support matrix against the passing rows, declared floors, and profile prerequisites. |

## Work orders

- [x] [Task 01. Build the isolated qualification harness](task-01-qualification-harness.md)
- [x] [Task 02. Qualify Codex ACP](task-02-codex-acp.md)
- [x] [Task 03. Qualify Codex app-server](task-03-codex-app-server.md)
- [x] [Task 04. Qualify Claude ACP](task-04-claude-acp.md)
- [x] [Task 05. Qualify OpenCode V1 and V2](task-05-opencode.md)
- [x] [Task 06. Qualify OMP](task-06-omp-acp.md)
- [x] [Task 07. Enable and document proven deliveries](task-07-activate-qualified-deliveries.md)
- [x] [Task 08. Check runtime updates against the qualified matrix](task-08-runtime-update-check.md)

Run the work orders sequentially. Tasks 02–06 each depend on Task 01 and can
record an unqualified outcome without blocking another agent. Task 07 needs a
record for every row, and Task 08 uses Task 07's qualified matrix.

## Verification results

- `python3 scripts/list-docs.py validate` passed (485 decisions and 2,238
  specifications).
- `python3 scripts/lint-spec-files.py --all` passed.
- `node scripts/validate-public-docs.mjs` validated 57 pages.
- `golangci-lint run` reported 0 issues for the changed Go packages.
- `git diff --check` and the separate no-index whitespace checks passed.
- `go build -tags fts5 ./...` passed.
- `go test -tags fts5 ./internal/agent/agents
  ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process`
  passed.
- `make -C apps/backend test` passed every package except
  `internal/task/repository/sqlite`, which hit the package timeout under
  parallel load. That package passed alone in 732s, and no changed package
  failed. `TestRunOwnerRegistrationPersistsWithoutTaskSession` flaked once
  under parallel load and then passed three consecutive isolated runs.
- `TestLLMProxyQualificationHarness`, the scanner controls, and the real
  Codex ACP, Claude ACP, and OpenCode V1/V2 cases passed through
  `scripts/qualify-proxy-agents.mjs` under `unshare -Urn` loopback isolation
  with run-scoped evidence. Codex ACP captured and audited both actual
  process nonces; the Codex shell policy kept the gateway header out of
  snapshots. Claude and the OpenCode Anthropic route used the production
  `x-api-key` contract, and the Codex gateway case preserved its registered
  base path. OpenCode V2 ran the real V2 runtime and plugin layer and waited
  for plugin readiness. The mount namespace confines absolute temp writes to the audited case root, and OpenCode declarations use the staged candidate version. The final run-scoped matrix
  `run-1796612182420-1cb606050ba0` reported `failed: false`, exact route
  sets, and all required checks.
- Streaming controls prove buffered text and missing completion fail closed.
  The scanner follows and checks symlinks, fails on unauditable stores, and
  covers SQLite, WAL, nested MCP auth, and the delivery journal.
- Runner regressions cover caller-owned scratch preservation, stale evidence,
  run binding, and rejection of unisolated vendor turns.
- Native OMP was exercised on the controller but remains gated for remote
  durable-state executors, where a different worker binary runs. Codex
  app-server remains gated with its recorded transport and snapshot failures.
- Codex app-server was attempted with `@openai/codex@0.172.0` and remains
  gated: the runtime opened Responses WebSocket transport instead of the
  fixture HTTP route, and the process nonce was persisted in
  `CODEX_HOME/shell_snapshots`.
- `node scripts/qualify-codex-acp-auth.mjs` passed its gateway, ephemeral
  API-key, and deliberate unsafe control.
- `node --test scripts/update-agent-runtime-pins.test.mjs`,
  `python3 .github/scripts/update-agent-runtime-pins-workflow-contract_test.py`,
  and `python3 .github/scripts/lint-action-pinning_test.py` passed.

## Risks

- A CLI may buffer, retry, or select a different transport or config layer
  than its wrapper suggests. Require proof from the production adapter and
  fixture, then scope fixes to the observed method, route, or runtime family.
- Native credential stores may share an XDG or CLI-home root with sessions.
  Keep the delivery gated if the scan cannot account for those files or if
  isolating them breaks native resume.
- The bundled vendor dependency can change independently of its bridge or
  the app-server default. Record both observed versions and exercise both
  actual binaries in the updater check.
