import type { Editor } from "@tiptap/core";
import { TextSelection } from "@tiptap/pm/state";
import type { ComposerDraftSnapshot } from "@/lib/plugins/composer-capability";

/** Inserts one newline at the caret, staying inside a code block when the caret is in one. */
export function insertEditorLineBreak(editor: Editor): boolean {
  return editor.commands.first(({ commands }) => [
    () => commands.newlineInCode(),
    () => commands.setHardBreak(),
  ]);
}

/**
 * Snapshots the document itself instead of its markdown so that restoring it
 * keeps mention, slash-command and entity chips.
 */
export function captureEditorDraft(editor: Editor, revision: number): ComposerDraftSnapshot {
  const { doc, selection } = editor.state;
  const { anchor, head } = selection;
  return {
    key: `${revision}:${JSON.stringify(doc.toJSON())}`,
    restore() {
      if (editor.isDestroyed) return false;
      const { tr } = editor.state;
      tr.replaceWith(0, tr.doc.content.size, doc.content);
      tr.setSelection(TextSelection.between(tr.doc.resolve(anchor), tr.doc.resolve(head)));
      editor.view.dispatch(tr.scrollIntoView());
      return true;
    },
  };
}
