---
id: "03-document-remote-auth"
title: "Document remote agent authentication"
status: complete
wave: 3
depends_on:
  - "02-create-auth-mode"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.6
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 03. Document remote agent authentication

## Summary

Document how to choose an authentication mode and set up supported subscription
credentials. Explain recovery during a Kandev restart and Kubernetes Pod replacement.

## In scope

1. Add a **Remote Credentials** section to `docs/public/executors.md` as the
   shared how-to. Show **Settings > Executors > profile > Remote Credentials**,
   the mode labels, new defaults, and the optional `config.auth_mode` key. Explain
   that a legacy profile stays automatic until the user saves a mode. Supply
   the SSH and other remote defaults and the role of selected methods and
   agent provider environment. Explain that explicit `managed` replaces
   conflicting inherited provider environment, while `executor` uses the
   destination's login and auth files. If the worker lacks a usable login, the
   CLI reports its provider authentication error. Existing method selections
   stay saved and inactive in executor mode. Git identity and portable bundles
   are independent.
2. Link this section from SSH, Sprites.dev, and both Docker runtime descriptions
   in `executors.md`. Scope managed delivery and admission statements to the
   correct mode. Keep SSH test-and-trust, Git identity limitations, the Sprites
   API token, image build, and Docker transport guidance accurate. In `docker.md`,
   correct the stale Remote Docker support statement beside the agent-environment
   guidance and link to the mode section. Distinguish the controller login,
   daemon SSH login, and worker login.
3. Give short managed setup instructions for Codex and Claude Code. For Codex,
   direct the reader to **Copy auth files** from the controller account that
   owns `~/.codex/auth.json`. For Claude Code, use `claude setup-token` and
   select a stored `CLAUDE_CODE_OAUTH_TOKEN` secret. Cover the independent
   `ANTHROPIC_API_KEY` route and qualify the existing agent-profile guidance in
   `agents-and-profiles.md`. Describe where copies live for the documented
   runtime and how users recover when provider login expires. Provider CLI
   login and refresh govern subscription credentials. For retained workloads,
   describe the existing auth-mode compatibility check before a native resume.
4. Link `k8s.md` to the mode section from Kubernetes setup. Distinguish agent
   authentication from kubeconfig and in-cluster access. Keep the existing
   `split-v1` managed-PVC description and deployment prerequisites. Include the
   limits of the Codex API-key and ACP gateway qualification. Codex subscription
   auth stays in ephemeral storage and uses conversation history when Pod
   replacement loses native state. Existing claims, older layouts, and
   `emptyDir` have their current storage limits.
5. Link to the existing **Agent lifetime and reconnect** and **Offline budget**
   sections for downtime. Distinguish continued turns in a surviving worker
   with provider reachability and valid credentials, replay of retained output
   after reconnect, and Kandev-dependent tool or credential requests. Use the
   existing per-executor recovery limits for compute loss and credential expiry.
   Keep public claims at shipped support. Mode A1/A2, the loopback proxy, and
   automated enterprise refresh remain later work.

## Exclusions

The public pages document the merged and implemented behavior for this slice.
Phase 1B state layouts and future proxy behavior belong to their own delivery work.

## Acceptance

1. Users can choose and save the correct mode from the named settings location.
   The guides explain the legacy omission behavior and both subscription flows.
2. Users can tell which Kubernetes storage survives Pod replacement and what
   a still-running remote agent can do while Kandev is unavailable.
3. Shared guidance has one owner under `docs/public/`. Executor-specific
   sections link to it and retain their existing operational prerequisites.

## Verification

Apply `/docs-maintainer` and [the public docs guide](../../public/README.md).
Keep `executors.md` and `agents-and-profiles.md` reference-oriented. Keep
the Docker and Kubernetes changes in their deployment how-to sections.
Verify copy and recovery claims against the source in the implementation
checkout. Verify that every new relative link resolves.

Run from the repository root.

```bash
for term in 'Remote Credentials' 'auth_mode' 'split-v1' 'CLAUDE_CODE_OAUTH_TOKEN' 'offline budget' 'Copy auth files' 'claude setup-token' 'ANTHROPIC_API_KEY' 'conversation history' 'Agent lifetime and reconnect'; do
  rg -n -F "$term" docs/public/executors.md docs/public/docker.md docs/public/k8s.md docs/public/agents-and-profiles.md >/dev/null || { echo "missing required docs term: $term" >&2; exit 1; }
done
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- [Executors](../../public/executors.md)
- [Docker](../../public/docker.md)
- [Kubernetes](../../public/k8s.md)
- [Agents and profiles](../../public/agents-and-profiles.md)
- [Coordinate work](../../public/coordination.md)

## Dependencies

Task 02 establishes the final create and edit labels and save behavior. The
Kubernetes storage and lifecycle descriptions use the merged #5610 behavior.

## Risks

Provider login, worker survival, credential storage, and delivery replay have
different failure conditions. Describe each guarantee where it applies.

## Parallelism

`sequential`

## Inputs

- [Requirements and system design](plan.md#overview)
- [Agent durable state copy flow design](../../specs/agents/system-design/agent-durable-state-contract.md)
- `apps/backend/internal/agent/agents/{codex_acp,claude_acp}.go`
- `docs/public/README.md` and `/docs-maintainer`

## Results

Completed. `executors.md` has a shared **Remote Credentials** section covering
mode selection, defaults, legacy automatic behavior, managed delivery,
destination-owned logins, Codex and Claude setup, credential lifetime, and
downtime behavior. SSH, Sprites, Local Docker, Remote Docker, and Kubernetes
sections link to it and keep their operational prerequisites. `docker.md`
replaces the stale unimplemented-Remote-Docker statement and distinguishes
controller, daemon, and container logins. `k8s.md` links agent authentication
from Kubernetes setup, keeps the `split-v1` details, and qualifies Codex
subscription and API-key/gateway storage. `agents-and-profiles.md` qualifies the
agent-profile credential guidance by authentication mode. `coordination.md` no
longer says Remote Docker is unimplemented; it names the multi-repository flows
that do not yet offer that runtime. The plugin executor section distinguishes
managed authentication uploads from non-auth portable bundles, and the managed
Kubernetes guidance states that PodTemplate-authored provider variables remain
in the Pod.

Verification:

- `node --test scripts/validate-public-docs.test.mjs` passed all 63 checks.
- `node scripts/validate-public-docs.mjs` validated 56 published pages.
- Each required credential, mode, recovery, and `split-v1` claim matched
  independently; the command fails when any one term is absent.
