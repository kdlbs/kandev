"use client";

import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { Combobox, type ComboboxOption } from "@/components/combobox";
import { useAppStore } from "@/components/state-provider";
import { useAgentProfileOptions } from "@/components/task-create-dialog-options";
import type { WorkflowMovePreviewStepAgent } from "@/lib/api";
import type { ExecutorProfile } from "@/lib/types/http";
import type { AppState } from "@/lib/state/store";
import { useCompatibleAgentProfiles } from "@/hooks/domains/session/use-compatible-agent-profiles";
import { cn } from "@/lib/utils";
import { resolveLatestTaskProjection } from "./task-page-content-helpers";

export const WORKFLOW_DEFAULT_AGENT_VALUE = "__workflow_default__";

export type WorkflowStepAgentDraftValue = string | undefined;

function findTaskProfileId(state: AppState, taskId: string): string | null {
  const task =
    state.taskOverview.byId[taskId] ??
    resolveLatestTaskProjection(taskId, state.kanban.tasks, state.kanbanMulti.snapshots);
  return task?.primaryExecutorProfileId ?? null;
}

function useTaskExecutorProfile(taskId: string): ExecutorProfile | null {
  const executorProfileId = useAppStore((state) => findTaskProfileId(state, taskId));
  return useAppStore((state) => {
    if (!executorProfileId) return null;
    const profiles = state.executors.items.flatMap((executor) => executor.profiles ?? []);
    return profiles.find((profile) => profile.id === executorProfileId) ?? null;
  });
}

function useTaskAgentProfiles(taskId: string) {
  const executorProfile = useTaskExecutorProfile(taskId);
  const profiles = useAppStore((state) => state.agentProfiles.items);
  const compatible = useCompatibleAgentProfiles(profiles, executorProfile);
  const options = useAgentProfileOptions(compatible);
  return { profiles, compatible, options };
}

function selectedDraftProfileId(
  draftValue: WorkflowStepAgentDraftValue,
  stepAgent: WorkflowMovePreviewStepAgent,
): string | null {
  if (draftValue === undefined) {
    return stepAgent.has_saved_choice ? (stepAgent.effective_profile_id ?? null) : null;
  }
  if (draftValue === "") return null;
  return draftValue;
}

function profileDisplayName(label: string): string {
  const parts = label.split(" \u2022 ");
  return parts[1] ?? parts[0] ?? label;
}

function buildProfileLabelMap(
  profiles: ReturnType<typeof useTaskAgentProfiles>["profiles"],
  compatible: ReturnType<typeof useTaskAgentProfiles>["compatible"],
): Map<string, string> {
  const map = new Map<string, string>();
  for (const profile of profiles) map.set(profile.id, profileDisplayName(profile.label));
  for (const profile of compatible) map.set(profile.id, profileDisplayName(profile.label));
  return map;
}

function selectedProfileUnavailable(
  selectedProfileId: string | null,
  compatible: ReturnType<typeof useTaskAgentProfiles>["compatible"],
): boolean {
  return Boolean(
    selectedProfileId && !compatible.some((profile) => profile.id === selectedProfileId),
  );
}

function savedChoiceMatchesBaseline(
  draftValue: WorkflowStepAgentDraftValue,
  stepAgent: WorkflowMovePreviewStepAgent,
  baselineId: string,
): boolean {
  if (draftValue !== undefined || !stepAgent.has_saved_choice || !baselineId) return false;
  return stepAgent.effective_profile_id === baselineId;
}

function showTaskOnlyChoice(
  selectedProfileId: string | null,
  draftValue: WorkflowStepAgentDraftValue,
  stepAgent: WorkflowMovePreviewStepAgent,
): boolean {
  if (selectedProfileId === null) return false;
  return draftValue !== undefined || Boolean(stepAgent.has_saved_choice);
}

function buildAgentOptions(args: {
  options: ReturnType<typeof useTaskAgentProfiles>["options"];
  labels: Map<string, string>;
  baselineId: string;
  baselineLabel: string;
  savedMatchesBaseline: boolean;
  selectedProfileId: string | null;
  workflowDefaultLabel: string;
}): ComboboxOption[] {
  const mapped = args.options.map(
    (option) =>
      ({
        ...option,
        disabled: false,
        // The closed picker reads like its Workflow default item: a name only.
        renderTriggerLabel: () => (
          <span className="truncate">{args.labels.get(option.value) ?? option.label}</span>
        ),
      }) satisfies ComboboxOption,
  );
  const filtered = mapped.filter((option) => {
    if (!args.baselineId || option.value !== args.baselineId) return true;
    return args.savedMatchesBaseline || option.value === args.selectedProfileId;
  });
  const visible: ComboboxOption[] = [
    { value: WORKFLOW_DEFAULT_AGENT_VALUE, label: args.workflowDefaultLabel },
    ...filtered,
  ];
  if (
    args.selectedProfileId &&
    !visible.some((option) => option.value === args.selectedProfileId)
  ) {
    visible.push({
      value: args.selectedProfileId,
      label: args.labels.get(args.selectedProfileId) ?? args.selectedProfileId,
      disabled: true,
    });
  }
  return visible;
}

function stepAgentValueChangeHandler(
  hasSavedChoice: boolean,
  onDraftValueChange: (value: WorkflowStepAgentDraftValue) => void,
) {
  return (value: string) => {
    if (!value) return;
    if (value === WORKFLOW_DEFAULT_AGENT_VALUE) {
      onDraftValueChange(hasSavedChoice ? "" : undefined);
      return;
    }
    onDraftValueChange(value);
  };
}

function profileLabelFor(profileId: string, labels: Map<string, string>) {
  if (!profileId) return "";
  return labels.get(profileId) ?? profileId;
}

function workflowDefaultLabelFor(t: ReturnType<typeof useTranslation>["t"], baselineLabel: string) {
  return baselineLabel
    ? t("task:workflowMoveAgentWorkflowDefault", { agent: baselineLabel })
    : t("task:workflowMoveAgentWorkflowDefaultNoBaseline");
}

export type WorkflowStepAgentFieldProps = {
  taskId: string;
  stepAgent: WorkflowMovePreviewStepAgent;
  draftValue: WorkflowStepAgentDraftValue;
  onDraftValueChange: (value: WorkflowStepAgentDraftValue) => void;
  isTouchSurface: boolean;
  disabled?: boolean;
  /** The server refused the drafted agent for this task. */
  rejected?: boolean;
  onPickerOpenChange?: (open: boolean) => void;
};

/**
 * The task-only agent chooser shared by every move-options surface. Its value
 * keeps three request states distinct: undefined (untouched), "" (reset to
 * Workflow default), or a concrete profile id (choose).
 */
export function WorkflowStepAgentField({
  taskId,
  stepAgent,
  draftValue,
  onDraftValueChange,
  isTouchSurface,
  disabled = false,
  rejected = false,
  onPickerOpenChange,
}: WorkflowStepAgentFieldProps) {
  const { t } = useTranslation();
  const { profiles, compatible, options } = useTaskAgentProfiles(taskId);
  const labels = useMemo(() => buildProfileLabelMap(profiles, compatible), [profiles, compatible]);
  const baselineId = (stepAgent.baseline_profile_id ?? "").trim();
  const baselineLabel = profileLabelFor(baselineId, labels);
  const savedMatchesBaseline = savedChoiceMatchesBaseline(draftValue, stepAgent, baselineId);
  const selectedProfileId = selectedDraftProfileId(draftValue, stepAgent);
  const workflowDefaultLabel = workflowDefaultLabelFor(t, baselineLabel);
  const profileOptions = useMemo(
    () =>
      buildAgentOptions({
        options,
        labels,
        baselineId,
        baselineLabel,
        savedMatchesBaseline,
        selectedProfileId,
        workflowDefaultLabel,
      }),
    [
      options,
      labels,
      baselineId,
      baselineLabel,
      savedMatchesBaseline,
      selectedProfileId,
      workflowDefaultLabel,
    ],
  );
  const selectedLabel = profileLabelFor(selectedProfileId ?? "", labels);
  const unavailable = Boolean(
    selectedLabel && (rejected || selectedProfileUnavailable(selectedProfileId, compatible)),
  );
  const showTaskOnly = showTaskOnlyChoice(selectedProfileId, draftValue, stepAgent);

  return (
    <div className="grid min-w-0 gap-1.5">
      <span className="font-medium">{t("task:workflowMoveAgentLabel")}</span>
      <Combobox
        options={profileOptions}
        value={selectedProfileId ?? WORKFLOW_DEFAULT_AGENT_VALUE}
        onValueChange={stepAgentValueChangeHandler(stepAgent.has_saved_choice, onDraftValueChange)}
        ariaLabel={t("task:workflowMoveAgentLabel")}
        ariaDescribedBy={unavailable ? "workflow-step-agent-unavailable" : undefined}
        searchPlaceholder={t("task:searchAgents")}
        emptyMessage={t("task:noAgentFound")}
        disabled={disabled}
        touchTarget={isTouchSurface}
        triggerClassName={cn(
          "w-full overflow-hidden border border-input bg-background hover:bg-secondary/50 dark:hover:bg-secondary/50",
          isTouchSurface ? "h-11 text-base" : "h-7",
          unavailable && "border-destructive/60",
        )}
        testId="workflow-step-agent-picker"
        dropdownTestId="workflow-step-agent-picker-list"
        popoverPortal
        onOpenChange={onPickerOpenChange}
      />
      {unavailable && (
        <p id="workflow-step-agent-unavailable" role="alert" className="text-destructive">
          {t("task:workflowMoveAgentUnavailable", { agent: selectedLabel })}
        </p>
      )}
      {showTaskOnly && !unavailable && (
        <span className={cn("text-muted-foreground", !isTouchSurface && "text-[11px]")}>
          {t("task:workflowMoveAgentOnlyThisTask")}
        </span>
      )}
    </div>
  );
}
