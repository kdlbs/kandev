"use client";

import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconDotsVertical, IconPencil, IconTrash } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger } from "@kandev/ui/select";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import type { WorkflowStep } from "@/lib/types/http";
import { cn } from "@/lib/utils";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { isWorkflowStepValueDirty } from "./workflow-dirty-state";
import { STEP_COLORS } from "./workflow-pipeline-editor-helpers";
import { settingsControlClassName } from "./settings-control";

type StepConfigHeaderProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  localName: string;
  onLocalNameChange: (name: string) => void;
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  onRemove: () => void;
  readOnly: boolean;
  debouncedUpdateName: (name: string) => void;
};

type StepConfigHeaderControlProps = StepConfigHeaderProps & { isTouchPointer: boolean };

function StepColorControl({
  step,
  savedStep,
  onUpdate,
  readOnly,
  isTouchPointer,
}: Pick<
  StepConfigHeaderControlProps,
  "step" | "savedStep" | "onUpdate" | "readOnly" | "isTouchPointer"
>) {
  const { t } = useTranslation();
  return (
    <Select
      value={step.color}
      onValueChange={(value) => {
        if (!readOnly) onUpdate({ color: value });
      }}
      disabled={readOnly}
    >
      <SelectTrigger
        aria-label={t("workflows:color")}
        className={cn(
          "shrink-0 justify-center gap-0 rounded-md border-0 bg-transparent p-0 shadow-none hover:bg-muted/60 focus-visible:ring-2 [&>svg]:hidden",
          isTouchPointer ? "size-11" : "size-8",
        )}
        data-settings-dirty={isWorkflowStepValueDirty(step, savedStep, (item) => item.color)}
      >
        <span
          className={cn("size-[11px] shrink-0 rounded-full bg-slate-500", step.color)}
          aria-hidden="true"
        />
      </SelectTrigger>
      <SelectContent position="popper" side="bottom" align="start">
        {STEP_COLORS.map((color) => (
          <SelectItem key={color.value} value={color.value}>
            <div className="flex items-center gap-2">
              <span className={cn("size-3 rounded-full", color.value)} aria-hidden="true" />
              {t(color.labelKey)}
            </div>
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function StepNameEditor({
  step,
  savedStep,
  localName,
  onLocalNameChange,
  readOnly,
  debouncedUpdateName,
  editing,
  onEditingChange,
  isTouchPointer,
}: Pick<
  StepConfigHeaderControlProps,
  | "step"
  | "savedStep"
  | "localName"
  | "onLocalNameChange"
  | "readOnly"
  | "debouncedUpdateName"
  | "isTouchPointer"
> & { editing: boolean; onEditingChange: (editing: boolean) => void }) {
  const { t } = useTranslation();
  const inputRef = useRef<HTMLInputElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const commit = () => {
    const name = localName.trim();
    if (name && name !== step.name) debouncedUpdateName(name);
    onEditingChange(false);
  };

  if (editing) {
    return (
      <Input
        ref={inputRef}
        id={`${step.id}-name`}
        autoFocus
        value={localName}
        onChange={(event) => {
          onLocalNameChange(event.target.value);
          debouncedUpdateName(event.target.value);
        }}
        onBlur={commit}
        onKeyDown={(event) => {
          if (event.key === "Enter") {
            event.preventDefault();
            inputRef.current?.blur();
            requestAnimationFrame(() => triggerRef.current?.focus({ preventScroll: true }));
          }
          if (event.key === "Escape") {
            onLocalNameChange(step.name);
            debouncedUpdateName(step.name);
            onEditingChange(false);
            requestAnimationFrame(() => triggerRef.current?.focus({ preventScroll: true }));
          }
        }}
        placeholder={t("workflows:stepNamePlaceholder")}
        disabled={readOnly}
        className={settingsControlClassName(
          cn(
            "min-w-0 max-w-[240px] flex-1 text-base font-semibold",
            isTouchPointer ? "h-11" : "h-8",
          ),
        )}
        data-settings-dirty={!savedStep || localName !== savedStep.name}
      />
    );
  }

  return (
    <div className="flex min-w-0 flex-1">
      <button
        ref={triggerRef}
        type="button"
        className={cn(
          "min-w-0 max-w-full cursor-text break-words rounded-md px-1.5 text-left text-[15px] font-semibold leading-tight enabled:hover:bg-muted/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-default sm:text-base",
          isTouchPointer ? "min-h-11" : "min-h-8",
        )}
        aria-label={t("workflows:renameStep", { stepName: localName })}
        title={readOnly ? undefined : t("common:rename")}
        disabled={readOnly}
        onClick={() => onEditingChange(true)}
        data-testid="workflow-step-name"
      >
        {localName}
      </button>
    </div>
  );
}

function StartStepControl({
  step,
  savedStep,
  onUpdate,
  readOnly,
}: Pick<StepConfigHeaderProps, "step" | "savedStep" | "onUpdate" | "readOnly">) {
  const { t } = useTranslation();
  const id = `${step.id}-start-step`;
  return (
    <label
      htmlFor={id}
      title={t("workflows:startStepHelp")}
      className="flex shrink-0 cursor-pointer items-center gap-2 text-[13px] max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
    >
      <Checkbox
        id={id}
        checked={step.is_start_step === true}
        onCheckedChange={(checked) => onUpdate({ is_start_step: checked === true })}
        disabled={readOnly}
        data-settings-dirty={isWorkflowStepValueDirty(
          step,
          savedStep,
          (item) => item.is_start_step ?? false,
        )}
      />
      {t("workflows:startStep")}
    </label>
  );
}

function StepActionsMenu({
  onRemove,
  onRename,
  readOnly,
  isTouchPointer,
}: Pick<StepConfigHeaderControlProps, "onRemove" | "readOnly" | "isTouchPointer"> & {
  onRename: () => void;
}) {
  const { t } = useTranslation();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className={cn("shrink-0", isTouchPointer ? "size-11" : "size-8")}
          aria-label={t("workflows:stepActions")}
          disabled={readOnly}
          data-testid="workflow-step-actions"
        >
          <IconDotsVertical className="size-4" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem onSelect={onRename}>
          <IconPencil className="size-4" aria-hidden="true" />
          {t("common:rename")}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem className="text-destructive" onSelect={onRemove}>
          <IconTrash className="size-4" aria-hidden="true" />
          {t("workflows:deleteStep")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function StepConfigHeader({
  step,
  savedStep,
  localName,
  onLocalNameChange,
  onUpdate,
  onRemove,
  readOnly,
  debouncedUpdateName,
}: StepConfigHeaderProps) {
  const { isMobile, isTablet } = useResponsiveBreakpoint();
  const isTouchPointer = isMobile || isTablet;
  const [editingName, setEditingName] = useState(false);
  return (
    <div className="flex min-h-14 min-w-0 items-center gap-1.5 border-b border-border px-2 py-1.5 sm:gap-2 sm:px-3.5">
      <StepColorControl
        step={step}
        savedStep={savedStep}
        onUpdate={onUpdate}
        readOnly={readOnly}
        isTouchPointer={isTouchPointer}
      />
      <StepNameEditor
        step={step}
        savedStep={savedStep}
        localName={localName}
        onLocalNameChange={onLocalNameChange}
        readOnly={readOnly}
        debouncedUpdateName={debouncedUpdateName}
        editing={editingName}
        onEditingChange={setEditingName}
        isTouchPointer={isTouchPointer}
      />
      {editingName && <span className="flex-1 max-sm:hidden" />}
      <StartStepControl step={step} savedStep={savedStep} onUpdate={onUpdate} readOnly={readOnly} />
      <StepActionsMenu
        onRemove={onRemove}
        onRename={() => setEditingName(true)}
        readOnly={readOnly}
        isTouchPointer={isTouchPointer}
      />
    </div>
  );
}
