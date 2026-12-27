"use client";

import { useLayoutEffect, useRef, useState } from "react";
import { cn } from "@kandev/ui/lib/utils";
import { PanelHeaderBar } from "./panel-primitives";
import { TaskPlanRevisions } from "./task-plan-revisions";
import { getPlanToolbarImplementState } from "./task-plan-implement";
import { ImplementPlanButton } from "./chat/implement-plan-button";
import { PlanDownloadButton } from "./plan-download-button";
import { useAppStore } from "@/components/state-provider";
import { usePlanActions } from "@/hooks/domains/kanban/use-plan-actions";
import type { TaskPlan, TaskPlanRevision } from "@/lib/types/http";

type PlanPanelHeaderProps = {
  taskId: string;
  plan: TaskPlan | null;
  draftContent: string;
  hasUnsavedChanges: boolean;
  activeSessionId: string | null;
  revisions: TaskPlanRevision[];
  isLoadingRevisions: boolean;
  isSaving: boolean;
  isAgentBusy: boolean;
  /** The guarded `attemptSave` wrapper (not the raw `savePlan`), so an
   * Implement-triggered save participates in the same autosave-suppression
   * bookkeeping as the autosave timer and the Ctrl/Cmd+S shortcut. */
  attemptSave: (content: string, title?: string) => Promise<TaskPlan | null>;
  onOpenRevisions: () => void;
  onRevert: (id: string) => Promise<TaskPlanRevision | null>;
  loadRevisionContent: (revisionId: string) => Promise<string>;
  previewRevisionId: string | null;
  setPreviewRevision: (revisionId: string | null) => void;
  comparePair: [string | null, string | null];
  toggleCompareSelection: (revisionId: string) => void;
  clearComparePair: () => void;
};

// Header bar lives only to host plan actions. The plan title is already shown
// by the dockview/mobile tab above the panel, so we don't repeat it here.
export function PlanPanelHeader({
  taskId,
  plan,
  draftContent,
  hasUnsavedChanges,
  activeSessionId,
  revisions,
  isLoadingRevisions,
  isSaving,
  isAgentBusy,
  attemptSave,
  onOpenRevisions,
  onRevert,
  loadRevisionContent,
  previewRevisionId,
  setPreviewRevision,
  comparePair,
  toggleCompareSelection,
  clearComparePair,
}: PlanPanelHeaderProps) {
  const [isImplementing, setIsImplementing] = useState(false);
  const { implementPlan, generation } = usePanelImplementation(taskId, activeSessionId);
  const implementState = getPlanToolbarImplementState({ draftContent, plan });
  const implementDisabled =
    implementState.disabled || isSaving || isImplementing || isAgentBusy || !activeSessionId;
  async function handleImplement(fresh: boolean) {
    if (implementDisabled || !implementPlan) return;
    const started = generation.current;
    setIsImplementing(true);
    try {
      const savedPlan =
        hasUnsavedChanges || !plan ? await attemptSave(draftContent, plan?.title) : plan;
      if (!savedPlan || started !== generation.current) return;
      const savedState = getPlanToolbarImplementState({
        draftContent: savedPlan.content,
        plan: savedPlan,
      });
      if (!savedState.visible || savedState.disabled) {
        return;
      }
      await implementPlan(fresh);
    } finally {
      setIsImplementing(false);
    }
  }

  return (
    <PanelHeaderBar>
      <div
        className={cn(
          "ms-auto flex min-w-0 scroll-px-0.5 items-center gap-1.5 overflow-x-auto overflow-y-hidden overscroll-x-contain scrollbar-hide",
          implementState.visible && "max-md:flex-1",
        )}
        onFocus={({ currentTarget, target }) => {
          if (
            currentTarget.scrollWidth > currentTarget.clientWidth &&
            currentTarget.contains(target)
          ) {
            target.scrollIntoView({ block: "nearest", inline: "nearest" });
          }
        }}
      >
        {implementState.visible && (
          <div className="flex shrink-0 max-md:me-auto">
            <ImplementPlanButton
              onClick={handleImplement}
              disabled={implementDisabled}
              disabledReason={implementState.disabledReason}
              framed
              testIds={{
                root: "plan-toolbar-implement-control",
                button: "plan-toolbar-implement-button",
                menuTrigger: "plan-toolbar-implement-menu-trigger",
                freshItem: "plan-toolbar-implement-fresh-menu-item",
              }}
            />
          </div>
        )}
        <PlanDownloadButton draftContent={draftContent} />
        <TaskPlanRevisions
          taskId={taskId}
          revisions={revisions}
          isLoading={isLoadingRevisions}
          isSaving={isSaving}
          onOpen={onOpenRevisions}
          onRevert={onRevert}
          loadRevisionContent={loadRevisionContent}
          previewRevisionId={previewRevisionId}
          setPreviewRevision={setPreviewRevision}
          comparePair={comparePair}
          toggleCompareSelection={toggleCompareSelection}
          clearComparePair={clearComparePair}
        />
      </div>
    </PanelHeaderBar>
  );
}

function usePanelImplementation(taskId: string, activeSessionId: string | null) {
  const planModeEnabled = useAppStore((s) =>
    Boolean(activeSessionId && s.chatInput.planModeBySessionId[activeSessionId]),
  );
  const {
    implementPlanHandler: implementPlan,
    workflowId,
    taskStepId,
    implementationTarget,
    placementResolved,
  } = usePlanActions({
    resolvedSessionId: activeSessionId,
    taskId,
    planModeEnabled,
    fromPanel: true,
  });
  // Retire pending saves when their task, session or workflow route changes.
  const generation = useRef(0);
  useLayoutEffect(
    () => () => {
      generation.current += 1;
    },
    [taskId, activeSessionId, workflowId, taskStepId, implementationTarget, placementResolved],
  );
  return { implementPlan, generation };
}
