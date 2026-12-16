---
id: "01-no-console-window-flag"
title: "fix(windows): keep background helper consoles hidden"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001
acceptance_criteria:
  - AC-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001.1
  - AC-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001.2
  - AC-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001.3
  - AC-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001.5
system_design:
  - ../../specs/platform/system-design/windows-background-process-console.md
---

# Keep background helper consoles hidden

## Outcome and scope

Add CREATE_NO_WINDOW only when GetConsoleWindow reports no existing window.
When a console window exists, keep attaching as before. Apply the flag at the
four existing helper entrypoints while preserving their existing flags, stdio,
process groups, suspended launch and Job Object cleanup.

This is the independent port of the existing helper-console change. It excludes
managed Git, PTY, named-job recovery, suspended-child resume and cooperative
backend shutdown changes. Original source history and existing PRs are retained.

## Implementation acceptance

1. Console-present and console-absent inputs choose the expected conditional bit.
2. Caller creation flags and rejection of an explicit new console are preserved.
3. A real detached parent starts an invisible managed child and captures stdout.
4. Selected existing Windows lifecycle checks and Linux compilation pass.

## Verification and limits

The earlier Windows five-package selection used temporary console-present and
console-absent overlays. It passed: common/winproc 0.020s, mcpconfig 0.024s,
launcher 0.117s, process 3.142s and utility 0.699s. The real DETACHED_PROCESS
parent entered `setProcGroup`. The managed child returned
`n1b_managed_hidden=true console_hwnd=0x0` through captured stdout and exited
successfully (0.07s). Existing Job Object descendant cleanup, leader-exit reap
and invalid-PID refusal checks passed.

The committed `console_windows_test.go` tests assert both flag values directly.
The Windows workflow and `make test-windows` now select these tests.

Linux amd64 CGO-disabled compilation of the four caller packages passed. The
normal commit hooks remain required before publication. Temporary overlays do
not become permanent test cases or public probe APIs.
The console-present and console-absent choice (acceptance 1) is kept as a
package-internal test in `internal/common/winproc/console_windows_test.go`,
which swaps the unexported probe; it adds no public probe API.

Committed Windows test selection from apps/backend:

```text
go test -trimpath -tags fts5 -v ./internal/common/winproc ./internal/common/subproc ./internal/agent/mcpconfig ./internal/agentctl/server/utility ./internal/agent/acpdbg ./internal/agent/codexdbg -run '^(TestNoConsoleWindowFlagLeavesFlagsWithConsoleWindow|TestNoConsoleWindowFlagSuppressesWindowWithoutConsole|TestWindowsPrepareGitLifecycleCommandHidesConsoleWindow|TestWindowsDetachedParentKeepsConsoleHiddenForDescendants|TestPrepareNativeMCPProcessHidesConsoleWindow|TestWindowsACPCommandProcAttrHidesConsoleWindow|TestConfigureProcessTreeHidesConsoleWindow)$'
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags=fts5 ./internal/agent/mcpconfig ./internal/agent/runtime/agentctl/launcher ./internal/agentctl/server/process ./internal/agentctl/server/utility
```

The detached-parent smoke test used a temporary overlay and left no reusable
overlay file in the repository.

The existing stdin-close, grace, forced tree termination and Job Object paths
remain. The windowless-helper WM_CLOSE/taskkill graceful effect is unmeasured;
this work does not claim equal console ownership or equal graceful close effects.

Documentation correction: the [Win32 process creation flags contract](https://learn.microsoft.com/en-us/windows/win32/procthread/process-creation-flags)
leaves the console handle unset for CREATE_NO_WINDOW; it does not promise
descendant console inheritance. The measured null window handle, captured stdout
and Job Object results remain valid. This comment/spec correction changes no
creation flags or execution code and does not require repeating those checks.

- [Plan](plan.md)
- [System design](../../specs/platform/system-design/windows-background-process-console.md)
