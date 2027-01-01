# ADR-2026-11-30-opt-in-http-plugin-repository-transport: Opt-In HTTP Transport for Plugin Repository Providers

**Status:** proposed
**Date:** 2026-11-30
**Area:** backend, frontend, protocol, security

## Context

`ADR-2026-07-31-plugin-repository-provider-extensions`, `ADR-2026-07-31-provider-neutral-git-credential-broker`, and `ADR-2026-08-26-server-owned-plugin-repository-task-resolution` require plugin-supplied repository descriptors and managed plugin Git credentials to use HTTPS exclusively.

Self-hosted code hosts such as Forgejo and Gitea are frequently deployed on private intranets over plain HTTP (`ROOT_URL=http://forge.internal:3000`) behind internal networks without TLS or with private CAs that operators do not distribute to every executor. Built-in self-managed GitLab already supports configured HTTP origins for clone URLs and credentials, while plugin repository providers cannot opt in. Today, configuring a Forgejo plugin with an HTTP instance URL succeeds in plugin settings and then fails at repository registration or task creation with a generic invalid-descriptor error.

Relaxing HTTPS enforcement globally or by default would expose access tokens in cleartext to any observer on the network path and would weaken origin guarantees for HTTPS providers.

## Decision

Kandev preserves HTTPS as the strict default for all plugin repository providers and adds an explicit, admin-managed, per-plugin opt-in (`allow_insecure_http`, defaulting to `false`) on installed plugins that declare `repository_providers`:

1. **Policy ownership and persistence:** `allow_insecure_http` is stored as a host-managed field on `store.Record` (persisted alongside `auto_update` in the plugin installation record, carried forward on in-place upgrades while the plugin still declares `repository_providers`, and deleted on uninstall). Only instance administrators may mutate it via `PUT /api/plugins/:id/insecure-http`.
2. **Default HTTPS enforcement and actionable rejection:** While `allow_insecure_http` is `false`, Kandev rejects HTTP plugin descriptors in `repositories.inspect`, bare URL discovery, plugin Host `Tasks.Create`, trusted-descriptor resolution, clone URL repair, initial clone/refresh, and Git credential lease issuance/redemption. When a plugin descriptor fails validation solely because it uses a valid, credential-free, exact-origin HTTP URL while the opt-in is disabled, Kandev returns a dedicated stable error code (`repository_selection_insecure_http`) across HTTP, WebSocket, and MCP surfaces (mapped to localized i18next copy in the web UI) explaining that HTTPS is required unless insecure HTTP is enabled for the plugin in Settings > Plugins.
3. **Exact-origin HTTP admission when opted in:** When `allow_insecure_http` is `true` for the active manifest owner of a provider, Kandev accepts `http://` `provider_host` and `clone_url` values only if both are credential-free, carry no query or fragment, pass raw-authority safety checks, and share an identical canonical `scheme://host[:port]` origin (normalizing explicit default ports `:80` on `http` and `:443` on `https` to match Git's host normalization, while keeping non-default ports such as `:3000`, `http://h:443`, and `https://h:80` distinct). Schemeless hosts still default to HTTPS; SSH remotes are never rewritten to HTTP; built-in GitHub remains HTTPS-only unconditionally.
4. **Scheme-scoped Git credentials and fail-closed revocation:** Managed Git credential identities, broker leases, reissue capabilities, `agentctl git-credential` helper scopes, and Git config helper keys (`credential.<scheme>://<host>.helper`) bind explicitly to the transport scheme (`https` or `http`, defaulting to `https` when omitted for wire compatibility). Credentials issued for an HTTP origin are never redeemed for HTTPS or for any other host, port, or path, and HTTPS leases are never redeemed over HTTP. Disabling `allow_insecure_http` immediately revokes all active `http`-scheme Git credential leases for that plugin's declared providers via `Broker.RevokeProviderScheme(providerID, "http")` (leaving active HTTPS leases for the same provider untouched), and live authorization re-checks the policy on every initial clone, refresh, lease issuance, redemption, and reissue so pre-existing HTTP repositories and reissue capabilities fail closed.
5. **No `pluginsdk` wire break:** Existing repository-provider plugins (such as `kandev-plugin-forgejo` v0.5.0) continue using the existing `repositories.inspect`, `ResolveGitCredential`, and `GetGitCredentialBinding` contracts without protocol changes.

## Consequences

- Intranet Forgejo/Gitea operators can explicitly opt a repository-provider plugin into HTTP clone origins with an unambiguous cleartext-credential warning, while every other plugin and all default installations remain strictly HTTPS-only.
- Disabling the opt-in immediately blocks subsequent HTTP credential redemptions, reissues, clones, and refreshes without deleting persisted repository metadata.
- Executor credential wiring (`Worktree`, `Local`, `Docker`, `SSH`, `Kubernetes`, `Sprites`, and plugin executors) and `agentctl git-credential` carry explicit protocol matching alongside host and path, keeping remote executor broker transport itself HTTPS-only for non-local executors.
- Existing `CredentialBrokerRequest` and sealed reissue capabilities without an explicit protocol field continue to decode as `https`, preserving seamless upgrade compatibility.

## Alternatives Considered

- **Per-workspace HTTP opt-in instead of per-plugin:** Rejected for the initial implementation because plugin installations, `config_schema` instance URLs, and `repository_providers` ownership are instance-level and admin-managed. A per-workspace setting would require workspace-scoped policy storage and UI switching inside an instance-scoped plugin detail screen while still leaving HTTPS repositories in other workspaces untouched under per-plugin exact-origin binding.
- **Reject HTTP at plugin configuration time only:** Rejected because it leaves intranet HTTP Forgejo/Gitea setups completely unusable even though Kandev already has transport and credential-helper machinery for HTTP GitLab origins.
- **Allow HTTP by default for all plugin providers:** Rejected because it silently exposes Git tokens in cleartext without operator consent.
- **Store `allowInsecureHTTP` inside plugin `config_schema`:** Rejected because transport security policy belongs to the Kandev host, not plugin-controlled configuration; a plugin must not be able to weaken host credential-origin boundaries or bypass admin-owned warning UI.

## References

- [Issue #5600](https://github.com/kdlbs/kandev/issues/5600)
- [ADR-2026-07-31-plugin-repository-provider-extensions](2026-07-31-plugin-repository-provider-extensions.md)
- [ADR-2026-07-31-provider-neutral-git-credential-broker](2026-07-31-provider-neutral-git-credential-broker.md)
- [ADR-2026-08-26-server-owned-plugin-repository-task-resolution](2026-08-26-server-owned-plugin-repository-task-resolution.md)
- [Plugin Repository Task Creation Requirements](../specs/plugins/requirements/repository-provider-task-creation.md)
- [Plugin Repository Task Creation System Design](../specs/plugins/system-design/repository-provider-task-creation.md)
