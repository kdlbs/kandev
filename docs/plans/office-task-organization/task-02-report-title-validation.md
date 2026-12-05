---
id: "02-report-title-validation"
title: "Report Office task and subtask validation"
status: done
wave: 2
depends_on: []
plan: plan.md
requirements:
  - REQ-TASKS-TITLE-LENGTH-LIMIT-001
acceptance_criteria:
  - AC-TASKS-TITLE-LENGTH-LIMIT-001.1
system_design:
  - ../../specs/tasks/system-design/title-length-limit.md
---

# Report Office task and subtask validation

Return HTTP 400 with a specific message and denied audit event for the task
service's title-length and Kanban nesting-depth errors. On the dedicated subtask
route, validate the title after scope checks and before calling the task
service. Apply the same whitespace handling as the signed task create route.
Resolve the requested parent from `parent_task_id`, or use the signed task when
the request omits it. Use this parent for both scope checks and denied audit
events. The [title contract](../../specs/tasks/requirements/title-length-limit.md)
defines the limit and persistence behavior. Permission and unexpected error
responses keep their existing handling.

## Verification

Run from `apps/backend`:

```sh
go test -trimpath ./internal/office/runtime ./internal/task/service -run 'TestRuntimeHandler_(CreateTaskReportsTitleLengthValidation|CreateSubtaskReportsValidation)|Test(CreateTask|UpdateTask)RejectsTitleLongerThanLimit|TestCreateTaskAcceptsTitleAtLimit' -count=1
```

This covers overlong root and child titles, multibyte titles, the title limit
boundary, and subtask nesting errors. The subtask cases cover both the explicit
`parent_task_id` and signed-task fallback. The explicit-parent case also checks
that the denied run event records the requested parent ID.

Run from the repository root:

```sh
bash scripts/lint-go-changed apps/backend/internal/office/runtime/actions.go apps/backend/internal/office/runtime/handler.go apps/backend/internal/office/runtime/handler_subtask_validation_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
gofmt -l apps/backend/internal/office/runtime/actions.go apps/backend/internal/office/runtime/handler.go apps/backend/internal/office/runtime/handler_subtask_validation_test.go
git diff --check
```

Run the documentation coverage preflight from the repository root:

```sh
node <<'NODE'
const fs = require('node:fs');
const { execFileSync } = require('node:child_process');
const { validateCoverage } = require('./.github/scripts/pr-docs.cjs');
const base = 'fe21b80663e3293d88d08eea064dc037a4245d2a';
const changedPaths = [
  execFileSync('git', ['diff', '--name-only', `${base}..HEAD`], { encoding: 'utf8' }),
  execFileSync('git', ['diff', '--name-only'], { encoding: 'utf8' }),
  execFileSync('git', ['diff', '--cached', '--name-only'], { encoding: 'utf8' }),
  execFileSync('git', ['ls-files', '--others', '--exclude-standard'], { encoding: 'utf8' }),
].flatMap(output => output.trim().split('\n').filter(Boolean));
const changedFiles = [...new Set(changedPaths)].map(filename => ({ filename, status: 'modified' }));
const paths = [
  'docs/plans/office-task-organization/plan.md',
  'docs/plans/office-task-organization/task-02-report-title-validation.md',
  'docs/specs/tasks/requirements/title-length-limit.md',
  'docs/specs/tasks/system-design/title-length-limit.md',
];
const fileContents = Object.fromEntries(paths.map(filename => [filename, fs.readFileSync(filename, 'utf8')]));
const result = validateCoverage({ changedFiles, fileContents });
if (!result.ok) throw new Error(JSON.stringify(result.errors));
console.log(JSON.stringify({ status: result.status, workOrders: result.workOrders, errors: result.errors }));
NODE
```

Results:

- The focused Go tests passed in both packages: `internal/office/runtime`
  (`0.081s`) and `internal/task/service` (`0.389s`).
- The changed-file Go lint passed with `0 issues`.
- Document validation passed: 483 decisions and 2228 specifications.
- Specification lint passed for all specification files.
- `gofmt -l` listed no files.
- `git diff --check` passed with no output.
- The local PR documentation coverage evaluator returned `covered` with no
  errors.
