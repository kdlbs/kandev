---
created: 2026-12-11
status: done
requirements:
  - REQ-AGENTS-AGENT-RICH-OUTPUT-002
system_design:
  - ../../specs/agents/system-design/agent-rich-output.md
legacy_specs: []
---

# Screenshot preview guidance

Codex ACP sent three `sandbox:/mnt/data/` image links as text. ACP preserved
the links and Kandev stored them in the reply. The Markdown renderer removed
the unsupported URLs. The screenshots also existed in the task workspace,
and the tool call supplied only a table.

Agents owns the instructions for authoring rich output. One work order adds
screenshot guidance at launch and discovery, with a matching example in the
public authoring guide.

## Scope

The guidance covers generated images that the agent can save in its current
workspace. The image preview uses the existing session file reader and chat
surface. The file's workspace lifetime controls whether a replay can load it.

## Technical approach

| Launch | Agent instruction | Evidence |
| --- | --- | --- |
| Task or Office with Rich Output | Save the image in the current workspace. Pass its workspace-relative path to `FilePreview`. | Go prompt and tool discovery tests |
| Task without Rich Output | Use a task-local Markdown image such as `![Screenshot](previews/view.png)`. | Go prompt test and task file resolution test |

Update the launch text in `internal/sysprompt`. Expose the image use of
`FilePreview` in `createRichOutputDescription` and regenerate the embedded
description. Use existing file-path authorization and component contracts.

## Tests

- AC-AGENTS-AGENT-RICH-OUTPUT-002.10 and .12 use the existing launch and discovery
  tests in `builtin_packages_test.go` and `sysprompt_sync_test.go`.
- AC-AGENTS-AGENT-RICH-OUTPUT-002.12 uses `guidance.test.ts` for generated guidance
  and `file-link-target.test.ts` for the Markdown example's path.

## End-to-end evidence

The existing `image-inspection.spec.ts` in `chromium` and
`mobile-image-inspection.spec.ts` in `mobile-chrome` prove that a workspace PNG
in a `FilePreview` opens in chat. Both cover the renderer used by this guidance.

## Work orders

- [x] [Task 01. Teach agents to publish screenshot previews](task-01-screenshot-authoring.md)

## Verification results

Implemented on 2026-12-11.

- Task and Office Rich Output launches direct agents to save generated images
  in the current workspace and pass the workspace-relative path to
  `FilePreview`; both launch lines stay within 750 runes.
- The generated discovery description names `FilePreview` and its
  workspace-relative image path within 650 runes.
- Task launches without Rich Output show `![Screenshot](previews/view.png)`.
  Markdown images use the same confirmed base and source-prefix resolution as
  file links, so a nested-checkout screenshot reads from the right session.
- The public authoring guide includes a valid version 2 image preview.
- Web rich-output, Markdown, and shared Markdown component suites passed (333
  tests), the full `internal/sysprompt` and `internal/mcp/server` Go packages
  passed, and changed-Go lint reported 0 issues. `rich-output:generate/check`,
  web typecheck, spec validation, public docs validation, and `git diff --check`
  passed.
- Desktop `chromium` image inspection passed (2 tests) and phone
  `mobile-chrome` image inspection passed (1 test).

## Risks

Models can ignore authoring guidance. Prompt and discovery tests cover the
text Kandev emits. Browser tests cover the resulting preview. An isolated
Codex ACP smoke can measure whether the model follows the instructions when
asked for a screenshot without a path or tool name.
