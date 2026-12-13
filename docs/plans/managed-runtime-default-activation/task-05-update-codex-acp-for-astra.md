---
id: "05-update-codex-acp-for-astra"
title: "Update Codex ACP for GPT-6.3 Astra"
status: done
wave: 5
depends_on:
  - "04-update-codex-acp-default"
plan: "plan.md"
requirements:
  - REQ-AGENTS-RUNTIME-UPDATES-001
  - REQ-AGENTS-RUNTIME-UPDATES-002
acceptance_criteria:
  - AC-AGENTS-RUNTIME-UPDATES-001.5
  - AC-AGENTS-RUNTIME-UPDATES-001.7
  - AC-AGENTS-RUNTIME-UPDATES-002.1
  - AC-AGENTS-RUNTIME-UPDATES-002.5
system_design:
  - ../../specs/agents/system-design/runtime-default-activation.md
  - ../../specs/agents/system-design/runtime-updates-01.md
---

# Task 05: Update Codex ACP for GPT-6.3 Astra

## Scope

Set the managed `@agentclientprotocol/codex-acp` default to `2.14.1`.
This release bundles Codex CLI `0.177.3`. GPT-6.3 Astra requires Codex CLI
`0.177.1` or later for ChatGPT sign-in. Model access depends on the
account's rollout.

- [Codex ACP 2.14.1 release](https://github.com/agentclientprotocol/codex-acp/releases/tag/v2.14.1)
- [OpenAI model availability and CLI requirements](https://help.openai.com/en/articles/20001275-chatgpt-work-and-codex)

The existing default-generation rules apply the new pin to future probes and
launches after startup. The standalone Codex App Server uses a separate pin.
The existing public guide covers managed runtime updates and rollback.

## Verification

The focused Go tests passed. Run these commands from `apps/backend`.

```bash
go test -trimpath -tags fts5 ./internal/agent/agents -run 'Test(Codex|ManagedNPM|ManagedAgents)' -count=1
go test -trimpath -tags fts5 ./internal/agent/managedruntime -count=1
```

Run the catalogue and qualification checks from the repository root.

- `node --test scripts/update-agent-runtime-pins.test.mjs` passed.
- An isolated `acpdbg` session reported bridge `2.14.1`, listed
  `gpt-6.3-astra`, and completed a prompt with the selected model.
- `node scripts/qualify-codex-acp-auth.mjs` passed. The installed bridge ran
  Codex CLI `0.177.3`. Gateway and ephemeral API-key authentication did not
  write `auth.json`. The API-key control wrote it as expected.
- `KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case harness,codex-acp`
  passed with loopback isolation. It covered the harness controls, `/openai`,
  and `/gateway/qualification`. The local preflight used a writable directory
  for its temporary mount source.
