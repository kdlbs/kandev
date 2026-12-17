---
id: "02-freehand-remote-credentials-docs"
title: "FreeHand remote credentials and docs"
status: in_progress
wave: 2
depends_on:
  - "01-add-freehand-acp-agent"
plan: "plan.md"
requirements:
  - REQ-AGENTS-FREEHAND-ACP-003
  - REQ-AGENTS-FREEHAND-ACP-004
acceptance_criteria:
  - AC-AGENTS-FREEHAND-ACP-003.1
  - AC-AGENTS-FREEHAND-ACP-004.1
  - AC-AGENTS-FREEHAND-ACP-004.2
  - AC-AGENTS-FREEHAND-ACP-004.3
  - AC-AGENTS-FREEHAND-ACP-004.4
system_design:
  - ../../specs/agents/system-design/freehand-acp-agent.md
---

# Task 02: FreeHand Remote Credentials and Docs

## Summary

Deliver FreeHand credentials and sessions to remote executors, and document
the FreeHand agent for users.

## In scope

- `FreeHandACP.RemoteAuth()`: the `files` method copies `.freehand/auth.json`
  into `.freehand`, and the `env` methods cover `OPENAI_API_KEY` and
  `ANTHROPIC_API_KEY`.
- `SessionDirTemplate: "{home}/.freehand"` and
  `SessionDirTarget: "/root/.freehand"` in `RuntimeConfig`.
- Tests for the remote auth methods, the provider env keys derived by
  `remoteauth.ProviderEnvKeys`, and the container session directory.
- A FreeHand section in `docs/public/agents-and-profiles.md` and the
  production registry list. The section covers sign-in (`freehand login`,
  `freehand login <provider>`), subscriptions FreeHand cannot use, the CLI
  flags limitation, the lack of an approval boundary, and remote credentials.
  Use `/docs-maintainer`.
- After both work orders pass, promote the requirement to `active`, the
  design to `current`, and the plan to `implemented`.

## Out of scope

- SSH allowlist changes. Both keys are already forwarded.
- Merging remote-only `auth.json` entries, and copying `config.json` or
  sessions.

## Acceptance

1. Tests show the two `env` methods and the `files` method with
   `SourceFiles` for `darwin` and `linux`. `ProviderEnvKeys` returns
   `ANTHROPIC_API_KEY` and `OPENAI_API_KEY` for `freehand-acp`, and the
   expanded container session directory targets `/root/.freehand`.
2. A Docker executor task with **Copy auth files** selected runs a FreeHand
   prompt on the host's ChatGPT sign-in.
3. The docs and spec validators pass.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/agent/agents/ -run 'NewACPAgents|FreeHand')
(cd apps/backend && go test -trimpath ./internal/agent/remoteauth/ ./internal/agent/runtime/lifecycle/ -run 'ProviderEnv|SessionDir|FreeHand')
make -C apps/backend lint
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
```

## Likely files

- `apps/backend/internal/agent/agents/freehand_acp.go`
- `apps/backend/internal/agent/agents/freehand_acp_test.go`
- `apps/backend/internal/agent/agents/new_acp_agents_test.go`
- `apps/backend/internal/agent/remoteauth/provider_env_test.go` (new)
- `docs/public/agents-and-profiles.md`
- `docs/specs/agents/requirements/freehand-acp-agent.md`, `docs/specs/agents/system-design/freehand-acp-agent.md`, `plan.md`

## Dependencies and risks

- Depends on Task 01's agent type.
- Remote ChatGPT refresh-token rotation can invalidate the host copy. The docs
  name the recovery steps.

## Results

Implemented FreeHand remote credentials and public docs.

- `RemoteAuth` copies only `.freehand/auth.json` into `.freehand` for `darwin`
  and `linux`. The copy covers ChatGPT and saved API-key sign-ins; the separate
  Copilot SDK secure store is not copied. The `OPENAI_API_KEY` and
  `ANTHROPIC_API_KEY` env methods are declared, and the Anthropic method
  merges `"provider": "anthropic"` into the destination config.
- `Runtime` keeps `{home}/.freehand` as the session directory and mounts it at
  `/root/.freehand` in containers.
- `remoteauth.ProviderEnvKeys` returns exactly the two provider keys. Shared
  container mount coverage now includes FreeHand.
- `docs/public/agents-and-profiles.md` covers sign-in, unsupported
  subscriptions, the CLI flag limitation, the missing approval boundary, and
  remote credentials. The production registry list includes FreeHand.

Status: code complete. The Docker copy-auth acceptance remains pending. The
requirement and system design stay `draft`, and the plan stays `in-progress`,
until that live acceptance completes.

Verification:

- `(cd apps/backend && go test -trimpath ./internal/agent/agents/ -run 'FreeHand' -count=1)`
- `(cd apps/backend && go test -trimpath ./internal/agent/remoteauth/ -run 'ProviderEnv' -count=1)`
- `(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle/ -run 'SessionDir|FreeHand' -count=1)`
- `python3 scripts/list-docs.py validate`
- `python3 scripts/lint-spec-files.py --all`
- `node scripts/validate-public-docs.mjs`

Not run: the Docker executor copy-auth acceptance. It needs a host FreeHand
sign-in and a running Docker executor.

