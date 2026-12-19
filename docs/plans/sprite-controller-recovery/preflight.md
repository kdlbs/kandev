# Sprites 2 preflight, December 17, 2026

## Evidence status, 2026-12-19

This file preserves earlier preflight observations. The user's 2026-12-19 decision in [the plan](plan.md#decisions) withdraws prior plan-level completion claims for managed Sprite 2 and mixed-backend runs; treat those passages and earlier attempts as historical, not accepted current criterion evidence. The latest exact tagged entrypoint stopped at the missing `SPRITES_API_TOKEN` before provider access. The current scoped-token and disposable-org variables are absent. Do not retry until isolated credentials and fixture identity are provisioned.


The original launcher failed on Sprites 2. The production recovery checks below now cover both generations.

## Setup

The organization selected Sprites 2 for new resources. The provider reported sprites_2 for disposable kandev-check-26aa4b12-mxrji5fg and sprites_1 for the existing workspace. No task was migrated. The probe used the configured CLI account, Linux amd64 binaries built from ebeb80d0720d with the repository Make targets and synthetic files. It used no production task data or model credentials.

## Reproduction and observations

1. Create a uniquely named disposable VM with the CLI. Verify the backend via GET /v1/sprites/{name}. Run commands as the default sprite user. Create a scratch repository with one modified tracked file and one untracked file.
2. Repeat the pinned SDK's PUT /fs/write with mode 0755, workingDir=/ and mkdirParents=true. The 11,997,346 byte mock agent uploaded. The approximately 52 MiB agentctl binary returned HTTP 413 file_too_large, max_bytes 16777216. GET /fs/list returned 409 unsupported_on_sprites_2. The CLI file push misleadingly reported a missing /tmp.
3. Pipe gzip-compressed agentctl via non-TTY exec to a temporary file and install in /usr/local/bin on this VM only. Local and installed SHA-256 matched 1bf27dd424c81144b9aeff08a4451a5155d00c7d9a099d1602f2381842159b8c. Start on loopback port 8765 with the three Go settings. Health succeeded and the control API created a mock instance.
4. The installed sprite proxy accepted a local connection but reset the request. The direct WebSocket upgrade on GET /proxy returned 409 unsupported_on_sprites_2. Do not retry the same legacy route indefinitely.
5. A temporary client using the repository agentctl package and authentication_modes_test.go turn sequence ran inside the VM. It created a mock ACP session and checked the exact streamed message and completion. Stop only the fixture agent and confirm stopped status. A host client then loaded the same mock session through a temporary private loopback bridge over exec stdin/stdout and received a completed response. The mock process inherited GOMEMLIMIT=4GiB, GOMAXPROCS=2 and GOGC=50. Both file edits survived. The harness had no plugin MCP dispatcher and logged a discovery error. Plugin integration was not tested.
6. Close the bridge, stop the test process and destroy only the named VM. The first lookup still returned 200. A subsequent lookup returned 404 not_found and the exact prefix list was empty. Removed the temporary clients and bridge.

## Limits

The guest exposed eight CPUs, 7.8 GiB via free, 511 MiB swap, unlimited cgroup memory.max and no /proc/pressure/memory. An idle sample showed 91.8% memory in agentctl and 51,052,544 bytes in memory.current. These have different scopes. Neither establishes the actual provider ceiling, a 16 GB allocation or a memory incident.

The probe bypassed the production upload and forwarding paths. It did not prove a real model resume, provider sleep cycle, native token rotation, scoped fm2_ access, network policies, journal replay, multi-session isolation or a full repository build. The installed CLI behavior does not establish whether a newer SDK already supports these operations. Check supported transports before implementing a relay. Do not use the probe's Python bridge as a production dependency.

## Dedicated Sprite 2 organization, December 18, 2026

The new test organization started empty. The named VM lookup reported
`sprites_2`. The guest exposed 7,963 MiB of RAM, 511 MiB of swap, Go 1.27.4,
GNU Make 4.4.1 and Python 3.14.8. The provider API returned an exit frame
with status zero for the guest probe.

A second disposable guest ran the Makefile, compiler observer and runtime
test from `remote_continuity_e2e_build_test.go` with the environment supplied
directly to the shell. Make, the compiler and the Go runtime observed
`GOMEMLIMIT=4GiB`, `GOMAXPROCS=2` and `GOGC=50`. The cgroup reported zero
OOM kills before and after the build. This measures a small compiler fixture.
Kandev profile propagation and recovery require the managed suite.

A short-lived child restricted to read access could list a third fixture
(HTTP 200). Executing `true` returned HTTP 403. Deleting the child token
returned HTTP 204. Each guest was deleted after its probe. Use the
[scoped token API](https://docs.fly.io/sprites/sprites-2/scoped-tokens.md)
to create temporary read credentials for repeat runs. Never record the
token values. No existing workspace or organization setting was changed.

### Production launch investigation

The isolated backend initially failed at the permission check. The pinned
Go SDK reproduced HTTP 400 `invalid_argv` with both the organization token
and a restricted child. The empty final auth-home argument caused the
failure. Omitting that argument passed the shell checks.

New guests run commands as UID 1001. Plain `mkdir /workspace` and changing
the mode of a root-owned installed binary both failed. The revised launch
probe created the missing directory with the guest as owner, verified
write access and returned `/home/sprite`. A separate WebSocket probe ran
the transfer scripts with the complete 53,936,290-byte Linux controller.
Remote SHA-256 matched the local binary
`9b9f6207b765d09ca62289bc739b00493b8f15ca968f50798397b74bf947eabf`.
The guest reported UID 0 and mode 0755. An optional version query used an
unsupported flag and gave no version information. These probes are separate
from the full managed launch and recovery checks.

## Managed Sprite 2 runs

An isolated Kandev launch uploaded the Linux controller and mock agent,
ran Make and the Go compiler, and observed the requested 4 GiB soft Go
heap limit, two logical processors and GOGC 50. Status requests completed
during this small build. No cgroup OOM kill was recorded during the run.
This does not establish a cause for the original disconnect or guarantee
that a full repository build fits in memory.

The restricted credential listed the test Sprite and received HTTP 403
for private execution. The idle-owner case survived concurrent Resume
requests and a delayed response with one prompt and one native owner.
Both tests removed their own disposable Sprite. The first combined
controller-loss run reached the startup reconciliation guard after both
controllers were stopped. Its failed Resume is recorded in
`live-v2-Sprite2Resume-77395.txt`.

The new organization had no retained Sprites 1 disk. Fly documents
[separate organizations and credentials](https://docs.fly.io/sprites/sprites-2/move-from-sprites-1).
Use the designated v1 fixture in its own organization for the mixed run.

## Recovery verification on 2026-12-19

Managed setup now resolves the absent repository URL to an empty shell
value. The test stages its mock agent independently after fresh preflight
so both launches use the default controller script. Kandev observed the
same execution and environment while the orchestrator changed the idle
session from WAITING_FOR_INPUT to STARTING. The explicit recovery check
accepts that transition while verifying the pinned owner, retained
journal, missing controller and unchanged inventory.

The final combined run passed both Sprite2Resume and
IdleOwnerDuplicateResumeLateResponse. The two file hashes and original
native conversation survived controller loss. The distinct follow-up
produced a second dispatch. The duplicate request case retained one
prompt, one dispatch and the original Sprite inventory. The test process
exited successfully after closing idle HTTP connections. Both temporary
tokens were revoked and the disposable organization listed no Sprites.

## Mixed recovery on 2026-12-19

A separate organization supplied an isolated Sprites 1 workspace. Its
scoped token could read the controller through a private proxy, but the
SDK’s pooled control connection reset the same request on a running VM.
The production client now uses a dedicated WebSocket. Both the running
and warm recovery tests exercise that client directly.

The mixed run verified the retained agent, task and session IDs, private
health endpoint, tracked and untracked file contents and a scratch file
round trip. The Sprites 1 guest had Python 3 and flock. Sprites 2 used
both tools during managed recovery, preserved the native session and
file hashes, and dispatched exactly one distinct follow-up. Duplicate
Resume preserved one owner. Cleanup removed the two disposable Sprites 2
resources and revoked all three test credentials. The retained Sprites 1
workspace was excluded from deletion.

## Restart inventory

The full live suite requires the same SQLite FTS5 support as the Kandev
binary. Without it, fixture preparation fails while updating the queued
task. The first complete run passed its database assertions, but the
provider inventory included an additional suspended Sprite after the
restart. The harness had not enforced the recorded one-session limit.
The extra resource had no verified fixture ownership and was left alone.

With one slot occupied and the queue protected, the repeated restart
preserved the provider inventory, three sessions, one live execution and
the pending message. The harness now compares provider names across
restart and passive opens in addition to checking database counters.
