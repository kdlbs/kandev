# @kandev/opencode-plugin

Private Kandev asset: one OpenCode v2 server plugin supplied automatically to
supported task launches. It is not published to npm and is not a Kandev
marketplace plugin.

## Entry point and lifecycle

`src/index.ts` exports the single `kandev` plugin with an `id` and `setup`.
`setup` reads the private bootstrap file named in `options.bootstrapFile`, waits
for the native event subscription barrier, then calls the private launch host.
Cleanup aborts the subscription, disposes every behavior, and stops the sender
outbox. A failed setup never makes the ACP conversation unusable.

## Behaviors

`src/behaviors/registry.ts` is the static production list. A behavior declares
its ID, version, native event types, `start`, `configure`, stable
`observationKey`, and optional `dispose`. Each behavior owns its configuration
shape, payload validation, claim authority, and stable payload identity. The
core owns transport, revisioning, sequencing, retries, and bounds; it never
interprets a behavior payload and never accepts a module name from
configuration.

`src/behaviors/shell-outcomes.ts` retains `shell.created` facts, joins
`shell.exited` by native shell ID, and emits a terminal observation only after
an exact ACP-confirmed claim arrives. Deletion alone and missing exit evidence
stay unknown. Creation facts remain eligible through a foreground timeout,
subject to the count and byte caps. An exit survives native deletion until the
short retention window expires. Replayed exits cannot change its outcome or
renew that window. Conflicting launch identities invalidate the cached fact.

`src/behaviors/scheduled-turns.ts` is compiled for stable OpenCode 2.5.1 and
later runtimes. It binds to the root session and generation configured after ACP
setup, requires a positive native automation inbox attribution and a fresh
execution start, and emits ordered text, tool, and terminal observations for
that run only. Child sessions, existing executions, ordinary client runs,
permission events, and mirrored or gapped parts produce no observation. Events
received before the binding arrives are buffered within the shared bounds and
replayed once. A binding reconciled after restart emits one stable uncertainty
observation per durable open run without waiting for a native event and does not
assign unverified native executions to that run. Older eligible runtimes
subscribe only to shell outcomes.

The sender outbox applies one awaited, abortable exponential backoff to a failed
batch. A new enqueue cannot bypass that delay, and a fact leaves the queue only
after a durable host acknowledgement or an explicitly logged bounded gap.

Adding a behavior requires an explicit descriptor here and an explicit typed
receiver in `apps/backend/internal/agentctl/server/opencodeplugin`, plus
contract tests on both sides.

## Build and artifact

```bash
pnpm --filter @kandev/opencode-plugin typecheck
pnpm --filter @kandev/opencode-plugin test
pnpm --filter @kandev/opencode-plugin build
pnpm --filter @kandev/opencode-plugin check:artifact
```

`scripts/build.mjs` bundles the dependency-free ESM entry with esbuild and writes
the exact bytes and SHA-256 manifest to
`apps/backend/internal/agentctl/server/opencodeplugin/assets`. Go builds embed
that checked artifact. Do not edit the generated asset by hand.

## Packaged conformance

```bash
KANDEV_OPENCODE_CONFORMANCE=1 \
  pnpm --filter @kandev/opencode-plugin test:conformance
```

The harness installs the exact `@opencode/cli@2.2.0` package into a disposable
directory, or uses a binary named by
`KANDEV_OPENCODE_CONFORMANCE_CLI`. It verifies the pinned version, loads the
shipped artifact through inline `OPENCODE_CONFIG_CONTENT`, preserves a
file-configured user plugin, waits for native subscription readiness, claims one
background shell, and asserts the terminal exit code. It uses an isolated HOME,
XDG roots, workspace, database, and a local model stub.

The managed command wait probe offers ACP 2, records the negotiated version,
and compares a timed-out foreground launch with an explicit background launch.
It feeds the shipped plugin claims from structured ACP frames, checks idle
snapshots and terminal observations, and inspects native notice delivery.
It also repeats a manual prompt to distinguish historical context from a
fresh delivery. The probe requires exact root inbox delivery within a serialized
execution, including two notices during one manual turn.
The fixture supplies claims directly and cannot validate adapter admission.

The same opt-in command installs 2.5.1 and the managed pin for the automatic
Stop probes. Set `KANDEV_OPENCODE_MANAGED_CLI` to reuse a local copy of the
managed CLI. The ACP handshake verifies its version. The probes load the
shipped plugin with an isolated observation fixture. They verify interruption,
a normal subsequent wake, optional suppression
before model transport and tool execution, sibling isolation and process recovery.
OpenCode still records a native failed execution on a guarded wake. The plugin
identifies those failures separately from ordinary errors.

Additional OpenCode versions require their own recorded conformance evidence
before joining the host's supported-version manifest.
