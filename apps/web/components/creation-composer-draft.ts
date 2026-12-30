import { useCallback, useLayoutEffect, useMemo, useRef, useState, type RefObject } from "react";
import type { RichTextInputHandle } from "@/components/task/chat/rich-text-input";
import {
  composerInsertionText,
  type NativeComposerDraftOperations,
} from "@/lib/plugins/composer-capability";

type DraftSelection = { start: number; end: number };

/** Reads and edits a creation draft in plain-text offsets. */
export type CreationDraftField = {
  getSelection(): DraftSelection;
  splice(text: string, selection: DraftSelection): void;
  replace(value: string, selection: DraftSelection): void;
};

export type CreationComposerDraft = NativeComposerDraftOperations & {
  insertText(text: string): boolean;
};

/** Edits the plain textarea draft and restores the selection before the next paint. */
export function useTextareaDraftField({
  description,
  descriptionRef,
  textareaRef,
  setDescriptionValue,
}: {
  description: string;
  descriptionRef: RefObject<string>;
  textareaRef: RefObject<HTMLTextAreaElement | null>;
  setDescriptionValue: (value: string) => void;
}): CreationDraftField {
  const pendingSelectionRef = useRef<DraftSelection | null>(null);
  // Several changes can leave the description as it was, so the effect below
  // needs its own trigger to apply the last selection.
  const [selectionRevision, setSelectionRevision] = useState(0);

  useLayoutEffect(() => {
    const selection = pendingSelectionRef.current;
    if (selection === null) return;
    pendingSelectionRef.current = null;
    const textarea = textareaRef.current;
    if (!textarea) return;
    textarea.focus();
    textarea.setSelectionRange(selection.start, selection.end);
  }, [description, selectionRevision, textareaRef]);

  const replace = useCallback(
    (value: string, selection: DraftSelection) => {
      pendingSelectionRef.current = selection;
      setDescriptionValue(value);
      setSelectionRevision((revision) => revision + 1);
    },
    [setDescriptionValue],
  );
  return useMemo(
    () => ({
      getSelection: () => {
        // A selection we set but have not applied yet outranks the DOM's: after
        // a programmatic change the textarea still reports the earlier
        // selection until the layout effect runs, so a second change in the
        // same callback would splice at the old offset.
        const textarea = textareaRef.current;
        const end = descriptionRef.current.length;
        return (
          pendingSelectionRef.current ?? {
            start: textarea?.selectionStart ?? end,
            end: textarea?.selectionEnd ?? end,
          }
        );
      },
      splice: (text, { start, end }) => {
        const current = descriptionRef.current;
        const caret = start + text.length;
        replace(current.slice(0, start) + text + current.slice(end), { start: caret, end: caret });
      },
      replace,
    }),
    [descriptionRef, replace, textareaRef],
  );
}

function referenceField(input: RichTextInputHandle): CreationDraftField {
  return {
    getSelection: () => ({ start: input.getSelectionStart(), end: input.getSelectionEnd() }),
    splice: (text, { start, end }) => input.insertText(text, start, end),
    replace: (value, { start, end }) => {
      input.setValue(value);
      input.setSelectionRange(start, end);
    },
  };
}

/** Editing operations shared by the textarea and the reference-editor creation composers. */
export function useCreationComposerDraft({
  promptReferencesEnabled,
  referenceInputRef,
  textareaField,
  descriptionRef,
  draftRevisionRef,
}: {
  promptReferencesEnabled: boolean;
  referenceInputRef: RefObject<RichTextInputHandle | null>;
  textareaField: CreationDraftField;
  /** Synchronous draft value: several operations can run before React re-renders. */
  descriptionRef: RefObject<string>;
  /** Advances when the host replaces the whole draft. */
  draftRevisionRef: RefObject<number>;
}): CreationComposerDraft {
  return useMemo(() => {
    const getField = () => {
      if (!promptReferencesEnabled) return textareaField;
      const input = referenceInputRef.current;
      return input ? referenceField(input) : null;
    };
    const insert = (createText: (charBefore: string) => string) => {
      const field = getField();
      if (!field) return false;
      const selection = field.getSelection();
      const { start } = selection;
      const text = createText(start > 0 ? descriptionRef.current.charAt(start - 1) : "");
      if (!text) return false;
      field.splice(text, selection);
      return true;
    };
    return {
      insertText: (text) => insert((charBefore) => composerInsertionText(text, charBefore)),
      insertLineBreak: () => insert(() => "\n"),
      clear: () => {
        const field = getField();
        if (!field) return false;
        if (descriptionRef.current) field.replace("", { start: 0, end: 0 });
        return true;
      },
      capture: () => {
        const field = getField();
        if (!field) return null;
        const value = descriptionRef.current;
        const selection = field.getSelection();
        return {
          key: `${draftRevisionRef.current}:${value}`,
          restore: () => {
            const target = getField();
            target?.replace(value, selection);
            return target !== null;
          },
        };
      },
    };
  }, [descriptionRef, draftRevisionRef, promptReferencesEnabled, referenceInputRef, textareaField]);
}
