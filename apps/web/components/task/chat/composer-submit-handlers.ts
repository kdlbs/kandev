import type { ChatInputEditorAreaProps } from "./chat-input-body";

export type ComposerSendNowProps = {
  /** Like a submit, but replaces a running turn instead of waiting for it. */
  handleSendNowWithReset: () => void;
  canSendNow: boolean;
  /** A plain send goes into the running turn instead of the queue. */
  supportsSteering: boolean;
};

export type ComposerSubmitKeys = { onSubmit: () => void; onSendNow: () => void };

/** Selects what the submit keys and the send control do in the composer's current state. */
export function composerSubmitHandlers(
  p: ChatInputEditorAreaProps,
  canSubmit: boolean,
  hasContent: boolean,
) {
  const { inputRef, handleSubmitWithReset, handleSendNowWithReset } = p;
  // Only a sendable draft on a recovery-refused composer has something to explain.
  const refusal =
    p.submitDisabled && (hasContent || p.hasSubmitComments) ? p.onRefusedSubmit : undefined;
  const refused = refusal ?? (() => {});
  const submitKeys: ComposerSubmitKeys = canSubmit
    ? { onSubmit: handleSubmitWithReset, onSendNow: handleSendNowWithReset }
    : { onSubmit: refused, onSendNow: refused };
  // The send button and the submit shortcut both accept a visible suggestion.
  const submitWithSuggestion = () => {
    const handle = inputRef.current;
    if (handle) handle.submitWithPromptSuggestion(handleSubmitWithReset);
    else handleSubmitWithReset();
  };
  return {
    submitKeys,
    toolbarSubmit: {
      onSubmit: canSubmit ? submitWithSuggestion : refused,
      onRefusedSubmit: refusal,
      sendNow:
        p.canSendNow && canSubmit && hasContent
          ? { onSendNow: handleSendNowWithReset, steering: p.supportsSteering }
          : undefined,
    },
  };
}
