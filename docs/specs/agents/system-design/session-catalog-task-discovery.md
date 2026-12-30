---
status: draft
system: agents
created: 2026-11-19
requirements:
  - REQ-AGENTS-SESSION-CATALOG-001
---

# Fresh task-context catalog discovery

## Boundary

This design defines the acquisition path of AC-AGENTS-SESSION-CATALOG-001.1.
The [parent design](session-catalog-refresh.md) retains publication, provider
availability, restart, consent, recovery and desktop/phone ownership.

Agents owns acquisition and provenance; Tasks owns authorization, execution and
publication. A successful saved-profile probe gates the operation but supplies
**no session candidate payload**. Each eligible host execution supplies its own
fresh observation. Installer identity and generic environment equivalence are
not candidate admission inputs. Live-adapter catalog reads, borrowed warm
caches, copied task secrets and conversation create/load are not acquisition
methods.

Related decisions:

- [Session catalog task-context discovery](../../../decisions/2026-11-29-session-catalog-task-context-discovery.md)

## Supported acquisition contract

A provider implementation must declare an internal versioned task-probe capability
and its supported model/mode surfaces. This is executable adapter capability,
not a provider-name switch in the publisher. Capability evidence includes actual
resolved runtime/version, launch shape, fresh acquisition method and forbidden
protocol operations. A shim pin, wire-schema version or unrelated installed CLI
is not evidence of the process implementation.

| Implementation | Planned acquisition | Initial eligibility |
| --- | --- | --- |
| Native Codex built-in unwrapped app-server, actual 0.169.0, 0.171.0, 0.172.0, 0.179.0, or 0.180.0 (each exact version) | New helper process; initialize then complete `model/list`; no thread operations | Model surface only, after versioned process/protocol tests and actual runtime proof for that exact version |
| ACP, including Claude/Codex ACP/Gemini/OpenCode/Copilot/Pi/Muse | No qualified generic fresh read-only model/mode operation established | Notice-only until a concrete implementation satisfies this contract |
| Custom command, passthrough, wrapper, unrecognized runtime/version | No established safe fresh-probe launch shape | Notice-only |
| Deterministic mock adapter | Real helper/protocol fixture with distinct task-specific models and modes | Tests only; never production-provider qualification |
| Docker/SSH/Sprites/Kubernetes/plugin remote or unknown locality | No automatic task probe | Notice-only, regardless of a provider capability |

This matrix does not promise automatic candidate publication for every ACP
provider. Native Local and Worktree positive paths require proof with the actual
qualified runtime. Additional versions/providers require their own
same-contract evidence, not permissive version ranges. A supported empty model
list is complete; unsupported mode surface is explicit, never a fabricated
empty supported mode catalog.

## Saved refresh and admission

Keep `POST /api/v1/agent-profiles/:id/model-catalog/refresh` and its no-overrides
request contract. The existing saved probe remains the editor response and
successful saved-source gate; draft/automatic/failed probes do not fan out.
After success, the narrow backendapp-injected consumer enumerates bounded pages
of initialized live concrete-profile sessions, including IDLE, and authorizes
each owning task **before any task-side request**, then again before publication.

Capture a request-owned saved-source token: concrete profile, saved launch-input
revision, runtime selection/binding currency, mutation fence and refresh generation.
The token has equality/currency semantics, not durable revision ordering. Carry
it through task acquisition and the existing conditional SQL publication. Profile
save/delete/disable, launch-input mutation, secret rebind/runtime activation or
newer refresh invalidates remaining work. A task launched under a different or
unavailable saved-source revision gets notice-only; never apply the current
profile's environment or CLI to an older execution to make it match.
A context-reset process restart takes flags, wrapper and runtime selection from
the current profile but reuses the launch environment snapshot. It keeps the
recorded revision only when the current saved inputs resolve to that revision;
otherwise the replacement and its later restarts are notice-only. A completed
restart is initialized like a launch, so an unchanged Reset epoch stays eligible.

Use one active helper per target instance and at most two per saved-refresh
request, with paginated admission and no detached worker. Saved probing retains
its existing bound. Following saved-probe success, fan-out has a 60-second total
deadline; each helper has a 15-second cap within the remaining budget. The
backend waits for one task read up to that cap plus agentctl's reap and pipe-drain
bounds and a margin, so it never abandons a request whose helper still holds the
slot. A newer refresh or saved mutation cancels the superseded request's fan-out.
Cancellation stops admission, cancels owned helpers and preserves earlier
committed writes. A busy target instance is contention, not that task's result:
write nothing, keep the prior record and report the publication partial.
Exhaustion is a sanitized partial/unavailable publication outcome, not all-session
success. Do not queue probes after the request ends or add automatic retries.

## Internal API and ownership

The backend-only HTTP action `POST /api/v1/agent/catalog-candidates/discover`
runs on the authenticated agentctl instance server and has a typed native client
method. It is distinct from the existing startup terminal-discovery getter;
neither becomes the other.

The backend derives the target from its authorized execution/runtime lease, never
from caller-supplied task IDs or URLs. Require current instance control-credential
authentication and a nonempty matching `X-Instance-ID`; reject legacy/auth-disabled
or unproven ownership. Explicitly deny this path in **every** generic browser/UI
proxy, including credential-injecting proxies. No frontend WS/MCP action can
forward it or choose its owner, command, credentials or protocol frames. Existing
profile/task authorization remains backend-owned; bearer authentication alone
must not become an unauthenticated browser discovery oracle.

Request fields: bounded request ID, expected manager ID, positive process
generation, native session ID and accepted session-source generation. No env,
executable, argv, cwd, secret IDs, helper command, arbitrary RPC or catalog input.
The backend obtains manager/process identity from the authenticated current
instance descriptor, not trust-on-first-use from the discovery reply.

Under the process manager's existing startup/ownership locks, capture the current
adapter, successful launch snapshot and a monotonically advancing session-source
epoch. `GetAdapterForGeneration` is the existing capture seam, but its generation
zero wildcard is not qualifying evidence. Increment/invalidate the session-source
epoch for same-process New/Load/Resume/replacement as well as native-ID changes;
same-native-ID replacement must not keep the old epoch. Do not hold startup or
settings locks across network/helper work.

Recheck actual manager/process/session-source identity after acquisition and at
reply admission. Backend independently rechecks runtime lease, execution,
attempt/source, saved-source token and access before its transactional
expected-profile/execution/prior-record write. A matching native session ID,
adapter pointer, request echo or old adapter getter alone is insufficient.
Missing descriptors/epochs mean unavailable, not a guessed owner.

Reply fields: request correlation, actual instance/manager/process/session-source
owner, capability/version, result status (`complete`, `unsupported`, `failed`),
explicit per-surface support/presence and normalized bounded model/mode choices.
No raw environment, argv, paths, credentials, config defaults, provider stderr or
helper launch material leaves agentctl. Use existing redacted errors/admission,
no-store replies and bounded decoding. Existing control credentials are reused
only for their established authentication, not a new key-derivation protocol.

## Fresh helper lifecycle

At the successful live process start, retain an immutable **private in-memory**
snapshot of the actual final executable, argv, `exec.Cmd.Environ()` and cwd after
all existing environment, stripping, runtime and wrapper stages. Preserve exact
unset/empty distinctions. Bind it to the process and session-source epoch; do not
serialize it to backend/SQL/events or reconstruct it from current backend env.
Retained/adopted processes without this evidence get notice-only.

The first qualified native implementation requires an unwrapped built-in app-server
launch with no prompt/one-shot/custom command arguments and a positively identified
supported version. The process manager launches a fresh helper from the sealed
snapshot, in the actual task cwd, with private stdin/stdout, bounded redacted
stderr and its own process group. Do not re-run preparation, install/update a
runtime, mutate the live command or change HOME/identity variables to imitate the
generic utility. Refuse unavailable executable/cwd or changed runtime identity;
never silently select another binary. Task credentials stay inside the owning
instance's existing trust boundary.

The helper is a **catalog observation**, not a task execution/session. Native
Codex may receive initialize/initialized and paginated model/list only. It must
not receive thread/start, thread/resume, thread/fork, prompt/turn, tool/config or
model setters. Do not attach it to the task transcript, journal, execution slot,
queue or live adapter, nor publish its model events as live advertisement. No
new conversation or native-history fallback is permitted. Provider-owned catalog
or credential-cache writes inherent in initialization are not advertised as a
filesystem sandbox; adapters requiring tool execution or unproven startup hooks
are unsupported rather than claimed side-effect-free.

Request completion/error/cancellation/owner invalidation kills and waits for only
the helper process group, closes pipes and releases admission. It must never kill
the active agent. The helper is instance-owned work: closed instance admission
refuses it before any spawn, and instance teardown cancels it and drains it with
other owned operations. Bound stdout and stderr draining without deadlock; clean up on
pipe/start/protocol errors and backend disconnect. No retained warm helper pool:
otherwise configuration caching would recreate the observed defect.

## Complete result and publication

Native pagination follows NextCursor until absent, with at most 16 pages,
1,024 aggregate choices and 1 MiB decoded provider payload within the helper
deadline. Repeated cursors, overflow, missing/null required data, malformed rows,
partial protocol failures or a nonterminal cursor at the bound are `failed`,
never complete-empty. Explicit `[]` on a supported surface is complete. Normalize
with existing catalog rules; preserve exact IDs/order and support per surface.
No synthetic modes from collaboration APIs or static dialect defaults. The live
native Codex adapter reads its startup catalogue with the same paginated reader
and bounds, so a restart never reports a partial first page as complete.

Only a complete task-owned result can supply candidate choices. An unsupported
or failed task probe produces a revisioned notice without transferring the generic
profile list. It is not provider-startup unsupported/failure and must not overwrite
`acp_model_state.catalog_discovery` or settle a post-Resume observation deadline.

Version the refresh record to identify `source: task_probe_v1` and its accepted
owner/saved-source correlation. Keep existing `host_candidates` disposition for
wire/UI compatibility; it now means task-owned host candidates. Models/modes
come from that one target's result, not another session or the generic probe.
Generic-origin candidates are refused at read time. Every browser parse (boot,
HTTP session metadata and WebSocket) demotes a `host_candidates` record without
complete `task_probe_v1` provenance to a same-revision `context_unverified`
notice, keeping provider choices and claiming no restart. The backend never
offers choices from the record: settlement discards its candidates, and a
legacy record never matches a task-probe projection, so it cannot suppress a
fresh publication. Stored records are not rewritten at startup; only unreleased
development builds wrote generic-origin candidates. Existing per-session
monotonic revisions, single-key SQL CAS, postcommit scoped delivery and
stale-HTTP guards remain.

Candidate activation continues to require explicit restart consent if not already
advertised by the live provider. A fresh helper never authorizes SetModel on a
warm live adapter or auto-applies a candidate. Terminal startup evidence alone
settles the replacement notice under the parent design.

## Implemented boundaries

- `process.Manager` seals `cmd.Path`, argv, `cmd.Environ()` and `cmd.Dir` when a
  generation starts. `DiscoverCatalogCandidates` captures and rechecks manager,
  positive generation, adapter, native ID and handshake epoch under `startMu`.
- `qualifyCatalogLaunch` is the capability table. Each exact Codex version has
  its own `codex_app_server_model_list_v1@<version>` entry. It requires the
  built-in unwrapped managed `@openai/codex@<version> app-server` launch without
  agent arguments and a `kandev/<version>` runtime user agent. There are no
  ranges; a regression test requires the reviewed default managed pin to be in
  the table, so a pin bump fails until it is requalified with native evidence.
  `mock_acp_catalog_v1` is the mock-agent fixture only.
- The instance route requires authenticated control and the exact `X-Instance-ID`.
  `client.ProxyTransport` refuses the action for every browser proxy.
- The backend client records handshake epochs from New/Load/Resume/Reset replies
  and reads the manager from the authenticated delivery descriptor. Lifecycle
  compares an in-memory saved-source digest recorded at host launch and carried
  across a context-reset process restart only while current inputs resolve to it.
- `PublishProfileCatalog` stores `source: task_probe_v1` with the per-surface
  `probe`; failures use `task_discovery_unsupported` or `task_discovery_failed`.
  The browser schema demotes legacy candidates to notices when it reads them.

## Requalifying a Codex version

Each `@openai/codex` version stays notice-only until it has its own evidence
under this contract. The managed runtime pin updater changes every package in
one grouped PR and runs
`TestSessionCatalogTaskDiscoveryQualifiesReviewedDefaultCodex` before it writes
the delivery record. The updater pins npm `latest` at run time, so an
unqualified Codex default blocks every grouped runtime pin refresh, not only
the Codex pin. Requalify the version named in the failing updater run:
`reviewed default @openai/codex@<version> is not a qualified catalog capability`.

Required evidence for the exact version:

| Rule | Evidence |
| --- | --- |
| Real managed binary | The production acquisition runs the managed `@openai/codex@<version> app-server` npx launch with production npm-prefix preparation; no shim, schema version or other installed CLI |
| Helper frames | Recorded helper stdin contains only `initialize`, `initialized` and `model/list` |
| Complete pagination | `model/list` follows `nextCursor` until absent within the bounds above, and the result is complete |
| User agent | The initialize reply user agent starts with exactly `kandev/<version> ` |
| No side effects | The helper adds no rollout or thread, and provider request counts are unchanged |
| Local and Worktree proof | Real `kandev` and `agentctl` built with the version listed run the managed runtime with an isolated home and a fake Responses provider. Each task's helper returns its own catalog as `task_probe_v1` candidates while the live catalog and execution are unchanged. Consented Stop/Resume keeps the native thread ID, advertises that task's catalog and clears the notice |

Use a throwaway harness and delete it afterwards; do not commit one. Keep raw
captures outside tracked files. Record only sanitized observations, such as the
version, frames, completion, user-agent prefix, rollout and request counts and
Local/Worktree outcomes, in the delivery PR body or in a Results entry of the
[implementation plan](../../../plans/session-catalog-refresh/plan.md) work order.
Never record secrets, tokens, raw environments or private paths.

Update these files in one change:

1. Add a `codexQualifications` entry in
   `apps/backend/internal/agentctl/server/process/catalog_probe_codex.go` with
   `codex_app_server_model_list_v1@<version>`, `@openai/codex@<version>` and
   `codexProbeClientName + "/<version> "`.
2. Add a qualified case to `TestSessionCatalogTaskDiscoveryCapabilityTable` in
   `catalog_probe_capability_test.go`, and keep an unlisted neighbouring
   version unsupported.
3. Update the Codex row of the acquisition table and the capability IDs under
   [Implemented boundaries](#implemented-boundaries).
4. Add the evidence record to the plan work order, or to a new plan and task
   record.
5. Update the supported Codex versions in
   [Agents and profiles](../../../public/agents-and-profiles.md).

Then run the updater's qualification command from `apps/backend`:
`go test -trimpath -tags fts5 ./internal/agentctl/server/process -run '^TestSessionCatalogTaskDiscovery(QualifiesReviewedDefaultCodex|CapabilityTable)$'`.
The next scheduled or manually dispatched updater run passes the gate only if
`@openai/codex` `latest` still resolves to the requalified version. If `latest`
has moved, that run names the newer version, and it needs its own
requalification.

## Verification

Behavioral, native-experiment, browser and gate evidence, with any remaining
external gate, lives in the
[implementation plan](../../../plans/session-catalog-refresh/plan.md) and its
work orders.
