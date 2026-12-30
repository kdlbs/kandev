---
status: current
system: integrations
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-001
---

# GitHub account access beside repository leases

## Purpose and boundaries

Follow the [account access decision](../../../decisions/2026-12-29-github-account-access-for-repository-tasks.md).

Managed launch and resume with attached GitHub repositories append one account
scope after the repository scopes. It reuses the scratch CLI eligibility rules
(PAT or named CLI, policy, explicit-token precedence, executor, actor, broker
transport) but has its own `account_scope` discriminator in the helper wire
format, lease, redemption, reissue capability, and broker HTTP requests. It has
no repository or path. It requires HTTPS on the connection host. Ineligibility
or issuance failure omits the scope and leaves the launch unchanged.

Redemption checks task, session, executor, actor, policy, connection source,
and connection generation. Unlike `scratch_cli`, it does not require empty task
inventory, and it may serve Git.

Selection keeps repository scopes first. The Git helper uses the account scope
only when no repository scope matches the requested host and path. A failure to
redeem a matching repository lease is final. Attached matching compares host,
owner, and repository, ignoring case. The `gh` shim first resolves the effective
target: URL and API path arguments, otherwise the repository flag, environment,
or checkout. An attached target selects its own repository scope and never uses
the account scope. Other commands validate against the selected repository scope
and use the account scope only when that selection or validation fails and the
target host matches. Commands with no outside target keep the primary repository
lease. The launch installs the Git
helper for the account host's HTTPS origin.

The primary environment variables keep describing the first repository scope,
so an older `agentctl` ignores the account entry and keeps today's restriction.
A running process keeps its launch environment until it is restarted.

## Requirement mapping

| Criteria under REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-001 | Design section |
| --- | --- |
| AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.28, 001.29 | Purpose and boundaries (selection) |
| AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.30, 001.31 | Purpose and boundaries (issuance, redemption) |
