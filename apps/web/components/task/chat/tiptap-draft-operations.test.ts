import { Editor, Extension } from "@tiptap/core";
import { PluginKey } from "@tiptap/pm/state";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { buildEditorExtensions } from "./use-tiptap-editor";
import { captureEditorDraft, insertEditorLineBreak } from "./tiptap-draft-operations";
import { getMarkdownText } from "./tiptap-helpers";

const CHIP = {
  type: "contextMention",
  attrs: { id: "file:a.ts", kind: "file", label: "a.ts", path: "src/a.ts" },
};
let editor: Editor;

beforeEach(() => {
  const suggestion = (char: string) => ({
    char,
    pluginKey: new PluginKey(`draft-test-${char}`),
    items: () => [],
    render: () => ({}),
  });
  editor = new Editor({
    element: document.createElement("div"),
    extensions: buildEditorExtensions({
      mentionSuggestion: suggestion("@"),
      slashSuggestion: suggestion("/"),
      submitKeymap: Extension.create({ name: "submit-test" }),
      historyKeymap: Extension.create({ name: "history-test" }),
    }),
    content: {
      type: "doc",
      content: [{ type: "paragraph", content: [{ type: "text", text: "see " }, CHIP] }],
    },
  });
  editor.commands.setTextSelection(editor.state.doc.content.size - 1);
});

afterEach(() => editor.destroy());

describe("chat editor draft operations", () => {
  it("restores chips and the caret after a clear", () => {
    const before = captureEditorDraft(editor, 0);
    const { from } = editor.state.selection;
    editor.commands.clearContent(true);
    expect(getMarkdownText(editor)).toBe("");

    before.restore();
    expect(editor.getJSON().content?.[0].content?.[1]).toMatchObject(CHIP);
    expect(editor.state.selection.from).toBe(from);
    expect(captureEditorDraft(editor, 0).key).toBe(before.key);
  });

  it("inserts one newline at the caret", () => {
    editor.commands.setTextSelection(1);
    expect(insertEditorLineBreak(editor)).toBe(true);
    expect(getMarkdownText(editor)).toMatch(/^\nsee /);
  });

  it("stays inside a code block", () => {
    editor.commands.setContent({
      type: "doc",
      content: [{ type: "codeBlock", content: [{ type: "text", text: "ab" }] }],
    });
    editor.commands.setTextSelection(2);
    insertEditorLineBreak(editor);
    expect(editor.state.doc.childCount).toBe(1);
    expect(editor.state.doc.textContent).toBe("a\nb");
  });

  it("tells drafts apart when the host replaced the text in between", () => {
    expect(captureEditorDraft(editor, 1).key).not.toBe(captureEditorDraft(editor, 0).key);
  });
});
