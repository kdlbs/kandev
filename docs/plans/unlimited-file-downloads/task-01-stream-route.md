---
id: "01-stream-route"
specification_version: 1
title: "Stream files from the workspace"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-WORKSPACE-FILE-TRANSFER-005
acceptance_criteria:
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.1
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.2
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.3
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.4
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.5
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.6
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.7
system_design:
  - ../../specs/ui/system-design/workspace-file-transfer.md
---

# Task 01: Stream files from the workspace

## Summary

Add an authenticated HTTP route that streams one workspace file of any size. Long transfers must survive the server's default deadlines and leave the session usable.

## In scope

- The agentctl download route and shared read-path resolution.
- The agentctl client stream and backend `GET` and `HEAD` route.
- Early release of the client lease and the idle-suspension guard.

## Out of scope

- Web changes.
- Raising the editor read limit.

## Acceptance

- A transfer longer than the server write timeout and the client timeout completes with matching bytes.
- A pending client replacement completes while a download is still streaming.
- Truncated transfers never look complete, and access and path rules match file reads.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/types/workspace_download.go",
    "apps/backend/internal/agentctl/server/process/workspace_download_unix_test.go",
    "apps/backend/internal/agent/runtime/workspace_download.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_download.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_download_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/read_only_workspace_execution.go",
    "apps/backend/internal/agentctl/server/process/workspace_files.go",
    "apps/backend/internal/agentctl/server/process/workspace_download.go",
    "apps/backend/internal/agentctl/server/process/workspace_download_test.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/server/api/workspace_download.go",
    "apps/backend/internal/agentctl/server/api/workspace_download_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_workspace_download.go",
    "apps/backend/internal/agent/runtime/agentctl/client_workspace_download_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_idle_parking.go",
    "apps/backend/internal/agent/handlers/git_handlers.go",
    "apps/backend/internal/task/handlers/workspace_file_http_handlers.go",
    "apps/backend/internal/task/handlers/workspace_file_download_handlers.go",
    "apps/backend/internal/task/handlers/workspace_file_download_handlers_test.go"
  ],
  "scenarios": [
    {
      "id": "long-transfer",
      "ac": [
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.2",
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.3",
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.6"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "Real HTTP servers with short write and client timeouts and a slow source",
      "action": "Stream past both timeouts, then repeat with a source that breaks partway",
      "expected": "The first transfer completes with matching bytes; the second fails visibly; heap growth stays bounded",
      "check": "Go handler and client tests",
      "surfaces": [],
      "owner": "01-stream-route"
    },
    {
      "id": "session-stays-usable",
      "ac": [
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.4"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "A download paused partway through its body",
      "action": "Take the lifecycle write lock, acquire a new client, then attempt idle suspension",
      "expected": "The lock and new client are available; suspension is rejected until the download ends or is cancelled",
      "check": "Go handler and lifecycle tests with the race detector",
      "surfaces": [],
      "owner": "01-stream-route"
    },
    {
      "id": "bytes-ranges-access",
      "ac": [
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.1",
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.5",
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.7"
      ],
      "setup": "A sparse file above 10 MB, a changed file, a symlink escape, a FIFO and a session without access",
      "action": "Request full, HEAD, range and If-Range downloads",
      "expected": "Bytes and name match; changed files restart; forbidden and special paths are refused; responses are attachments",
      "check": "Go route tests against real files",
      "surfaces": [],
      "owner": "01-stream-route"
    },
    {
      "id": "thirty-gigabytes",
      "ac": [
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.1",
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.2",
        "AC-UI-WORKSPACE-FILE-TRANSFER-005.3"
      ],
      "setup": "An isolated Kandev instance with a 30 GB sparse file",
      "action": "Download with curl to a checksum, interrupt once and resume, while sampling process memory",
      "expected": "The size and checksum match, with no memory growth proportional to the file",
      "check": "Isolated instance run with saved log",
      "surfaces": [],
      "owner": "01-stream-route"
    }
  ]
}
```

## Verification

Write each regression first and confirm that it fails for the expected reason. Then run:

```bash
(cd apps/backend && go test -race ./internal/agentctl/server/process ./internal/agentctl/server/api -run 'Download|FileContent')
(cd apps/backend && go test -race ./internal/agent/runtime/agentctl ./internal/task/handlers -run 'Download|WorkspaceUpload')
(cd apps/backend && go test -race ./internal/agent/runtime/lifecycle -run 'WorkspaceDownload|IdleSuspension|AcquireAgentCtlClient|ReadOnlyWorkspace')
```

## Files likely touched

- `apps/backend/internal/agentctl/types/workspace_download.go`
- `apps/backend/internal/agentctl/server/process/workspace_download_unix_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/workspace_download.go`
- `apps/backend/internal/agent/runtime/lifecycle/workspace_download_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/read_only_workspace_execution.go`
- `apps/backend/internal/agentctl/server/process/workspace_files.go`
- `apps/backend/internal/agentctl/server/process/workspace_download.go`
- `apps/backend/internal/agentctl/server/process/workspace_download_test.go`
- `apps/backend/internal/agentctl/server/api/server.go`
- `apps/backend/internal/agentctl/server/api/workspace_download.go`
- `apps/backend/internal/agentctl/server/api/workspace_download_test.go`
- `apps/backend/internal/agent/runtime/agentctl/client_workspace_download.go`
- `apps/backend/internal/agent/runtime/agentctl/client_workspace_download_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/types.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_idle_parking.go`
- `apps/backend/internal/agent/handlers/git_handlers.go`
- `apps/backend/internal/task/handlers/workspace_file_http_handlers.go`
- `apps/backend/internal/task/handlers/workspace_file_download_handlers.go`
- `apps/backend/internal/task/handlers/workspace_file_download_handlers_test.go`

## Dependencies

None.

## Risks

- Releasing the lease early means a replaced runtime can end the transfer.
- The open bound must cover response headers only, not the body.
- The sparse file needs no matching disk space at the source; pipe the output to a checksum instead of saving it.

## Parallelism

`sequential`

## Inputs

- The [system design](../../specs/ui/system-design/workspace-file-transfer.md) and the existing tests listed above.

## Results

Twelve new tests failed against stubs before the implementation. Removing the write-deadline reset makes the long-transfer test fail again. The 30 GB file was sparse, with random blocks at every gigabyte and at the end, and the client was limited to 250 MB/s.

All checks ran again after the requirement and shared translation files changed.

The opposite-order tests admitted a download during suspension before the fix. They passed 5 of 5 race-detector runs after it.

```json
[
  {
    "id": "long-transfer",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "fd69ce2148c94e425bc05a4997c7c8fbd2d35c1f1c2a970a269ba198344179a6",
    "observed": "The transfer outlived the server write timeout and the client timeout with matching bytes. A source that broke partway ended the response as incomplete.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/go-stream.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/go-stream.log": "00e5f38cb83a24751dd32a33af33b807d64f2bfaaf2bcb6f2739e19d44a65cd3"
    },
    "verdict": "pass"
  },
  {
    "id": "session-stays-usable",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "fd69ce2148c94e425bc05a4997c7c8fbd2d35c1f1c2a970a269ba198344179a6",
    "observed": "With a download paused, the lifecycle lock and a new client were available. Idle suspension was refused until the download ended or was cancelled.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/go-stream.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/go-stream.log": "00e5f38cb83a24751dd32a33af33b807d64f2bfaaf2bcb6f2739e19d44a65cd3"
    },
    "verdict": "pass"
  },
  {
    "id": "bytes-ranges-access",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "fd69ce2148c94e425bc05a4997c7c8fbd2d35c1f1c2a970a269ba198344179a6",
    "observed": "Full, HEAD, range and If-Range requests matched the file, and a changed file restarted. Symlink escapes, a FIFO and a session without access were refused.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/go-stream.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/go-stream.log": "00e5f38cb83a24751dd32a33af33b807d64f2bfaaf2bcb6f2739e19d44a65cd3"
    },
    "verdict": "pass"
  },
  {
    "id": "thirty-gigabytes",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "fd69ce2148c94e425bc05a4997c7c8fbd2d35c1f1c2a970a269ba198344179a6",
    "observed": "32,212,254,720 bytes arrived in two parts after one interruption, and the checksum matched the source. Backend memory peaked at its 213 MiB starting level and agentctl at 100 MiB.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/thirty-gigabytes.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads/thirty-gigabytes.log": "dde20407df65d6ccbfd25b82de122b068beeedd5e9824cfeb74aa2c9588d5df3"
    },
    "verdict": "pass"
  },
  {
    "id": "long-transfer",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "d19b835ac9fe6c7ff362d8ee1245ccb5f9d44d10814bdc35ceb49ca97577060f",
    "observed": "The transfer outlived the server write timeout and the client timeout with matching bytes. A source that broke partway ended the response as incomplete.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/go-stream.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/go-stream.log": "aad4a8c9c316a276f74c9d29a403fc16b3eb162bdb7f886dd4b4892129a18083"
    },
    "verdict": "pass",
    "resolution": "Requirement 006 and shared translation files changed, so every check ran again."
  },
  {
    "id": "session-stays-usable",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "d19b835ac9fe6c7ff362d8ee1245ccb5f9d44d10814bdc35ceb49ca97577060f",
    "observed": "With a download paused, the lifecycle lock and a new client were available. Idle suspension was refused until the download ended or was cancelled.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/go-stream.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/go-stream.log": "aad4a8c9c316a276f74c9d29a403fc16b3eb162bdb7f886dd4b4892129a18083"
    },
    "verdict": "pass",
    "resolution": "Requirement 006 and shared translation files changed, so every check ran again."
  },
  {
    "id": "bytes-ranges-access",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "d19b835ac9fe6c7ff362d8ee1245ccb5f9d44d10814bdc35ceb49ca97577060f",
    "observed": "Full, HEAD, range and If-Range requests matched the file, and a changed file restarted. Symlink escapes, a FIFO and a session without access were refused.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/go-stream.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/go-stream.log": "aad4a8c9c316a276f74c9d29a403fc16b3eb162bdb7f886dd4b4892129a18083"
    },
    "verdict": "pass",
    "resolution": "Requirement 006 and shared translation files changed, so every check ran again."
  },
  {
    "id": "thirty-gigabytes",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "d19b835ac9fe6c7ff362d8ee1245ccb5f9d44d10814bdc35ceb49ca97577060f",
    "observed": "32,212,254,720 bytes arrived in two parts after one interruption, and the checksum matched the source. Backend memory peaked at its 272 MiB starting level and agentctl at 103 MiB.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/thirty-gigabytes.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r2/thirty-gigabytes.log": "0900ccd6b5b6ab3fb224c9fe43beac114865d7f674da48252f3b0721cf169d43"
    },
    "verdict": "pass",
    "resolution": "Requirement 006 and shared translation files changed, so every check ran again."
  },
  {
    "id": "long-transfer",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "9b180289282d2f8dcca7e0e9ea9e7af0b8f4d9de830b043603256f447b834ed7",
    "observed": "The transfer outlived the server write timeout and the client timeout with matching bytes. A source that broke partway ended the response as incomplete.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/go-stream.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/go-stream.log": "6ca8285627880f000a3e97b9d375ccc54e96ed0137bd94cd0333494ca98b8e02"
    },
    "verdict": "pass",
    "resolution": "A review found that a download could start after idle suspension had checked for downloads. The fix changed shared inputs, so every check ran again."
  },
  {
    "id": "session-stays-usable",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "9b180289282d2f8dcca7e0e9ea9e7af0b8f4d9de830b043603256f447b834ed7",
    "observed": "With a download paused, the lifecycle lock and a new client were available. Idle suspension was refused until the download ended or was cancelled. A download that arrived after suspension started waited. It then used the replacement runtime, or the same runtime when suspension was rejected.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/go-stream.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/race-before-fix.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/race-after-fix.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/go-stream.log": "6ca8285627880f000a3e97b9d375ccc54e96ed0137bd94cd0333494ca98b8e02",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/race-before-fix.log": "731aa5bea7364606947b8c60ee82e5647dd20a8b3bb98792549e9e8004d25311",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/race-after-fix.log": "fea99f8a23f0fb001184877798f6f509a0653c6fd8701b3c3d87fa1de55be96e"
    },
    "verdict": "pass",
    "resolution": "A review found that a download could start after idle suspension had checked for downloads. The fix changed shared inputs, so every check ran again."
  },
  {
    "id": "bytes-ranges-access",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "9b180289282d2f8dcca7e0e9ea9e7af0b8f4d9de830b043603256f447b834ed7",
    "observed": "Full, HEAD, range and If-Range requests matched the file, and a changed file restarted. Symlink escapes, a FIFO and a session without access were refused.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/go-stream.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/go-stream.log": "6ca8285627880f000a3e97b9d375ccc54e96ed0137bd94cd0333494ca98b8e02"
    },
    "verdict": "pass",
    "resolution": "A review found that a download could start after idle suspension had checked for downloads. The fix changed shared inputs, so every check ran again."
  },
  {
    "id": "thirty-gigabytes",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "9b180289282d2f8dcca7e0e9ea9e7af0b8f4d9de830b043603256f447b834ed7",
    "observed": "32,212,254,720 bytes arrived in two parts after one interruption, and the checksum matched the source. Backend memory peaked at its 213 MiB starting level and agentctl at 103 MiB.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/thirty-gigabytes.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/thirty-gigabytes.log": "becd0e3e2a730df417cd89cacf3fbe1b5e104cb37e5a7833fb8312c84a9956d0"
    },
    "verdict": "pass",
    "resolution": "A review found that a download could start after idle suspension had checked for downloads. The fix changed shared inputs, so every check ran again."
  },
  {
    "id": "long-transfer",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "f265b2378eb0164c7f92c03e480ca765a0533005a032b5ffffc4e6a0576be0a2",
    "observed": "The transfer outlived the server write timeout and the client timeout with matching bytes. A source that broke partway ended the response as incomplete.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/go-stream.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/go-stream.log": "5d8242c8f66537b1d5ccf4b60d0d0b1faa2fe6ebf932926ecea71b0e71129283"
    },
    "verdict": "pass",
    "resolution": "The architecture check moved download opening into the runtime facade and the branch was rebased onto main, so every check ran again."
  },
  {
    "id": "session-stays-usable",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "f265b2378eb0164c7f92c03e480ca765a0533005a032b5ffffc4e6a0576be0a2",
    "observed": "With a download paused, the lifecycle lock and a new client were available. Idle suspension was refused until the download ended or was cancelled. A download that arrived after suspension started waited. It then used the replacement runtime, or the same runtime when suspension was rejected.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/go-stream.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/race-before-fix.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/race-after-fix.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/go-stream.log": "5d8242c8f66537b1d5ccf4b60d0d0b1faa2fe6ebf932926ecea71b0e71129283",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/race-before-fix.log": "731aa5bea7364606947b8c60ee82e5647dd20a8b3bb98792549e9e8004d25311",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/race-after-fix.log": "fea99f8a23f0fb001184877798f6f509a0653c6fd8701b3c3d87fa1de55be96e"
    },
    "verdict": "pass",
    "resolution": "The architecture check moved download opening into the runtime facade and the branch was rebased onto main, so every check ran again."
  },
  {
    "id": "bytes-ranges-access",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "f265b2378eb0164c7f92c03e480ca765a0533005a032b5ffffc4e6a0576be0a2",
    "observed": "Full, HEAD, range and If-Range requests matched the file, and a changed file restarted. Symlink escapes, a FIFO and a session without access were refused.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/go-stream.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/go-stream.log": "5d8242c8f66537b1d5ccf4b60d0d0b1faa2fe6ebf932926ecea71b0e71129283"
    },
    "verdict": "pass",
    "resolution": "The architecture check moved download opening into the runtime facade and the branch was rebased onto main, so every check ran again."
  },
  {
    "id": "thirty-gigabytes",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "f265b2378eb0164c7f92c03e480ca765a0533005a032b5ffffc4e6a0576be0a2",
    "observed": "32,212,254,720 bytes arrived in two parts after one interruption, and the checksum matched the source. Backend memory peaked at its 269 MiB starting level and agentctl at 102 MiB.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/thirty-gigabytes.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r4/thirty-gigabytes.log": "c0bf12fe36d5ec2cad5881a3c5c9f340b3f5cbe605fbafb252480cbd91cf6ed4"
    },
    "verdict": "pass",
    "resolution": "The architecture check moved download opening into the runtime facade and the branch was rebased onto main, so every check ran again."
  },
  {
    "id": "long-transfer",
    "attempt": 5,
    "revision": "ac47e7a835+dirty",
    "digest": "1d22131591c77a8a341f3ece8556c53f5be1c7bedfaa25694e3b9fe58b588c59",
    "observed": "The transfer outlived the server write timeout and the client timeout with matching bytes. A source that broke partway ended the response as incomplete.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/go-stream.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/go-stream.log": "a40af7f8d218fc97f0906e085dca51e1a09161442d18eb2de727e71c5634449d"
    },
    "verdict": "pass",
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  },
  {
    "id": "session-stays-usable",
    "attempt": 5,
    "revision": "ac47e7a835+dirty",
    "digest": "1d22131591c77a8a341f3ece8556c53f5be1c7bedfaa25694e3b9fe58b588c59",
    "observed": "With a download paused, the lifecycle lock and a new client were available. Idle suspension was refused until the download ended or was cancelled. A download that arrived after suspension started waited. It then used the replacement runtime, or the same runtime when suspension was rejected.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/go-stream.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/race-before-fix.log",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/race-after-fix.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/go-stream.log": "a40af7f8d218fc97f0906e085dca51e1a09161442d18eb2de727e71c5634449d",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/race-before-fix.log": "731aa5bea7364606947b8c60ee82e5647dd20a8b3bb98792549e9e8004d25311",
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r3/race-after-fix.log": "fea99f8a23f0fb001184877798f6f509a0653c6fd8701b3c3d87fa1de55be96e"
    },
    "verdict": "pass",
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  },
  {
    "id": "bytes-ranges-access",
    "attempt": 5,
    "revision": "ac47e7a835+dirty",
    "digest": "1d22131591c77a8a341f3ece8556c53f5be1c7bedfaa25694e3b9fe58b588c59",
    "observed": "Full, HEAD, range and If-Range requests matched the file, and a changed file restarted. Symlink escapes, a FIFO and a session without access were refused.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/go-stream.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/go-stream.log": "a40af7f8d218fc97f0906e085dca51e1a09161442d18eb2de727e71c5634449d"
    },
    "verdict": "pass",
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  },
  {
    "id": "thirty-gigabytes",
    "attempt": 5,
    "revision": "ac47e7a835+dirty",
    "digest": "1d22131591c77a8a341f3ece8556c53f5be1c7bedfaa25694e3b9fe58b588c59",
    "observed": "32,212,254,720 bytes arrived in two parts after one interruption, and the checksum matched the source. Backend memory peaked at its 269 MiB starting level and agentctl at 102 MiB.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/thirty-gigabytes.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/unlimited-file-downloads-r6/thirty-gigabytes.log": "cde7682996f7a8f8c4f8479711407852ef6dcaee0d8ced2f3a9c88ac7c931f37"
    },
    "verdict": "pass",
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  }
]
```
