---
created: 2026-12-06
status: completed
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
legacy_specs: []
---

# Implementation Plan for LLM Proxy Settings

## Overview

Give installation administrators a workspace Settings flow to create and revoke
write-only LLM proxy secret-use handles. Give authorized operators a Remote
Credentials flow to select proxy delivery for a managed remote profile. Publish
the server's route and adapter metadata first so both surfaces consume the
same supported choices. Deliver handle management, profile editing, profile
creation, and the public instructions in dependency order.

Analysis compared `HEAD` with the fetched `origin/main` at `5d3549c47418`.
The base includes #5610, #5633, #5634, #5723, #5724, and #5750. The closest
delivery records are [Remote Credentials Settings](../remote-auth-settings-ui/plan.md)
and [Wave 4 adapters and handles](../wire-proxy-agents/plan.md), including
[Wave 4's handle work order](../wire-proxy-agents/task-08-admin-secret-use-handles.md).
The earlier dependencies are [Kubernetes state](../long-term-remote-auth/plan.md),
[multi-agent state](../multi-agent-durable-state/plan.md),
[executor auth mode](../remote-executor-auth-mode/plan.md), and
[proxy core](../agentctl-offline-llm-proxy/plan.md).

Use the [remote credential requirements](../../specs/executors/requirements/remote-agent-credentials.md),
[system design](../../specs/executors/system-design/remote-agent-credentials.md),
and [credential architecture decision](../../decisions/2026-11-30-agent-remote-credential-architecture.md)
as the product and runtime contracts. This package covers their Settings
extension. Runtime acceptance criteria cited below refer to the UI behavior or
read model that supports them.

## Scope

### In scope

- One authenticated read-only discovery endpoint under the existing API
  middleware. Use the same route registry and concrete adapter rules as
  existing profile validation.
- A handles group on **Settings > Workspaces > [workspace] > Secrets**.
  Existing workspace scopes and the live installation role govern actions.
- Proxy selection on **Settings > Executors > [profile or create type] >
  Remote Credentials** for Kubernetes, Local Docker, Remote Docker, SSH, and
  Sprites. Include an explicit way to clear stale and conflicting selections.
- Desktop and phone operation, all localized copy, focused tests and public
  instructions for UI and existing API callers.

### Out of scope

- Adapter qualification, provider or gateway setup, credential minting,
  runtime admission changes, session migration, and proxy transport changes.
- Extending handle permissions, ordinary Shared-secret behavior, handle value
  reveal or edit, and Local, Worktree, or plugin executor controls.

## Technical approach

### Discover the current server contract

Add `GET /api/v1/llm-proxy/catalog` next to profile routes in
`apps/backend/internal/backendapp/helpers.go`. Use the live broker wired in
`main.go` and `llm_proxy_wiring.go`. Project an allowlist from the registry
in `agent/llmproxy/routes.go` and the enabled concrete agents from the agent
lister. Admission and credential APIs retain their current authority.

| Response field | Safe fields and authority |
| --- | --- |
| `routes` | `route_id`, `allowed_auth_kinds`, `default_auth_kind` from the normalized live registry, including registered gateways. |
| `adapters` | `agent_id`, `display_name`, explicit `qualified`, and `route_groups` from `agents.ProxyAdapterSpecForID` and `ProxyAdapterSupportsRoute` intersected with the registry. Each group is an array of supported IDs that share one choice. |
| `limits` | `max_agents`, `max_routes_per_agent`, `max_config_bytes` sourced from the existing `remoteauth` parser limits (16, 16, 8192 on this base). |

Use a locked, copied, stable-order projection of the registry. Exclude upstream
URLs, private destinations, runtime environment fields and credential data from
the DTO. All callers of Settings, including single-user installs, can use
discovery through the existing API authentication middleware. Return a
service-unavailable status when the broker is absent. The web domain client
uses `fetchJson` and the hook handles loading, empty, retry and older backend
responses. A missing catalog keeps legacy form controls available.

Gateway-capable adapters share one OpenAI slot for the built-in OpenAI route
and registered gateways. Agentctl rejects a selection with two routes in that
slot even though the individual routes pass profile save. Project the slot in
the backend catalog using `AllowGateway` and the existing route classification.
Give independent routes separate groups. Keep the launcher and write
validators as shipped.

| Enabled concrete adapter on the inspected base | Registered choices | Settings behavior |
| --- | --- | --- |
| Codex ACP and Codex app-server | One OpenAI slot with built-in OpenAI or a registered gateway | Show unavailable while `qualified: false`. A later qualified adapter can select one route. |
| Claude Code ACP | Anthropic | Same qualification gate. |
| OpenCode ACP | Independent OpenAI and Anthropic aliases | Same gate. A later qualified adapter can select both routes. |
| OMP ACP | One OpenAI slot plus independent Anthropic | Same gate. A later qualified adapter can select one route for each slot. |
| Agent without an adapter or absent from the enabled catalog | No new choices | Preserve existing credential controls. Show a recovery action for an already saved binding. |

On the inspected base, every listed adapter declaration leaves `Qualified`
false. Codex ACP's existing gateway delivery has separate qualification.
The browser follows the live catalog as `qualify-proxy-agents` updates
the declarations. Launch still checks the effective runtime version and
helper capability.

### Manage workspace handles

Mount the group in `SecretsSettings` for `scope="workspace"`. The active SPA
route in `apps/web/src/settings-routes.tsx` renders that component directly.
The source page in `app/settings/workspace/[id]/secrets/page.tsx` also uses it.
Use the route workspace ID and its scopes from the boot store. Keep the
ordinary Secrets form and its save contributor independent.

Reuse `GET` and `POST /api/v1/workspaces/:id/llm-proxy-secret-handles` and
`DELETE /api/v1/workspaces/:id/llm-proxy-secret-handles/:handle_id`. GET
returns a metadata array. POST accepts `name`, `route_id`, `auth_kind`, and
`value`, and returns metadata with status 201. DELETE returns 204. Bind
the form to catalog routes and default/allowed kinds. Keep the masked value
local to the create form and send it only in that POST. Clear it on submission
or dismissal and on workspace or identity change. A failed submit retains
the other fields. Localize errors without forwarding the request or raw
server error text to toasts, logs, or analytics. Do not retry POST automatically.
Keep listing and revoking available during a route catalog outage. Creation
needs a current route and auth kind.

The `llm_proxy_handles_service.go` contract requires a live installation
administrator plus workspace `secret.manage` for create and revoke.
Workspace ownership alone is insufficient. Listing and selecting require
workspace read and `session.prompt`. Eligible members can read the list.
Viewers without the scope get an explanation. Gate mutations on a real
authenticated identity and current scopes. `useIsAdmin` by itself includes
the synthetic admin used when auth is off.

With auth disabled, show the multi-user requirement and omit handle requests
on the normal path. Map a returned 403 with the existing multi-user-required
sentinel to the same explanation. Distinguish other 403 or scope-loss results,
not-found, empty, and retryable failures. Scope asynchronous reads and writes
to the requested workspace and identity. Refresh after mutations and discard
stale results after switching context. Confirm revoke with the handle name
and the effect on future proxy requests. Keep existing profile references
visible for repair after a revoke.

### Edit and create executor profile bindings

Extend `RemoteCredentialsCard` and `AuthSection` with an opt-in proxy row
within the matching agent section. Merge by concrete ID and include enabled
adapter-only agents if they have no legacy method or bundle. Show the row for
an explicit `managed` selection. A saved binding also gets a recovery row
when the adapter is missing, unqualified, or the mode is invalid. The current
automatic-mode copy, choices and credential forms stay on their existing path
for profiles with no binding. An explicitly managed profile gains the optional
proxy affordance. Discovery by itself creates no draft or config keys.

In the editor, choose delivery per agent. **Direct egress** (`a1_static`)
keeps the static key in helper memory and supports active turns while the
backend is offline. **Through Kandev** (`a2`) streams through the backend
and needs its connection. Selecting the **Workspace handle** source makes
the whole binding A2 and explains that the value stays on the backend.
Select one source type for the binding because the parser rejects mixed
ordinary and protected rows. Confirm source changes that discard existing
selections. Choose one supported route per catalog group and a credential for
each route. Ordinary credentials use a server-allowed kind with the route
default initially selected. Handle rows use the chosen handle's exact route,
auth kind and workspace from the metadata.

Use the existing metadata-only ordinary secrets API for Global and personal
Workspace secrets with a value. Workspace listings also contain ordinary
Shared rows. Filter those out here because the proxy's `GetForWorkspace` and
`RevealSelected` resolve personal rows. Use a labeled workspace picker scoped
to readable, prompt-enabled workspaces, preselected from the saved reference
or the active workspace when eligible. Keep scoped route references in one
workspace per agent so a task can use the full binding. Preserve Global
choices if the operator switches the workspace. Refresh choice metadata
when opening the editor and revalidate scoped choices after context changes.
The handle picker only offers handles from that workspace and the current
route. It becomes unavailable when auth is off while ordinary secret choices
remain usable.

The wire value is a stringified JSON object on the executor **profile**
with concrete agent IDs as keys. Each entry has `mode` and `credentials`.
Ordinary rows carry `route_id`, `auth_kind`, and `secret_id`. The current
parser also accepts an optional `workspace_id` for ordinary credentials.
Store it for a new personal Workspace selection to restore the workspace
and enforce the same-workspace launch boundary. Handle rows carry
`route_id`, `auth_kind`, `handle_id`, and `workspace_id`. Use the server
limits and allowlists at apply, show missing/revoked references as unavailable,
and keep partial rows local to the editor. Applying a completed choice updates
the profile draft only. The existing profile save commits it.

### Save, clear, and recover

`UpdateExecutorProfile` validates the incoming map in
`service_resources.go` before `profileConfigForUpdate` later preserves an
omitted mode. Today `buildSaveConfig` spreads the saved map and strips an
unchanged `auth_mode`. A save carrying a nonempty binding must also send
explicit `auth_mode: "managed"`, including an unrelated edit that retains a
binding. Implement that condition at the serializer. Retain the sparse
auth-mode behavior for profiles without bindings. The auth save contribution
must still compare effective draft and baseline, even when the payload
carries the unchanged required mode.

| Situation | User action and resulting profile config |
| --- | --- |
| No saved or applied proxy entry | Regular save sends no new proxy key. An originally implicit auth mode stays omitted until chosen. |
| Saved binding, no proxy change | Carry its exact stored string and its required explicit managed mode. Unqualified or hidden existing entries remain removable and cannot be newly applied. |
| Switch to remote host credentials with proxy entries | Confirm clearing all proxy entries, then save `auth_mode: "executor"` with `llm_proxy_bindings: "{}"` for a stored selection. Keep the existing legacy credential and portable bundle rules. |
| Enable a legacy method or select a legacy secret for a bound agent | Confirm replacing that agent's proxy binding. Commit the legacy choice and remove that agent in the same profile request. Write `"{}"` when the last saved entry is removed. Preserve other agent bindings. |
| Add a proxy binding for an agent with legacy selections | Confirm replacing the agent's conflicting `remote_credentials` IDs and `remote_auth_secrets` keys together. Keep GitHub, other agents, Git identity and portable bundles. |
| Remove a binding without changing auth mode | Save the remaining document or `"{}"` if this clears a saved document. Removing an unsaved draft before Create restores omission. |
| Revoked handle, missing route, or unparseable stored binding | Show a localized repair state and an explicit Remove or Clear control even without a working catalog. A known-invalid retained document must be repaired or cleared before submitting a config save. |

Match conflicts using the backend's trimmed `agent:<id>:<method>` rule
against the keys that the two legacy fields will actually send. Cancel leaves
both drafts unchanged. Validate the final payload as well as action
callbacks. Never silently migrate one credential mechanism into another.
Launch-time checks against agent-profile provider environment, runtime or
project configuration still apply. The UI can explain those constraints
without deleting environment variables or claiming launch qualification.

Reuse the profile draft, dirty, reset and save-coordinator paths. Treat
`llm_proxy_bindings` as a stable string in the payload revision, including a
committed `"{}"`. A success acknowledges what the request actually sent. A
failed save leaves the draft available, and a newer draft remains dirty.
Adopt observed profile updates for a pristine draft. Keep explicit local edits
visible if fresh server state differs, and require reconciliation before
overwriting an observed conflicting change. The profile PATCH API uses the
existing replacement-map semantics and has no client version precondition.

| Entry point | Existing boundary to preserve |
| --- | --- |
| Edit all five | `[profileId]/page.tsx` owns drafts; `SpritesSections` forwards card props. `buildSaveConfig` builds the string map. Kubernetes separates workload from connection save and confirms session impact. |
| Local Docker and Sprites create | `new/[type]/page.tsx` uses `buildProfileConfig` and settings Save. Sprites still requires its API token. |
| SSH create | `ssh-create-page.tsx` starts in executor mode and uses the managed `SSHConnectionEditor`. Preserve the test and verified-route gate and retained-parent retry. |
| Remote Docker create | `remote-docker-create-page.tsx` uses the fingerprint trust form and the shared profile serializer. Preserve the parent rollback and keep the proxy field out of connection config. |
| Kubernetes create | `kubernetes-create-page.tsx` passes workload `profileConfig` to `createKubernetesExecutorPair`. Preserve parent cluster `auth_mode`, rollback and diagnostics inputs. |

### Mobile and localization contracts

Use the existing mobile Settings workspace navigation and content scroller.
Reuse `SettingsGroup`, settings control sizing, and `useResponsiveBreakpoint`.
`SecretsShareConfirmation` provides the concrete Settings precedent for a
desktop dialog and phone `MobileActionConfirmation` drawer. The curated
`mobile-menu-sheet.tsx` provides the inset drawer and internal scroll
pattern. The shipped stacked auth-mode cards anchor the Remote Credentials
layout. Use inline stacked rows for repeated metadata, a focused form drawer
for short create/binding tasks, and a confirmation drawer for destructive
decisions. Use inline or native phone choices inside the form to keep a
single overlay. Keep draft and validation shared across viewports.

Use one vertical scroll owner per surface. The phone form has a fixed
heading and actions, a `min-h-0` scroll body capped by dynamic viewport
height, and safe-area clearance. On phones and coarse pointers require
rendered touch targets of at least 44px. Keep ordinary fine-pointer controls
at 28px. Verify wrapping, containment, no document horizontal overflow,
keyboard navigation, and focus return. Use the next logical trigger after
a revoked row disappears.

Use `settings.json` for workspace handle copy, `executors.json` for profile
copy and `common.json` for new labels shared by both. Cover `en`, `ja`,
`ko`, `pt-pt`, `zh-cn`, `zh-tw`, and `zh-hk`, then regenerate `pseudo`.
Generate Traditional Chinese from `zh-cn` with `i18n:zh-hant`. Translate
labels, status, errors, confirmations and accessible names at render time.
Keep wire values, server route IDs and display data intact. Use zero Unicode
em dashes and zero module-scope translation calls.

## ASCII UI preview

The control order, entry points, scoped actions, and mobile surface types
are required. Labels and spacing are illustrative. Route and agent examples
are values from the API.

### UI-01. Workspace Secrets, handle list and create

Desktop, Settings > Workspaces > Platform > Secrets. The group follows the
ordinary secrets list inside the page scroller.

```text
Secrets
  Ordinary secret rows

LLM proxy secret-use handles                         [Add handle]
+---------------------------------------------------------------+
| Team key      /anthropic     API key                 [Revoke] |
| Build key     /openai        Bearer                  [Revoke] |
+---------------------------------------------------------------+

             +-- Add LLM proxy handle ------------------+
             | Display name    [                       ]|
             | Route           [ /anthropic          v ]|
             | Auth kind       [ API key             v ]|
             | Secret value    [ ********              ]|
             |                       [Cancel] [Create]  |
             +------------------------------------------+
```

Phone, 375px. The page scrolls to the stacked list. The open form drawer
owns scrolling until dismissed. Its footer clears the bottom safe area.

```text
+---------------------------------+
| < Settings      Platform       |
| Secrets                         |
| Ordinary secret rows            |
|                                 |
| LLM proxy secret-use handles    |
| [ Add handle                  ] |
| +-----------------------------+ |
| | Team key                    | |
| | /anthropic                  | |
| | API key                     | |
| | [ Revoke                  ] | |
| +-----------------------------+ |
+---------------------------------+
          Add handle opens
   +---------------------------+
   | Add LLM proxy handle      |
   | Display name              |
   | [ Team key              ] |
   | Route [ /anthropic     v ] |
   | Auth kind [ API key    v ] |
   | Secret value [ ******** ] |
   |---------------------------|
   | [ Cancel ]  [ Create    ] |
   +---------------------------+
```

Use a confirmation dialog or phone drawer with **Cancel** and **Revoke**.
Render a metadata-only list with no action buttons for members. The viewer or
single-user state shows one explanation in the same group. Loading, no
handles, and a retryable load failure have distinct messages.
Evidence covers AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2 and .002.5.

### UI-02. Remote Credentials, configure a binding

Desktop, Settings > Executors > a remote profile or create form. An agent
row opens the editor. The existing profile Save remains the commit action.

```text
Remote Credentials
[x] Kandev managed              [ ] Use remote host credentials
  Git identity >
  Agent v
    Credential methods
    LLM proxy                       [Configure LLM proxy]
  Other agent v
    LLM proxy unavailable until this adapter is qualified

   +-- Configure LLM proxy for Agent --------------------+
   | Source        [ Workspace handle                 v ] |
   | Workspace     [ Platform                         v ] |
   | Delivery       Through Kandev (required for handles) |
   | Route          [ /anthropic                      v ] |
   | Handle         [ Team key                        v ] |
   | Auth kind       API key                               |
   | [Add route]                     [Cancel] [Apply]     |
   +------------------------------------------------------+
```

Phone, 375px. Tap an agent accordion and its action. The drawer focuses on
one agent. Route rows stack inside its scroll body. Apply returns to the
profile with the selected metadata and leaves the existing Save available.

```text
+---------------------------------+
| < Executors     Profile         |
| Remote Credentials              |
| [x] Kandev managed              |
| [ ] Use remote host credentials |
| Git identity                 >  |
| Agent                        v  |
|   Credential methods           |
|   [ Configure LLM proxy       ] |
| Other agent                  v  |
|   Adapter qualification needed  |
+---------------------------------+
   +---------------------------+
   | Configure LLM proxy       |
   | Source                    |
   | [ Workspace handle     v ] |
   | Workspace [ Platform   v ] |
   | Through Kandev (required) |
   | Route [ /anthropic     v ] |
   | Handle [ Team key      v ] |
   | Auth kind: API key        |
   | [ Add route             ] |
   |---------------------------|
   | [ Cancel ]  [ Apply     ] |
   +---------------------------+
```

An ordinary source shows both delivery choices and the allowed auth kinds.
Show the unqualified explanation without a Configure action. Show localized
empty, unavailable or Retry states where a selected source lacks current
metadata. Apply requires a complete, valid binding.
Evidence covers AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2, .002.3, .002.5,
AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.3, .003.4, and .003.5.

### UI-03. Remote Credentials, clear conflicting bindings

Illustrated for the auth-mode change. A same-agent legacy change uses the
same confirmation with the affected agent in its description. An explicit
Remove/Clear action is also available on a saved unavailable entry.

```text
Desktop                               Phone, 375px bottom drawer
+-----------------------------------+   +---------------------------+
| Switch to remote host credentials?|   | Switch credentials?       |
| This clears all LLM proxy bindings|   | This clears all LLM       |
| when you save this profile.       |   | proxy bindings on Save.   |
|       [Cancel] [Switch and clear] |   | [ Cancel ] [ Switch      ]|
+-----------------------------------+   |             and clear    |
                                        +---------------------------+
```

Cancel returns focus to the initiating control and preserves the previous
choices. Confirm updates the profile draft and the outer Save commits both
changes. Evidence covers AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.3 and .002.5.

## Tests

| Acceptance | Targeted implementation evidence |
| --- | --- |
| .002.2, .003.5 | Add `TestLLMProxyCatalogHTTP` in `internal/backendapp/llm_proxy_catalog_test.go`. Verify registered gateway groups, ordinary/synthetic discovery, and the exact allowlisted DTO. Compare each adapter's qualification with `agents.ProxyAdapterSpecForID(id).Qualified`. Prove explicit false serialization with a dedicated unqualified fixture. Reuse `TestLLMProxyHandleHTTPRoutes`, `TestValidateLLMProxyHandleSelection` and `TestExecutorProfileProxyHandleValidation`. |
| .002.2, .002.5 | Add scope and failure cases in `hooks/domains/settings/use-llm-proxy-handles.test.tsx` for stale reads and permission loss. Use Playwright for the write-only field, cancellation, and role-dependent actions. |
| .002.2, .002.3, .002.5, .003.3, .003.4 | Add `llm-proxy-binding-draft.test.ts` alongside the profile helpers. Exercise allowed choices, source exclusivity, stale references, conflicts and cancellation. Extend `serialize-executor-config.test.ts` and both save-contributor tests for sparse/explicit config, clear, in-flight acknowledgment and Kubernetes partial-save behavior. Prove an unrelated save that sends unchanged managed auth with a retained binding settles cleanly before and after the profile baseline refresh. |
| .002.3, .002.5 | Extend `build-create-profile-config.test.ts` and existing create wiring tests for exact profile payloads and preserved parent config. Exercise existing connection failure and retry logic. |
| .002.6, .003.3, .003.4, .003.6 | Public docs validator plus comparison of the described flows against the code, permissions and verified browser actions. |

## E2E tests

Run the named specs against a rebuilt Vite bundle and Go backend. Exact
commands are in the work orders. The existing auth fixture can restart an
isolated account-enabled database. In profile create and edit specs,
intercept `GET /api/v1/llm-proxy/catalog` and set a real declared adapter's
`qualified` to true for selection tests and false for the unqualified-state
regressions. Keep the rest of the response live and use real profile and
handle endpoints. This keeps both cases reproducible across qualification
merges. Use disposable secret values and inspect request and response fields
without logging values or using real keys.

| Flow | Playwright evidence |
| --- | --- |
| Workspace handle create, read-only member access, viewer explanation, cancel/revoke, and workspace scoping (.002.2, .002.5, .003.6) | `tests/auth/llm-proxy-secret-handles.spec.ts` (`auth`) and `tests/auth/mobile-llm-proxy-secret-handles.spec.ts` (`mobile-chrome`). Exercise the actual auth-disabled result in the existing `tests/settings/secrets-edit.spec.ts` (`chromium`). |
| Managed profile ordinary binding, mode switch and conflict clearing, unqualified state, legacy no-key regression (.002.2, .002.3, .002.5, .003.3, .003.4) | Extend `tests/settings/executor-agent-config.spec.ts` (`chromium`) and `tests/settings/mobile-executor-agent-config.spec.ts` (`mobile-chrome`). Assert exact PATCH and persisted config, including `"{}"`. |
| Entitled member selects handle, whole binding uses A2, recovery after revoke (.002.2, .002.5, .003.4, .003.6) | Add the authenticated profile scenario to the handle specs in both projects. Assert the exact persisted reference and the repair/clear path after revocation. |
| Create a remote profile with a binding (.002.2, .002.3, .002.5) | Extend the desktop and phone executor-agent-config specs with real profile creation and reload. Extend `tests/settings/kubernetes-executor.spec.ts` (`chromium`) to verify cluster and profile POST boundaries. Cover the five create payload paths across the browser and component integration tests. |

Phone cases use the configured Pixel 5 project for actual taps. Check the
375px layout as well, including a 375px fine-pointer regression in Chromium
and geometry around the 768px boundary. Measure touch targets, dialog/drawer
containment and no horizontal document scroll with long and pseudo-localized
labels. Use enough content to prove the drawer body can scroll while actions
remain visible. Exercise the profile draft across resize and verify focus
after cancel. Keep full-suite and real-CLI qualification work outside this
package.

## Work orders

- [x] [Task 01. Discover server routes and adapter support](task-01-proxy-discovery.md)
- [x] [Task 02. Manage workspace secret-use handles](task-02-workspace-handles.md)
- [x] [Task 03. Edit and clear saved executor bindings](task-03-edit-profile-bindings.md)
- [x] [Task 04. Configure bindings during profile creation](task-04-create-profile-bindings.md)
- [x] [Task 05. Document the Settings and API workflows](task-05-public-docs.md)

## Verification results

Analysis checks passed.

- `python3 scripts/list-docs.py validate` validated 485 decisions and
  2238 specifications.
- `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed. A separate whitespace check covered all six
  unstaged plan files.
- The repository PR docs coverage preflight accepted all five work orders
  against the referenced requirements and system design. Local links and
  dependency order also passed.

Implementation verification is recorded in each work order and passed:

- Backend: catalog HTTP/projection tests, remote-auth and llm-proxy packages,
  secrets, task service, agentctl duplicate-slot evidence, and `go build ./...`.
- Web: 213 focused Vitest cases across profile-edit, handle, catalog, and API
  suites; `typecheck`, `lint`, `i18n:check`, and the production Vite build.
- Docs: public docs validation, `list-docs validate`, spec lint, and
  `git diff --check`.
- Playwright passed: 10/10 desktop and 3/3 phone executor-agent-config cases,
  3/3 desktop and 3/3 phone authenticated handle cases, including member A2
  selection, revocation repair, create-with-binding, discovery retry, and the
  unqualified regression.

## Risks

- A registry or permission change can invalidate a previously configured
  reference. The server validates at save and use. The UI preserves rejected
  drafts and provides a direct clear action.
- The default UI on the inspected base shows the unqualified state. The
  qualification task supplies separate provider and remote helper evidence.
  Keep the Settings docs edits within the workflows so the support matrix
  can merge independently.
- The profile API validates before mode preservation and replaces the config
  map. The serializer and integration checks must demonstrate the atomic
  clear and keep rules on the actual HTTP path.
