import { expect, it, vi } from "vitest";
import { tags } from "@lezer/highlight";
import * as vscode from "@uiw/codemirror-theme-vscode";
import { EditorState, Compartment } from "@codemirror/state";
import { codeMirrorTheme } from "./codemirror-theme";
it("reconfigures an existing document and selection with a contributed palette", () => {
  const slot = new Compartment();
  const make = (digest: string, base: "light" | "dark") =>
    codeMirrorTheme({
      reference: "theme:test/night",
      base,
      digest,
      status: "ready",
      definition: {
        schema_version: 1,
        base,
        editor: { background: "#272822" },
        syntax: { keyword: { foreground: "#f92672" } },
      },
    });
  let state = EditorState.create({
    doc: 'const value = "hello";',
    selection: { anchor: 6, head: 11 },
    extensions: [slot.of(make("a", "dark"))],
  });
  state = state.update({ changes: { from: 11, insert: "Changed" } }).state;
  const before = state.doc.toString(),
    selection = state.selection;
  state = state.update({ effects: slot.reconfigure(make("b", "light")) }).state;
  expect(state.doc.toString()).toBe(before);
  expect(state.selection).toEqual(selection);
});

it("keeps the ordinary variable color when a theme also styles parameters", () => {
  const init = vi.spyOn(vscode, "vscodeDarkInit");
  try {
    codeMirrorTheme({
      reference: "theme:test/night",
      base: "dark",
      digest: "distinct-roles",
      status: "ready",
      definition: {
        schema_version: 1,
        base: "dark",
        syntax: {
          variable: { foreground: "#123456" },
          parameter: { foreground: "#abcdef" },
        },
      },
    });
    const styles = init.mock.calls[0][0]?.styles ?? [];
    const variables = styles.filter(({ tag }) => tag === tags.variableName);
    expect(variables.map(({ color }) => color)).toEqual(["#123456"]);
  } finally {
    init.mockRestore();
  }
});
