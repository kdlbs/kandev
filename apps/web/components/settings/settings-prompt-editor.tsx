"use client";

import type { ReactNode } from "react";
import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { useCustomPrompts } from "@/hooks/domains/settings/use-custom-prompts";
import {
  computeEditorHeight,
  ScriptEditor,
} from "@/components/settings/profile-edit/script-editor";
import { PromptEditorResizeHandle, usePromptEditorHeight } from "./prompt-editor-resize";
import type { ScriptPlaceholder } from "@/components/settings/profile-edit/script-editor-completions";

const EMPTY_EXCLUDED_PROMPT_IDS: string[] = [];

export type SettingsPromptEditorProps = {
  value: string;
  onChange: (value: string) => void;
  placeholders?: ScriptPlaceholder[];
  promptReferences?: boolean;
  excludedPromptIds?: string[];
  language?: "markdown" | "plaintext";
  height?: string | number;
  minLines?: number;
  readOnly?: boolean;
  tabFocusMode?: boolean;
  ariaLabel?: string;
  testId?: string;
  isDirty?: boolean;
  dirtyLevel?: "field" | "container";
  help?: ReactNode;
  inlineHint?: boolean;
  /** Fit the height to the rendered content and let the user drag it. */
  resizable?: boolean;
  autoFocus?: boolean;
};

function completionHint(
  t: (key: string, options?: Record<string, string>) => string,
  hasPlaceholders: boolean,
  hasPromptReferences: boolean,
) {
  if (hasPlaceholders && hasPromptReferences) {
    return t("settings:promptEditorBothHint", { placeholder: "{{", mention: "@" });
  }
  if (hasPlaceholders) {
    return t("settings:promptEditorPlaceholderHint", { placeholder: "{{" });
  }
  if (hasPromptReferences) {
    return t("settings:promptEditorPromptReferenceHint", { mention: "@" });
  }
  return null;
}

type ResolvedPromptEditorOptions = {
  placeholders: ScriptPlaceholder[];
  promptReferences: boolean;
  excludedPromptIds: string[];
  language: "markdown" | "plaintext";
  height?: string | number;
  minLines: number;
  readOnly: boolean;
  tabFocusMode?: boolean;
  testId?: string;
  isDirty?: boolean;
  dirtyLevel: "field" | "container";
  help?: ReactNode;
  inlineHint: boolean;
  resizable: boolean;
  frameClassName: string;
};

function resolvePromptEditorOptions(props: SettingsPromptEditorProps): ResolvedPromptEditorOptions {
  const placeholders = props.placeholders ?? [];
  const readOnly = props.readOnly ?? false;
  return {
    placeholders,
    promptReferences: props.promptReferences ?? false,
    excludedPromptIds: props.excludedPromptIds ?? EMPTY_EXCLUDED_PROMPT_IDS,
    language: props.language ?? "markdown",
    height: props.height,
    minLines: props.minLines ?? 3,
    readOnly,
    tabFocusMode: props.tabFocusMode,
    testId: props.testId,
    isDirty: props.isDirty,
    dirtyLevel: props.dirtyLevel ?? "container",
    help: props.help,
    inlineHint: props.inlineHint ?? false,
    resizable: props.resizable ?? false,
    frameClassName: cn(
      "rounded-md border border-border overflow-hidden",
      readOnly && "border-dashed",
    ),
  };
}

export function SettingsPromptEditor(props: SettingsPromptEditorProps) {
  const { t } = useTranslation();
  const options = resolvePromptEditorOptions(props);
  const mentionPrompts = usePromptMentionPrompts(
    options.promptReferences,
    options.excludedPromptIds,
  );
  const hint = completionHint(t, options.placeholders.length > 0, options.promptReferences);
  const fitted = usePromptEditorHeight();
  const fixedHeight = options.height ?? computeEditorHeight(props.value, options.minLines);

  return (
    <div
      className="settings-prompt-editor space-y-1.5"
      data-read-only={options.readOnly || undefined}
      data-settings-dirty={options.isDirty}
      data-settings-dirty-level={options.dirtyLevel}
    >
      <div id={options.testId} className={options.frameClassName} data-testid={options.testId}>
        <ScriptEditor
          value={props.value}
          onChange={props.onChange}
          language={options.language}
          height={options.resizable ? fitted.height : fixedHeight}
          onContentHeightChange={options.resizable ? fitted.setContentHeight : undefined}
          lineNumbers="off"
          placeholders={options.placeholders}
          mentionPrompts={options.promptReferences ? mentionPrompts : undefined}
          readOnly={options.readOnly}
          tabFocusMode={options.tabFocusMode}
          ariaLabel={props.ariaLabel ?? t("settings:promptEditorAriaLabel")}
          testId={options.testId ? `${options.testId}-editor` : undefined}
          autoFocus={props.autoFocus}
        />
        {options.inlineHint && <InlineCompletionHint hint={hint} />}
        {options.resizable && (
          <PromptEditorResizeHandle
            height={fitted.height}
            maxHeight={fitted.maxHeight}
            onResize={fitted.resize}
            onReset={fitted.reset}
          />
        )}
      </div>
      {!options.inlineHint && <PromptCompletionHint hint={hint} />}
      {options.help}
    </div>
  );
}

function usePromptMentionPrompts(promptReferences: boolean, excludedPromptIds: string[]) {
  const { prompts, loaded, loading } = useCustomPrompts({ enabled: promptReferences });
  const excludedIds = useMemo(() => new Set(excludedPromptIds), [excludedPromptIds]);
  return useMemo(() => {
    if (!loaded || loading) return [];
    return prompts.filter((prompt) => !excludedIds.has(prompt.id));
  }, [excludedIds, loaded, loading, prompts]);
}

function PromptCompletionHint({ hint }: { hint: string | null }) {
  if (!hint) return null;
  return <p className="text-[11px] text-muted-foreground/60">{hint}</p>;
}

function InlineCompletionHint({ hint }: { hint: string | null }) {
  if (!hint) return null;
  return (
    <p className="border-t border-border/50 px-3 py-2 text-xs text-muted-foreground/75">{hint}</p>
  );
}
