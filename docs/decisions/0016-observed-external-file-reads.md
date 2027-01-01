# 0016: Read-Only Absolute File Paths

**Status:** accepted
**Date:** 2026-06-14
**Area:** backend

## Context

Agent CLIs can read files outside the configured task workspace, and those absolute paths can appear in normalized ACP tool-call messages. Kandev's workspace file API previously rejected every outside-workspace path as path traversal, which prevented the UI from reopening files the agent could already inspect. The product decision is to let the UI read absolute file paths directly for parity with agent CLI behavior.

## Decision

The current-file content and download routes accept absolute paths outside the task workspace for read-only access. Both resolve symlinks before opening the file. The 10 MB content-read limit still applies to editors, previews, and diffs. The streaming download route has no Kandev size limit, including for files outside the workspace.

Relative paths that escape the workspace are rejected. Writes, directory tree reads, search, and Git ref reads stay workspace-scoped.

## Consequences

Anyone with access to a session can download any regular file, of any size, that its agentctl process can read. The session can also read those files into the UI within the content-read limit. This includes files outside the workspace, such as Sprite documentation, without needing an ACP observation first.

## Alternatives Considered

- Allow only observed absolute paths from agent read events: rejected because it prevents direct inspection of absolute paths even though the agent CLI can already read them.
- Allow specific host prefixes such as `/.sprite`: rejected because the problem is not Sprite-specific and prefix allowlists are easy to broaden incorrectly.
- Keep rejecting all external paths: rejected because it breaks inspection parity with the agent CLI.
