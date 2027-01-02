---
id: "02-enable-sprites"
specification_version: 1
title: "Turn it on for Sprites"
status: done
wave: 2
depends_on: ["01-agent-launcher"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-001.13
  - AC-EXECUTORS-SPRITE-RUNTIME-001.14
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 02: Turn it on for Sprites

## Summary

The Sprites executor sets `isolate_agent_node` on every agent instance. A live check proves that
an agent starts in a repository with an untrusted `mise.toml`.

## In scope

- The field at the Sprites caller of `agentctlInstanceRequest`, for first launch, reconnect and sibling sessions.
  Plugin executors share that builder, so the builder itself must not set it.
- A live test that creates and deletes its own sandbox.
- Public text: agents start without trusting the repository, and agent commands can still need `mise trust`.

## Out of scope

- Other executors.
- The user's existing sandboxes and tasks.

## Acceptance

- Sprites instance requests have the field, and requests of other executors do not.
- On a real Sprite 2, Codex and Claude initialize in a repository with an untrusted `mise.toml` and in one that selects Node.js 14.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_agent_node_e2e_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_agent_node_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go",
    "docs/public/executors.md",
    "docs/public/sessions-and-review.md"
  ],
  "scenarios": [
    {
      "id": "sprites-set-field",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.13"
      ],
      "owner": "02-enable-sprites",
      "setup": "a Sprites controller fixture that records instance requests, and a request from the shared builder",
      "action": "create a Sprites agent instance, and build a request for a plugin executor",
      "expected": "the recorded Sprites request has isolate_agent_node; the shared builder's request does not",
      "check": "TestSpritesInstanceRequestIsolatesAgentNode",
      "surfaces": []
    },
    {
      "id": "live-untrusted-repository",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.13",
        "AC-EXECUTORS-SPRITE-RUNTIME-001.14"
      ],
      "owner": "02-enable-sprites",
      "setup": "a temporary Sprite 2 with the built controller and two workspaces: this repository's mise.toml, and .tool-versions with Node.js 14",
      "action": "start codex-acp and claude-agent-acp through the instance API and initialize them, then run node from an agent environment",
      "expected": "both initialize in both workspaces; the command finds the mise shim; mise reports the file as untrusted; the sandbox is deleted",
      "check": "TestSpritesE2EAgentStartsInUntrustedMiseRepository",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "verification_kind": "staging",
      "prerequisites": [
        "SPRITES_API_TOKEN: an fm2_ token of a disposable Sprites 2 organization, supplied by the user",
        "KANDEV_REMOTE_CONTINUITY_SPRITES_DISPOSABLE_ORG=1, set by the user"
      ]
    }
  ]
}
```

## Verification

Run the live check first, because it is the only proof on a real sandbox. The most likely failure
is that the image resolves Node.js differently from the local test.

```bash
(cd apps/backend && go test -trimpath -tags fts5,sprites_e2e ./internal/agent/runtime/lifecycle -run '^TestSpritesE2EAgentStartsInUntrustedMiseRepository$' -count=1 -v -timeout=10m)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^(TestSpritesInstanceRequestIsolatesAgentNode|TestSpriteCreateInstanceRequestMapsEveryField)$' -count=1 -timeout=180s)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_agent_node_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_agent_node_e2e_test.go`
- `docs/public/executors.md`
- `docs/public/sessions-and-review.md`

## Dependencies

Task 01, which adds the field and the launcher.

## Risks

- The live check creates a billed sandbox. Its cleanup must run after a failure too.
- A skipped live check is not a pass.

## Parallelism

`sequential`

## Inputs

- [Agent Node.js](../../specs/executors/system-design/sprite-runtime.md#agent-nodejs)
- `executor_sprites_operations.go:606`: the Sprites caller of `agentctlInstanceRequest`.
- `executor_plugin.go:330`: the other caller, which must stay unchanged.
- `executor_sprites_token_test.go`: `TestSpritesAccountTokenStaysInBackend`, which records instance requests.
- `executor_sprites_remote_test.go`: `TestSpriteCreateInstanceRequestMapsEveryField`, the shared builder's test.
- `executor_sprites_prepare_e2e_test.go`: `TestSpritesE2ELongPrepareScript`, the live test pattern and its cleanup.
- `docs/public/sessions-and-review.md`: the **Agent startup blocked by mise** text.
- `docs/public/executors.md`: the Sprites.dev section.

## Results

```json
[
  {
    "id": "sprites-set-field",
    "attempt": 1,
    "revision": "8722177f1571cf9c5e7c45e3892ed5563f6aeaf6+dirty-worktree",
    "digest": "3c03529aa33b5d009a302d2d4ec3c94de023187615c083cefe61523151187273",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesInstanceRequestIsolatesAgentNode|TestSpriteCreateInstanceRequestMapsEveryField)$'",
    "observed": "Failed before the field was set, then passed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/sprites-field.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/sprites-field.log": "2ad424bab48b2b7f3f1e1dfa44a15a9f4bca3029379ef025fd6165de49f16408"
    },
    "verdict": "pass"
  },
  {
    "id": "live-untrusted-repository",
    "attempt": 1,
    "revision": "8722177f1571cf9c5e7c45e3892ed5563f6aeaf6+dirty-worktree",
    "digest": "3c03529aa33b5d009a302d2d4ec3c94de023187615c083cefe61523151187273",
    "command": "TMPDIR=/private/tmp go test -trimpath -tags sprites_e2e ./internal/agent/runtime/lifecycle -run '^TestSpritesE2EAgentStartsInUntrustedMiseRepository$' -timeout=10m",
    "observed": "Passed on a temporary Sprite 2: npx was refused in the workspace, Codex and Claude initialized with both toolchain files, agent commands found the mise shim, and the file stayed untrusted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/live.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/live.log": "0b4097e513c469184fe64cb34e9cc23e71b3d6f009b50efab4d83c6b9b93cd34"
    },
    "verdict": "pass",
    "proof_kind": "staging"
  }
]
```
