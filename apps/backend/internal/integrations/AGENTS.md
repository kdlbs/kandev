# Third-party integrations

Read the [integration playbook](../../../../.agents/skills/add-integration/SKILL.md)
when adding an integration or changing service wiring, credential adapters,
auth-health polling, mocks, frontend components, or provider data models.

## Backend invariants

- Workspace credential IDs must follow the native `secrets.IsWorkspaceIntegrationID` contract. Those exact service-owned keys support cross-maintainer CRUD and copy in the encrypted store, including legacy rows. Keep caller identity intact; personal provider keys remain user-scoped. User-visible and generic agent-reference APIs exclude workspace integration keys. Connection services must authorize workspace and persisted resource authority before accessing them.
- For a per-watch `MaxInflightTasks` cap, `WatcherSource.WatchMetadataKey()` must return the same watch ID metadata key that the source writes to `BuildTaskRequest.Metadata`. `CountOpenWatcherCreatedTasks` uses that key to count open tasks for the watch. An empty key makes the throttle treat the watch as uncapped.

## Per-user scoping (the integration route group is query-only)

The global `integrationWorkspaceScopeMiddleware` (`backendapp/helpers.go`) only
authorizes the workspace named in the **`workspace_id` query param**, and it
**falls through when that param is absent**. So two shapes bypass it and MUST
guard themselves at the service layer:

- **A body-supplied workspace** — e.g. `POST /config/copy`'s `targetWorkspaceId`.
  The middleware authorizes the source (query) but never the target (body), so a
  copy must call `authorizeWorkspaceAccess` on **both** source and target, up
  front — before any per-workspace side effect (the pre-write `UpdateAuthHealth`
  flip counts). Mirror `github/copy.go`.
- **An omitted `workspace_id`** — `normalizeWorkspaceID("")` resolves a global
  *default* workspace not owned by the caller. User-facing config entry points
  resolve+authorize in one step via `resolveWorkspaceID(ctx, id)` instead of bare
  `normalizeWorkspaceID`. The unscoped `ListAllIssueWatches` (reached by omitting
  `workspace_id`) filters to the caller's workspaces; an identity-less internal
  caller (nil authorizer) still sees all, preserving poller use.

Configuration authority is separate from runtime reach. Wire
`SetWorkspaceDecisionAuthorizer(taskSvc.WorkspaceDecisionByID)` alongside the
runtime workspace authorizer. Connections persist immutable `team_managed`:
legacy and owner-created rows default protected, while maintainer-created rows
are team-managed. Project `can_manage` from the current caller and stored row.
Configuration mutations, copies, and OAuth completion must recheck the stored
authority under the existing workspace mutation gate before health, secret,
client, or cleanup effects. A copy checks both source authority and target
creation/replacement authority. Validate normalized effective authentication
methods before resolving ambient credentials or making network requests.

Wire the boundary with `SetWorkspaceAuthorizer(taskSvc.AuthorizeWorkspaceAccess)`
in `backendapp/helpers.go`; nil (unit tests, auth disabled) means unscoped.
Denials surface `repoerrors.ErrWorkspaceNotFound`, which handlers map to 404 (no
existence leak). Jira, Linear, Sentry, and GitLab's `ListAllIssueWatches` all
filter through this mechanism.

## Auto-link guarantee (GitHub pull requests / GitLab merge requests)

For pull or merge request auto-linking, read [auto-link guidance](AUTO-LINK.md).

## Provider-specific behavior

- **Sentry — multiple instances per workspace:** unlike the one-config-per-workspace integrations, `sentry_configs` is keyed by an instance `id` (UUID) with a `workspace_id` column + `UNIQUE(workspace_id, name)`, so a workspace holds several named instances. Secrets are keyed `sentry:instance:<id>:token`. Issue watches carry a nullable `sentry_instance_id` FK (`ON DELETE RESTRICT`); the bound instance is immutable. The HTTP surface is instance CRUD under `/api/v1/sentry/instances?workspace_id=` (no install-wide `/config`); deleting an in-use instance is 409 `SENTRY_INSTANCE_IN_USE`. See ADR-0030.
- **Azure DevOps is a plugin, not a built-in integration:** it ships as the `kandev-plugin-azure-devops` runtime plugin. Do not add Azure DevOps code to the host; plugin-provider gaps belong in generic plugin contracts.
