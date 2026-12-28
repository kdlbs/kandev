---
id: "04-helper"
title: "agentctl connect helper"
status: done
wave: 4
depends_on: ["03-control-connection"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-002
  - REQ-EXECUTORS-MACHINE-ENROLL-005
  - REQ-EXECUTORS-MACHINE-ENROLL-006
acceptance_criteria:
  - AC-EXECUTORS-MACHINE-ENROLL-002.4
  - AC-EXECUTORS-MACHINE-ENROLL-005.3
  - AC-EXECUTORS-MACHINE-ENROLL-006.1
  - AC-EXECUTORS-MACHINE-ENROLL-006.3
  - AC-EXECUTORS-MACHINE-ENROLL-006.4
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
---

# Task 04: agentctl connect helper

## Summary

Add `agentctl connect <link-url>`. It confirms the destination, account,
project, and fingerprint locally, then reads the secret without echo. It
submits an idempotent claim and holds a reconnecting control connection until
the person exits it. It stores nothing.

## In scope

- `connect` dispatch in `runMain`, before flag parsing.
- The prompts. TTY input uses `term.ReadPassword`; otherwise one line is read
  from stdin. `golang.org/x/term` becomes a direct dependency.
- Claim retry with the same body, and enforcement of the address policy on
  `control_url`.
- The WebSocket client: challenge signing, 15-second heartbeats, backoff from
  1 to 30 seconds with full jitter, exit 2 on terminal states, and `goodbye` on
  SIGINT or SIGTERM.

## Out of scope

- Persistent mode, service installation, and running agents.

## Acceptance

- Against the real `remotemachines` handlers on `httptest.Server`, a declined
  confirmation makes no request, and an accepted one reaches `online` after
  approval.
- After the server is stopped and restarted on the same listener, the helper
  reconnects as the same machine.
- The helper process never puts the secret in its arguments or environment, and
  never writes a file.

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./cmd/agentctl/... -run Connect -count=1)
(cd apps/backend && make build-agentctl-linux build-agentctl-darwin-arm64)
```

## Files likely touched

- `apps/backend/cmd/agentctl/main.go`, `connect.go`, `connect_test.go`
- `apps/backend/go.mod`, `go.sum`

## Dependencies

Task 03.

## Risks

- `/dev/tty` behavior on macOS. Confirm it manually on darwin/arm64 before
  release (the manual verification step in the plan).

## Parallelism

`sequential`

## Inputs

- Design sections: Helper (`agentctl connect`), Control connection.

## Results

Done on 2026-12-14.

- `go test -trimpath -race ./cmd/agentctl/... -run Connect -count=1`: ok. A `-count=5` run is stable.
- `make build-agentctl-linux build-agentctl-darwin-arm64`: ok.
- `golang.org/x/term` moved from an indirect to a direct dependency.
- Deviations: the helper also exits 2 on `ended` and on close code 4403, and retries `5xx` claim responses up to five attempts.
