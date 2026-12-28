---
id: "08-pr-review-evidence"
title: "Deliver screenshot pairs and reviewer links"
status: done
wave: 4
depends_on:
  - "01-office-task-detail"
  - "02-regular-task-views"
  - "03-office-task-views"
  - "04-workflow-step-editor"
  - "05-office-workspace-settings"
  - "06-office-routine-editor"
  - "07-office-project-agent"
plan: "plan.md"
requirements:
  - REQ-OFFICE-TASK-WORKSPACE-001
  - REQ-OFFICE-TASK-WORKSPACE-002
  - REQ-UI-TASK-VIEW-CONTROLS-001
  - REQ-UI-TASK-VIEW-CONTROLS-002
  - REQ-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001
  - REQ-OFFICE-SETTINGS-LAYOUT-001
  - REQ-OFFICE-SETTINGS-LAYOUT-002
  - REQ-OFFICE-SETTINGS-LAYOUT-003
acceptance_criteria:
  - AC-OFFICE-TASK-WORKSPACE-001.4
  - AC-OFFICE-TASK-WORKSPACE-002.1
  - AC-UI-TASK-VIEW-CONTROLS-001.1
  - AC-UI-TASK-VIEW-CONTROLS-002.1
  - AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.2
  - AC-OFFICE-SETTINGS-LAYOUT-001.1
  - AC-OFFICE-SETTINGS-LAYOUT-002.3
  - AC-OFFICE-SETTINGS-LAYOUT-003.1
  - AC-OFFICE-SETTINGS-LAYOUT-003.2
system_design:
  - ../../specs/office/system-design/task-workspace.md
  - ../../specs/ui/system-design/task-view-controls.md
  - ../../specs/ui/system-design/workflow-step-editor-layout.md
  - ../../specs/office/system-design/settings-layout.md
---

# Task 08 Deliver screenshot pairs and reviewer links

## Summary

Give reviewers a side-by-side comparison and direct routes to exercise each changed surface.
Publish the evidence in the PR body after the product checks pass.

## In scope

- One fictional scenario for both revisions and viewports. Use a regular workspace and an Office workspace.
- Paired before and after screenshots for the changed surfaces. Include desktop and native phone views.
- A reviewer seed command that prints task and settings links against a disposable candidate instance.
- Public instructions affected by the new controls and labels.

## Out of scope

- Product changes, a new preview service, and video capture.
- Screenshot files in the feature branch or a database copied from a live instance.

## Acceptance

- Every capture in the matrix has a matched pair from the correct revisions. Images show the settled real UI and have descriptive alt text.
- The PR contains HTTPS image embeds and a reproduction section with working deep links or exact local route setup.
- A fresh isolated candidate can reproduce the links and core review flows. Reviewers can identify the expected result for each link.

## Scenario

Harbor maintains a status portal. A reviewer scans work, opens an incident task, and checks its review state and run.
Seed a Development workflow with Backlog, Work, Review, and Done. Seed long and short task titles with different priorities.
Seed Harbor Office with one project, an in-review task, two subtasks, a comment, and a controlled agent run.
Include a routine with a valid schedule and another with no schedule.
Seed an agent with an effective execution profile and a read-only capability summary.

Use the existing test fixture and API helpers. Give each capture run a fresh database and a pinned seed definition.
Use dev or E2E mock providers. Pause the default coordinator routine if the scenario does not need it.
Record the seed hash, expected records, built revisions, and exact task IDs from the API.
Record the host, browser version, viewport, theme, and locale in the capture manifest.
Use a 1440 by 960 CSS pixel desktop and the Playwright Pixel 5 device.
Use the same visible task titles, properties, and state on both revisions.

## Route and capture matrix

Resolve each identifier from the fixture. The route column documents the expected shape.
The reviewer command prints each full URL and its real IDs.

| Screen | Route | Capture state and reviewer action |
| --- | --- | --- |
| Regular Board | `/?workspaceId=<id>&workflowId=<id>` | Open Development. Inspect the long title and Display. |
| Regular List | `/tasks?workspace=<id>&workflow=<id>` | Open the same work in List. Verify current scope and switch back. |
| Office List | `/office/tasks?workspaceId=<id>` | Select Group by Priority. Open a row or change its priority. |
| Office task preview | `/office/tasks?workspaceId=<id>&peek=<taskId>` | On desktop, see the task beside the originating results. Close it to return focus to the list. |
| Office Board | `/office/tasks?workspaceId=<id>` | Select Board and show In Review. Inspect the status picker on a phone. |
| Office task | `/office/tasks/<id>?workspaceId=<id>` | Open the in-review task. Read its body. Open Properties on a phone. |
| Workflow step | `/settings/workspaces/<id>/workflows#workflow-card-<id>` | Open Development and select Review. Verify save and Back. |
| Office Preferences | `/office/workspace/settings?workspaceId=<id>` | Find Configuration and sync. Inspect the local and repository actions. |
| Office Routing | `/office/workspace/routing?workspaceId=<id>` | See the default tier, then open overrides. |
| Office routine | `/office/routines/<id>?workspaceId=<id>` | Read the next run and the complete selected policy. |
| Office project | `/office/projects/<id>?workspaceId=<id>` | Open a task, then locate repository and executor settings. |
| Office agent configuration | `/office/agents/<id>/configuration?workspaceId=<id>` | Find execution settings and open Permissions. |

Use an Overview image pair for each screen and viewport. Match the intent of the state on both versions.
If a control is absent on the base, capture the same destination in its previous layout. Note the difference in its caption.
Capture a second phone task pair with the properties sheet open after the change. Show the previous properties rail in the before image.
Include the desktop peek in the Office List pair. Open the full detail or its equivalent on the base.
Include a separate phone Routing pair at the role overrides. Show the inline controls on the base and the focused editor on the candidate.
Use collapsible groups in the PR if the body needs to stay short.

## Capture and publication

1. Fetch the actual PR base and record it and the candidate revision. Rebuild both in clean detached checkouts.
2. Seed and rehearse each viewport. After rehearsal, create fresh capture state.
3. Use temporary Playwright capture specs with the existing `prCapture` fixture. Use separate capture keys for revision and viewport.
4. Preserve each manifest before the next managed run clears its asset directory. Check all names against the route matrix.
5. Inspect the frames, compress PNGs with the PR skill, and stage them in ignored `apps/web/.pr-assets`.
6. Publish native GitHub attachments with a supported CLI when available. Use the PR skill's immutable public media fallback when required.
7. Build the body from the repository template. Read the current body before editing and preserve the preview section and other edits.
8. Add a Screenshots section and the reviewer instructions. Read the final body back and verify the images and destination URLs.

The current GitHub actor has repository write access. The installed `gh` is older than the native attachment requirement.
Before capture, install a supported CLI in a temporary directory. Verify its published checksum and attachment support.
Use only authorized isolated previews. Configure Office there only through supported preview settings and verified access.
If hosted Office cannot be seeded safely, give reviewers the exact local command. Public links should point only to tested preview destinations.
If a preview deploy replaces its records, regenerate links after it is ready.

## Verification

Install dependencies and build in each capture checkout. Run this block from each checkout root.
The block creates a fresh `UX_ASSET_STAGE` outside the checkout for each revision.
The temporary capture specs use the same seed instructions as the reviewer command.

```bash
set -e
UX_ASSET_STAGE="$(mktemp -d /tmp/kandev-ux-pairs.XXXXXX)"
printf 'Evidence directory %s\n' "$UX_ASSET_STAGE"
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/ux-review/task-ux-pr-capture.spec.ts
test -s apps/web/.pr-assets/manifest.json
cp -a apps/web/.pr-assets "$UX_ASSET_STAGE/desktop"
pnpm --dir apps/web e2e:run --host --shards 1 --no-build --project mobile-chrome tests/ux-review/mobile-task-ux-pr-capture.spec.ts
test -s apps/web/.pr-assets/manifest.json
cp -a apps/web/.pr-assets "$UX_ASSET_STAGE/phone"
```

Verify the reviewer setup in the candidate checkout. Start with unused ports.
Use the resulting candidate manifest when checking local deep links in Chromium.

```bash
set -e
scripts/dev-isolated --web --backend-port 58429 --web-port 57429 --agentctl-port 59429
pnpm --dir apps/web exec tsx e2e/scripts/task-ux-review.ts --backend-url http://localhost:58429 --web-url http://localhost:57429
```

Open the printed URLs. Verify a visible identifier or heading at each destination.
For hosted evidence, verify the final status, URL, and content with a reviewer-equivalent browser session.

```bash
scripts/kandev-kill --pidfile /tmp/kandev-dev-isolated-58429.pid --yes
```

```bash
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

- `apps/web/e2e/scripts/task-ux-review.ts` (new reviewer seed entry point)
- `docs/public/tasks-and-workflows.md`
- `docs/public/office-tasks.md`
- `docs/public/office-operations.md`
- `docs/public/office-config-sync.md`
- `docs/public/office-provider-routing.md`
- `docs/public/office-routines.md`
- `docs/public/office-agents.md`

Use the existing capture assets directory and PR template. Keep production screenshot assets separate.

## Dependencies

Product work orders 01 through 07 must pass their checks.

## Risks

- Hosted previews reset state on deploy. The seed command prints fresh URLs on a local instance.
- Refresh the after images if a later commit changes the reviewed UI. Keep the two source SHAs beside the images.
- Sequential capture invocations clear the managed asset directory. Stage each result before the next invocation.

## Parallelism

Sequential in the primary session.

## Inputs

- The four system designs and the [preview and capture plan](plan.md#reviewer-evidence).
- [PR template](../../../.github/pull_request_template.md) and repository PR skill.
- Playwright office and regular fixtures, product-demo-seeding, and native capture instructions.

## Results

Captured 25 matched pairs from base `abcb68da6b6d` and UI revision `d563d8f856dc`.
The seed was `3eb7cd12f371`. Chromium 149.0.7827.55 used the
light theme and English at 1440 × 960 and on Pixel 5. The same scenarios and
viewports were used on both revisions.

Verified all 11 desktop links and the 10 phone destinations in a fresh isolated
candidate. The task preview is a wide-screen destination. The PR supplies the
paired captures, reviewer routes, and commands for a separate local instance.
