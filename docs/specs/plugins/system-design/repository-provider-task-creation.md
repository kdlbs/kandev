---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-REPOSITORY-TASK-CREATION-001
  - REQ-PLUGINS-REPOSITORY-TASK-CREATION-002
---

# Plugin Repository Task Creation System Design

## Purpose and boundaries

The plugin system owns the server-side contract that turns an untrusted plugin
repository selection into an authoritative repository descriptor. The task
service consumes that contract before it writes a new task.

The task system continues to own task validation, idempotency, repository
attachment, branch policies, and task persistence. The workspace system
continues to own repository rows. The plugin keeps ownership of provider API
calls and external credentials.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-001.1` | [Create sequence](#create-sequence) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-001.2` | [Inspection action](#inspection-action) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-001.3` | [Trust boundary](#trust-boundary) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-001.4` | [Descriptor validation](#descriptor-validation) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-001.5` | [Failure contract](#failure-contract) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-001.6` | [Multi-repository preflight](#multi-repository-preflight) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-001.7` | [Compatibility](#compatibility) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-001.8` | [Failure contract](#failure-contract) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-001.9` | [Responsive behavior](#responsive-behavior) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-001.10` | [Native URL cache refresh](#native-url-cache-refresh) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-001.11` | [Native URL cache refresh](#native-url-cache-refresh) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-001.12` | [Native URL cache refresh](#native-url-cache-refresh) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-002.1` | [Opt-in HTTP repository transport](#opt-in-http-repository-transport) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-002.2` | [Opt-in HTTP repository transport](#opt-in-http-repository-transport) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-002.3` | [Per-plugin policy storage and API](#per-plugin-policy-storage-and-api) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-002.4` | [Plugin transport settings UI](#plugin-transport-settings-ui) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-002.5` | [Origin and descriptor validation](#origin-and-descriptor-validation) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-002.6` | [Origin and descriptor validation](#origin-and-descriptor-validation) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-002.7` | [Scheme-scoped Git credentials and helper](#scheme-scoped-git-credentials-and-helper) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-002.8` | [Executor and lifecycle helper wiring](#executor-and-lifecycle-helper-wiring) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-002.9` | [Live enforcement and lease revocation](#live-enforcement-and-lease-revocation) |
| `AC-PLUGINS-REPOSITORY-TASK-CREATION-002.10` | [Public documentation](#public-documentation) |

## Components and responsibilities

- `internal/plugins.Service` resolves the active manifest owner and invokes its
  standardized workspace-scoped `repositories.inspect` action. It limits,
  parses, and validates the response.
- A narrow task-service `RepositorySelectionResolver` interface accepts the
  verified workspace ID and an untrusted repository selection. Production
  composition adapts the plugin service to this interface. Focused task tests
  use a stub.
- `internal/task/service.Service` preflights all first-use plugin selections,
  replaces each one with an internal trusted descriptor, and only then enters
  the existing create and repository-attachment sequence.
- Task HTTP and WebSocket handlers map typed inspection failures to bounded
  client errors. The existing task-dialog submit path keeps the dialog open and
  shows the returned message in its error toast.
- The plugin fixture supplies deterministic list, inspect, and branch action
  results for backend and Playwright tests. It contains no real credentials.

## Data and contracts

No database migration or public task-create schema change is required. The
existing task-create repository fields remain selection hints. The internal
`TrustedProviderDescriptor` marker remains unavailable to JSON callers.

The task service classifies each selection before persistence:

- An existing `repository_id` or an internal trusted descriptor uses its
  existing server-owned path.
- A remote URL with a non-built-in provider uses the plugin resolver.
- A remote URL with an explicit built-in provider uses the existing built-in path.
- A blank-provider URL uses the task service's shared admission, including
  [provider discovery](repository-url-discovery.md) for URLs outside the public built-in path.
  An unsupported, malformed, ambiguous, or provider-mismatched URL fails before writes.

The resolver returns the existing internal repository input shape with a
complete descriptor and `TrustedProviderDescriptor` set by server code. It
does not return credentials.

## Inspection action

A plugin that supports first-use repository selection declares this action:

```yaml
actions:
  - key: "repositories.inspect"
    scope: "workspace"
    max_body_bytes: 16384
```

Kandev selects the active plugin from manifest ownership of the requested
provider ID. It does not accept a plugin ID from the request. It invokes the
action with verified workspace context and a small body:

```json
{
  "url": "https://code.example.com/owner/repository"
}
```

The URL is untrusted. The plugin must first prove that the URL belongs to its
configured provider connection. It must not send connection credentials to an
origin selected only by this value.

A successful response contains either a `repository` object or the same object
as the top-level response for compatibility with existing provider actions:

```json
{
  "repository": {
    "provider_id": "example-provider",
    "provider_host": "https://code.example.com",
    "provider_scope": "https://code.example.com/context-a",
    "provider_repository_id": "immutable-repository-id",
    "owner_or_project": "owner",
    "name": "repository",
    "clone_url": "https://code.example.com/owner/repository.git",
    "default_branch": "main"
  }
}
```

`{"matched":false}` is a normal no-match response. Pull-request inspection
envelopes may contain additional change-request fields, but task repository
resolution reads only the nested repository descriptor.

The host applies the declared request limit, a 15-second deadline, a 1 MiB
response limit, and typed action error classification. It does not retry the
action inside one task-create attempt.

## Trust boundary

The request's provider ID is used only to select a manifest ownership slot. The
active registry determines the plugin record. The remote URL and any other
request fields are lookup or pinning hints. They never become persisted
authority and never enter the Git credential broker.

The plugin response is authoritative because it arrives server-to-server from
the active manifest owner under verified workspace context. Installed plugin
code is trusted to use its own connection safely, but Kandev still validates
the returned descriptor before persistence.

The browser cannot set `TrustedProviderDescriptor`. The existing plugin Host
`Tasks.Create` adapter can still set it after its separate authenticated Host
authorization. These are the only two server-owned paths to the trusted
resolver.

## Descriptor validation

The plugin service and task service jointly enforce these rules before writes:

- The response provider ID equals the manifest-owned provider ID.
- Provider host is a normalized HTTPS origin without user information, or a
  normalized HTTP origin when `allow_insecure_http` is enabled for the active
  owning plugin.
- Provider scope is either empty or a valid normalized scope.
- Immutable provider repository ID, owner or project, name, clone URL, and
  default branch are present.
- Clone URL is credential-free HTTPS (or HTTP when `allow_insecure_http` is
  enabled for the active owning plugin) with no query or fragment, and its
  exact `scheme://host[:port]` origin matches the provider host.
- Optional immutable request hints, such as provider scope or repository ID,
  match the response. Mutable owner, name, host, clone URL, and branch values
  from the browser are ignored.
- The response is within size limits and contains one repository descriptor.

The existing trusted remote repository validator remains the final persistence
guard. Validation logic should be shared instead of creating a weaker plugin
action path.

## Create sequence

```mermaid
sequenceDiagram
    actor User
    participant UI as Native task dialog
    participant Task as Task service
    participant Plugins as Plugin service
    participant Plugin as Connected code-host plugin
    participant DB as Kandev database

    User->>UI: Select plugin repository and create task
    UI->>Task: Task fields plus repository selection
    Task->>Task: Authorize workspace and check external ID
    Task->>Plugins: Resolve selection in verified workspace
    Plugins->>Plugins: Find active manifest owner
    Plugins->>Plugin: repositories.inspect with untrusted URL
    Plugin-->>Plugins: Authoritative credential-free descriptor
    Plugins->>Plugins: Validate identity, origin, scope, and limits
    Plugins-->>Task: Internal trusted descriptor
    Task->>Task: Preflight all selected repositories
    Task->>DB: Create task, canonical repository, and association
    Task-->>UI: Created task
    UI-->>User: Open created task
```

Task-create idempotency stays first. If an external ID already names an
existing task, Kandev returns that task without contacting a plugin. For a new
task, plugin preflight runs after workspace authorization and request
normalization but before the task row insert.

After preflight, the existing `resolveTrustedRemoteRepository` and
`FindOrCreateRepository` path preserves canonical provider identity and
deduplicates a repository that another request registered concurrently.

## Multi-repository preflight

Kandev resolves repository selections in request order into an in-memory list.
It validates every plugin descriptor before it creates a task or repository
row. A failure discards the list and returns an error.

The service can resolve selections sequentially in the first implementation.
This avoids concurrent calls to the same plugin connection and keeps error
ordering deterministic. Repository database insertion continues through the
existing canonical identity lock after all external work succeeds.

This boundary prevents the issue's empty task and partially registered plugin
repository set. It does not make later blocker, branch-policy, attachment, or
database failures transactional. That broader create-atomicity work remains
separate.

## Failure contract

Inspection failures use typed categories instead of string matching:

| Failure | REST result | WebSocket result | User result |
| --- | --- | --- | --- |
| Invalid selection or descriptor | `400` | validation error | Correct the repository selection. |
| Provider or repository not found | `404` | not-found or validation error | Reconnect or select another repository. |
| Plugin inactive, timeout, rate limit, or upstream unavailable | `503` or typed retryable status | unavailable error | Retry after the provider is available. |

The response includes a stable error code for plugin repository resolution and
a bounded message. Logs can include workspace ID, provider ID, plugin ID,
action key, duration, and failure category. Logs and client responses exclude
secrets, authenticated URLs, plugin configuration, and raw response bodies.

Cancellation stops the action and returns without writes. A provider-specific
failure occurs before the task-created event and before task-create last-used
settings are recorded.

## Compatibility

- A non-empty workspace `repository_id` keeps the current authorized lookup.
- GitHub, GitLab, and Azure DevOps URLs keep the built-in parser.
- Plugin Host `Tasks.Create` keeps its authenticated trusted-descriptor path.
- REST, WebSocket, and MCP callers cannot set the internal trust marker.
- A provider without a valid workspace-scoped `repositories.inspect` action
  cannot create a task from a first-use repository. Its already-persisted
  repositories remain usable.
- Direct and nested repository action responses are accepted during the
  compatibility period. Public documentation defines the nested form as the
  preferred shape.

## Native URL cache refresh

`useBranchesByURL` and `usePRInfoByURL` own separate per-URL caches within
one hook instance and workspace. `usePluginRegistry().getVersion()` changes
their `ensure` callback identities. `RemoteRepoChipsRow` already responds by
ensuring every nonempty row through both hooks, then applies structured
inspection to the corresponding row. No coordinator or registry API changes
are needed.

On the first valid `ensure` call that observes a different registry version,
each hook invalidates its entire local cache before the per-URL deduplication
check. It advances existing per-URL request sequences, aborts outstanding
controllers, clears in-flight and loaded sets, and clears visible URL state.
Only then does it record the observed version and resolve the requested URL
through the existing candidate inspection and built-in fallback paths. Other
URLs remain eligible for their next `ensure`; the first URL cannot consume
their invalidation. Empty input remains a no-op.

The existing sequence comparisons fence success, failure, and finalization
callbacks. Sequence values advance rather than reset, so a late callback
cannot match a new request for the same URL or clear its in-flight slot.
Workspace ID and epoch checks continue to isolate workspace switches.
Unmount and explicit `clear(url)` retain their current cleanup and retry
behavior. No request identity fields or exported result shapes are added.

Settled success, error, empty, and unsupported entries all lose their loaded
markers on a version transition. Within one version, loaded and in-flight
deduplication still applies per trimmed URL. Pending old requests cannot
repopulate invalidated entries. Provider removal clears obsolete inspection,
metadata, branch, and error output from the loaders; subsequent resolution
uses the existing built-in or unsupported result. This does not rewrite
committed dialog row selections or change the existing unsupported URL
`settled` semantics.

The registry version is the existing coarse invalidation signal, including
notifications from other contributions. This correction introduces no
provider-specific registry revision or shared cache. Hook callers are
`task-create-dialog-state.ts`, `task/new-subtask-form-state.ts`, and the
per-row `RemoteRepositoryRow` in
`task/add-workspace-sources/add-workspace-sources-dialog.tsx`. The first two
share a multi-URL form cache; the attachment row owns one URL per hook
instance. Consumer effects and picker markup retain their existing contracts.

Focused hook tests use the real `pluginRegistry` and real URL inspection,
mocking only API/provider transports. Multi-URL sentinels and reversed ensure
order prove every cached URL recovers. Replacement/removal and controlled
pending settlement cover the invalidation boundary. A rendered
`RemoteRepoChipsRow` test with real chips and both real hooks proves automatic
row hydration and distinct branch choices after late provider registration.

## Responsive behavior

The feature uses the existing shared task dialog and repository picker. It
adds no desktop-only control, compressed table, hover-only action, or new phone
navigation. The same submit error keeps the dialog open on both presentations.

Playwright must prove the complete first-use flow in a desktop project and a
phone project. The phone test also verifies that the repository and branch
controls remain reachable, the submit action has a touch-sized target, and the
dialog has no horizontal overflow.

URL cache refresh is pure state/data behavior within that unchanged dialog.
The focused hook and rendered chips tests satisfy the mobile-parity exception:
no layout, copy, touch target, scrolling, navigation, or breakpoint behavior
changes, and no additional browser build or mobile E2E is needed for this
correction.

## Observability

Structured logs record one inspection outcome with provider ID, plugin ID,
workspace ID, duration, response shape, and typed failure category. Success
logs do not include repository URLs. Existing task-created logs remain the
evidence that persistence followed a successful preflight.

No new metric is required for the first implementation. If operational data
shows repeated provider-specific failures, a later change can add bounded
outcome counters without changing this contract.

## Opt-in HTTP repository transport

### Per-plugin policy storage and API

`store.Record` (`apps/backend/internal/plugins/store/store.go`) adds a
host-managed boolean field:

```go
AllowInsecureHTTP bool `yaml:"allow_insecure_http,omitempty" json:"allow_insecure_http"`
```

- Default is `false` on every fresh install and for records predating this field.
- `Service.Install` carries `AllowInsecureHTTP` forward across in-place upgrades
  only while the new manifest still declares `repository_providers`; dropping
  `repository_providers` resets it to `false`. Uninstall removes the record file.
- `Service.SetPluginAllowInsecureHTTP(id string, allow bool) (*store.Record, error)`
  serializes mutations under `lifecycleLocks`, `mu`, and `recordPersistMu`
  (matching `SetPluginAutoUpdate`), updates the in-memory record via
  `Registry.SetAllowInsecureHTTP(id, allow)`, rejects plugins that declare no
  `repository_providers` with a validation error (`400`), rolls back in-memory
  state if persistence fails, and calls
  `revokeGitCredentialProviderScheme(providerID, "http")` for each declared
  provider immediately when `allow` transitions from `true` to `false`.
- `PUT /api/plugins/:id/insecure-http` (gated by `authn.RequireAdmin()`) accepts
  `{"allow_insecure_http": true|false}` and returns `200 OK` with the updated
  `*store.Record`. Following the existing `PUT /api/plugins/:id/auto-update`
  pattern, this mutation updates the calling tab's store from the HTTP response
  with no WebSocket broadcast; other open admin tabs observe the updated value
  on reload or plugin list refresh.
- `Service.AllowsInsecureHTTPForProvider(providerID string) bool` and
  `Service.AllowsInsecureHTTPForPlugin(pluginID string) bool` return `true` only
  when an active plugin owns the provider (or matches `pluginID`) and has
  `AllowInsecureHTTP == true`.
- `repositoryProviderDiscoverySnapshot` captures each candidate's
  `allowInsecureHTTP` state and `repositoryProviderDiscoverySnapshotUnchanged`
  checks it before returning candidates so a concurrent policy change during
  discovery fails closed.

### Origin and descriptor validation

`internal/repoclone/origin.go` preserves `HTTPSProviderOrigin` and
`ValidateHTTPSCloneOrigin` as HTTPS-only by default and adds explicit opt-in
functions plus a sentinel error:

- `ErrInsecureHTTPDisallowed`: returned (wrapped) only when
  `allowInsecureHTTP == false` and a candidate `providerHost` / `cloneURL`
  would pass `ValidateCloneOrigin(..., true)` as a clean, credential-free,
  query-free, fragment-free, exact-origin `http://` descriptor. Malformed,
  credentialed, or origin-mismatched HTTP URLs continue returning generic
  invalid-origin errors without wrapping `ErrInsecureHTTPDisallowed`.
- `ProviderOrigin(providerHost string, allowInsecureHTTP bool) (string, error)`
  and `ValidateCloneOrigin(cloneURL, providerHost string, allowInsecureHTTP bool) error`:
  reject any raw `#`, `parsed.ForceQuery`, `parsed.RawQuery != ""`,
  `parsed.Fragment != ""`, `parsed.User != nil`, and unsafe raw authorities.
  A bare provider origin such as `http://host` is valid; `ValidateCloneOrigin`
  additionally rejects an empty clone path. Provider hosts without a scheme
  default to `https://`; both normalize explicit default ports (`:80` when
  `scheme == "http"`, `:443` when `scheme == "https"`) to the bare lowercase
  hostname so `http://host:80` equals `http://host` and matches Git's own
  credential host normalization while keeping non-default ports (such as
  `http://host:3000`, `http://host:443`, `https://host:80`) distinct; and
  require exact lowercase `scheme://host[:port]` equality between `cloneURL`
  and `providerHost`.
- `internal/plugins/repository_provider_inspect.go` passes the active owner's
  `record.AllowInsecureHTTP` into `validateRepositoryProviderInspection` and
  classifies `ErrInsecureHTTPDisallowed` as
  `RepositoryProviderErrorInsecureHTTP` (bounded error text without URLs or
  plugin bodies). `repository_provider_discovery.go` ranks
  `RepositoryProviderErrorInsecureHTTP` above `Invalid` and `NotFound` (below
  `Unavailable`) so unhinted URL discovery surfaces the actionable code when
  a matching plugin returns an HTTP descriptor while opt-in is disabled.
- `internal/plugins/host_write.go` (`validatePluginTaskRepositories`) and
  `internal/backendapp/services.go` (`pluginTaskRepositoryInput`) check live
  `AllowsInsecureHTTPForPlugin` / `AllowsInsecureHTTPForProvider` instead of
  hardcoding `ValidateHTTPSCloneOrigin`.
- `internal/task/service/repository_selection.go` adds a dedicated error code
  `RepositorySelectionErrorInsecureHTTP = "repository_selection_insecure_http"`
  (HTTP `400` in `repositorySelectionHTTPStatus`, WS `validation` with
  `details.error_code: "repository_selection_insecure_http"` in
  `repositorySelectionWSCode` / `taskErrorDetails`, and compact MCP
  `repository_selection_insecure_http` via `repositorySettingsDomainError`).
  `internal/backendapp/repository_selection.go` explicitly maps
  `plugins.RepositoryProviderErrorInsecureHTTP` to
  `taskservice.RepositorySelectionErrorInsecureHTTP` (so it does not fall
  through to the `Unavailable` default).
- `internal/task/service/repository_selection.go`, `service_tasks.go`, and
  `service_repository_remote_url.go` consume an injected live read-only
  `pluginInsecureHTTPPolicy func(providerID string) bool` (defaulting to
  `false`).
- Same-identity clone URL repair (`validatePluginRepositoryRemoteURL` in
  `service_repository_remote_url.go`, plus `repository_remote_url_handlers.go`
  HTTP and WS error mapping) admits `http://` only when the plugin has
  `allow_insecure_http` enabled AND the saved `provider_host` already uses the
  exact same canonical `http://` origin (preventing silent HTTPS-to-HTTP
  downgrade during repair). When a saved `http://` plugin repository is
  repaired while `allow_insecure_http` is disabled, it returns
  `RepositorySelectionErrorInsecureHTTP` and both `writeRepositoryMutationError`
  (HTTP) and `repositoryMutationWSError` (WS, passing `taskErrorDetails(err)`
  and `selectionErr.Error()`) preserve `repository_selection_insecure_http`
  instead of collapsing it to generic invalid settings.

### Scheme-scoped Git credentials and helper

- `internal/gitcredentials/identity.go`: `RepositoryIdentity` gains
  `Scheme string` (`"https"` or `"http"`) and `RepositoryIdentityInput` gains
  `AllowInsecureHTTP bool` (default `false`). HTTP is allowed only when
  `AllowInsecureHTTP` is `true` and `Provider` is non-empty and not `"github"`.
  SSH remote URLs are never canonicalized to `http://`.
- `internal/gitcredentials/broker.go`: `Scope`, `Redemption`, and
  `ReissueRequest` gain `Scheme string` (empty normalizes to `"https"` for
  backward compatibility with existing callers and sealed reissue capabilities).
  `matchesRedemption` requires exact scheme equality.
- `internal/githubauth/broker_request.go` & `environment.go`:
  `CredentialBrokerRequest` gains `Protocol string \`json:"protocol,omitempty"\``;
  `CredentialProtocolEnv = "KANDEV_GITHUB_CREDENTIAL_PROTOCOL"` is added to the
  managed broker env list and cleanup helpers; `managedGitCredentialHelperScope`
  recognizes both `credential.https://...helper` and
  `credential.http://...helper` when paired with a managed helper value (leaving
  GitLab's `gitLabCredentialHelper` untouched).
- `internal/github/credential_broker.go` & `controller_auth.go`: thread
  `Protocol` through `/resolve` and `/reissue` into `gitcredentials.Broker`.
- `cmd/agentctl/github_credential.go`: `gitCredentialRequestForInput` compares
  Git's `protocol=` input against `scope.Protocol` (defaulting to `"https"` when
  empty) and rejects any mismatch, forwarding the exact `Protocol` to the broker.
- `internal/repoclone/clone.go`: `Cloner` validates non-GitHub/non-GitLab
  origins through `ValidateCloneOrigin(..., allowInsecureHTTP)` using an
  injected live policy checker (defaulting to `false`), and passes lowercase
  `scheme://host` as `cloneAuth.origin`.
- No `pluginsdk` protobuf change is needed: existing `ResolveGitCredential` and
  `GetGitCredentialBinding` RPCs already accept host-verified `ProviderID`,
  `WorkspaceID`, `TaskID`, `SessionID`, `RepositoryID`, `Host`, and `Path`.

### Live enforcement and lease revocation

- **Single policy authority:** `plugins.Service.AllowsInsecureHTTPForProvider` is
  the single authoritative live source of the opt-in policy. `backendapp`
  injects that exact read-only callback into `task.Service`, `repoclone.Cloner`,
  `githubBrokerScopeAuthorizer` / `repositoryCloneCredentialProvider`, and
  `orchestrator/executor.Executor` — no component keeps a separate policy copy.
- `orchestrator/executor.Executor` reads that live callback when building
  managed helper config at session launch. For a session already launched while
  opt-in was ON, turning opt-in OFF immediately revokes active `http`-scheme
  leases via `gitcredentials.Broker.RevokeProviderScheme(providerID, "http")`
  (leaving active `https`-scheme leases for the same provider untouched), and
  every subsequent `Redeem` and `Reissue` re-runs
  `githubBrokerScopeAuthorizer.AuthorizeGitCredential`, failing closed even if
  `agentctl` holds a sealed reissue capability.
- `backendapp/git_credentials.go` checks live
  `AllowsInsecureHTTPForProvider(providerID)` on every initial clone, strict
  refresh, lease issuance, lease redemption, and capability reissue.
- GitHub scopes reject `http` unconditionally.

### Executor and lifecycle helper wiring

- `internal/orchestrator/executor/executor_credentials.go`:
  - `Executor` receives `pluginInsecureHTTPPolicy` (default `false`).
  - `gitCredentialCloneIdentity` returns `(scheme, host, path, owner, repo, err)`.
  - `helpers` keys by exact origin (`scheme + "://" + host`), emitting
    `credential.<origin>.helper` reset + `ManagedGitCredentialHelper` entries.
  - `githubCredentialScope` includes `Protocol: scheme`, serialized into
    `KANDEV_GITHUB_CREDENTIAL_SCOPES`, and `KANDEV_GITHUB_CREDENTIAL_PROTOCOL`
    is set for the primary scope when `http`.
  - `removeManagedGitCredentials` cleans both `credential.https://` and
    `credential.http://` entries that carry a managed helper value.
  - `validateGitHubCredentialBrokerURL` remains unchanged: non-local executors
    still require HTTPS when contacting Kandev's credential broker.
- `internal/agent/runtime/lifecycle/`:
  - `remote_github_env.go` includes `CredentialProtocolEnv` in
    `managedGitCredentialBrokerEnvKeys`; `copyIndexedGitConfig` already forwards
    all `GIT_CONFIG_KEY_*` entries across Docker, Kubernetes, Sprites, SSH, and
    plugin executors.
  - `executor_ssh_remote_contribution.go` (`rewriteSSHManagedGitCredentialHelpers`),
    `env_preparer_worktree.go` (`isManagedSetupScriptGitHelper`), and
    `repository_checkout_options.go` (`checkoutCredentialEnvironment`) match
    both `credential.https://` and `credential.http://` for managed helpers and
    `useHttpPath` entries without touching host `gh` bridge or GitLab helpers.

### Plugin transport settings UI

- Entry point: `Settings > Plugins > <plugin>` (`PluginDetail` in
  `apps/web/components/settings/plugins/plugin-detail.tsx`), rendered only when
  `canManage && !!plugin.repository_providers?.length`.
- Nearest shipped exemplar: `GlobalAutoUpdateToggle` (`plugins-settings.tsx`,
  `SettingsRow` with `touchTarget="switch"`) and `FilePreviewPolicySetting`
  (`file-preview-policy.tsx`, conditional per-plugin host policy section).
- Composition: one inline `SettingsGroup` (`data-testid="plugin-repository-transport-card"`)
  containing a `SettingsRow` (`touchTarget="switch"`, `Switch` with
  `data-testid="plugin-allow-insecure-http"`) and an explicit amber warning
  callout stating that Git credentials are sent in cleartext over HTTP and
  recommending a TLS reverse proxy for production.
- Mobile behavior: shared single-column inline surface inside the settings
  scroll container (single scroll owner, zero horizontal overflow, 44px touch
  target provided by `SettingsRow` `touchTarget="switch"`, no hover-only
  explanations or nested scroll regions).
- State and recovery: toggling calls `PUT /api/plugins/:id/insecure-http`
  (`setPluginAllowInsecureHTTP` in `lib/api/domains/plugins-api.ts`), updates
  the plugins store with the returned `PluginRecord`, disables the switch while
  in flight, and shows an inline `role="alert"` error without keeping a failed
  optimistic toggle on failure.
- Localized error surfaces: one shared helper maps
  `error_code: "repository_selection_insecure_http"` (from HTTP `ApiError` or
  WS `WebSocketRequestError`) to `task:repositorySelectionInsecureHTTP` across
  every rendered web surface where plugin repository selection can fail:
  - Task creation dialog (`apps/web/components/task-create-dialog-submit.tsx`,
    `REPOSITORY_SELECTION_ERROR_KEYS`),
  - Workspace remote repository registration dialog
    (`apps/web/app/settings/workspace/workspace-add-remote-repository-dialog.tsx`),
  - Add workspace sources dialog
    (`apps/web/components/task/add-workspace-sources/use-submit-workspace-sources.ts`).
  Clone-URL repair has no rendered web form and exposes
  `error_code: "repository_selection_insecure_http"` on its HTTP, WS, and MCP
  surfaces.
- Copy: localized across all supported web locales (`en`, `ja`, `ko`, `pt-pt`,
  `zh-cn`, `zh-hk`, `zh-tw`, `pseudo`), avoiding Unicode em dashes.

### Public documentation

- `docs/public/plugins.md` (operator settings guide) documents the
  `Allow insecure HTTP` toggle on **Settings > Plugins > `<plugin>`**, the
  cleartext-credential security warning, and the recommendation to terminate
  TLS at a reverse proxy for production.
- `docs/public/plugins-authoring.md` and `docs/public/plugins-manifest.md`
  (plugin author references) document that plugin repository clone URLs require
  HTTPS by default (HTTP requires an administrator to enable
  `Allow insecure HTTP clone URLs` on the plugin in Settings > Plugins), warn that Git
  credentials travel in cleartext over HTTP, and recommend a TLS reverse proxy
  for production.

## Related decisions

- [Opt-In HTTP Transport for Plugin Repository Providers](../../../decisions/2026-11-30-opt-in-http-plugin-repository-transport.md)
- [Provider-owned bare URL discovery](../../../decisions/2026-10-29-provider-owned-repository-url-discovery.md)
- [Resolve First-Use Plugin Repositories on the Server](../../../decisions/2026-08-26-server-owned-plugin-repository-task-resolution.md)
- [Plugin Repository Provider Extensions](../../../decisions/2026-07-31-plugin-repository-provider-extensions.md)
- [Authenticated Plugin Actions](../../../decisions/2026-07-31-authenticated-plugin-actions.md)
- [Provider-Neutral Git Credential Broker](../../../decisions/2026-07-31-provider-neutral-git-credential-broker.md)
- [Code-Host Plugins Reuse Native Dashboard Primitives](../../../decisions/2026-08-06-plugin-code-host-dashboard-parity.md)
