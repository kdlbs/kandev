---
id: "01-login-attempts"
title: "Verify Codex login attempts"
status: done
wave: 1
depends_on: []
plan: "plan.md"
acceptance_criteria:
  - AC-AGENTS-CODEX-LOGIN-001.1
  - AC-AGENTS-CODEX-LOGIN-001.2
  - AC-AGENTS-CODEX-LOGIN-001.3
  - AC-AGENTS-CODEX-LOGIN-001.4
  - AC-AGENTS-CODEX-LOGIN-001.5
requirements:
  - REQ-AGENTS-CODEX-LOGIN-001
system_design:
  - ../../specs/agents/system-design/codex-chatgpt-login.md
legacy_specs: []
---

# Task 01. Verify Codex login attempts

[Requirements](../../specs/agents/requirements/codex-chatgpt-login.md) · [System design](../../specs/agents/system-design/codex-chatgpt-login.md) · [Research](../../audits/codex-chatgpt-sign-in-2026-12-27.md)

## Summary

Provide bounded, owner-scoped login attempts for both Codex adapters. No dependencies.

## In scope

- Extend apps/backend/internal/agent/hostutility alongside antigravity_login.go and host_setup_readiness.go. Reuse hostcli/host_setup_auth.go process conventions and the agentctl utility boundary. Keep the interactive process separate from read-only probes.
- Register the three routes in capabilities/handlers/handlers.go. Validate runtime, permission and owner. Document deployment eligibility for operators. Return only the allowed interaction snapshot.
- Add fake process and handler coverage for early notifications, mismatched IDs, wrong account mode, cancellation races, conflicting homes, expiry, owner isolation, interlock, redaction and cleanup.

## Out of scope

UI, token custody, executor changes and hosted OAuth registration.

## Acceptance

1. Both methods confirm the selected runtime, including ACP home matching. Unsupported versions report a bounded fallback reason.
2. No foreign or stale attempt reveals interaction data or publishes success. Every exit reaps the process.
3. No synthetic sensitive markers reach logs, shared broadcasts or persistence.

## Verification

Run from the repository root.

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/agent/hostcli ./internal/agent/hostutility ./internal/agent/capabilities/handlers ./internal/agentctl/server/utility ./pkg/codexappserver)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

Implemented owner-bound POST, GET and DELETE routes and a supervised Codex app-server process. The process verifies ChatGPT account mode before Kandev rechecks the runtime. Protocol fixtures exercise early and foreign notifications, invalid URLs, wrong account type and cancellation. Manager and HTTP tests cover runtime selection, conflicting attempts, ownership, retention and authorization.

The target is the open-source Kandev distribution. Deployment eligibility is documented for operators. Native sign-in is available by default without a deployment check. Commercial and hosted services must use a separate integration.

The initial five Go packages passed with the fts5 tag. Go lint passed for the three affected packages. The installed Codex CLI 0.179.0 generated the expected browser and device response schemas.

Review follow-up added stable runtime selection across authentication, retained setup during probing, owner-scoped replacement after reload, compatibility handling for older CLIs and a bounded completion log. Lifecycle tests cover concurrent refresh, changed credentials, expiry, shutdown and ownership. HTTP tests cover response status, error redaction and private no-store headers.

After review, all five Go packages passed. The host utility tests passed again after test helper cleanup and lint reported zero issues across the four affected packages.
