---
id: "01-explain-start"
specification_version: 1
title: "Explain the current blocker in the New Task footer"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CREATE-DISABLED-REASON-001
acceptance_criteria:
  - AC-TASKS-CREATE-DISABLED-REASON-001.1
  - AC-TASKS-CREATE-DISABLED-REASON-001.2
  - AC-TASKS-CREATE-DISABLED-REASON-001.3
  - AC-TASKS-CREATE-DISABLED-REASON-001.4
  - AC-TASKS-CREATE-DISABLED-REASON-001.5
system_design:
  - ../../specs/tasks/system-design/task-create-disabled-reason.md
---

# Task 01. Explain the current blocker in the New Task footer

## Summary

Show the next required action or the operation in progress. Keep the guidance
visible while users edit the form on desktop and phone.

## In scope

1. Extend the existing reason and browser tests. Demonstrate the hidden
   reason and the wrong branch prompt before changing production code.
2. Extract the pure footer state from the oversized component into
   `task-create-dialog-footer-state.ts`. Preserve current imports through
   re-exports. Carry the cause of the existing source check through the
   footer props. Correct the Improve Kandev failure summary.
3. Render the shared status and describe the actual submit button in both
   create variants. Preserve the existing enabled desktop shortcut.
4. Keep Cancel beside the primary action on phones. Let the user activate
   title and prompt instructions to focus the corresponding input.
5. Keep remote branch selection active after the sheet closes. Identify a
   failed or empty result and link the message to existing recovery controls.

## Out of scope

Submission eligibility, new recovery flows, persistence, changes to other
dialogs and changes to shared tooltip or button primitives.

## Acceptance

- Render the correct localized reason for the disabled primary action with
  no interaction. Keep keyboard, pointer and touch submission consistent.
- Update the accessible description and visible status together. Keep the
  draft, focus, recovery controls and progress state intact.
- Fit guidance in all three layouts, including long and translated text.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview). UI-01 through UI-03 cover
AC-TASKS-CREATE-DISABLED-REASON-001.1, .4 and .5. UI-04 covers .2 and .3.

```text
UI-01 Desktop, blocked
Add a task title            [Cancel] [Start task | v]

UI-02 Phone, blocked
[       Cancel       ]
Add a task title
[     Start task     ]
[      Plan mode     ]
[     Create only    ]

UI-03 Short phone, blocked
Add a task title
[Cancel] [Start task] [v]

UI-04 Primary action states
Add a task prompt        [Start Plan Mode]
                         [Start task | v]  ready
                         [Starting...| v]  busy
```

Keep these action groups above the safe area while the form scrolls.
Ready and busy are annotations. Remove empty spacing when the reason clears.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task-create-dialog-footer.tsx",
    "apps/web/components/task-create-dialog-footer-slot.tsx",
    "apps/web/components/task-create-dialog-supporting-notice.tsx",
    "apps/web/components/task-create-dialog-footer-state.ts",
    "apps/web/components/task-create-dialog-footer.test.ts",
    "apps/web/components/task-create-dialog-prop-builders.ts",
    "apps/web/components/task-create-dialog-prop-builders.test.ts",
    "apps/web/components/task-create-dialog-remote-provider-readiness.ts",
    "apps/web/components/task-create-dialog-remote-provider-error.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-picker.ts",
    "apps/web/components/task-create-dialog-form-body.test.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-chips.test.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-chips.tsx",
    "apps/web/components/task-create-dialog-remote-repo-chip.tsx",
    "apps/web/components/task-create-dialog-remote-repo-chips.test.tsx",
    "apps/web/components/task-create-dialog-repo-chips.test.tsx",
    "apps/web/components/task/new-subtask-dialog.test.tsx",
    "apps/web/components/agent-projects/agent-project-repository-picker.test.tsx",
    "apps/web/components/task-create-dialog-remote-repo-picker.tsx",
    "apps/web/components/task-create-dialog.test.tsx",
    "apps/web/hooks/domains/github/use-branches-by-url.ts",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/components/task-create-dialog-remote-repo-chip.branch.test.tsx",
    "apps/web/hooks/domains/github/use-branches-by-url.test.ts",
    "apps/web/components/task-create-dialog-computed.ts",
    "apps/web/components/task-create-dialog-setup.ts",
    "apps/web/components/task-create-dialog-types.ts",
    "apps/web/components/task-create-dialog-selectors.tsx",
    "apps/web/components/task-create-dialog-selectors.test.tsx",
    "apps/web/components/task-create-dialog-selectors-attachment-lifecycle.test.tsx",
    "apps/web/components/task-create-dialog-launch-preview-control.tsx",
    "apps/web/components/task-prompt-reference-editor.tsx",
    "apps/web/components/task-create-dialog.tsx",
    "apps/web/components/task-create-dialog-viewport.ts",
    "apps/web/components/task-create-dialog-short-viewport-content.tsx",
    "apps/web/components/task-create-dialog-submit.tsx",
    "apps/web/components/task-create-dialog-submit.test.tsx",
    "apps/web/components/task-create-dialog-composition.test.tsx",
    "apps/web/components/keyboard-shortcut-tooltip.tsx",
    "apps/web/components/improve-kandev-dialog-create.tsx",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/en/common.json",
    "apps/web/src/locales/en/chat.json",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/regular-mode.ts",
    "apps/web/e2e/helpers/plugin-fixture.ts",
    "apps/web/e2e/helpers/task-repository-picker.ts",
    "apps/web/e2e/tests/improve-kandev.spec.ts",
    "apps/web/e2e/tests/mobile-improve-kandev.spec.ts",
    "apps/web/e2e/tests/task/create-task-disabled-tooltip.spec.ts",
    "apps/web/e2e/tests/task/agent-generated-task-titles.spec.ts",
    "apps/web/e2e/helpers/pr-asset-capture.ts",
    "apps/web/e2e/helpers/causal-waits.ts",
    "apps/web/e2e/tests/task/plugin-repository-task-create.spec.ts",
    "apps/web/e2e/tests/task/task-create-composition.spec.ts",
    "apps/web/e2e/tests/task/task-create-composition-helpers.ts",
    "apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-repository-selection.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-agent-compatibility.spec.ts",
    "apps/web/e2e/tests/task/agent-compatibility-helpers.ts",
    "apps/web/e2e/tests/task/mobile-list-helpers.ts",
    "apps/web/e2e/pages/kanban-page.ts",
    "apps/web/e2e/pages/mobile-kanban-page.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/packages/ui/src/dialog.tsx",
    "apps/packages/ui/src/button.tsx"
  ],
  "scenarios": [
    {
      "id": "causes",
      "ac": [
        "AC-TASKS-CREATE-DISABLED-REASON-001.2",
        "AC-TASKS-CREATE-DISABLED-REASON-001.3"
      ],
      "owner": "01-explain-start",
      "setup": "Use the existing footer and mixed-source fixtures.",
      "action": "Vary one gate, combine two and repeat while starting.",
      "expected": "Reason and primary disabled state agree. A provider failure never becomes a branch prompt. Other modes keep their gates.",
      "check": "Run the Vitest block and inspect the reason and boolean assertions.",
      "surfaces": [],
      "cadence": "focused"
    },
    {
      "id": "desktop",
      "ac": [
        "AC-TASKS-CREATE-DISABLED-REASON-001.1",
        "AC-TASKS-CREATE-DISABLED-REASON-001.2",
        "AC-TASKS-CREATE-DISABLED-REASON-001.3",
        "AC-TASKS-CREATE-DISABLED-REASON-001.4"
      ],
      "owner": "01-explain-start",
      "setup": "Open New Task with manual titles, then repeat with automatic titles.",
      "action": "Enter a prompt, fix and clear the title, use the shortcut while blocked and start once after correction. In a separate draft retry a failed remote lookup and remove the empty repository.",
      "expected": "The actual button describes the visible first reason. Ready and busy states clear it. Only one task persists. Retry focuses the failed row. An empty list offers repository recovery.",
      "check": "Run the chromium title and remote recovery cases and inspect the status, focus, request log, reload and captures.",
      "surfaces": [
        "desktop/empty",
        "desktop/branches-empty",
        "desktop/blocked",
        "desktop/auto-title",
        "desktop/ready",
        "desktop/starting"
      ],
      "cadence": "focused"
    },
    {
      "id": "provider",
      "ac": [
        "AC-TASKS-CREATE-DISABLED-REASON-001.2",
        "AC-TASKS-CREATE-DISABLED-REASON-001.3"
      ],
      "owner": "01-explain-start",
      "setup": "Select the fixture provider, repository and branch in a complete draft.",
      "action": "Disable the fixture plugin.",
      "expected": "The selected branch remains. The footer explains the provider failure. No task persists.",
      "check": "Run the chromium inactive provider case. Inspect the row and footer separately and read back the task list.",
      "surfaces": [
        "desktop/provider-unavailable"
      ],
      "cadence": "focused"
    },
    {
      "id": "preparation",
      "ac": [
        "AC-TASKS-CREATE-DISABLED-REASON-001.2",
        "AC-TASKS-CREATE-DISABLED-REASON-001.3",
        "AC-TASKS-CREATE-DISABLED-REASON-001.4"
      ],
      "owner": "01-explain-start",
      "setup": "Use the existing delayed and failed Improve Kandev fixtures.",
      "action": "Try the shortcut while waiting. Release the response or retry the failed preparation.",
      "expected": "The status names the pending operation or failure and clears when ready. The draft survives.",
      "check": "Run the Chromium preparation cases and the mobile retry case. Check the draft, the form advice and the Start description. Select Open issue and check that the status clears.",
      "surfaces": [
        "desktop/preparing",
        "desktop/setup-failed",
        "desktop/recovered"
      ],
      "cadence": "focused"
    },
    {
      "id": "phone",
      "ac": [
        "AC-TASKS-CREATE-DISABLED-REASON-001.1",
        "AC-TASKS-CREATE-DISABLED-REASON-001.2",
        "AC-TASKS-CREATE-DISABLED-REASON-001.3",
        "AC-TASKS-CREATE-DISABLED-REASON-001.4",
        "AC-TASKS-CREATE-DISABLED-REASON-001.5"
      ],
      "owner": "01-explain-start",
      "setup": "Open New Task from the phone board with manual titles.",
      "action": "Enter a prompt, tap the title instruction, reduce the visual viewport with focus in the editor, correct the missing title and tap Start task. In fresh drafts add a remote with a delayed or empty list.",
      "expected": "The hint focuses the title without submitting. Cancel stays beside the primary action. The hint clears when ready. Exactly one task survives reload. A late branch enables Start with the sheet closed. An empty list names the repository and links to the sheet.",
      "check": "Run the mobile-chrome touch and panned viewport cases. Inspect geometry, focus, description, captures and readback.",
      "surfaces": [
        "phone/empty",
        "phone/branches-loading",
        "phone/branches-ready",
        "phone/branches-empty",
        "phone/blocked",
        "phone/scratch",
        "phone/keyboard",
        "phone/landscape",
        "phone/ready",
        "phone/reloaded"
      ],
      "cadence": "focused"
    },
    {
      "id": "long-reason",
      "ac": [
        "AC-TASKS-CREATE-DISABLED-REASON-001.2",
        "AC-TASKS-CREATE-DISABLED-REASON-001.5"
      ],
      "owner": "01-explain-start",
      "setup": "Use the locked workflow with an incompatible executor and no conflicting source policy.",
      "action": "Choose the executor, scroll, inspect the wrapped reason and follow the credential link.",
      "expected": "The message names the agent and executor. The link and all actions remain reachable.",
      "check": "Run the mobile-chrome locked workflow case. Inspect bounding boxes, page width and destination.",
      "surfaces": [
        "phone/long-reason",
        "phone/compact-long-reason"
      ],
      "cadence": "focused"
    }
  ]
}
```

## Verification

Run this Bash block from a dedicated checkout with the changes staged or
committed. It replaces local test binaries and the web dist directory. The
4 GB build uses esbuild from the locked tsx dependency for JavaScript and
Vite for HTML and styles. Use this bundle only for the focused browser tests.
Use CI to verify the standard build. Record the coverage result and any
package paths from git status in Results.
Use Node 24 and Python 3 with PyYAML. Install Chromium if absent.

```bash
set -e
export GOMAXPROCS=2 GOFLAGS=-p=2 GOMEMLIMIT=1450MiB RAYON_NUM_THREADS=2
export CAPTURE_PR_ASSETS=1
mkdir -p "$HOME/.cache/kdev-control/runs"
run_limited_task_check() {
  systemd-run --user --scope --quiet -p MemoryMax=4G -p MemorySwapMax=0 -- "$@"
}
run_limited_task_check pnpm --dir apps install --frozen-lockfile
run_limited_task_check pnpm --dir apps/web exec playwright install chromium
run_limited_task_check pnpm --dir apps/web exec vitest run components/task-create-dialog-footer.test.ts components/task-create-dialog-prop-builders.test.ts components/task-create-dialog-submit.test.tsx components/task-create-dialog-composition.test.tsx components/task-create-dialog-selectors.test.tsx components/task-create-dialog-selectors-attachment-lifecycle.test.tsx components/task-create-dialog-form-body.test.tsx components/task-create-dialog-mixed-repository-chips.test.tsx components/task-create-dialog-remote-repo-chips.test.tsx components/task-create-dialog.test.tsx components/task-create-dialog-remote-repo-chip.branch.test.tsx hooks/domains/github/use-branches-by-url.test.ts components/task-create-dialog-repo-chips.test.tsx components/agent-projects/agent-project-repository-picker.test.tsx components/task/new-subtask-dialog.test.tsx
run_limited_task_check pnpm --dir apps/web exec oxlint -c oxlint.config.mjs --deny-warnings components/task-create-dialog-footer.tsx components/task-create-dialog-footer-state.ts components/task-create-dialog-footer-slot.tsx components/task-create-dialog-selectors.tsx components/task-create-dialog-types.ts components/task-create-dialog-prop-builders.ts components/improve-kandev-dialog-create.tsx components/task-create-dialog-footer.test.ts components/task-create-dialog-prop-builders.test.ts e2e/tests/improve-kandev.spec.ts e2e/tests/mobile-improve-kandev.spec.ts e2e/tests/task/create-task-disabled-tooltip.spec.ts e2e/tests/task/agent-generated-task-titles.spec.ts e2e/tests/task/plugin-repository-task-create.spec.ts e2e/tests/task/mobile-task-create-composition.spec.ts e2e/tests/task/mobile-create-task-repository-selection.spec.ts e2e/tests/task/mobile-create-task-agent-compatibility.spec.ts components/task-create-dialog-form-body.test.tsx components/task-create-dialog-mixed-repository-chips-surfaces.tsx components/task-create-dialog-mixed-repository-chips.test.tsx components/task-create-dialog-mixed-repository-chips.tsx components/task-create-dialog-remote-repo-chip.tsx components/task-create-dialog-remote-repo-chips.test.tsx components/task-create-dialog-remote-repo-picker.tsx components/task-create-dialog.test.tsx hooks/domains/github/use-branches-by-url.ts components/task-create-dialog-repo-chips.test.tsx components/task/new-subtask-dialog.test.tsx
run_limited_task_check pnpm --dir apps/web run typecheck
run_limited_task_check pnpm --dir apps/web run i18n:check
# Use the same backend targets as the host runner.
run_limited_task_check make -C apps/backend build-dev build-e2e-sso-fixture build-e2e-delivery-fixture build-e2e-send-now-fixture e2e-plugin-package
# Build the test SPA in this checkout. Only the JavaScript uses esbuild.
(
  cd apps/web
  export KANDEV_I18N_BUNDLE_PSEUDO=1 KANDEV_VERSION=e2e
  run_limited_task_check node --input-type=module <<'JS'
import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";
import { build } from "vite";
const require = createRequire(import.meta.url);
const esbuild = createRequire(require.resolve("tsx"))("esbuild");
const css = new Set(["katex/dist/katex.min.css", "@/app/globals.css"]);
const inputs = { name: "test-inputs", setup(builder) {
  builder.onResolve({ filter: /\.css$/ }, ({ path: file, resolveDir }) => {
    if (file.startsWith(".") && resolveDir.includes("node_modules")) return;
    css.add(file.startsWith(".") ? path.resolve(resolveDir, file) : file);
    return { path: file, namespace: "vite-css" };
  });
  builder.onLoad({ filter: /.*/, namespace: "vite-css" }, () => ({ contents: "" }));
  // Expand the two locale globs for esbuild. Keep English eager.
  builder.onLoad({ filter: /lib\/i18n\/index\.ts$/ }, ({ path: file }) => {
    const source = fs.readFileSync(file, "utf8");
    const start = source.indexOf("const eagerEnCatalogs =");
    const end = source.indexOf("const CATALOG_PATH");
    if (start < 0 || end <= start) throw Error("Check the locale loader");
    const en = {}, lazy = [];
    for (const name of fs.globSync("src/locales/*/*.json")) {
      const key = "../../" + name;
      if (name.startsWith("src/locales/en/")) en[key] = JSON.parse(fs.readFileSync(name, "utf8"));
      else lazy.push(JSON.stringify(key) + ":()=>import(" + JSON.stringify(key) + ").then(m=>m.default)");
    }
    const catalogs = "const eagerEnCatalogs=" + JSON.stringify(en) +
      ";const lazyCatalogs={" + lazy.join(",") + "};";
    return { contents: source.slice(0, start) + catalogs + source.slice(end), loader: "ts" };
  });
}};
const result = await esbuild.build({
  entryPoints: ["src/main.tsx"], bundle: true, format: "esm", outdir: "dist/assets/app",
  splitting: true, jsx: "automatic", target: "es2022", minify: true, write: false,
  plugins: [inputs], loader: { ".ttf": "file", ".woff2": "file", ".svg": "file" },
  define: { "import.meta.env.PROD": "true", "process.env.NODE_ENV": '"production"',
            __KANDEV_PSEUDO_LOCALE_BUNDLED__: "true" },
});
esbuild.stop();
const main = "/assets/app/main.js";
await build({ plugins: [{ name: "test-entry", enforce: "pre",
  load(id) {
    if (id !== path.resolve("src/main.tsx")) return;
    return [...css].map(file => "import " + JSON.stringify(file) + ";").join("\n") +
      "import(/* @vite-ignore */ " + JSON.stringify(main) + ");";
  },
  resolveId(id) { if (id === main) return { id, external: true }; },
}] });
for (const file of result.outputFiles) {
  fs.mkdirSync(path.dirname(file.path), { recursive: true });
  fs.writeFileSync(file.path, file.contents);
}
JS
)
run_limited_task_check scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/create-task-disabled-tooltip.spec.ts tests/task/agent-generated-task-titles.spec.ts tests/task/task-create-composition.spec.ts tests/task/plugin-repository-task-create.spec.ts tests/task/remote-01-estimates.spec.ts tests/improve-kandev.spec.ts -- --grep 'bootstrap|blocks implementation|Create task button guidance|Agent-generated task titles|plugin repository task creation|recovery estimates follow|Create Task|task create' --retries=0
capture_dir=$(mktemp -d "$HOME/.cache/kdev-control/runs/start-hints.XXXXXX")
cp -r apps/web/.pr-assets "$capture_dir/desktop"
run_limited_task_check scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/mobile-improve-kandev.spec.ts tests/task/mobile-task-create-composition.spec.ts tests/task/mobile-create-task-repository-selection.spec.ts tests/task/mobile-create-task-agent-compatibility.spec.ts tests/task/mobile-remote-01-estimates.spec.ts -- --retries=0
cp -r apps/web/.pr-assets "$capture_dir/phone"
run_limited_task_check python3 scripts/list-docs.py validate
run_limited_task_check python3 scripts/lint-spec-files.test.py
run_limited_task_check python3 scripts/lint-spec-files.py --all
# Include the changed work order and all documents it references.
run_limited_task_check node <<'JS'
const { execFileSync } = require("node:child_process");
const { readFileSync } = require("node:fs");
const { validateCoverage } = require("./.github/scripts/pr-docs.cjs");
const git = (...args) => execFileSync("git", args, { encoding: "utf8" });
const base = git("merge-base", "origin/main", "HEAD").trim();
const changedFiles = git("diff", "--name-only", "-z", base).split("\0").filter(Boolean);
const fileContents = Object.fromEntries([
  "docs/plans/task-create-disabled-reason/plan.md",
  "docs/plans/task-create-disabled-reason/task-01-explain-start.md",
  "docs/specs/tasks/requirements/task-create-disabled-reason.md",
  "docs/specs/tasks/system-design/task-create-disabled-reason.md",
].map(file => [file, readFileSync(file, "utf8")]));
const result = validateCoverage({ changedFiles, fileContents });
console.log(result.status, result.workOrders, result.errors);
if (!result.ok || result.status !== "covered") process.exitCode = 1;
JS
git status --short -- docs/plans/task-create-disabled-reason
git diff --check
```

### Evidence

- **causes**. Check title versus prompt, external priority, branch versus
  provider, missing agent, selected incompatibility, no repository, neutral
  pasted URL and busy suppression. Preserve existing edit and session cases.
  Keep the failing and passing test output.
- **desktop**. Replace disabled hover assertions with visible text and
  `toHaveAccessibleDescription` on the primary button. Check a single polite
  status through a prompt edit, title correction and clearing. Check the
  ready shortcut tooltip, no stale description and the busy state during a
  held create response. Count requests and read back the task after reload.
  Activate the prompt instruction with automatic titles and verify focus.
  Check 1280 px and the 767/768 px boundary with a fine pointer.
- **provider** and **preparation**. The highest risk is a false branch prompt.
  Disable the fixture plugin with a selected branch. Scope the existing
  duplicate-text locator to the row and assert the footer separately.
  In Improve Kandev, check the footer before and after releasing preparation
  and after a failed attempt. Check Retry keeps the typed draft. A banner
  elsewhere cannot prove the footer. Record zero blocked shortcut requests.
- **phone**. Replace the simulated hover in the touch test. Inspect before
  tapping, after cancellation and after reopening. Tap the hint and verify title focus and draft retention. Compare controls and status bounds with the unobscured viewport.
  Remove the last repository from an untitled draft. Check that the scratch
  workspace notice and title guidance are both visible.
  With a local branch selected, add a remote, close its sheet and release a
  delayed branch response. Verify both branches. Repeat with an empty list,
  tap the explanation, remove the remote and check the draft.
  Check the configured Pixel 5 size and 568 x 320 landscape.
  Simulate 520, 519 and 330 px visual heights. Check a
  panned keyboard, visible caret, body scrolling, alternate actions and
  44 px hit targets. Keep the single request and reloaded task assertions.
- **long-reason**. Use the existing locked workflow fixture. Remove any
  conflicting source as in its replacement test. Check wrapping at 390 px
  and with a short viewport. Check the credential link by touch. Inspect
  light and dark captures, enlarged text and a longer translation.

For every visual scenario follow the [UI review](../../../.agents/skills/qa/references/ui-review.md).
Save private captures, geometry, accessibility observations and logs for
each surface. Inspect changes with a screen reader for repeated announcements
and focus loss. Label keyboard simulation accurately. Record simplicity and
visual quality separately. Record the revision and hashes with each attempt.

## Files likely touched

Under `apps/web/components/`, change `task-create-dialog-footer.tsx`,
`task-create-dialog-footer-slot.tsx`, `task-create-dialog-prop-builders.ts`,
`improve-kandev-dialog-create.tsx` and the footer and prop builder tests.
Update the input handle in `task-create-dialog-types.ts` and `task-create-dialog-selectors.tsx`. Add `task-create-dialog-footer-state.ts`. Extend the browser suites
in the [plan](plan.md#e2e-tests). The scenario inputs include their shared
dependencies. Update inputs if file boundaries change.

## Dependencies

None.

## Risks

The compact footer can clip the editor. Duplicate status and tooltip text
can also hide an accessibility regression in a page-wide text assertion.

## Parallelism

Sequential.

## Inputs

Use the [requirements](../../specs/tasks/requirements/task-create-disabled-reason.md),
[design](../../specs/tasks/system-design/task-create-disabled-reason.md) and
existing recovery panel as the reference for inline status.

## Results

The first design passed the original checks. A user could not identify the
plain line between Cancel and Start in portrait mode. The new touch test
failed on that version because there was no control to focus the title.
The second attempt checks the revised footer and preserves the earlier proof.
The combined Chromium runner received SIGTERM. Its log shows all 18 Improve
Kandev cases passed before interruption. The nine task cases and the four
changed preparation and fork cases ran separately for confirmation.

All attempts use the working tree at the listed revision. The digest includes
the uncommitted inputs. The logs and captures are local to the test host.

The standard Vite transform exceeded the 4 GB limit. The browser runs used
the managed host runner with `--no-build`, the built Go fixtures, esbuild for
the application JavaScript and Vite for the HTML and styles. The test build
script is in the desktop evidence. It did not change production build settings.
The initial server inherited the host configuration. Starting it in an isolated
environment and loading the Nix Chromium libraries resolved the startup failures.

The phone checks used Chromium touch emulation and a simulated visual viewport.
A separate Guidepup virtual screen reader check used French and dark mode.
It observed one polite title instruction when the title was cleared and no
repeat during prompt edits. Physical devices and native speech were not tested.

The local archives preserve earlier proof. Attempt 3 checked the shared
worktree notice. Attempt 4 checked the build instructions. Attempts 5 and
6 covered the scratch workspace notice and recovery after a failed fork.

Attempt 7 covers the two remote branch findings from PR #6193. Before
the fix both tests displayed a branch instruction while the control was
disabled. The revised checks passed with a delayed response, an empty
response and a failed request followed by Retry. They used 226 unit tests,
15 desktop cases and 17 phone cases in Chromium emulation. The separate
virtual screen reader and enlarged French text check passed. Attempts 5 and 6
link to their original records in separate local archives.

Attempt 8 covers the repository row and subtask fixtures that failed in the
frontend CI jobs. The partial mock preserves the branch selection component.
The subtask fixture supplies the loading state of each request.
After updating the base to include the Full CI Gate script, all 272 tests
in 15 suites, 15 desktop cases and 17 emulated phone cases passed. The
virtual screen reader and enlarged text check passed again. Attempt 7
links to its original records in a separate local archive.

```json
[
  {
    "id": "causes",
    "attempt": 1,
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "688588e5c32c1f0f14872b21844e2c1774736f77f6c2b3ac385c2c49619afdd5",
    "observed": "Before the change the provider cases returned the branch prompt. The four Vitest suites now pass 108 checks including readiness, priorities, busy state, native submit and composition.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    }
  },
  {
    "id": "desktop",
    "attempt": 1,
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "688588e5c32c1f0f14872b21844e2c1774736f77f6c2b3ac385c2c49619afdd5",
    "observed": "The initial render probe failed without hover. Chromium now exposes the current reason on the primary button at 767, 768 and 1280 px. Editing preserves focus. A blocked shortcut sent zero requests. One corrected start persisted after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "provider",
    "attempt": 1,
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "688588e5c32c1f0f14872b21844e2c1774736f77f6c2b3ac385c2c49619afdd5",
    "observed": "Disabling the fixture plugin retained the repository and branch. The action described the provider failure and the server rejected creation. No task persisted.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "preparation",
    "attempt": 1,
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "688588e5c32c1f0f14872b21844e2c1774736f77f6c2b3ac385c2c49619afdd5",
    "observed": "The shortcut stayed blocked during preparation. Retry preserved both fields and cleared the description. Two initial fork checks matched the body and footer. Scoping them to each region verified both.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "phone",
    "attempt": 1,
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "688588e5c32c1f0f14872b21844e2c1774736f77f6c2b3ac385c2c49619afdd5",
    "observed": "Touch cancellation made no request. After reopening, the hint and focused prompt remained accessible at simulated visual heights of 520, 519 and 330 px. A single tap after correction persisted one task. The panned and short viewport checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "long-reason",
    "attempt": 1,
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "688588e5c32c1f0f14872b21844e2c1774736f77f6c2b3ac385c2c49619afdd5",
    "observed": "The phone showed the agent and executor. The credentials link opened the correct settings page. The first enlarged French check needed scrolling. Four full lines now fit at 390 by 360 px and 125% root font size. Guidepup recorded one polite title reminder through subsequent typing.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "causes",
    "attempt": 2,
    "resolution": "Rechecked after the portrait redesign. The title and prompt instructions now focus the field. The primary action shares a row with Cancel.",
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "56392dd60e74df7b686fbd8f76fed4b594f510eef08c3678192d5ababdd9cc75",
    "observed": "Before the change the provider cases returned the branch prompt. The six Vitest suites now pass 137 checks including readiness, priorities, busy state, native submit and composition.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    }
  },
  {
    "id": "desktop",
    "attempt": 2,
    "resolution": "Rechecked after the portrait redesign. The title and prompt instructions now focus the field. The primary action shares a row with Cancel.",
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "56392dd60e74df7b686fbd8f76fed4b594f510eef08c3678192d5ababdd9cc75",
    "observed": "The initial render probe failed without hover. Chromium now exposes the current reason on the primary button at 767, 768 and 1280 px. The desktop dropdown was taller than the adjacent button. Both now measure 28 px. Editing preserves focus. A blocked shortcut sent zero requests. One corrected start persisted after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "provider",
    "attempt": 2,
    "resolution": "Rechecked after the portrait redesign. The title and prompt instructions now focus the field. The primary action shares a row with Cancel.",
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "56392dd60e74df7b686fbd8f76fed4b594f510eef08c3678192d5ababdd9cc75",
    "observed": "Disabling the fixture plugin retained the repository and branch. The action described the provider failure and the server rejected creation. No task persisted.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "preparation",
    "attempt": 2,
    "resolution": "Rechecked after the portrait redesign. The title and prompt instructions now focus the field. The primary action shares a row with Cancel.",
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "56392dd60e74df7b686fbd8f76fed4b594f510eef08c3678192d5ababdd9cc75",
    "observed": "The shortcut stayed blocked during preparation. Retry preserved both fields and cleared the description. Two initial fork checks matched the body and footer. Scoping them to each region verified both.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "phone",
    "attempt": 2,
    "resolution": "Rechecked after the portrait redesign. The title and prompt instructions now focus the field. The primary action shares a row with Cancel.",
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "56392dd60e74df7b686fbd8f76fed4b594f510eef08c3678192d5ababdd9cc75",
    "observed": "Tapping the title instruction focused the title without submitting or clearing the prompt. A separate portrait check scrolled the hidden title back into view. Cancellation made no request. After reopening, the hint and focused prompt remained accessible at simulated visual heights of 520, 519 and 330 px. A single tap after correction persisted one task. The panned and short viewport checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "long-reason",
    "attempt": 2,
    "resolution": "Rechecked after the portrait redesign. The title and prompt instructions now focus the field. The primary action shares a row with Cancel.",
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "56392dd60e74df7b686fbd8f76fed4b594f510eef08c3678192d5ababdd9cc75",
    "observed": "The phone showed the agent and executor. The credentials link opened the correct settings page. The first enlarged French check needed scrolling. Five full lines now fit at 390 by 360 px and 125% root font size. Guidepup recorded one polite title reminder through subsequent typing.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "causes",
    "attempt": 3,
    "resolution": "Rechecked on the current main branch with the shared worktree notice.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "b230a57302fa6d2fa8cd45ac219bbddcb0a2acab4246179ad97899f5585bacaa",
    "observed": "Before the change the provider cases returned the branch prompt. The six Vitest suites now pass 137 checks including readiness, priorities, busy state, native submit and composition.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    }
  },
  {
    "id": "desktop",
    "attempt": 3,
    "resolution": "Rechecked on the current main branch with the shared worktree notice.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "b230a57302fa6d2fa8cd45ac219bbddcb0a2acab4246179ad97899f5585bacaa",
    "observed": "The missing title and prompt actions focus the correct fields. The submit button, menu and worktree notice align when ready. Blocked starts send no request. One corrected start persists.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "provider",
    "attempt": 3,
    "resolution": "Rechecked on the current main branch with the shared worktree notice.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "b230a57302fa6d2fa8cd45ac219bbddcb0a2acab4246179ad97899f5585bacaa",
    "observed": "Disabling the fixture plugin retained the repository and branch. The action described the provider failure and the server rejected creation. No task persisted.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "preparation",
    "attempt": 3,
    "resolution": "Rechecked on the current main branch with the shared worktree notice.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "b230a57302fa6d2fa8cd45ac219bbddcb0a2acab4246179ad97899f5585bacaa",
    "observed": "Setup and failure reasons stayed visible. Retry preserved both fields and cleared the description. The blocked shortcut sent no request.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "phone",
    "attempt": 3,
    "resolution": "Rechecked on the current main branch with the shared worktree notice.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "b230a57302fa6d2fa8cd45ac219bbddcb0a2acab4246179ad97899f5585bacaa",
    "observed": "The title action preserved the typed prompt and focused the title. The message cleared when ready, and the worktree notice remained accessible. Keyboard, landscape, persistence and cancellation checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "long-reason",
    "attempt": 3,
    "resolution": "Rechecked on the current main branch with the shared worktree notice.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "b230a57302fa6d2fa8cd45ac219bbddcb0a2acab4246179ad97899f5585bacaa",
    "observed": "The credentials message fit in five lines at 125% with French copy. A virtual screen reader announced the title instruction once. The credentials link opened settings.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempts-1-to-3.json": "8ad49023d800b4b3c5e3af8ac1ccf3513fb6a0dff869feb8f2eda9df0e749b24"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "causes",
    "attempt": 4,
    "resolution": "Executed the documented 4 GB commands after review. Only the work order changed.",
    "revision": "ba32980740d623b31e891162a62a2225fee3b617",
    "digest": "4a801d3d80b0317718f8caf6cc0aebc2d86eec7d7066661c99734f89bb7c9650",
    "observed": "Before the change the provider cases returned the branch prompt. The six Vitest suites now pass 137 checks including readiness, priorities, busy state, native submit and composition.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-4.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-4.json": "4b6e9020fbe15d9eda844a1cf2d75ca025b1165d79d68258633a8ee8182695ab"
    }
  },
  {
    "id": "desktop",
    "attempt": 4,
    "resolution": "Executed the documented 4 GB commands after review. Only the work order changed.",
    "revision": "ba32980740d623b31e891162a62a2225fee3b617",
    "digest": "4a801d3d80b0317718f8caf6cc0aebc2d86eec7d7066661c99734f89bb7c9650",
    "observed": "The missing title and prompt actions focus the correct fields. The submit button, menu and worktree notice align when ready. Blocked starts send no request. One corrected start persists.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-4.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-4.json": "4b6e9020fbe15d9eda844a1cf2d75ca025b1165d79d68258633a8ee8182695ab"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "provider",
    "attempt": 4,
    "resolution": "Executed the documented 4 GB commands after review. Only the work order changed.",
    "revision": "ba32980740d623b31e891162a62a2225fee3b617",
    "digest": "4a801d3d80b0317718f8caf6cc0aebc2d86eec7d7066661c99734f89bb7c9650",
    "observed": "Disabling the fixture plugin retained the repository and branch. The action described the provider failure and the server rejected creation. No task persisted.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-4.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-4.json": "4b6e9020fbe15d9eda844a1cf2d75ca025b1165d79d68258633a8ee8182695ab"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "preparation",
    "attempt": 4,
    "resolution": "Executed the documented 4 GB commands after review. Only the work order changed.",
    "revision": "ba32980740d623b31e891162a62a2225fee3b617",
    "digest": "4a801d3d80b0317718f8caf6cc0aebc2d86eec7d7066661c99734f89bb7c9650",
    "observed": "Setup and failure reasons stayed visible. Retry preserved both fields and cleared the description. The blocked shortcut sent no request.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-4.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-4.json": "4b6e9020fbe15d9eda844a1cf2d75ca025b1165d79d68258633a8ee8182695ab"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "phone",
    "attempt": 4,
    "resolution": "Executed the documented 4 GB commands after review. Only the work order changed.",
    "revision": "ba32980740d623b31e891162a62a2225fee3b617",
    "digest": "4a801d3d80b0317718f8caf6cc0aebc2d86eec7d7066661c99734f89bb7c9650",
    "observed": "The title action preserved the typed prompt and focused the title. The message cleared when ready, and the worktree notice remained accessible. Keyboard, landscape, persistence and cancellation checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-4.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-4.json": "4b6e9020fbe15d9eda844a1cf2d75ca025b1165d79d68258633a8ee8182695ab"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "long-reason",
    "attempt": 4,
    "resolution": "Executed the documented 4 GB commands after review. Only the work order changed.",
    "revision": "ba32980740d623b31e891162a62a2225fee3b617",
    "digest": "4a801d3d80b0317718f8caf6cc0aebc2d86eec7d7066661c99734f89bb7c9650",
    "observed": "The credentials message fit in five lines at 125% with French copy. A virtual screen reader announced the title instruction once. The credentials link opened settings.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-4.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-4.json": "4b6e9020fbe15d9eda844a1cf2d75ca025b1165d79d68258633a8ee8182695ab"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "causes",
    "attempt": 5,
    "resolution": "Retested after preserving the scratch workspace notice on phones.",
    "revision": "5fed3af4013d6b1ca98b23b67f13dde95799b643",
    "digest": "90bd0fc54795cbc3e513ad2bb4374b969d5484881e2432310b15ca1fb2326540",
    "observed": "Before the change the provider cases returned the branch prompt. The six Vitest suites now pass 137 checks including readiness, priorities, busy state, native submit and composition.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-5.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-5.json": "2cb25dd03c0c771dec7f0cebdd078daaafd3d3dca7448d10c4e9a90703954961"
    }
  },
  {
    "id": "desktop",
    "attempt": 5,
    "resolution": "Retested after preserving the scratch workspace notice on phones.",
    "revision": "5fed3af4013d6b1ca98b23b67f13dde95799b643",
    "digest": "90bd0fc54795cbc3e513ad2bb4374b969d5484881e2432310b15ca1fb2326540",
    "observed": "The missing title and prompt actions focus the correct fields. The submit button, menu and worktree notice align when ready. Blocked starts send no request. One corrected start persists.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-5.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-5.json": "2cb25dd03c0c771dec7f0cebdd078daaafd3d3dca7448d10c4e9a90703954961"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "provider",
    "attempt": 5,
    "resolution": "Retested after preserving the scratch workspace notice on phones.",
    "revision": "5fed3af4013d6b1ca98b23b67f13dde95799b643",
    "digest": "90bd0fc54795cbc3e513ad2bb4374b969d5484881e2432310b15ca1fb2326540",
    "observed": "Disabling the fixture plugin retained the repository and branch. The action described the provider failure and the server rejected creation. No task persisted.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-5.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-5.json": "2cb25dd03c0c771dec7f0cebdd078daaafd3d3dca7448d10c4e9a90703954961"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "preparation",
    "attempt": 5,
    "resolution": "Retested after preserving the scratch workspace notice on phones.",
    "revision": "5fed3af4013d6b1ca98b23b67f13dde95799b643",
    "digest": "90bd0fc54795cbc3e513ad2bb4374b969d5484881e2432310b15ca1fb2326540",
    "observed": "Setup and failure reasons stayed visible. Retry preserved both fields and cleared the description. The blocked shortcut sent no request.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-5.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-5.json": "2cb25dd03c0c771dec7f0cebdd078daaafd3d3dca7448d10c4e9a90703954961"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "phone",
    "attempt": 5,
    "resolution": "Retested after preserving the scratch workspace notice on phones.",
    "revision": "5fed3af4013d6b1ca98b23b67f13dde95799b643",
    "digest": "90bd0fc54795cbc3e513ad2bb4374b969d5484881e2432310b15ca1fb2326540",
    "observed": "Removing the last repository preserved the prompt. The empty workspace notice appeared above the title action. Tapping the action moved focus to the title. The other keyboard, landscape, persistence and cancellation checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-5.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-5.json": "2cb25dd03c0c771dec7f0cebdd078daaafd3d3dca7448d10c4e9a90703954961"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "long-reason",
    "attempt": 5,
    "resolution": "Retested after preserving the scratch workspace notice on phones.",
    "revision": "5fed3af4013d6b1ca98b23b67f13dde95799b643",
    "digest": "90bd0fc54795cbc3e513ad2bb4374b969d5484881e2432310b15ca1fb2326540",
    "observed": "The credentials message fit in five lines at 125% with French copy. A virtual screen reader announced the title instruction once. The credentials link opened settings.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-5.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-5.json": "2cb25dd03c0c771dec7f0cebdd078daaafd3d3dca7448d10c4e9a90703954961"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "causes",
    "attempt": 6,
    "resolution": "Checked fork recovery on mobile in addition to the desktop and phone cases.",
    "revision": "6ee1e1ecb0aa3b597616dbc7b7ae760b3dd73af4",
    "digest": "193e14d0c2f86b43d76fead99481d9546ee6997f13e94cab4616e570ff2798e2",
    "observed": "Before the change the provider cases returned the branch prompt. The six Vitest suites now pass 137 checks including readiness, priorities, busy state, native submit and composition.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-6.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-6.json": "4d1197b912aca2dcfaa8624d5ab981203c3d2d81ac14ab16873db1a5400dc039"
    }
  },
  {
    "id": "desktop",
    "attempt": 6,
    "resolution": "Checked fork recovery on mobile in addition to the desktop and phone cases.",
    "revision": "6ee1e1ecb0aa3b597616dbc7b7ae760b3dd73af4",
    "digest": "193e14d0c2f86b43d76fead99481d9546ee6997f13e94cab4616e570ff2798e2",
    "observed": "The missing title and prompt actions focus the correct fields. The submit button, menu and worktree notice align when ready. Blocked starts send no request. One corrected start persists.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-6.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-6.json": "4d1197b912aca2dcfaa8624d5ab981203c3d2d81ac14ab16873db1a5400dc039"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "provider",
    "attempt": 6,
    "resolution": "Checked fork recovery on mobile in addition to the desktop and phone cases.",
    "revision": "6ee1e1ecb0aa3b597616dbc7b7ae760b3dd73af4",
    "digest": "193e14d0c2f86b43d76fead99481d9546ee6997f13e94cab4616e570ff2798e2",
    "observed": "Disabling the fixture plugin retained the repository and branch. The action described the provider failure and the server rejected creation. No task persisted.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-6.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-6.json": "4d1197b912aca2dcfaa8624d5ab981203c3d2d81ac14ab16873db1a5400dc039"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "preparation",
    "attempt": 6,
    "resolution": "Checked fork recovery on mobile in addition to the desktop and phone cases.",
    "revision": "6ee1e1ecb0aa3b597616dbc7b7ae760b3dd73af4",
    "digest": "193e14d0c2f86b43d76fead99481d9546ee6997f13e94cab4616e570ff2798e2",
    "observed": "Retry kept the draft. The form advice and the Start description named the blocked fork. Open issue cleared the status and enabled Start at both 390 and 700 pixels. Desktop preparation and retry checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-6.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-6.json": "4d1197b912aca2dcfaa8624d5ab981203c3d2d81ac14ab16873db1a5400dc039"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "phone",
    "attempt": 6,
    "resolution": "Checked fork recovery on mobile in addition to the desktop and phone cases.",
    "revision": "6ee1e1ecb0aa3b597616dbc7b7ae760b3dd73af4",
    "digest": "193e14d0c2f86b43d76fead99481d9546ee6997f13e94cab4616e570ff2798e2",
    "observed": "Removing the last repository preserved the prompt. The empty workspace notice appeared above the title action. Tapping the action moved focus to the title. The other keyboard, landscape, persistence and cancellation checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-6.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-6.json": "4d1197b912aca2dcfaa8624d5ab981203c3d2d81ac14ab16873db1a5400dc039"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "long-reason",
    "attempt": 6,
    "resolution": "Checked fork recovery on mobile in addition to the desktop and phone cases.",
    "revision": "6ee1e1ecb0aa3b597616dbc7b7ae760b3dd73af4",
    "digest": "193e14d0c2f86b43d76fead99481d9546ee6997f13e94cab4616e570ff2798e2",
    "observed": "The credentials message fit in five lines at 125% with French copy. A virtual screen reader announced the title instruction once. The credentials link opened settings.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-6.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-6.json": "4d1197b912aca2dcfaa8624d5ab981203c3d2d81ac14ab16873db1a5400dc039"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "causes",
    "attempt": 7,
    "resolution": "Checked delayed and empty remote branches with the sheet closed and keyboard recovery for a failed lookup.",
    "revision": "fb33e361241642261a0921a178c10d66a348f478",
    "digest": "52fbbfd4a87fcdc3e65d7fac7ca923ec8ea743e36aff45be94cd29538e056076",
    "observed": "All 226 tests in 12 suites passed, including provider readiness, explicit branch picks, late pull request heads, submit guards and composition.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-7.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-7.json": "d50320434cb7356b1058ace4956f5e760b62430314a5a62378c5d0e34c5d278b"
    }
  },
  {
    "id": "desktop",
    "attempt": 7,
    "resolution": "Checked delayed and empty remote branches with the sheet closed and keyboard recovery for a failed lookup.",
    "revision": "fb33e361241642261a0921a178c10d66a348f478",
    "digest": "52fbbfd4a87fcdc3e65d7fac7ca923ec8ea743e36aff45be94cd29538e056076",
    "observed": "Enter focused Retry after a failed lookup and the affected repository after an empty response. Removal enabled Start and preserved the title. Title and prompt actions, blocked submission and one persisted start passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-7.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-7.json": "d50320434cb7356b1058ace4956f5e760b62430314a5a62378c5d0e34c5d278b"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "provider",
    "attempt": 7,
    "resolution": "Checked delayed and empty remote branches with the sheet closed and keyboard recovery for a failed lookup.",
    "revision": "fb33e361241642261a0921a178c10d66a348f478",
    "digest": "52fbbfd4a87fcdc3e65d7fac7ca923ec8ea743e36aff45be94cd29538e056076",
    "observed": "Disabling the fixture plugin retained the repository and branch. The action described the provider failure and the server rejected creation. No task persisted.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-7.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-7.json": "d50320434cb7356b1058ace4956f5e760b62430314a5a62378c5d0e34c5d278b"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "preparation",
    "attempt": 7,
    "resolution": "Checked delayed and empty remote branches with the sheet closed and keyboard recovery for a failed lookup.",
    "revision": "fb33e361241642261a0921a178c10d66a348f478",
    "digest": "52fbbfd4a87fcdc3e65d7fac7ca923ec8ea743e36aff45be94cd29538e056076",
    "observed": "Retry kept the draft. The form advice and Start description named the blocked fork. Open issue cleared the status and enabled Start. Desktop preparation and retry checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-7.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-7.json": "d50320434cb7356b1058ace4956f5e760b62430314a5a62378c5d0e34c5d278b"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "phone",
    "attempt": 7,
    "resolution": "Checked delayed and empty remote branches with the sheet closed and keyboard recovery for a failed lookup.",
    "revision": "fb33e361241642261a0921a178c10d66a348f478",
    "digest": "52fbbfd4a87fcdc3e65d7fac7ca923ec8ea743e36aff45be94cd29538e056076",
    "observed": "Both cases previously said Select a branch. A delayed response now enabled Start with the sheet closed. The local main and remote release branches remained. Tapping the empty result opened the sheet. Removal preserved the prompt. Scratch, keyboard, landscape, persistence and cancellation passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-7.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-7.json": "d50320434cb7356b1058ace4956f5e760b62430314a5a62378c5d0e34c5d278b"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "long-reason",
    "attempt": 7,
    "resolution": "Checked delayed and empty remote branches with the sheet closed and keyboard recovery for a failed lookup.",
    "revision": "fb33e361241642261a0921a178c10d66a348f478",
    "digest": "52fbbfd4a87fcdc3e65d7fac7ca923ec8ea743e36aff45be94cd29538e056076",
    "observed": "The credentials message fit in five lines at 125% with French copy. A virtual screen reader announced the title instruction once. The credentials link opened settings.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-7.json"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/attempt-7.json": "d50320434cb7356b1058ace4956f5e760b62430314a5a62378c5d0e34c5d278b"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true
  },
  {
    "id": "causes",
    "attempt": 8,
    "resolution": "Retested on the updated base with the repository row mock fixed.",
    "revision": "aa97f7df9a707ba8d6b4ae8ed36b937c3bbd8b0d",
    "digest": "21f6bba13bab1be05068dc36a9c982eb916b4b90cb77729e0457f200593e3429",
    "observed": "All 272 tests in 15 suites passed, including provider readiness, explicit branch picks, late pull request heads, submit guards and composition.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/refreshed-recipe.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/mock-red",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/mock-green",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/sub-red",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/sub-green",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/harness"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/refreshed-recipe.log": "27d82852fa5ce5da78d9d6dadb64032d5ffbaa64cd89c52a235ac72d1611068b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/mock-red": "26826662eae7d6c99b8edb8b0198564f52a852495c33a4d567fbd1f2e122b041",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/mock-green": "c146a853af875832a86c3baa909109235f948684ebceacd460fa49edf8b5929c",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/sub-red": "bf50a23ba3408b879d9289455dd57255ae2d08742c69bcc3aacbb3b4cee2d74f",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/sub-green": "ad5a7695e7837d74b72696f7772255ba6722a7df1fa40afc1801de70d8986244",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/harness": "c9bc54b594560640badccbe84fe058c0740ac29b2c92436ec347e0c13060d432"
    }
  },
  {
    "id": "desktop",
    "attempt": 8,
    "resolution": "Retested on the updated base with the repository row mock fixed.",
    "revision": "aa97f7df9a707ba8d6b4ae8ed36b937c3bbd8b0d",
    "digest": "21f6bba13bab1be05068dc36a9c982eb916b4b90cb77729e0457f200593e3429",
    "observed": "Enter focused Retry after a failed lookup and the affected repository after an empty response. Removal enabled Start and preserved the title. Title and prompt actions, blocked submission and one persisted start passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/refreshed-recipe.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.aoPiai54.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/refreshed-recipe.log": "27d82852fa5ce5da78d9d6dadb64032d5ffbaa64cd89c52a235ac72d1611068b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.aoPiai54.log": "9cfe041ed6acf48b3a30f2cf7e2063011e95a3fd3ab2bbebe55030102c60fbd5",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/create-task-disabled-tooltip--empty.png": "0d39e8b35f6c7e1ce3bd14ddf3a76605e49f9cc5892d77bb62929d06b968cc4e",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/create-task-disabled-tooltip--blocked.png": "3309483c72f91b2aa3df0e6d663a3bd9766f6b9e32b8d5a9b83016acb3b9151a",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/agent-generated-task-titles--auto-title.png": "356ac05521c78db93e20e97ac20b10ad858db82bafae23901e38bb84ff848200",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/create-task-disabled-tooltip--ready.png": "043e65c72dc50d97e6af6dba65774df405a6c14b4ff4683badd917ff498cba12",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/create-task-disabled-tooltip--starting.png": "dced25af3ae09cbe56cabdf8edd17c65f9081a2b85ed4c56a6bb2ab24ff5ea3f",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/create-task-disabled-tooltip--branches-empty.png": "7f70cd3c33212ad5bfdd591f12671a5b2dcc7e88accf4c42ee3b812524a20d53"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/create-task-disabled-tooltip--empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "A new manual draft immediately asks for its title.",
        "visual_verdict": "pass",
        "visual": "The instruction stands out above the muted workspace hint."
      },
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/create-task-disabled-tooltip--blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Adding a prompt keeps the same next step.",
        "visual_verdict": "pass",
        "visual": "The focused prompt and disabled Start task are both in view."
      },
      "desktop/auto-title": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/agent-generated-task-titles--auto-title.png",
        "simplicity_verdict": "pass",
        "simplicity": "Activating the hint moved focus into the prompt with automatic titles enabled.",
        "visual_verdict": "pass",
        "visual": "The hint and Start Plan Mode fit the footer."
      },
      "desktop/ready": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/create-task-disabled-tooltip--ready.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completing the draft clears the description and restores the shortcut.",
        "visual_verdict": "pass",
        "visual": "The enabled action stays right aligned."
      },
      "desktop/starting": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/create-task-disabled-tooltip--starting.png",
        "simplicity_verdict": "pass",
        "simplicity": "The in-flight button shows progress without old advice.",
        "visual_verdict": "pass",
        "visual": "The spinner and progress label fit the group."
      },
      "desktop/branches-empty": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/create-task-disabled-tooltip--branches-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The message identifies the second repository and focuses its control.",
        "visual_verdict": "pass",
        "visual": "The repository name fits beside Cancel and Start. The worktree description stays below it."
      }
    }
  },
  {
    "id": "provider",
    "attempt": 8,
    "resolution": "Retested on the updated base with the repository row mock fixed.",
    "revision": "aa97f7df9a707ba8d6b4ae8ed36b937c3bbd8b0d",
    "digest": "21f6bba13bab1be05068dc36a9c982eb916b4b90cb77729e0457f200593e3429",
    "observed": "Disabling the fixture plugin retained the repository and branch. The action described the provider failure and the server rejected creation. No task persisted.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/refreshed-recipe.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.aoPiai54.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/refreshed-recipe.log": "27d82852fa5ce5da78d9d6dadb64032d5ffbaa64cd89c52a235ac72d1611068b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.aoPiai54.log": "9cfe041ed6acf48b3a30f2cf7e2063011e95a3fd3ab2bbebe55030102c60fbd5",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/plugin-repository-task-create--provider-unavailable.png": "795497be6f850db4a7b127e7149152c717e5399b099815e813d9063d9dd879df"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "desktop/provider-unavailable": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/plugin-repository-task-create--provider-unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reason directs users to the connection. Retry and Settings stay with the source.",
        "visual_verdict": "pass",
        "visual": "The footer fits the whole message and separates it from the workspace hint."
      }
    }
  },
  {
    "id": "preparation",
    "attempt": 8,
    "resolution": "Retested on the updated base with the repository row mock fixed.",
    "revision": "aa97f7df9a707ba8d6b4ae8ed36b937c3bbd8b0d",
    "digest": "21f6bba13bab1be05068dc36a9c982eb916b4b90cb77729e0457f200593e3429",
    "observed": "Retry kept the draft. The form advice and Start description named the blocked fork. Open issue cleared the status and enabled Start. Desktop preparation and retry checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/refreshed-recipe.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.aoPiai54.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.rPqnpSnj.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/refreshed-recipe.log": "27d82852fa5ce5da78d9d6dadb64032d5ffbaa64cd89c52a235ac72d1611068b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.aoPiai54.log": "9cfe041ed6acf48b3a30f2cf7e2063011e95a3fd3ab2bbebe55030102c60fbd5",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.rPqnpSnj.log": "e1eeac18cd1bf41f39c07fd0f36c58816604e4e9f9dda65f0b9e13bf582e185b",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/improve-kandev--preparing.png": "6a3f71859e20ed5d70ae0972a5376d64017488d06790f4799132b38e91cddc7f",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/improve-kandev--desktop-bootstrap-retry.png": "0da717d04011623c1cc2f20681a53384bf7ddb5bcb238c82d813f002c05924ba",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/improve-kandev--recovered.png": "22804e2c630814b7728692e8b03f6c6a655170294a222e2b98791ce0608a092d"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "desktop/preparing": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/improve-kandev--preparing.png",
        "simplicity_verdict": "pass",
        "simplicity": "The footer names the operation while the user can type.",
        "visual_verdict": "pass",
        "visual": "The waiting message fits beside the actions."
      },
      "desktop/setup-failed": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/improve-kandev--desktop-bootstrap-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "The summary explains the failure and the form offers one Retry action.",
        "visual_verdict": "pass",
        "visual": "The failure panel and footer remain legible with the draft visible."
      },
      "desktop/recovered": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/desktop/improve-kandev--recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry keeps the draft and restores submission.",
        "visual_verdict": "pass",
        "visual": "The enabled button has no stale failure text."
      }
    }
  },
  {
    "id": "phone",
    "attempt": 8,
    "resolution": "Retested on the updated base with the repository row mock fixed.",
    "revision": "aa97f7df9a707ba8d6b4ae8ed36b937c3bbd8b0d",
    "digest": "21f6bba13bab1be05068dc36a9c982eb916b4b90cb77729e0457f200593e3429",
    "observed": "Both cases previously said Select a branch. A delayed response now enabled Start with the sheet closed. The local main and remote release branches remained. Tapping the empty result opened the sheet. Removal preserved the prompt. Scratch, keyboard, landscape, persistence and cancellation passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/refreshed-recipe.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.rPqnpSnj.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/kandev-run.e2e.GD7fNngH.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/refreshed-recipe.log": "27d82852fa5ce5da78d9d6dadb64032d5ffbaa64cd89c52a235ac72d1611068b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.rPqnpSnj.log": "e1eeac18cd1bf41f39c07fd0f36c58816604e4e9f9dda65f0b9e13bf582e185b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/kandev-run.e2e.GD7fNngH.log": "9e137fba9b7ddb496e80ae222efa8829a908e41ea712d7bd6376a9872b1ac080",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-task-create-composition--mobile-create-empty.png": "4e380595657bfaf5926fd27a0f8f92fd9fe2f8bebeab86a7b780fd45d486f058",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-task-create-composition--mobile-create-disabled-reason.png": "7cf27ec6010247c713dac48ca71914b919b7ca804729237a22061884692c9dde",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-task-create-composition--keyboard-blocked.png": "4bde7228f69732a41855a2074334a452f4b7b4e6d86ea2b3adccf8974648cedf",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-task-create-composition--blocked-landscape.png": "7444fbf17401c873df75445186eb3b5e425995acf51fd10eb5e9ef46851185fa",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-task-create-composition--mobile-create-expanded.png": "a9a083ff759d53a3141524589a0c69b90dec90b6585fe203f55a1e7b9abab089",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-task-create-composition--mobile-create-reloaded.png": "c2ca8748027e8bbf64982a16ec090dd2f0b097ee0cafe2e916808e70fe9bdef2",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-create-task-repository-selection--picker-empty.png": "d135341a1628f6f19560a53c462fd3e328ec5f22b0378b37c35343937320b730",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-create-task-repository-selection--branches-loading.png": "76c6b17c459e4b2534a99f6edb28edd932d594e0a16302ae21e8ae0262cf47d1",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-create-task-repository-selection--branches-ready.png": "2605ca210c6d72d02b473680187bbdcdad4efa90c516731ce1a9521872130e35",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-create-task-repository-selection--branches-empty.png": "219f45db7d78eb721628b3901eb045be4682b94b51038b7668404c4ac4375d3a"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-task-create-composition--mobile-create-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can see the missing title before tapping.",
        "visual_verdict": "pass",
        "visual": "The tinted instruction sits above the shared Cancel and start row."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-task-create-composition--mobile-create-disabled-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The instruction remains after entering the prompt.",
        "visual_verdict": "pass",
        "visual": "The two short rows keep the primary and secondary actions together."
      },
      "phone/keyboard": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-task-create-composition--keyboard-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can keep typing while reading the hint.",
        "visual_verdict": "pass",
        "visual": "The compact row stays above the simulated keyboard boundary."
      },
      "phone/landscape": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-task-create-composition--blocked-landscape.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can cancel or open the compact options when enabled.",
        "visual_verdict": "pass",
        "visual": "At 568 by 320 the instruction fits above the controls."
      },
      "phone/ready": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-task-create-composition--mobile-create-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Filling the title clears the hint and enables submission.",
        "visual_verdict": "pass",
        "visual": "Opening advanced settings keeps the actions in view."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-task-create-composition--mobile-create-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The created task is visible after reload.",
        "visual_verdict": "pass",
        "visual": "The list shows the new task without a dialog covering it."
      },
      "phone/scratch": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-create-task-repository-selection--picker-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Removing the last repository explains where the task will start without losing the draft.",
        "visual_verdict": "pass",
        "visual": "The muted workspace notice sits above the highlighted title action. Both fit above the buttons."
      },
      "phone/branches-loading": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-create-task-repository-selection--branches-loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "The status explains why Start must wait.",
        "visual_verdict": "pass",
        "visual": "The short message fits above both buttons."
      },
      "phone/branches-ready": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-create-task-repository-selection--branches-ready.png",
        "simplicity_verdict": "pass",
        "simplicity": "Start enables without a second trip to the repository sheet.",
        "visual_verdict": "pass",
        "visual": "The message clears and the title and prompt stay visible."
      },
      "phone/branches-empty": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-create-task-repository-selection--branches-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The message names the affected repository and opens the sheet.",
        "visual_verdict": "pass",
        "visual": "The text wraps inside the tinted button. Its arrow stays clear of Cancel and Start."
      }
    }
  },
  {
    "id": "long-reason",
    "attempt": 8,
    "resolution": "Retested on the updated base with the repository row mock fixed.",
    "revision": "aa97f7df9a707ba8d6b4ae8ed36b937c3bbd8b0d",
    "digest": "21f6bba13bab1be05068dc36a9c982eb916b4b90cb77729e0457f200593e3429",
    "observed": "The credentials message fit in five lines at 125% with French copy. A virtual screen reader announced the title instruction once. The credentials link opened settings.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/refreshed-recipe.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.rPqnpSnj.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/kandev-run.e2e.bj4IsEbz.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/refreshed-reader-dark-fr-125.png"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/refreshed-recipe.log": "27d82852fa5ce5da78d9d6dadb64032d5ffbaa64cd89c52a235ac72d1611068b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.rPqnpSnj.log": "e1eeac18cd1bf41f39c07fd0f36c58816604e4e9f9dda65f0b9e13bf582e185b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/PR6193/branches/kandev-run.e2e.bj4IsEbz.log": "f1268b02918aa2a6fa88475212b06df9fe74b2b254b0dcebeed9c9939248ac6f",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/refreshed-reader-dark-fr-125.png": "019a7b48b464648f0343380a9db08b0d5e27edb0c8f4df2561147c4527e39f0b",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-create-task-agent-compatibility--long-reason.png": "f5361e688db60b21a02f83ed69892ce02d2c2387d48dacaf968a085ee179ccbd",
      "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-create-task-agent-compatibility--compact-long-reason.png": "c102f4afad0c7fb42058ade8ee6ae9353b7748c36986fba9386c88de6f161dd2"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "phone/long-reason": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-create-task-agent-compatibility--long-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The instruction names the affected profile and where to configure credentials.",
        "visual_verdict": "pass",
        "visual": "The message wraps above Start task without widening the page."
      },
      "phone/compact-long-reason": {
        "capture": "~/.cache/kdev-control/runs/start-hints.20aeUW/phone/mobile-create-task-agent-compatibility--compact-long-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The credential link remains reachable in the scrollable form.",
        "visual_verdict": "pass",
        "visual": "The compact actions and wrapped explanation fit within 360 px of height."
      }
    }
  }
]
```
