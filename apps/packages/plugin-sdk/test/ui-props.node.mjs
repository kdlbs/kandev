import assert from "node:assert/strict";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const ts = createRequire(import.meta.url)("typescript");
const sdk = fileURLToPath(new URL("../src/index.ts", import.meta.url));

/** Compiles one statement the way a plugin would and returns its diagnostics. */
async function diagnose(statement) {
  const root = await mkdtemp(join(tmpdir(), "sdk-ui-props-"));
  try {
    const file = join(root, "plugin.ts");
    const header = `import type { PluginUIApi, PluginToastApi } from ${JSON.stringify(sdk.replace(/\.ts$/, ""))};\ndeclare const ui: PluginUIApi;\ndeclare const toast: PluginToastApi;\n`;
    await writeFile(file, header + statement);
    const program = ts.createProgram([file], {
      strict: true,
      noEmit: true,
      target: ts.ScriptTarget.ES2022,
      module: ts.ModuleKind.ESNext,
      moduleResolution: ts.ModuleResolutionKind.Bundler,
    });
    return ts
      .getPreEmitDiagnostics(program)
      .map((diagnostic) => ts.flattenDiagnosticMessageText(diagnostic.messageText, "\n"));
  } finally {
    await rm(root, { recursive: true, force: true });
  }
}

test("correct host.ui props compile", async () => {
  assert.deepEqual(
    await diagnose(
      `ui.Button({ variant: "outline", size: "sm", "data-testid": "save" });\nui.SelectItem({ value: "a", children: "A" });`,
    ),
    [],
  );
});

test("correct host.toast options compile and keep extra keys", async () => {
  assert.deepEqual(
    await diagnose(
      `toast("Saved", { description: "Done", duration: 2000, id: "save", action: { label: "Undo", onClick: () => {} }, extra: true });\ntoast.error("Failed", { description: "Retry later" });`,
    ),
    [],
  );
});

test("host.toast accepts options held in variables", async () => {
  assert.deepEqual(
    await diagnose(
      `const options = { position: "bottom-right" };\ntoast("Saved", options);\nconst record: Record<string, unknown> = { duration: 1000 };\ntoast("Saved", record);`,
    ),
    [],
  );
});

test("a wrong host.toast option type is a clear type error", async () => {
  const messages = await diagnose(`toast("Saved", { duration: "fast" });`);
  assert.equal(messages.length, 1, messages.join("\n"));
  assert.match(messages[0], /'string' is not assignable to type 'number'/);
});

for (const [name, statement, expected] of [
  ["a wrong Button variant", `ui.Button({ variant: "primary" });`, /'"primary"' is not assignable/],
  ["a missing required prop", `ui.SelectItem({ children: "A" });`, /Property 'value' is missing/],
  ["a misspelled prop", `ui.Button({ varient: "outline" });`, /'varient' does not exist/],
]) {
  test(`${name} is a clear type error`, async () => {
    const messages = await diagnose(statement);
    assert.equal(messages.length, 1, messages.join("\n"));
    assert.match(messages[0], expected);
  });
}
