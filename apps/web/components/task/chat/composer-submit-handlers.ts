import type { ChatInputEditorAreaProps } from "./chat-input-body";

/** Selects what Enter and the send control do in the composer's current state. */
export function composerSubmitHandlers(
  p: ChatInputEditorAreaProps,
  canSubmit: boolean,
  hasContent: boolean,
) {
  const { inputRef, handleSubmitWithReset } = p;
  // Only a sendable draft on a recovery-refused composer has something to explain.
  const refusal =
    p.submitDisabled && (hasContent || p.hasSubmitComments) ? p.onRefusedSubmit : undefined;
  const wrappedSubmit = canSubmit ? handleSubmitWithReset : (refusal ?? (() => {}));
  // The send button and the submit shortcut both accept a visible suggestion.
  const submitWithSuggestion = () => {
    const handle = inputRef.current;
    if (handle) handle.submitWithPromptSuggestion(handleSubmitWithReset);
    else handleSubmitWithReset();
  };
  return {
    refusal,
    wrappedSubmit,
    toolbarSubmit: canSubmit ? submitWithSuggestion : wrappedSubmit,
  };
}
