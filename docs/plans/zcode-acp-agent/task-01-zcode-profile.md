---
id: "01-zcode-profile"
specification_version: 1
title: "Run GLM-5.3 tasks with a ZCode profile"
status: paused
pause_reason: "Browser checks and heavy verification are reserved for CI. Live verification needs an authorized GLM-5.3 test account."
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ZCODE-001
  - REQ-AGENTS-ZCODE-002
acceptance_criteria:
  - AC-AGENTS-ZCODE-001.1
  - AC-AGENTS-ZCODE-001.2
  - AC-AGENTS-ZCODE-002.1
  - AC-AGENTS-ZCODE-002.2
  - AC-AGENTS-ZCODE-002.3
  - AC-AGENTS-ZCODE-002.4
system_design:
  - ../../specs/agents/system-design/zcode-acp-agent.md
---

# Task 01. Run GLM-5.3 tasks with a ZCode profile

## Summary

Register ZCode as a structured local agent and exercise every advertised
model through a controlled ACP peer, including custom models. Verify a signed-in GLM-5.3 turn separately.

## In scope

- Start with discovery and command tests. Implement the descriptor, managed
  package registration and default version. Use the existing ACP path.
- Follow the MiniMax E2E example with temporary executable stubs, controlled
  catalog and error states, no real credentials and cleanup after each run.
- Update the agent reference and its registry list. Explain Node 24, ZCode
  installation and external sign-in, the community package and trusted host
  access, PATH checks, build mode overrides, model refresh, exact selection
  and recovery. Confirm actual sign-in instructions against the live check.

## Out of scope

Installing anything during discovery, modifying ZCode account files, new
transport or general model policy, remote setup, new web controls or copy.

## Acceptance

1. Discovery requires the CLI and npx. Probe and task use the same
   explicit ZCode engine and build default.
2. A profile saved on desktop or phone drives GLM-5.3 in chat and preserves
   approval handling. A real authenticated session confirms the result.
3. Strict mismatch and authentication errors are visible and recoverable
   with the saved profile. Compatible launch behavior stays intact.

## ASCII UI preview

[Full views](plan.md#ascii-ui-preview). UI-01 covers AC-AGENTS-ZCODE-001.2.
UI-02 covers AC-AGENTS-ZCODE-002.1 through 002.4.

```text
UI-01 Desktop profile             UI-01 Phone drawer
Start model [GLM-5.3 v]           Model             [x]
[x] Require exact model           * GLM-5.3
                 [Save]             GLM-5.3-Flash

UI-02 Task chat on either layout
ZCode / GLM-5.3    Assistant response
File approval      [Deny] [Allow]
Error state        Model unavailable or sign-in needed
```

Return to the phone profile to save. Keep existing labels and layout.
The examples show separate chat outcomes.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/agents/managed_npm_runtime.go",
    "apps/backend/internal/agent/agents/managed_npm_runtime_registration_test.go",
    "apps/backend/internal/agent/agents/managed_npm_runtime_test.go",
    "apps/backend/internal/agent/agents/managed_npm_runtime_versions.json",
    "apps/backend/internal/agent/agents/ACP_BRIDGE_VERSIONS.md",
    "apps/backend/internal/agent/agents/zcode_acp.go",
    "apps/backend/internal/agent/agents/zcode_acp_test.go",
    "apps/backend/internal/agent/agents/detect.go",
    "apps/backend/internal/agent/agents/helpers.go",
    "apps/backend/internal/agent/registry/registry.go",
    "apps/backend/internal/agent/registry/runtime_update_coverage_test.go",
    "apps/backend/internal/agentctl/server/utility/acp_executor.go",
    "apps/backend/internal/agentctl/server/utility/probe_allowlist_test.go",
    "apps/backend/internal/agentctl/sessionmodel/sessionmodel.go",
    "apps/backend/internal/agentctl/sessionmodel/sessionmodel_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/web/components/model-config-selector.tsx",
    "apps/web/components/model-config-sheet.tsx",
    "apps/web/e2e/helpers/zcode-acp-fixture.mjs",
    "apps/web/e2e/tests/settings/zcode-agent-helpers.ts",
    "apps/web/e2e/tests/settings/zcode-agent.spec.ts",
    "apps/web/e2e/tests/settings/mobile-zcode-agent.spec.ts",
    "docs/public/agents-and-profiles.md"
  ],
  "scenarios": [
    {
      "id": "discovery",
      "owner": "01-zcode-profile",
      "ac": ["AC-AGENTS-ZCODE-001.1"],
      "setup": "Use a temporary PATH with a missing, failing or working ZCode CLI and an optional npx sentinel.",
      "action": "Load defaults, detect, restore the prerequisites and detect again. Inspect the environment for a linked JavaScript entry and an explicit override. Check concurrent requests, command vectors and cancellation.",
      "expected": "One managed ZCode registration. Both prerequisites required. No discovery downloads. Cancellation propagates. Concurrent checks share a single CLI process. The provider catalog entry reaches both probes and launches. The selected exact package launches with server --backend zcode.",
      "check": "Run the isolated Go command below for discovery, command vectors, registry coverage and managed runtime selection. Retain the test log. CI also checks the shared probe allowlist.",
      "surfaces": []
    },
    {
      "id": "profile",
      "owner": "01-zcode-profile",
      "ac": ["AC-AGENTS-ZCODE-001.2"],
      "setup": "Offer Flash first, two GLM-5.3 providers, GLM-5.4 and a custom model with a slash in its ID.",
      "action": "Verify every choice, select the second GLM-5.3 provider via keyboard or touch, enable exactness, save, reload, remove that option and refresh.",
      "expected": "Profile GET preserves the complete value and exactness. Reopened selector shows the chosen provider. Refresh preserves the saved ID with a warning and no fabricated choice.",
      "check": "Both Playwright runs, exerciseZCodeProfile. Compare independent GET with the fixture value and inspect UI-01 before and after refresh.",
      "surfaces": ["desktop/picker","phone/drawer","desktop/saved","phone/saved","desktop/advisory","phone/advisory"]
    },
    {
      "id": "conversation",
      "owner": "01-zcode-profile",
      "ac": ["AC-AGENTS-ZCODE-002.1","AC-AGENTS-ZCODE-002.2"],
      "setup": "Use the saved strict profile, different default model, no overrides, automatic approval off and an ordinary file permission request.",
      "action": "Start a task, deny the file request, read the reply and send a follow-up. Launch another task with the custom model.",
      "expected": "Correct workspace and build mode, exact model applied before prompt, denial reaches the peer, no file written, two visible responses for the same provider session. The independent task uses the exact custom ID.",
      "check": "Both Playwright runs. Compare UI-02 and the fixture's sanitized method sequence, mode, session, model and permission response. Check workspace file absence.",
      "surfaces": ["desktop/permission","phone/permission","desktop/chat","phone/chat","desktop/custom","phone/custom"]
    },
    {
      "id": "model-recovery",
      "owner": "01-zcode-profile",
      "ac": ["AC-AGENTS-ZCODE-002.3"],
      "setup": "Keep the host catalog intact. First omit the selected provider at launch, then reject its advertised value on application.",
      "action": "Start each strict attempt and inspect the error. Restore the option and retry. Repeat omission on a compatible profile with fallback unset.",
      "expected": "Neither strict failure sends a prompt. Retry sends one on the selected model. Compatible default use has one warning after reload. Saved models never change.",
      "check": "Both Playwright runs. Compare prompt counts per attempt, profile GET, launch error, recovered reply and warning after reload.",
      "surfaces": ["desktop/missing","phone/missing","desktop/rejected","phone/rejected","desktop/retry","phone/retry","desktop/fallback","phone/fallback"]
    },
    {
      "id": "sign-in",
      "owner": "01-zcode-profile",
      "ac": ["AC-AGENTS-ZCODE-002.4"],
      "setup": "Advertise the exact option but return an authentication error when prompted.",
      "action": "Launch, inspect the task, simulate external sign-in, refresh and retry with the same profile.",
      "expected": "The authentication error is visible without secrets. Retry returns the expected chat response.",
      "check": "Both Playwright runs. Inspect UI-02 error, profile ID, redacted failure and successful response after retry.",
      "surfaces": ["desktop/auth-error","phone/auth-error","desktop/auth-recovered","phone/auth-recovered"]
    },
    {
      "id": "live",
      "owner": "01-zcode-profile",
      "ac": ["AC-AGENTS-ZCODE-002.1"],
      "setup": "Local development host with a test account authorized for GLM-5.3, isolated empty repository and documented versions.",
      "action": "Probe the bridge, select the exact GLM-5.3 option and start a task asking for a short acknowledgement without tools.",
      "expected": "A real turn finishes with confirmed GLM-5.3 provider identity and a visible reply.",
      "check": "Use the live procedure below. Retain sanitized version, session model evidence and a cropped reply capture.",
      "surfaces": ["desktop/live-reply"]
    }
  ]
}
```

## Verification

Run only isolated tests locally. The registration checks initially
failed because the ZCode descriptor and package were missing. The following
focused run from the repository root passed after implementation.

```bash
export GOMAXPROCS=1 GOMEMLIMIT=320MiB
(cd apps/backend && go test -p 1 -vet=off -trimpath -tags fts5 -count=1 -run '^(TestZCodeCatalogEntry|TestZCodeConcurrentDiscovery|TestZCodeACPDiscovery|TestZCodeACPCommands|TestEveryDefaultRegistrationHasAnExplicitRuntimeUpdateCapability|TestBuiltinManagedNPMRuntimeRegistration|TestManagedNPMRuntimeContracts|TestManagedAgentsHonorExactVersionCommandOption)$/^(zcode|zcode-acp)$' -v ./internal/agent/agents ./internal/agent/registry)
```

Reserve the following commands for CI. Use a fresh installed workspace for Playwright.

```bash
set -e
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agent/agents ./internal/agent/registry ./internal/agentctl/server/utility ./internal/agentctl/sessionmodel)
bash scripts/lint-go-changed apps/backend/internal/agent/agents/zcode_acp.go apps/backend/internal/agent/agents/zcode_acp_test.go apps/backend/internal/agent/registry/registry.go apps/backend/internal/agent/registry/runtime_update_coverage_test.go apps/backend/internal/agent/agents/managed_npm_runtime.go apps/backend/internal/agent/agents/managed_npm_runtime_registration_test.go apps/backend/internal/agent/agents/managed_npm_runtime_test.go
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/zcode-agent.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-zcode-agent.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

The biggest risk is a correct-looking profile sending a prompt to Flash or
another account. In conversation, require the exact provider-qualified
backslash value on the wire before the first prompt and on both turns.
In model-recovery, record each terminal failure before counting requests.
Never use a model's own description of its identity as evidence.

For each rendered state, follow the [UI review](../../../.agents/skills/qa/references/ui-review.md).
Inspect desktop keyboard focus and the mobile-chrome drawer, tap targets,
scrolling, safe area and no horizontal overflow. Record separate simplicity
and visual quality judgments with viewport, revision and private captures.

For live verification, use a separate authorized runner with a CI build from
this checkout and a test account approved for inference. Build acpdbg in CI.
Keep provider output private.

```bash
set -e
node --version
zcode --version
npx --version
apps/backend/bin/acpdbg probe zcode-acp
```

Open Settings > Agents > ZCode, refresh and select GLM-5.3. Enable Require
exact model and save. Start a task with that profile in the empty repository.
Ask it to reply with only OK and use no tools. Check the effective session
model and provider against the selection and confirm the response in chat.
If an eligible account is unavailable or the runtime cannot confirm the
model, record live as blocked. A passing fixture cannot establish live access.

## Files likely touched

- `apps/backend/internal/agent/agents/zcode_acp.go` and `zcode_acp_test.go`
- `apps/backend/internal/agent/registry/registry.go` and `runtime_update_coverage_test.go`
- Managed npm runtime registration, version catalog, bridge reference and tests in `apps/backend/internal/agent/agents/`
- `apps/web/e2e/helpers/zcode-acp-fixture.mjs`
- `apps/web/e2e/tests/settings/{zcode-agent-helpers.ts,zcode-agent.spec.ts,mobile-zcode-agent.spec.ts}`
- `docs/public/agents-and-profiles.md`

## Dependencies

None. Live verification needs ZCode, Node 24, npx and an eligible account.

## Risks

The bridge has its own release cycle and can return a provisional catalog.
A bridge configuration file can override the default permission mode.

## Parallelism

sequential

## Inputs

- [Requirements](../../specs/agents/requirements/zcode-acp-agent.md)
- [Design](../../specs/agents/system-design/zcode-acp-agent.md)
- `agents/freehand_acp.go` for command discovery and `agents/custom_acp.go`
  for the structured-only interface shape.
- `apps/web/e2e/tests/settings/minimax-agent-helpers.ts` for end-to-end setup.

## Resume

```json
{
  "progress": "Added the managed agent, shared concurrent discovery, catalog entry resolution and desktop and mobile coverage for all advertised models.",
  "files": "See the scenario inputs for the backend agent and registry, Playwright fixtures and public setup guide.",
  "evidence": "Focused Go checks passed. The isolated API persisted five synthetic provider choices. The live catalog exposed three models with the Desktop plan selection supplied separately. CLI login alone exposed only the fallback.",
  "remaining": "The Chromium build stopped before any captures. Browser runs, broad checks and linters are reserved for CI. No authenticated inference was attempted.",
  "next": "Collect both browser runs and review captures in CI. Verify a signed-in turn on an authorized runner and record the effective provider and model."
}
```

## Results

```json
[
  {
    "id": "discovery",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f plus uncommitted ZCode descriptor, registry, managed runtime and discovery tests before CLI entry resolution and shared version checks. No exact working tree snapshot was retained.",
    "digest": "e8fb2231a697216b3da208c7b538bd4aae3b6d191e15eefdc0f4317b6ebd34cd",
    "observed": "The isolated registration, managed command, CLI discovery and cancellation checks passed. In a separate empty home, the pinned 0.118.1 bridge reported HTTP MCP, GLM-5.3 and build mode without a prompt.",
    "evidence": [
      "~/.cache/kdev-control/runs/zcode-5c8a4e5e/green.log",
      "~/.cache/kdev-control/runs/zcode-5c8a4e5e/bridge.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/zcode-5c8a4e5e/green.log": "50827b9e66d173051eea9ef5f0aca572c016b07391030ff8f71dffb4eb0525e9",
      "~/.cache/kdev-control/runs/zcode-5c8a4e5e/bridge.log": "4c42686e3a70b67715c707f57680135f15dba298b5d89ec962cd21e45c0298c9"
    },
    "verdict": "pass"
  },
  {
    "id": "discovery",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f plus uncommitted ZCode registration, linked CLI entry resolution, singleflight discovery and catalog fixtures. The API check used the earlier preview binaries with an explicit ZCODE_BIN. No exact working tree snapshot was retained.",
    "digest": "8b5fee2371be29a69c7027c946f2446fce280907fc11eff486a3b4acc7b477eb",
    "observed": "Six concurrent lookups ran one native version check. Probes and launches received the linked entry or explicit override. With an explicit entry, an isolated Kandev API using the earlier preview binaries and synthetic providers exposed and persisted all five choices. The separate test peer accepted each qualified ID.",
    "resolution": "Resolved the linked CLI entry for the bridge and shared overlapping version checks. Kept the complete provider model catalog dynamic.",
    "evidence": [
      "~/.cache/kdev-control/runs/zcode-5c8a4e5e/catalog-green.log",
      "~/.cache/kdev-control/runs/zcode-5c8a4e5e/fixture-catalog-api.log",
      "~/.cache/kdev-control/runs/zcode-5c8a4e5e/fixture-catalog-save.log",
      "~/.cache/kdev-control/runs/zcode-5c8a4e5e/catalog-fixture.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/zcode-5c8a4e5e/catalog-green.log": "e7fec39fb77b86c80db81da944bc054f50969554ea5c3da34484c7e726bd91dd",
      "~/.cache/kdev-control/runs/zcode-5c8a4e5e/fixture-catalog-api.log": "7feb163061830dc1dbed8cc6437c1241ed3921d14af0045fd18fd5b261a9e558",
      "~/.cache/kdev-control/runs/zcode-5c8a4e5e/fixture-catalog-save.log": "45927a4f7a70fdf4e73e56c16249984f1e2edf0a8f152f95d985ebc19b8cf5d0",
      "~/.cache/kdev-control/runs/zcode-5c8a4e5e/catalog-fixture.log": "8bcb14f424e2309fe00c270493bfd461830ee295b4a0b82d5763ba3676be715e"
    },
    "verdict": "pass"
  }
]
```
