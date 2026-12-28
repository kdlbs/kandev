---
id: "03-windows-tests"
specification_version: 1
title: "Make download tests portable"
status: in_progress
wave: 3
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-WORKSPACE-FILE-TRANSFER-005
acceptance_criteria:
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.1
system_design:
  - ../../specs/ui/system-design/workspace-file-transfer.md
---

# Task 03: Make download tests portable

## Summary

Run literal-colon filename assertions only where the filesystem allows them. Product code does not change.

## In scope

- Move the `notes.txt:2-3` assertions into the unix-tagged test file.
- Keep the `other.txt:4-9` selector case on every platform.

## Out of scope

- Changing path resolution.

## Acceptance

- Unix coverage of literal colon names is unchanged.
- Both Windows process shards pass in Full CI.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/agentctl/server/process/workspace_download_test.go",
  "apps/backend/internal/agentctl/server/process/workspace_download_unix_test.go"
 ],
 "scenarios": [
  {
   "id": "download-paths",
   "ac": [
    "AC-UI-WORKSPACE-FILE-TRANSFER-005.1"
   ],
   "owner": "03-windows-tests",
   "setup": "Workspace with test files",
   "action": "Open downloads",
   "expected": "Original bytes are served",
   "check": "Go tests on Linux, Full CI on Windows",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'OpenFileDownload|TooLargeColonName' ./internal/agentctl/server/process)
(cd apps/backend && GOOS=windows go vet ./internal/agentctl/server/process)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/workspace_download_test.go`
- `apps/backend/internal/agentctl/server/process/workspace_download_unix_test.go`

## Dependencies

None.

## Risks

- Windows behavior is unverified locally.

## Parallelism

`sequential`

## Results

The focused download tests pass on Linux and `GOOS=windows go vet` passes. The work order stays in progress until both Windows process shards pass in Full CI.
