---
created: 2026-12-04
status: implemented
requirements:
  - REQ-RELEASE-PR-CHANGELOG-001
  - REQ-RELEASE-PR-CHANGELOG-002
  - REQ-RELEASE-PR-CHANGELOG-003
system_design:
  - ../../specs/release/system-design/pr-changelog.md
legacy_specs: []
---

# User-facing changelog plan

1. [Commit a PR entry](task-01-pr-note-capture.md).
2. [Publish and browse entries](task-02-stable-composition.md).


## UI previews

```text
Desktop                               Phone
Changelog [All products v]            Changelog
Kandev v1.2.0 [View commits]          [All products v]
[View release]                        Kandev v1.2.0 [View commits]
Plugin v1.1.0 [View release]          Plugin v1.1.0 [View release]
Installed v1.0.0 · Available v1.1.0    Installed v1.0.0 · Available v1.1.0
```

The existing phone settings route holds one scrollable list. The filter uses
the native picker and touch-sized controls. What's New lets users choose an
older host release and open its commits.
