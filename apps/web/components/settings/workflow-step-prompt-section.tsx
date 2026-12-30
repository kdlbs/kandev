"use client";

import type { WorkflowStep } from "@/lib/types/http";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconPlus } from "@tabler/icons-react";
import { Label } from "@kandev/ui/label";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { SettingsPromptEditor } from "./settings-prompt-editor";
import { stepPromptPlaceholders, PROMPT_TEMPLATES } from "./workflow-pipeline-editor-helpers";

type PromptTemplate = (typeof PROMPT_TEMPLATES)[number];

/** Buttons beside the label, or one menu on narrow screens. */
function PromptTemplates({ onApply }: { onApply: (template: PromptTemplate) => void }) {
  const { t } = useTranslation();
  return (
    <>
      <div className="hidden items-center gap-1.5 sm:flex">
        <span className="text-xs text-primary/80">{t("workflows:stepTemplates")}</span>
        {PROMPT_TEMPLATES.map((template) => (
          <button
            key={template.labelKey}
            type="button"
            onClick={() => onApply(template)}
            className="h-7 cursor-pointer rounded-md border border-border/80 bg-muted/30 px-2 text-xs text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
          >
            {t(template.labelKey)}
          </button>
        ))}
      </div>
      <div className="sm:hidden">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              type="button"
              className="inline-flex min-h-11 cursor-pointer items-center gap-1 rounded-md px-1 text-[13px] font-medium text-primary"
            >
              {t("workflows:stepTemplates")}
              <IconChevronDown className="size-3.5" aria-hidden="true" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {PROMPT_TEMPLATES.map((template) => (
              <DropdownMenuItem key={template.labelKey} onSelect={() => onApply(template)}>
                {t(template.labelKey)}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </>
  );
}

/** Stands in for the editor while the step has no instructions. */
function EmptyInstructions({
  stepId,
  readOnly,
  dirty,
  onOpen,
}: {
  stepId: string;
  readOnly: boolean;
  dirty: boolean;
  onOpen: () => void;
}) {
  const { t } = useTranslation();
  return (
    <button
      type="button"
      className="flex min-h-11 w-full cursor-pointer flex-wrap items-center gap-x-2 gap-y-0.5 rounded-md border border-dashed border-border px-3 py-2 text-left text-sm text-muted-foreground hover:border-primary/50 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-default disabled:hover:border-border disabled:hover:text-muted-foreground"
      disabled={readOnly}
      onClick={onOpen}
      data-settings-dirty={dirty}
      data-testid={`${stepId}-instructions-add`}
    >
      {!readOnly && <IconPlus className="size-4 shrink-0" aria-hidden="true" />}
      <span className="font-medium">
        {t(readOnly ? "workflows:stepInstructionsNone" : "workflows:stepInstructionsAdd")}
      </span>
      <span className="text-xs">{t("workflows:stepInstructionsEmptyHint")}</span>
    </button>
  );
}

export function StepPromptSection({
  step,
  savedStep,
  localPrompt,
  onLocalPromptChange,
  debouncedUpdatePrompt,
  readOnly,
}: {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  localPrompt: string;
  onLocalPromptChange: (prompt: string) => void;
  debouncedUpdatePrompt: (prompt: string) => void;
  readOnly: boolean;
}) {
  const { t } = useTranslation();
  const placeholders = useMemo(() => stepPromptPlaceholders(t), [t]);
  // Once open, the editor stays open even if the author clears it.
  const [opened, setOpened] = useState(false);
  const showEditor = opened || localPrompt !== "";
  const dirty = !savedStep || localPrompt !== (savedStep.prompt ?? "");
  const applyTemplate = (template: PromptTemplate) => {
    if (readOnly) return;
    setOpened(true);
    onLocalPromptChange(template.prompt);
    debouncedUpdatePrompt(template.prompt);
  };
  return (
    <div className="space-y-2" data-testid="workflow-step-prompt-section">
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
        <Label
          htmlFor={`${step.id}-prompt`}
          className="text-[13px] font-medium text-muted-foreground"
          title={t("workflows:stepPromptHelp", { taskPrompt: "{{task_prompt}}" })}
        >
          {t("workflows:stepInstructions")}
        </Label>
        {!readOnly && <PromptTemplates onApply={applyTemplate} />}
      </div>
      {showEditor ? (
        <SettingsPromptEditor
          value={localPrompt}
          onChange={(value) => {
            if (readOnly) return;
            setOpened(true);
            onLocalPromptChange(value);
            debouncedUpdatePrompt(value);
          }}
          language="markdown"
          readOnly={readOnly}
          placeholders={placeholders}
          promptReferences
          testId={`workflow-step-prompt-${step.id}`}
          isDirty={dirty}
          dirtyLevel="container"
          inlineHint
          resizable
          autoFocus={opened && localPrompt === ""}
        />
      ) : (
        <EmptyInstructions
          stepId={step.id}
          readOnly={readOnly}
          dirty={dirty}
          onOpen={() => setOpened(true)}
        />
      )}
      <span className="sr-only">
        {t("workflows:stepPromptHint")}.{" "}
        {t("workflows:stepPromptUsageHint", {
          open: "{{",
          taskPrompt: "{{task_prompt}}",
        })}
      </span>
    </div>
  );
}
