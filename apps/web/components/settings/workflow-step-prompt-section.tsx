"use client";

import type { WorkflowStep } from "@/lib/types/http";
import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown } from "@tabler/icons-react";
import { Label } from "@kandev/ui/label";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { SettingsPromptEditor } from "./settings-prompt-editor";
import { stepPromptPlaceholders, PROMPT_TEMPLATES } from "./workflow-pipeline-editor-helpers";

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
  const applyTemplate = (template: (typeof PROMPT_TEMPLATES)[number]) => {
    if (readOnly) return;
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
        {!readOnly && (
          <>
            <div className="hidden items-center gap-1.5 sm:flex">
              <span className="text-xs text-primary/80">{t("workflows:stepTemplates")}</span>
              {PROMPT_TEMPLATES.map((template) => (
                <button
                  key={template.labelKey}
                  type="button"
                  onClick={() => applyTemplate(template)}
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
                    className="inline-flex min-h-7 cursor-pointer items-center gap-1 rounded-md px-1 text-[13px] font-medium text-primary"
                  >
                    {t("workflows:stepTemplates")}
                    <IconChevronDown className="size-3.5" aria-hidden="true" />
                  </button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {PROMPT_TEMPLATES.map((template) => (
                    <DropdownMenuItem
                      key={template.labelKey}
                      onSelect={() => applyTemplate(template)}
                    >
                      {t(template.labelKey)}
                    </DropdownMenuItem>
                  ))}
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          </>
        )}
      </div>
      <SettingsPromptEditor
        value={localPrompt}
        onChange={(value) => {
          if (readOnly) return;
          onLocalPromptChange(value);
          debouncedUpdatePrompt(value);
        }}
        language="markdown"
        readOnly={readOnly}
        placeholders={placeholders}
        promptReferences
        testId={`workflow-step-prompt-${step.id}`}
        isDirty={!savedStep || localPrompt !== (savedStep.prompt ?? "")}
        dirtyLevel="container"
        inlineHint
        minHeight={100}
      />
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
