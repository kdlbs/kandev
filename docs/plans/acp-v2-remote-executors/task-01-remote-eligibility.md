---
id: "01-remote-eligibility"
specification_version: 1
title: "Offer ACP v2 on SSH and Remote Docker"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-V2-001
acceptance_criteria:
  - AC-AGENTS-ACP-V2-001.2
  - AC-AGENTS-ACP-V2-001.3
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
---


# Task 01: Offer ACP v2 on SSH and Remote Docker

## Summary

Extend v2 eligibility to SSH and Remote Docker tasks. Keep Antigravity and all
other executors on their current protocol, and prove launch, fallback and restart.

## In scope

- The runtime switch and Antigravity exclusion in `canLaunchACPV2`.
- Unit cases, two container browser-suite cases and public documentation.

## Out of scope

- Negotiation, adapters, recovery code and other executors.

## Acceptance

- Eligible SSH and Remote Docker tasks send `prefer_acp_v2` on cold and promoted starts.
- A legacy agent there completes its turn over a fresh v1 connection.
- Antigravity and every other runtime never send the preference.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/acp_preview.go","apps/backend/internal/agent/runtime/lifecycle/acp_preview_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_launch.go","apps/backend/internal/agentctl/server/process/acp_preview.go","apps/backend/internal/agentctl/server/process/acp_preview_test.go","apps/backend/cmd/mock-agent/acp_preview.go","apps/web/e2e/fixtures/ssh-test-base.ts","apps/web/e2e/fixtures/remote-docker-test-base.ts","apps/web/e2e/tests/ssh/launch-task.spec.ts","apps/web/e2e/tests/remote-docker/remote-docker-task.spec.ts","docs/public/agents-and-profiles.md","apps/backend/internal/agent/runtime/lifecycle/project_mcp_delivery_test.go","apps/web/e2e/helpers/remote-acp-v2.ts"],"scenarios":[{"id":"eligibility","ac":["AC-AGENTS-ACP-V2-001.2"],"owner":"01-remote-eligibility","setup":"launch requests for each runtime and for Antigravity","action":"resolve the preference on cold and promoted paths","expected":"v2 only for local, SSH and Remote Docker, never for Antigravity","check":"lifecycle Go tests","surfaces":[]},{"id":"legacy-fallback","ac":["AC-AGENTS-ACP-V2-001.3"],"owner":"01-remote-eligibility","setup":"mock agent as a legacy peer on both remote executors","action":"run the existing launch cases and the agentctl fallback tests","expected":"one fresh v1 process, then a completed turn","check":"process Go tests and managed Playwright, containers","surfaces":[]},{"id":"remote-v2","ac":["AC-AGENTS-ACP-V2-001.2"],"owner":"01-remote-eligibility","setup":"profile with E2E_MOCK_AGENT_ACP_V2=true on both remote executors","action":"complete a turn, restart the backend, send another prompt","expected":"the v2-only reply is stored once per prompt and the session settles","check":"managed Playwright, containers","surfaces":[]}]}
```

## Verification

The highest risk is a restart that reattaches to a running remote v2 agent. The
v2 cases must read the stored messages after the restart and count the replies.

Run from the repository root. The two Go commands are independent. Run the browser
command alone because it starts containers.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run 'ACPSelection|ACPV2|RetainedACP' -count=1)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/process -run 'LegacyRestart|ACPPreview|ACPV2' -count=1)
(cd apps/web && pnpm e2e:run --host --project containers tests/ssh/launch-task.spec.ts tests/remote-docker/remote-docker-task.spec.ts -- --retries=0)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

CI runs the remaining `containers` suite, including Remote Docker recovery.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/acp_preview.go`
- `apps/backend/internal/agent/runtime/lifecycle/acp_preview_test.go`
- `apps/web/e2e/tests/ssh/launch-task.spec.ts`
- `apps/web/e2e/tests/remote-docker/remote-docker-task.spec.ts`
- `docs/public/agents-and-profiles.md`

## Dependencies

None.

## Risks

- A remote test that relied on v1-only mock behavior can fail after the fallback
  restart. Fix the fixture only if the product behavior is correct.

## Parallelism

`sequential`

## Inputs

- [Launch admission design](../../specs/agents/system-design/acp-v2-preview.md#launch-admission-and-negotiation)
- [Original negotiation delivery](../acp-negotiation-and-scheduled-turns/plan.md)
- `apps/web/e2e/tests/chat/acp-v2-preview.spec.ts` for the local restart pattern.

## Results

All three scenarios passed. Attempt 1 of the two container scenarios was blocked by Docker socket access; attempt 2 ran them on the same working tree.

```json
[{"id":"eligibility","attempt":1,"digest":"805b570a0332b78bbfd76a00049cf40dfb3f65525c06a381f7a7abc9e489fee0","revision":"f05cdd1e91 (dirty working tree)","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/acp-lifecycle.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/acp-lifecycle.log":"68ac342b420a422a2f843faffd54599b9dab9f09dcb0a37910aed65f5f75e3c6"},"observed":"Lifecycle ACP selection and prepared-workspace tests passed for local, SSH and Remote Docker, excluded runtimes and Antigravity.","verdict":"pass"},{"id":"legacy-fallback","attempt":1,"digest":"805b570a0332b78bbfd76a00049cf40dfb3f65525c06a381f7a7abc9e489fee0","revision":"f05cdd1e91 (dirty working tree)","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/acp-process.log","~/.cache/kdev-control/runs/issue-6439-6441/docker-unavailable.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/acp-process.log":"bc1eba894d5e1d941d16d500b6143029315e532efe4139b3b335d07f5a1a91ec","~/.cache/kdev-control/runs/issue-6439-6441/docker-unavailable.log":"1a01cfa93ff5beb8c71fba0b9955669408038612025403798aeba2a8ad76c77b"},"observed":"Agentctl legacy fallback Go tests passed; the required SSH and Remote Docker container browser cases could not run because the Docker daemon socket is not accessible in this environment.","verdict":"blocked"},{"id":"remote-v2","attempt":1,"digest":"805b570a0332b78bbfd76a00049cf40dfb3f65525c06a381f7a7abc9e489fee0","revision":"f05cdd1e91 (dirty working tree)","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/docker-unavailable.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/docker-unavailable.log":"1a01cfa93ff5beb8c71fba0b9955669408038612025403798aeba2a8ad76c77b"},"observed":"Not run: the Docker daemon socket is not accessible in this environment, so the SSH and Remote Docker ACP v2 browser cases remain pending.","verdict":"blocked"},{"id":"legacy-fallback","attempt":2,"resolution":"Granted this host temporary Docker socket access, installed docker-buildx and ran the fixtures with umask 022; no product change.","digest":"805b570a0332b78bbfd76a00049cf40dfb3f65525c06a381f7a7abc9e489fee0","revision":"f05cdd1e91 (dirty working tree)","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/acp-process.log","~/.cache/kdev-control/runs/issue-6439-6441/e2e-containers-ssh.log","~/.cache/kdev-control/runs/issue-6439-6441/e2e-containers-remote-docker.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/acp-process.log":"bc1eba894d5e1d941d16d500b6143029315e532efe4139b3b335d07f5a1a91ec","~/.cache/kdev-control/runs/issue-6439-6441/e2e-containers-ssh.log":"f5229f5ce44bc7dd23b7ae033facf4fbde3e0388a0fd4b6b24e81587209fe10a","~/.cache/kdev-control/runs/issue-6439-6441/e2e-containers-remote-docker.log":"563690559d57621d0fe15a519794c51e3e4e9b7444986bef1237c6519952885b"},"observed":"Agentctl legacy fallback Go tests passed, and the existing launch cases with the legacy mock agent completed on SSH (10 cases) and Remote Docker (4 cases).","verdict":"pass"},{"id":"remote-v2","attempt":2,"resolution":"Granted this host temporary Docker socket access, installed docker-buildx and ran the fixtures with umask 022; no product change.","digest":"805b570a0332b78bbfd76a00049cf40dfb3f65525c06a381f7a7abc9e489fee0","revision":"f05cdd1e91 (dirty working tree)","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/e2e-containers-ssh.log","~/.cache/kdev-control/runs/issue-6439-6441/e2e-containers-remote-docker.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/e2e-containers-ssh.log":"f5229f5ce44bc7dd23b7ae033facf4fbde3e0388a0fd4b6b24e81587209fe10a","~/.cache/kdev-control/runs/issue-6439-6441/e2e-containers-remote-docker.log":"563690559d57621d0fe15a519794c51e3e4e9b7444986bef1237c6519952885b"},"observed":"The ACP v2 turn before and after a backend restart passed on SSH and on Remote Docker. The Remote Docker cases in the SSH log failed on host setup (missing buildx, umask 002) and passed in the later Remote Docker run.","verdict":"pass"},{"id":"eligibility","attempt":2,"digest":"8c1efaa298ea03ce8a3c5f1013480bc1a8c905b39f58ef8bdcd8a0f856425d44","revision":"c42bfdf368","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/rebased/lifecycle.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/rebased/lifecycle.log":"5ba4d3e368291a60e5916671c102fe18b3cfb27a95b3049da7924cfa9f423283"},"observed":"ACP selection tests passed on the rebased commit.","verdict":"pass","resolution":"Reran after the commit hook reformatted inputs and the branch was rebased on main."},{"id":"legacy-fallback","attempt":3,"digest":"8c1efaa298ea03ce8a3c5f1013480bc1a8c905b39f58ef8bdcd8a0f856425d44","revision":"c42bfdf368","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/rebased/process.log","~/.cache/kdev-control/runs/issue-6439-6441/rebased/e2e-containers.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/rebased/process.log":"edb6025fa205877f904e4550da543e8b4f7448dfa9562d90f61532f348b533ef","~/.cache/kdev-control/runs/issue-6439-6441/rebased/e2e-containers.log":"9465f8573abdc93ef43680c540a2eb6a6e5eb28086994acc4b0fc24e894b9438"},"observed":"Agentctl fallback tests and all 14 SSH and Remote Docker container cases passed.","verdict":"pass","resolution":"Reran after the commit hook reformatted inputs and the branch was rebased on main."},{"id":"remote-v2","attempt":3,"digest":"8c1efaa298ea03ce8a3c5f1013480bc1a8c905b39f58ef8bdcd8a0f856425d44","revision":"c42bfdf368","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/rebased/e2e-containers.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/rebased/e2e-containers.log":"9465f8573abdc93ef43680c540a2eb6a6e5eb28086994acc4b0fc24e894b9438"},"observed":"ACP v2 turns before and after backend restart passed on SSH and Remote Docker (14/14).","verdict":"pass","resolution":"Reran after the commit hook reformatted inputs and the branch was rebased on main."}]
```
