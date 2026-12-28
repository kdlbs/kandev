---
id: "01-ignored-read-contract"
specification_version: 1
title: "Serve ignored entries"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-IGNORED-FILES-VISIBILITY-003
  - REQ-UI-IGNORED-FILES-VISIBILITY-004
acceptance_criteria:
  - AC-UI-IGNORED-FILES-VISIBILITY-003.3
  - AC-UI-IGNORED-FILES-VISIBILITY-003.4
  - AC-UI-IGNORED-FILES-VISIBILITY-004.3
  - AC-UI-IGNORED-FILES-VISIBILITY-004.4
  - AC-UI-IGNORED-FILES-VISIBILITY-004.5
system_design:
  - ../../specs/ui/system-design/ignored-files-visibility.md
---

# Task 01: Serve ignored entries

## Summary

Add the read-only listing of ignored entries and the optional `include_ignored`
flag on tree and search reads. Existing callers see no change.

## In scope

- `GET /api/v1/workspace/ignored`, its agentctl client method, and `workspace.ignored.list`.
- `include_ignored` on `workspace.tree.get`, with `is_ignored` node flags.
- `include_ignored` on `workspace.files.search`, with its own bounds.
- Per-repository limits, partial failure, and existing exclusions.

## Out of scope

- Web code, preferences, and Git status polling.

## Acceptance

- The listing and node flags never mark a tracked file or its folder as ignored.
- The listing limit does not affect tree flags or search.
- Tree and search responses are unchanged when the flag is omitted.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/process/workspace_ignored_files.go",
    "apps/backend/internal/agentctl/server/process/workspace_ignored_files_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_ignored_search_budget_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_files.go",
    "apps/backend/internal/agentctl/server/process/workspace_files_test.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/server/api/workspace.go",
    "apps/backend/internal/agentctl/server/api/workspace_ignored_files_test.go",
    "apps/backend/internal/agentctl/types/types.go",
    "apps/backend/internal/agentctl/types/streams/file.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/agent/runtime/agentctl/client_files.go",
    "apps/backend/internal/agent/handlers/workspace_file_handlers.go",
    "apps/backend/internal/agent/handlers/workspace_file_handlers_test.go",
    "apps/backend/pkg/websocket/actions.go"
  ],
  "scenarios": [
    {
      "id": "listing",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-004.4",
        "AC-UI-IGNORED-FILES-VISIBILITY-004.5"
      ],
      "owner": "01-ignored-read-contract",
      "setup": "Real Git fixtures with an ignored folder, a mixed folder, a tracked file under an ignore rule, unusual names, and 2,001 individually ignored siblings",
      "action": "List ignored entries and compare the index file before and after",
      "expected": "Folders collapse, the tracked file is absent, names are literal, 2,000 entries return with the repository marked truncated, and the index is unchanged",
      "check": "TestIgnoredFilesListing",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "tree-flags",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-003.4"
      ],
      "owner": "01-ignored-read-contract",
      "setup": "2,001 individually ignored siblings beside a tracked file that matches the same rule, a folder with tracked and ignored content, and a nested repository",
      "action": "Read the folder with include_ignored, then without it",
      "expected": "All 2,001 siblings are flagged, the tracked file and its folder are not, nested paths use their own repository rules, and the omitted flag matches the current response",
      "check": "TestIgnoredFilesTree",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "partial-failure",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-004.3"
      ],
      "owner": "01-ignored-read-contract",
      "setup": "Two repositories, one whose Git reads fail",
      "action": "List ignored entries and read the task-root and repository trees",
      "expected": "The healthy repository returns entries and flags; the other is named as failed in both responses and its nodes are still returned",
      "check": "TestIgnoredFilesPartialFailure",
      "surfaces": []
    },
    {
      "id": "search",
      "ac": [
        "AC-UI-IGNORED-FILES-VISIBILITY-003.3"
      ],
      "owner": "01-ignored-read-contract",
      "setup": "An ignored image, an ignored file inside node_modules, a tracked file, the 2,001-sibling fixture, and a fixture over the search bound",
      "action": "Search with and without include_ignored",
      "expected": "The flag adds the image and the 2,001st sibling but never the node_modules file; crossing the bound sets ignored_truncated; an omitted flag matches the current response",
      "check": "TestIgnoredFilesSearch",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely consequential failure is listing a tracked file as ignored,
which would hide it in Files. The listing and tree-flags scenarios expose it with
a force-added file. Confirm that `Backend Static Checks` covers Go lint in CI.

```bash
(cd apps/backend && go test -trimpath -count=1 -run 'TestIgnoredFiles|TestGetFileTree|TestSearchFiles' ./internal/agentctl/server/process ./internal/agentctl/server/api)
(cd apps/backend && go test -trimpath -count=1 ./internal/agent/runtime/agentctl ./internal/agent/handlers)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/workspace_ignored_files.go`
- `apps/backend/internal/agentctl/server/process/workspace_ignored_files_test.go`
- `apps/backend/internal/agentctl/server/process/workspace_files.go`
- `apps/backend/internal/agentctl/server/process/workspace_files_test.go`
- `apps/backend/internal/agentctl/server/api/server.go`
- `apps/backend/internal/agentctl/server/api/workspace.go`
- `apps/backend/internal/agentctl/server/api/workspace_ignored_files_test.go`
- `apps/backend/internal/agentctl/types/types.go`
- `apps/backend/internal/agentctl/types/streams/file.go`
- `apps/backend/internal/agent/runtime/agentctl/client.go`
- `apps/backend/internal/agent/runtime/agentctl/client_files.go`
- `apps/backend/internal/agent/handlers/workspace_file_handlers.go`
- `apps/backend/internal/agent/handlers/workspace_file_handlers_test.go`
- `apps/backend/pkg/websocket/actions.go`

## Dependencies

None

## Risks

- Git's `matching` mode lists files individually when a pattern matches files rather than their folder. The limit bounds that case.

## Parallelism

`sequential`

## Inputs

- System design: Listing, Tree contents, Search.
- Pattern: `workspace_root_files.go` and `wsListWorkspaceRootFiles`.

## Results

```json
[
 {
  "id": "listing",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "7d677bd5022cf35abd343189647aa9daca9ddc635be55ace36e23e7564e991f5",
  "observed": "TestIgnoredFilesListing passes",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go.log": "e154037fcdcdf16a60541f766fd11a802c4b6eaba45d64957444d0521019d563"
  },
  "verdict": "pass"
 },
 {
  "id": "tree-flags",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "7d677bd5022cf35abd343189647aa9daca9ddc635be55ace36e23e7564e991f5",
  "observed": "TestIgnoredFilesTree passes",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go.log": "e154037fcdcdf16a60541f766fd11a802c4b6eaba45d64957444d0521019d563"
  },
  "verdict": "pass"
 },
 {
  "id": "partial-failure",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "7d677bd5022cf35abd343189647aa9daca9ddc635be55ace36e23e7564e991f5",
  "observed": "TestIgnoredFilesPartialFailure passes",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go.log": "e154037fcdcdf16a60541f766fd11a802c4b6eaba45d64957444d0521019d563"
  },
  "verdict": "pass"
 },
 {
  "id": "search",
  "attempt": 1,
  "revision": "9b4f51cd9b+dirty",
  "digest": "7d677bd5022cf35abd343189647aa9daca9ddc635be55ace36e23e7564e991f5",
  "observed": "TestIgnoredFilesSearch passes",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go.log": "e154037fcdcdf16a60541f766fd11a802c4b6eaba45d64957444d0521019d563"
  },
  "verdict": "pass"
 },
 {
  "id": "listing",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "fb739b82c960a674c944849876b3d6276a584a829b9b323c12b5458308d8026d",
  "observed": "TestIgnoredFilesListing passes",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-3.log": "4919407bea0b65cfe943dc501b3acc547b8169dcaef497ebc1dcdfb2179a84e9"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "tree-flags",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "fb739b82c960a674c944849876b3d6276a584a829b9b323c12b5458308d8026d",
  "observed": "TestIgnoredFilesTree passes",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-3.log": "4919407bea0b65cfe943dc501b3acc547b8169dcaef497ebc1dcdfb2179a84e9"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "partial-failure",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "fb739b82c960a674c944849876b3d6276a584a829b9b323c12b5458308d8026d",
  "observed": "TestIgnoredFilesPartialFailure passes",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-3.log": "4919407bea0b65cfe943dc501b3acc547b8169dcaef497ebc1dcdfb2179a84e9"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "search",
  "attempt": 2,
  "revision": "aa4e7ac771+dirty",
  "digest": "fb739b82c960a674c944849876b3d6276a584a829b9b323c12b5458308d8026d",
  "observed": "TestIgnoredFilesSearch passes",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-3.log": "4919407bea0b65cfe943dc501b3acc547b8169dcaef497ebc1dcdfb2179a84e9"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "listing",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "3a599380bcde74ae285b8049d68079549d9a15168a093c6870eca06511ed5a79",
  "observed": "TestIgnoredFilesListing passes",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-4.log": "f4dda29d9faa408f240e9f229eb03e17003e49c12cbfcf9deb4a4e66c5e9684d"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "tree-flags",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "3a599380bcde74ae285b8049d68079549d9a15168a093c6870eca06511ed5a79",
  "observed": "TestIgnoredFilesTree passes",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-4.log": "f4dda29d9faa408f240e9f229eb03e17003e49c12cbfcf9deb4a4e66c5e9684d"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "partial-failure",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "3a599380bcde74ae285b8049d68079549d9a15168a093c6870eca06511ed5a79",
  "observed": "TestIgnoredFilesPartialFailure passes",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-4.log": "f4dda29d9faa408f240e9f229eb03e17003e49c12cbfcf9deb4a4e66c5e9684d"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 },
 {
  "id": "search",
  "attempt": 3,
  "revision": "e0e09d574c+dirty",
  "digest": "3a599380bcde74ae285b8049d68079549d9a15168a093c6870eca06511ed5a79",
  "observed": "TestIgnoredFilesSearch passes",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/ignored-files/01-go-4.log": "f4dda29d9faa408f240e9f229eb03e17003e49c12cbfcf9deb4a4e66c5e9684d"
  },
  "verdict": "pass",
  "resolution": "Rerun after review corrections changed the inputs."
 }
]
```
