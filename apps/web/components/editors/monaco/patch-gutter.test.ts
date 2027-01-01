import { expect, it } from "vitest";
import { computePatchGutterDecorations } from "./use-monaco-editor-lsp";

it("marks the right lines when a changed line looks like a file header", () => {
  const diff = `--- a/seed.sql
+++ b/seed.sql
@@ -1,3 +1,3 @@
+++ marker
 select 1;
 select 2;
--- last comment`;
  const marks = computePatchGutterDecorations(diff).map(({ range, options }) => [
    range.startLineNumber,
    options.linesDecorationsClassName,
  ]);
  expect(marks).toEqual([
    [1, "monaco-diff-added-gutter"],
    [3, "monaco-diff-deleted-gutter"],
  ]);
});
