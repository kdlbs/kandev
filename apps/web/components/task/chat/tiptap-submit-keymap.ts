import { Extension } from "@tiptap/core";
import { Plugin, PluginKey } from "@tiptap/pm/state";
import type { KeyboardShortcut } from "@/lib/keyboard/constants";
import {
  getShortcut,
  validSendNowShortcut,
  type StoredShortcutOverrides,
} from "@/lib/keyboard/shortcut-overrides";
import { matchesShortcut } from "@/lib/keyboard/utils";
import { submitWithPromptSuggestion } from "./tiptap-prompt-suggestion";

export type SubmitShortcutDecision = "consume-noop" | "submit" | "defer";

/** Pure decision for whether an Enter/Mod-Enter press in the chat input should
 *  submit the message, defer to the next ProseMirror handler (e.g. the slash/
 *  mention suggestion plugin or paragraph-split), or no-op while disabled.
 *  Kept pure so the keymap contract is unit-testable without mounting TipTap. */
export function decideSubmitShortcut(args: {
  pressed: "enter" | "mod-enter";
  disabled: boolean;
  submitKey: "enter" | "cmd_enter";
  isSuggestionMenuOpen: boolean;
}): SubmitShortcutDecision {
  if (args.disabled) return "consume-noop";
  if (args.pressed === "enter") {
    if (args.submitKey !== "enter") return "defer";
    if (args.isSuggestionMenuOpen) return "defer";
    return "submit";
  }
  if (args.submitKey !== "cmd_enter") return "defer";
  return "submit";
}

function isEnterKey(event: Pick<KeyboardEvent, "key" | "code">): boolean {
  return event.key === "Enter" || event.code === "Enter" || event.code === "NumpadEnter";
}

/** ProseMirror exposes the DOM observer without a public type; flush applies
 *  any pending IME DOM mutations before the chord reads the draft. */
function flushPendingEditorChanges(view: object): void {
  const { domObserver } = view as { domObserver?: { flush?: () => void } };
  domObserver?.flush?.();
}

/** Tests whether a keydown is the composer's Ctrl/Cmd+Enter chord. `code`
 *  covers IME keydowns whose `key` is reported as "Process" while composing. */
export function isSubmitModEnter(
  event: Pick<KeyboardEvent, "key" | "code" | "metaKey" | "ctrlKey" | "altKey" | "shiftKey">,
): boolean {
  if (!isEnterKey(event) || event.altKey || event.shiftKey) return false;
  return event.metaKey || event.ctrlKey;
}

/** Tests whether a keydown is the Send now shortcut. A shortcut recorded over the
 *  active submit key leaves that key to the ordinary submit, which never stops a turn. */
export function isSendNowKey(
  event: Pick<KeyboardEvent, "key" | "code" | "metaKey" | "ctrlKey" | "altKey" | "shiftKey">,
  shortcut: KeyboardShortcut,
  submitKey: "enter" | "cmd_enter",
): boolean {
  if (!validSendNowShortcut(shortcut)) return false;
  const { code, metaKey, ctrlKey, altKey, shiftKey } = event;
  // An IME reports `key` as "Process" while composing, as isSubmitModEnter explains.
  const key = isEnterKey(event) ? "Enter" : event.key;
  const pressed = { key, code, metaKey, ctrlKey, altKey, shiftKey } as KeyboardEvent;
  if (!matchesShortcut(pressed, shortcut)) return false;
  if (submitKey === "cmd_enter") return !isSubmitModEnter(event);
  return key !== "Enter" || metaKey || ctrlKey || altKey || shiftKey;
}

export type SubmitKeymapRefs = {
  disabledRef: React.RefObject<boolean | undefined>;
  submitKeyRef: React.RefObject<"enter" | "cmd_enter">;
  onSubmitRef: React.RefObject<(() => void) | undefined>;
  onSendNowRef: React.RefObject<(() => void) | undefined>;
  planModeEnabledRef: React.RefObject<boolean>;
  onPlanModeChangeRef: React.RefObject<((enabled: boolean) => void) | undefined>;
  isSuggestionMenuOpenRef: React.RefObject<boolean>;
  keyboardShortcutsRef: React.RefObject<StoredShortcutOverrides | undefined>;
};

/** Builds the submit/plan-mode keyboard extension. Exported for editor tests. */
export function createSubmitKeymapExtension(refs: SubmitKeymapRefs) {
  const {
    disabledRef,
    submitKeyRef,
    onSubmitRef,
    onSendNowRef,
    planModeEnabledRef,
    onPlanModeChangeRef,
    isSuggestionMenuOpenRef,
    keyboardShortcutsRef,
  } = refs;
  return Extension.create({
    name: "submitKeymap",
    addKeyboardShortcuts() {
      return {
        Enter: () => {
          const decision = decideSubmitShortcut({
            pressed: "enter",
            disabled: !!disabledRef.current,
            submitKey: submitKeyRef.current ?? "cmd_enter",
            isSuggestionMenuOpen: isSuggestionMenuOpenRef.current,
          });
          if (decision === "consume-noop") return true;
          if (decision === "submit") {
            submitWithPromptSuggestion(this.editor, () => onSubmitRef.current?.());
            return true;
          }
          return false;
        },
      };
    },
    addProseMirrorPlugins() {
      const editor = this.editor;
      // Korean Chrome can emit a second Enter keydown after committing the
      // composition of the same physical press. Suppress it until keyup so a
      // single press cannot submit twice.
      let swallowCompanionKeydown = false;
      return [
        new Plugin({
          key: new PluginKey("submitModEnter"),
          props: {
            // handleDOMEvents runs before ProseMirror's keydown edit handler,
            // which drops every keydown while an IME composition is active
            // (or within Safari's post-compositionend window). The shortcut
            // keymap never sees those events, so Ctrl/Cmd+Enter would need a
            // second press after composition commits.
            handleDOMEvents: {
              keydown: (_view, event) => {
                if (swallowCompanionKeydown && isEnterKey(event)) {
                  event.preventDefault();
                  return true;
                }
                const submitKey = submitKeyRef.current ?? "cmd_enter";
                const sendNow = isSendNowKey(
                  event,
                  getShortcut("SEND_NOW", keyboardShortcutsRef.current),
                  submitKey,
                );
                if (!sendNow && !isSubmitModEnter(event)) return false;
                const decision = decideSubmitShortcut({
                  pressed: "mod-enter",
                  disabled: !!disabledRef.current,
                  submitKey: sendNow ? "cmd_enter" : submitKey,
                  isSuggestionMenuOpen: isSuggestionMenuOpenRef.current,
                });
                if (decision === "defer") return false;
                event.preventDefault();
                if (decision === "submit") {
                  swallowCompanionKeydown = true;
                  // handleDOMEvents runs before ProseMirror's keydown handler
                  // flushes pending DOM changes. Flush so the submitted draft
                  // includes composition text that has not reached state yet.
                  flushPendingEditorChanges(editor.view);
                  const send = sendNow ? onSendNowRef : onSubmitRef;
                  submitWithPromptSuggestion(editor, () => send.current?.());
                }
                return true;
              },
              keyup: () => {
                swallowCompanionKeydown = false;
                return false;
              },
              blur: () => {
                swallowCompanionKeydown = false;
                return false;
              },
            },
          },
        }),
        new Plugin({
          key: new PluginKey("planModeToggle"),
          props: {
            handleKeyDown: (_view, event) => {
              const shortcut = getShortcut("TOGGLE_PLAN_MODE", keyboardShortcutsRef.current);
              if (matchesShortcut(event, shortcut)) {
                onPlanModeChangeRef.current?.(!planModeEnabledRef.current);
                return true;
              }
              return false;
            },
          },
        }),
      ];
    },
  });
}
