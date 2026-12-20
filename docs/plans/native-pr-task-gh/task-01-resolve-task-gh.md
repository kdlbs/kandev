---
id: "01-resolve-task-gh"
title: "Resolve the task GitHub CLI"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.23
system_design:
  - ../../specs/integrations/system-design/github-authentication-03.md
---

# Task 01: Resolve the task GitHub CLI

Resolve the executable from the same task environment passed to the command,
including its `PATHEXT` on Windows. Report a lookup failure when task PATH is
missing or contains no usable `gh`. Test shim precedence, task lease delivery,
missing and empty PATH, PATH without `gh`, and differing agentctl/task
`PATHEXT` values.

## Validation

From `apps/backend`, run:

```sh
go test -trimpath ./internal/agentctl/server/process ./internal/common/launchwrapper -run 'Test(CreateGitHubPRUsesTaskGH|RepositoryGHDoesNotFallBackOutsideTaskPath|FindExecutableUsesTaskPATHEXTOnWindows)$' -count=1
```

From the repository root, run:

```sh
bash scripts/lint-go-changed apps/backend/internal/agentctl/server/process/git_pr_managed_gh_test.go apps/backend/internal/agentctl/server/process/git_pr_providers.go apps/backend/internal/agentctl/server/process/testmain_test.go apps/backend/internal/common/launchwrapper/executable.go apps/backend/internal/common/launchwrapper/executable_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```
