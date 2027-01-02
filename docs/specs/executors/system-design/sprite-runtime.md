---
status: current
system: executors
created: 2026-12-17
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
  - REQ-EXECUTORS-SPRITE-RUNTIME-002
  - REQ-EXECUTORS-SPRITE-RUNTIME-003
---

# Sprite runtime compatibility design

## Purpose and boundaries

Keep provider-specific transfer, connection and environment handling inside the Sprites executor. Continue to present the existing private agentctl control and instance clients to lifecycle code.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-EXECUTORS-SPRITE-RUNTIME-001 | Control flow, [Private launcher files](#private-launcher-files), [Managed file uploads](#managed-file-uploads), [Failed first launch](#failed-first-launch), [Sprite destruction](#sprite-destruction), [Account token](#account-token), [Agent Node.js](#agent-nodejs) |
| REQ-EXECUTORS-SPRITE-RUNTIME-002 | Data and contracts |
| REQ-EXECUTORS-SPRITE-RUNTIME-003 | [Sandbox management](#sandbox-management) |

## Components and responsibilities

Inspect the pinned sprites-go client and current supported provider transport before adding code. Prefer a maintained implementation that covers both backends. Identify the actual named Sprite's backend from the authenticated provider response on creation and lookup. Keep selection per resource because organizations can own both generations. Preserve legacy behavior for established compatible resources. Never interpret permission errors or timeouts as a capability signal.

## Control flow

1. Verify command execution, required policy support and destination ownership before sending private files. Use the existing Sprite 1 upload and proxy where supported. On Sprite 2, avoid legacy directory listing and oversized filesystem writes. Check all helper, skill and credential read/write paths.
2. Stream large managed artifacts over a binary-safe non-TTY exec channel into a unique restricted temporary file. Verify size and SHA-256 against the local artifact before publishing under the expected owner and mode by same-filesystem rename. Reject traversal and symlink substitution. Remove partial files on cancellation. Bound retries to transient errors within the launch budget.
3. Use a provider-supported private port connection for HTTP and WebSocket traffic. If unavailable, test a binary-safe exec relay with fixed loopback destinations, concurrent streams, half-close, cancellation and bounded teardown. Keep the listener private, including on the host. Cover control lookup, idle reclaim, instance creation, terminal, Git and reconnect. Close every child and socket when its owner detaches. No public URL or persistent keepalive.
4. Verify health, protocol version and session ownership before attachment. Delegate replay to [remote continuity](../../platform/system-design/remote-executor-continuity.md).

### Private launcher files

Both provider clients can put environment values in the request URL, and Sprites 2
rejects a command argument of about 8 KiB or more. Therefore every command that
needs environment values or user script text uses a launcher file. This covers
prepare and required steps, credential setup scripts, the controller restart, the
credential broker check and the cleanup script.

The launcher is uploaded through the verified transfer to a unique path under
`/tmp` with mode `0600`. It contains, in order: a line that removes the file,
quoted `export` lines, and the command. Kandev then executes the shell with only
the file path as its argument and sends no environment with the request. A name
that a shell cannot export is left out of scripts, and the step shows a warning
that names it. The agent still receives it, because its environment goes to the
controller in a request body.

Durable agent configuration is written with the verified transfer, not with a
command that contains its content. Fixed commands without values stay inline.

A failed credential setup script gives the credentials step a warning that names
the provider and the exit status. Its output stays out of the warning and the log.

### Managed file uploads

The controller executable is compressed with gzip at its fastest level, sent, and
decompressed in the sandbox before verification. Size, SHA-256, mode, owner and
the promotion rules apply to the decompressed file. Other uploads stay
uncompressed because they are small.

Instruction files for Office agents go to
`/usr/local/libexec/kandev/runtime/<workspace>/instructions/<agent>`. The agent
user cannot enter `/root`. The uploader and the prompt builder share one constant
for this location in `internal/common/instructionrefs`. The Office service must not
import lifecycle packages. A reconnect uploads the instruction files again and
skips every other setup step, because a retained sandbox can have them only at an
older path. It does not change the workspace.

### Failed first launch

The sandbox name is unique to the attempt and is known before the create request.
A create error that proves that nothing was created, such as a 401, 403 or 422
response, needs no cleanup. After any other create error, including a timeout or a
rate limit,
Kandev deletes the sandbox by name.

Deletion after a failed first launch uses a context that survives cancellation,
at most three attempts and 15 seconds in total. A provider 404 counts as deleted.
After an ambiguous create, a 404 is checked again before the time ends, because
the provider can finish the create late. If deletion is not confirmed, the create
step gets a warning with the sandbox name, and the log records it. The sandbox
stays visible in the profile's list. Reconnect never enters this path.

The executor removes a proxy session from its map while it holds its lock, and
closes the session after it releases the lock. One slow close cannot delay other
tasks.

### Agent Node.js

Sprites 2 images provide Node.js through mise shims. A shim reads the configuration
of its working directory on every call, so `npx` in `/workspace` obeys the
repository. mise refuses an untrusted file, and it can select a Node.js version
that the agent does not support. Setup does not show this, because it installs
agents from `$HOME`.

The Sprites executor sets `isolate_agent_node` in the agent instance request. Other
executors leave it unset and keep their launch. An older controller ignores the field.

With the field set, agentctl starts every `npx` agent command through its own
subcommand, `agentctl agent-launch -- npx ...`. This applies to sessions, one-shot
prompts and terminal agents, inside a configured launch wrapper. The subcommand
runs as the agent process. It runs `node -p process.execPath` in `$HOME` with a ten
second limit. When the command names an exact package version with the npx options
that Kandev passes, it then does this:

1. Install the package with those options. Only this step has the real Node.js
   directory first in `PATH`. It reads no input, and its output goes to stderr so
   the agent protocol stays clean.
2. Find the package executable with `InspectNpxExecutionTree`.
3. Replace itself with that Node.js, the executable and the agent arguments. The
   working directory and the environment are the ones it received.

Installation stays in the agent process because the backend limits the start
request to 60 seconds. npm errors also keep their current route to startup
diagnostics and cache repair.

If the Node.js lookup fails, or the package has no Node.js script, the subcommand
runs the received command unchanged and the existing diagnostics apply. If the
install fails, it exits with the npm status. For every other `npx` command, such as
an unpinned package, it only puts the real Node.js directory first in `PATH`,
because the executable cannot be verified. Commands of those agents can therefore
find the sandbox's Node.js first. This is the one exception to
AC-EXECUTORS-SPRITE-RUNTIME-001.14.

Alternatives: trusting the workspace lets a repository run configuration before the
agent starts, and still fails for an incompatible version. Putting Node.js first in
`PATH` for every agent overrides the repository's version in all agent commands.

## Sandbox management

The Sprites HTTP handlers own the list, destroy and test operations of a token.
The list follows all provider pages for the `kandev-` prefix and returns an empty
array when there are none. `in_use` is true when either source has the sandbox name:

- A task environment that is not retired. This is one read for all listed names.
- A launch that the Sprites executor still tracks. The executor records the name in
  memory before it sends the create request, and again when it falls back to a new
  name. It removes the name when the launch fails or the instance stops. This covers
  the time before the environment record exists.

The running-executor record is not a source, because Kandev writes it only after
the sandbox is ready. If a source cannot be read, the list request fails.
The response contains no task data, because another user can own the task.

`POST /api/v1/sprites/instances/destroy` accepts the exact confirmed names and
replaces the delete-all request. Every name must start with `kandev-` and contain
only lowercase letters, digits and hyphens. Otherwise the whole request is
refused before any deletion. The single delete route and its WebSocket action
apply the same rule. The response lists destroyed names, and failed names with a
safe reason. A 404 counts as destroyed. At most four deletions run at a time.

The token test uses a probe that the Sprites executor provides, so it takes the
same generation detection and command path as a launch. It creates a sandbox named
`kandev-test-<random>`, runs a fixed command and deletes it. Deletion runs even
when the command fails or the request is cancelled. Steps have stable IDs
(`token`, `list`, `create`, `command`, `delete`) that the web app translates.

The web list uses one row layout on both viewports: name, then health, age and
use, with a destroy action at the end. On desktop, one sandbox uses the anchored
confirmation popover and destroy-all uses a dialog. On phones both use the shared
confirmation drawer. The request contains the names that the confirmation
covered. Rows leave the list only when the response reports them as destroyed.
Changing the token closes an open confirmation and clears earlier failures.

A failed load is a separate state from the token status. The status stays when its
own request succeeded. The list shows an error with a retry action, and nothing
reloads until the user retries or selects another token.

## Data and contracts

Use existing executor profile environment values for the Kandev Go profile. Start with GOMEMLIMIT=4GiB, GOMAXPROCS=2 and GOGC=50 as trial defaults. Supply unset values before repository setup and controller launch and independently in the validated per-instance environment on each launch. Preserve explicit settings and credential filtering. Check the actual compiler environment. Go's memory target applies per process and can be exceeded. Tune only with measured build completion and controller latency.

## Failure and recovery

For AC-EXECUTORS-SPRITE-RUNTIME-001.5, treat a Sprite 1 filesystem upload as input owned by the guest. For the controller, copy the regular file into a fresh private staging directory under the verified root-owned destination directory using the privileged installer. Check the copy’s size, digest, mode and owner before atomic rename. Never grant executable privileges to the guest-owned inode. Use attempt-specific paths so normal and interrupted cleanup can remove both files and the empty staging directory without following links. Preserve Sprite 2 streaming and guest-owned destinations.

For AC-EXECUTORS-SPRITE-RUNTIME-001.4, preserve already classified command errors through cleanup. Normalize SDK errors once into safe HTTP, exit, cancellation, timeout, network or unknown outcomes. Classify typed transient transport failures before discarding raw errors. Tie known script codes to their issuing operation (36 size, 37 digest, 38 mode, 39 owner). Distinguish filesystem write, streaming, promotion, executable check and cleanup when evidence allows. Never infer a script phase from an unrelated exit. Log generation, attempt and safe category only alongside existing safe telemetry. Stop on failed cleanup and preserve the original category for diagnosis. Reuse the bounded retry loop with a fresh temporary path and input per attempt.

For Sprite 1, WriteFileContext uses the SDK HTTP client for the whole PUT. Give file transfer its own context-bound client policy so the 30-second API timeout cannot truncate an otherwise healthy upload. Retain the shorter caps on unrelated calls. For Sprite 2 verify RunStreaming dial, write and completion deadlines separately. The earliest parent launch or upload deadline wins across retries. A per-request network timeout while budget remains is distinct from parent expiry. Unwrap typed network failures inside filesystem and URL errors without serializing them.

Map exits 30 through 35 only within the transfer script, 80 and 81 to the input gate, and a failed executable probe to verification. Failed cleanup is terminal even when the original error is retryable. Keep both safe categories in diagnostics. Sanitize before completeStepError, preparation events and error wrapping. Use the same safe category for the step and the launch failure.

Follow CreateInstance through the manager, handleLaunchFailure, buildLastAgentError and handleLaunchFailed. Preserve bounded causes through normalization and reload independently of asynchronous process bootstrap. A current failed installation remains visible with or without a saved preparation result or start ID. Settle only its owning failed turn as error terminated with durable reply outcome none. Preserve successful empty replies and superseding turns.

Carry allowlisted installation stage and reason through bootstrap failure projection and persisted setup details. Render localized failure and appropriate existing actions on desktop and phone, including after reload. Unknown details fall back to helper installation failure. Gate empty-turn and recovery notices on actual launch and history evidence, preserving real interruptions. No raw command, stderr, path, token or payload belongs in user messages.

Distinguish unavailable transport, insufficient token scope, file integrity failure and missing resource. Preserve retained disks on failure. Never retry by silently using another credential or starting fresh. A platform change during an open task does not migrate that task.

## Sprite destruction

For `AC-EXECUTORS-SPRITE-RUNTIME-001.6` and `.7`, task reset first resolves the
launch-time secret reference persisted on the task environment. Direct teardown
uses the token metadata carried by its executor instance. The environment row
outlives individual session running rows and stores no literal token. Matching
running-row metadata may supply resource-bound token metadata for older
environments that do not have the persisted reference. Use the current profile
token only when neither resource-bound source can resolve a token. Resolve
resource-bound metadata first, then a cached token for the same non-empty
execution ID, then an explicitly marked current-profile fallback. The cache is
scoped to a non-empty execution ID, and every failed destroy evicts its entry so
a retry resolves the supplied metadata again. A typed provider 404 or the exact
provider error `sprite not found` proves the sandbox absent only when destroy
used resource-bound token metadata. The same responses from a profile fallback
are ambiguous and preserve the task environment row as a cleanup error. Generic
not-found text, authorization failures, and other errors also preserve the row.

## Persistence

When Sprite launch uses a secret-store reference for its encrypted token,
persist that reference with its task environment so cleanup can identify the
owning account after session running rows are removed. Keep it internal to the
backend API model. Do not persist literal tokens there. Keep temporary
transport state out of durable task records. Recreate connections on demand and
leave the delivery journal in place.

## Security

Never put token values or uploaded content in URLs, arguments, reports or logs. Keep trusted executable installation separate from user-writable checkout content. Scope cleanup to the exact resource created by the attempt. Do not copy production credentials into test VMs.

### Account token

`SPRITES_API_TOKEN` controls every sandbox of the account, so only the backend
uses it. The executor keeps it in the launch request for its own calls and removes
it at the two places where environment values leave for the sandbox: the script
environment and the agent instance request. The instance request also lists the
name in `strip_env`. A controller that an older version started can hold the token
in its own environment, and this stops agents from inheriting it there. An existing
sandbox has still seen the token, so the public documentation tells users to
replace it.

## Observability

Record provider generation, transport, transfer phase, byte count and bounded outcome categories. Redact remote output. Measure time to first healthy request and verify successful traffic after reconnect.

## Related decisions

Follow [retained journal ownership](../../../decisions/2026-12-15-remote-journal-ownership.md), [setup timeout ownership](../../../decisions/2026-08-12-setup-timeout-owns-launch-budget.md), and [resource-bound Sprites destroy credentials](../../../decisions/2026-12-23-sprites-destroy-token-provenance.md).

## Implementation plans

- [Remote environment setup review fixes](../../../plans/remote-environment-setup-review-fixes/plan.md)
- [Sprites hardening](../../../plans/sprites-hardening/plan.md)
- [Sprites agent Node.js](../../../plans/sprites-agent-node/plan.md)
