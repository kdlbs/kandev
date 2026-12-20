---
created: 2026-12-03
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-001
system_design:
  - ../../specs/integrations/system-design/github-authentication-03.md
legacy_specs: []
---

# Native PR creation with the task GitHub CLI

Native PR creation pushes the Git branch and then invokes `gh`. Resolve `gh`
from the task PATH and, on Windows, the task PATHEXT before creating the command
so managed tasks can get repository-scoped credentials through the installed
shim. Keep GitLab command lookup, retry rules, and credential scope unchanged.

## Work orders

- [x] [Task 01: Resolve the task GitHub CLI](task-01-resolve-task-gh.md)
