---
id: "02-reach-check"
specification_version: 1
title: "Docker reach check and repository-free start"
status: pending
wave: 2
depends_on: ["01-admission"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CARDISO-001
  - REQ-PLUGINS-CARDISO-003
acceptance_criteria:
  - AC-PLUGINS-CARDISO-001.2
  - AC-PLUGINS-CARDISO-003.1
  - AC-PLUGINS-CARDISO-003.2
system_design:
  - ../../specs/plugins/system-design/chat-home-card-isolation.md
---

# Task 02 · Docker reach check and repository-free start

## Summary

With sign-in off, a card chat starts only after its container fails to connect to Kandev. A card chat without a repository prepares cleanly. Security sensitive: the architect writes this.

## In scope

- agentctl `POST /api/v1/reach` and client call; TCP dial only.
- Call before the first agent start of each container start; typed errors `card_chat_backend_reachable` and `card_chat_check_failed`; stored pass with the listen address.
- Default Docker prepare script skips clone and branch checkout when there is no repository.

## Out of scope

- Probes for other executors; proxies the person runs.

## Acceptance

- Reachable, timed-out and missing-route results all stop the launch before any agent process.
- A changed listen address or a replaced container needs a new pass.
- Sign-in on starts without the check.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agentctl/server/api/reach.go","apps/backend/internal/agentctl/server/api/reach_test.go","apps/backend/internal/agent/runtime/agentctl/reach.go","apps/backend/internal/agent/runtime/lifecycle/card_chat_reach.go","apps/backend/internal/agent/runtime/lifecycle/card_chat_reach_test.go","apps/backend/internal/agent/runtime/lifecycle/docker_launch.go","apps/backend/internal/agent/runtime/lifecycle/default_scripts.go"],"scenarios":[{"id":"reach","ac":["AC-PLUGINS-CARDISO-001.2","AC-PLUGINS-CARDISO-003.2"],"setup":"fake agentctl answering connected, refused, timeout and 404","action":"start a card chat with sign-in off","expected":"only refused starts; others fail with their code","check":"Go TestCardChatReachCheck","surfaces":[],"risk":"high","cadence":"early","owner":"02-reach-check"},{"id":"no-repo","ac":["AC-PLUGINS-CARDISO-003.1"],"setup":"Docker launch without repository","action":"resolve the prepare script","expected":"no git clone or checkout","check":"Go TestDockerPrepareScriptWithoutRepository","surfaces":[],"owner":"02-reach-check"}]}
```

## Verification

```bash
cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run 'CardChatReach|DockerPrepareScript' -count=1
cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/api -run 'Reach' -count=1
```

## Files likely touched

- `apps/backend/internal/agentctl/server/api/reach.go`
- `apps/backend/internal/agentctl/server/api/reach_test.go`
- `apps/backend/internal/agent/runtime/agentctl/reach.go`
- `apps/backend/internal/agent/runtime/lifecycle/card_chat_reach.go`
- `apps/backend/internal/agent/runtime/lifecycle/card_chat_reach_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/docker_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/default_scripts.go`

## Dependencies

01-admission

## Risks

- A resume or recovered execution that skips the launch path would have no record; it must refuse card tools, not assume a pass.
- Custom prepare scripts with a clone line and no repository still report the existing script failure.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-home-card-isolation.md).

## Resume

## Results

Pending.
