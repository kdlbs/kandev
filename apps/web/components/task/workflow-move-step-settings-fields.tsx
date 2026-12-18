"use client";

import { useId, type ReactNode } from "react";
import { IconArrowBackUp } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import type { WorkflowMovePreviewToggle } from "@/lib/api/domains/kanban-api";
import { cn } from "@/lib/utils";
import { stepSettingsToggleValue } from "./workflow-move-step-settings-model";

// Select needs a non-empty value for "keep the step's own setting".
export const STEP_DEFAULT_VALUE = "__step_default__"; // i18n-exempt: select sentinel value
const TOGGLE_ON = "on"; // i18n-exempt: toggle value
const TOGGLE_OFF = "off"; // i18n-exempt: toggle value

/** Amber marks a control whose value differs from its default. */
export const CHANGED_TEXT_CLASS = "text-amber-600 dark:text-amber-400";

/** How a field shows that it differs from its default and returns to it. */
export type FieldChange = {
  changed: boolean;
  onReset: () => void;
  resetTestId: string;
  isTouchSurface: boolean;
};

/**
 * A labelled field whose control is named by the visible label. A changed
 * field is amber and offers a reset to its default.
 */
export function Field({
  label,
  change,
  action,
  hint,
  children,
}: {
  label: string;
  change: FieldChange;
  /** Shown beside the label while the field is unchanged. */
  action?: ReactNode;
  hint?: string;
  children: (labelId: string) => ReactNode;
}) {
  const labelId = useId();
  return (
    <div data-changed={String(change.changed)} className="grid min-w-0 gap-1.5">
      <div className="flex min-h-6 items-center justify-between gap-2">
        <span id={labelId} className={cn("font-medium", change.changed && CHANGED_TEXT_CLASS)}>
          {label}
        </span>
        {change.changed ? <ResetButton change={change} /> : action}
      </div>
      <div className={cn("min-w-0 rounded-md", change.changed && "ring-1 ring-amber-500/60")}>
        {children(labelId)}
      </div>
      {hint && <p className="text-muted-foreground text-xs">{hint}</p>}
    </div>
  );
}

function ResetButton({ change }: { change: FieldChange }) {
  const { t } = useTranslation();
  const label = t("task:workflowMoveUseStepDefault");
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon-sm"
      className={cn("cursor-pointer", CHANGED_TEXT_CLASS, change.isTouchSurface && "size-11")}
      aria-label={label}
      title={label}
      onClick={change.onReset}
      data-testid={change.resetTestId}
    >
      <IconArrowBackUp />
    </Button>
  );
}

/**
 * Select value for a field that opens on its default: the user's change, else
 * the default when the list offers it, else the step-default sentinel.
 */
export function selectValue(value: string, defaultValue: string | undefined, offered: string[]) {
  if (value) return value;
  return defaultValue && offered.includes(defaultValue) ? defaultValue : STEP_DEFAULT_VALUE;
}

/** Choosing the default, or the step-default sentinel, clears the change. */
export function selectChange(next: string, defaultValue: string | undefined) {
  return next === STEP_DEFAULT_VALUE || next === defaultValue ? "" : next;
}

function toggleState(value: boolean | undefined, fallback: WorkflowMovePreviewToggle | undefined) {
  const effective = value ?? (fallback?.known ? fallback.enabled : undefined);
  if (effective === undefined) return "";
  return effective ? TOGGLE_ON : TOGGLE_OFF;
}

/**
 * An On/Off choice that opens on the predicted default. Choosing the default
 * clears the change; an unknown default reads as the step default.
 */
export function ToggleField({
  label,
  testId,
  value,
  fallback,
  hint,
  isTouchSurface,
  onChange,
}: {
  label: string;
  testId: string;
  value: boolean | undefined;
  fallback: WorkflowMovePreviewToggle | undefined;
  hint?: string;
  isTouchSurface: boolean;
  onChange: (value: boolean | undefined) => void;
}) {
  const { t } = useTranslation();
  const unknown = !fallback?.known && (
    <span className="text-muted-foreground text-xs">{t("task:workflowMoveStepDefault")}</span>
  );
  const change: FieldChange = {
    changed: value !== undefined,
    onReset: () => onChange(undefined),
    resetTestId: `${testId}-reset`,
    isTouchSurface,
  };
  return (
    <Field label={label} change={change} action={unknown} hint={hint}>
      {(labelId) => (
        <ToggleGroup
          type="single"
          variant="outline"
          size="sm"
          value={toggleState(value, fallback)}
          className="w-full"
          aria-labelledby={labelId}
          data-testid={testId}
          onValueChange={(next) =>
            next && onChange(stepSettingsToggleValue(next === TOGGLE_ON, fallback))
          }
        >
          {[TOGGLE_ON, TOGGLE_OFF].map((state) => (
            <ToggleGroupItem
              key={state}
              value={state}
              data-testid={`${testId}-${state}`}
              className={cn("flex-1 cursor-pointer", isTouchSurface && "min-h-11")}
            >
              {state === TOGGLE_ON ? t("task:workflowMoveTriOn") : t("task:workflowMoveTriOff")}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
      )}
    </Field>
  );
}
