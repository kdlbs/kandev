---
id: "01-accept-status-notification"
title: "Accept the advisory ACP auth status notification"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-AGENTS-SESSION-AUTHENTICATION-001
acceptance_criteria:
  - AC-AGENTS-SESSION-AUTHENTICATION-001.1
  - AC-AGENTS-SESSION-AUTHENTICATION-001.5
system_design:
  - ../../specs/agents/system-design/session-authentication-recovery.md
---

# Accept the advisory ACP auth status notification

## Summary

Allow the exact inbound `auth/status_update` notification on the common agentctl ACP client connection. The notification stays advisory and does not create authentication recovery state.

## In scope

- Register the notification on the shared connection used by task sessions, capability probes, and utility prompts.
- Preserve the current default handling for other vendor notifications and inbound requests.
- Confirm that the SDK processes a later notification after the advisory message.

## Out of scope

- Parse or persist authentication status from notification payloads.
- Change authentication recovery state or user-facing behavior.

## Acceptance

- The shared connection accepts the exact `auth/status_update` notification, while recovery remains tied to typed session-operation errors.
- A following notification is processed after `auth/status_update`.
- An unrelated vendor notification reaches the callback only after explicit opt-in.

## Verification

Run from the repository root:

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/agentctl/server/acp -run 'TestAuthStatusNotification|TestClientAllowedExtensionNotifications|TestClientDefaultRejectsCopilot')
(cd apps/backend && go test -trimpath -count=1 -tags fts5 ./internal/agentctl/server/adapter/transport/acp -run 'Test(New|Load|Resume)SessionAuthenticationFailure|TestMaybeEmitAuthRequired')
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/acp/connection.go`
- `apps/backend/internal/agentctl/server/acp/client_extension_notification_test.go`
- `docs/specs/agents/requirements/session-authentication-recovery.md`
- `docs/specs/agents/system-design/session-authentication-recovery.md`
- `docs/plans/acp-auth-status-notification/plan.md`

## Dependencies

None.

## Risks

- The connection must accept the notification before the ACP initialize handshake completes.

## Results

- The ACP notification tests passed with the first command.
- The session authentication tests passed with the second command.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `git diff --check` passed.
- The PR author reports that notification and connection tests passed ten consecutive runs. The author also reports that Windows session authentication tests passed with CGO and `fts5`.
- The PR author reports that the rest of the ACP client package passed on Windows without `TestResolvePath`. The author attributes that test's failure to Unix path assumptions and reports reproducing those assumptions with upstream files restored through a Go overlay. This Windows result was not rerun in the current environment.
