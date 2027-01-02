"use client";

import { type ReactNode } from "react";
import {
  IconArchive,
  IconArchiveOff,
  IconArrowRight,
  IconBuildingWarehouse,
  IconFlag,
  IconLoader,
  IconLogicBuffer,
  IconTrash,
} from "@tabler/icons-react";
import {
  stepHasAutoStart,
  TASK_MOVE_MENU_WIDTH,
  type TaskMoveStep,
  type TaskMoveWorkflow,
} from "@/components/task/task-move-context-menu";
import {
  isTaskPriority,
  TASK_PRIORITY_LABEL_KEYS,
  TASK_PRIORITY_TOKENS,
} from "@/lib/tasks/task-priority";
import type { TaskPriority } from "@/lib/types/http";
import { cn } from "@/lib/utils";
import type { PluginIcon, PluginTaskMenuContext } from "@/lib/plugins/types";
import { buildEditMenuEntry } from "./kanban-card-edit-submenu";
import { buildPrimaryPluginEntries } from "./plugins/task-menu-actions";
import { useTranslation } from "react-i18next";
import { t } from "@/lib/i18n";
import { buildSingleTaskWorkflowEntry } from "./kanban-card-single-workflow-entry";
export {
  KanbanCardContextMenuItems,
  KanbanCardDropdownMenuItems,
} from "./kanban-card-menu-entry-renderers";
export { useKanbanCardMoveTargets } from "@/hooks/use-kanban-card-move-targets";

type ItemEntry = {
  kind: "item";
  key: string;
  label: ReactNode;
  icon?: ReactNode;
  leading?: ReactNode;
  trailing?: ReactNode;
  disabled?: boolean;
  destructive?: boolean;
  testId?: string;
  onSelect?: () => void;
};

type SeparatorEntry = { kind: "separator"; key: string };

type SubmenuEntry = {
  kind: "submenu";
  key: string;
  label: ReactNode;
  icon?: ReactNode;
  disabled?: boolean;
  testId?: string;
  className?: string;
  children: KanbanCardMenuEntry[];
  stepTarget?: { workflowId: string; onSelect: (stepId: string) => void };
};

export type KanbanCardMenuEntry = ItemEntry | SeparatorEntry | SubmenuEntry;

export type KanbanCardMenuEntryGroup = {
  key: string;
  entries: readonly KanbanCardMenuEntry[];
};

/** Inserts one separator between each nonempty top-level menu group. */
export function buildGroupedMenuEntries(
  groups: readonly KanbanCardMenuEntryGroup[],
): KanbanCardMenuEntry[] {
  return groups
    .filter((group) => group.entries.length > 0)
    .flatMap((group, index) => {
      const separator: SeparatorEntry = {
        kind: "separator",
        key: `${group.key}-separator`,
      };
      return index === 0 ? [...group.entries] : [separator, ...group.entries];
    });
}

export type KanbanCardMoveTargets = {
  currentWorkflowId: string | null;
  workflowItems: TaskMoveWorkflow[];
  stepsByWorkflowId: Record<string, TaskMoveStep[]>;
};

/** Registry action already bound to this card's immutable task context. */
export type KanbanPluginLinkAction = {
  id: string;
  label: string;
  icon?: PluginIcon;
  disabled?: boolean;
  onSelect: () => void;
};

export type BuildKanbanCardMenuEntriesArgs = {
  currentWorkflowId?: string | null;
  currentStepId?: string | null;
  workflows: TaskMoveWorkflow[];
  stepsByWorkflowId: Record<string, TaskMoveStep[]>;
  /** Disables only move and change-workflow entries while a row-local move runs. */
  moveDisabled?: boolean;
  disabled?: boolean;
  isDeleting?: boolean;
  isArchiving?: boolean;
  isDetaching?: boolean;
  parentTaskId?: string | null;
  /** The task's currently held priority; may be absent, empty or unrecognized. */
  currentPriority?: string | null;
  onSelectPriority?: (priority: TaskPriority) => void;
  onEdit?: () => void;
  onArchive?: () => void;
  onUnarchive?: () => void;
  onDelete?: () => void;
  isUnarchiving?: boolean;
  onDetach?: () => void;
  /** Open the task in the task graph; absent for archived or multi-selection. */
  onShowGraph?: () => void;
  onLinkPullRequest?: () => void;
  onLinkIssue?: () => void;
  onLinkMergeRequest?: () => void;
  onLinkJiraTicket?: () => void;
  onLinkLinearIssue?: () => void;
  onLinkSentryIssue?: () => void;
  pluginLinkActions?: KanbanPluginLinkAction[];
  onMoveToStep?: (stepId: string) => void;
  onChangeWorkflow?: () => void;
  /** Opens the single-task workspace transfer form; never offered for bulk selection. */
  onChangeWorkspace?: () => void;
  onSendToWorkflow?: (workflowId: string, stepId: string) => void;
  isBulkSelection?: boolean;
  /** Defaults to an empty-id context (no visible plugin actions match it in practice). */
  pluginMenuContext?: PluginTaskMenuContext;
  /**
   * Plugin contributions already built from this call's `PluginEntryInputs`.
   * Callers must build them with the same inputs they pass here: the entries
   * carry the disabled state, the edit handler and the menu context, so reusing
   * a set across an input mismatch silently renders one call's plugin entries
   * with another's behaviour. Building them in place is always correct.
   */
  pluginEntries?: CardPluginEntries;
  nativeUnlinkEntries?: KanbanCardMenuEntry[];
  loadingUnlinkLabel?: string;
  /**
   * Forces the flat Edit item regardless of registered plugin `edit`-group
   * actions. Group `edit` is a card-only plugin contract; surfaces outside
   * the card set this so they never present the submenu form.
   */
  forceFlatEdit?: boolean;
};

const EMPTY_PLUGIN_MENU_CONTEXT: PluginTaskMenuContext = {
  workspaceId: "",
  taskId: "",
  taskTitle: "",
  workflowStepId: null,
  presentation: "desktop",
};

export function resolvePluginMenuContext(context?: PluginTaskMenuContext): PluginTaskMenuContext {
  return context ?? EMPTY_PLUGIN_MENU_CONTEXT;
}

/** The two plugin-derived pieces of a card menu: group "primary", and `Edit`. */
export type CardPluginEntries = { primary: KanbanCardMenuEntry[]; edit: KanbanCardMenuEntry };

/** The card-menu inputs that decide those two entries. */
export type PluginEntryInputs = Pick<
  BuildKanbanCardMenuEntriesArgs,
  | "disabled"
  | "isDeleting"
  | "isArchiving"
  | "isDetaching"
  | "onEdit"
  | "forceFlatEdit"
  | "nativeUnlinkEntries"
  | "loadingUnlinkLabel"
  | "pluginMenuContext"
>;

/**
 * Builds both plugin-derived card menu entries. `useKanbanCardMenus` builds one
 * card's dropdown and context variants in a single render and they share every
 * input here, so it calls this once and passes the result to both -- otherwise
 * each plugin action's `items()` runs twice per render for the same children.
 */
export function buildCardPluginEntries(args: PluginEntryInputs): CardPluginEntries {
  const isProcessing = Boolean(
    args.disabled || args.isDeleting || args.isArchiving || args.isDetaching,
  );
  const context = resolvePluginMenuContext(args.pluginMenuContext);
  return {
    primary: buildPrimaryPluginEntries({ disabled: isProcessing, context }),
    edit: buildEditMenuEntry({
      onEdit: args.onEdit,
      disabled: isProcessing,
      context,
      forceFlat: args.forceFlatEdit,
      nativeUnlinkEntries: args.nativeUnlinkEntries,
      loadingUnlinkLabel: args.loadingUnlinkLabel,
    }),
  };
}

function StepBadges({ step, isCurrent }: { step: TaskMoveStep; isCurrent: boolean }) {
  const { t } = useTranslation();
  const hasAutoStart = stepHasAutoStart(step);
  if (!isCurrent && !hasAutoStart) return null;

  return (
    <span className="ml-auto flex items-center gap-1 text-[10px] text-muted-foreground">
      {isCurrent && (
        <span data-testid={`task-context-step-current-${step.id}`}>{t("kanban:current")}</span>
      )}
      {hasAutoStart && (
        <span data-testid={`task-context-step-autostart-${step.id}`}>{t("kanban:autoStart")}</span>
      )}
    </span>
  );
}

function buildStepEntry(
  step: TaskMoveStep,
  currentStepId: string | null | undefined,
  onSelect: (stepId: string) => void,
): KanbanCardMenuEntry {
  const isCurrent = step.id === currentStepId;
  return {
    kind: "item",
    key: `step-${step.id}`,
    testId: `task-context-step-${step.id}`,
    disabled: isCurrent,
    leading: <span className={cn("block h-2 w-2 rounded-full shrink-0", step.color ?? "")} />,
    label: <span className="min-w-0 flex-1 whitespace-normal break-words">{step.title}</span>,
    trailing: <StepBadges step={step} isCurrent={isCurrent} />,
    onSelect: () => {
      if (!isCurrent) onSelect(step.id);
    },
  };
}

function buildMoveToCurrentWorkflowSubmenu({
  steps,
  currentStepId,
  disabled,
  onMoveToStep,
  nested = false,
}: {
  steps: TaskMoveStep[];
  currentStepId?: string | null;
  disabled?: boolean;
  onMoveToStep?: (stepId: string) => void;
  /** Nested under the single-task `Move to` group as its `Workflow step` child. */
  nested?: boolean;
}): KanbanCardMenuEntry | null {
  if (!onMoveToStep || steps.length <= 1) return null;
  return {
    kind: "submenu",
    key: nested ? "move-step" : "move-to",
    testId: nested ? "task-context-move-step" : "task-context-move-to",
    icon: <IconArrowRight className="mr-2 h-4 w-4" />,
    label: nested ? t("task:moveToWorkflowStep") : t("kanban:moveTo"),
    disabled,
    className: TASK_MOVE_MENU_WIDTH,
    children: steps.map((step) => buildStepEntry(step, currentStepId, onMoveToStep)),
  };
}

/**
 * Reselecting the task's current priority stays enabled and completes
 * idempotently, unlike `buildStepEntry`, which disables the current step for
 * a move action.
 */
function buildPriorityItemEntry(
  priority: TaskPriority,
  currentPriority: string | null | undefined,
  onSelect: (priority: TaskPriority) => void,
): KanbanCardMenuEntry {
  const isCurrent = isTaskPriority(currentPriority) && currentPriority === priority;
  return {
    kind: "item",
    key: `priority-${priority}`,
    testId: `task-context-priority-${priority}`,
    label: <span className="flex-1 truncate">{t(TASK_PRIORITY_LABEL_KEYS[priority])}</span>,
    trailing: isCurrent ? (
      <span
        data-testid={`task-context-priority-current-${priority}`}
        className="ml-auto text-[10px] text-muted-foreground"
      >
        {t("kanban:current")}
      </span>
    ) : undefined,
    onSelect: () => onSelect(priority),
  };
}

export function buildPriorityMenuEntry({
  currentPriority,
  disabled,
  onSelectPriority,
}: {
  currentPriority?: string | null;
  disabled?: boolean;
  onSelectPriority?: (priority: TaskPriority) => void;
}): KanbanCardMenuEntry | null {
  if (!onSelectPriority) return null;
  return {
    kind: "submenu",
    key: "priority",
    testId: "task-context-priority",
    icon: <IconFlag className="mr-2 h-4 w-4" />,
    label: t("kanban:priority"),
    disabled,
    className: "w-40",
    children: TASK_PRIORITY_TOKENS.map((priority) =>
      buildPriorityItemEntry(priority, currentPriority, onSelectPriority),
    ),
  };
}

function buildWorkflowTargetEntry({
  workflow,
  steps,
  disabled,
  onSendToWorkflow,
}: {
  workflow: TaskMoveWorkflow;
  steps?: TaskMoveStep[];
  disabled?: boolean;
  onSendToWorkflow?: (workflowId: string, stepId: string) => void;
}): KanbanCardMenuEntry {
  if (steps?.length === 0 || !onSendToWorkflow) {
    return {
      kind: "item",
      key: `workflow-${workflow.id}`,
      testId: `task-context-workflow-${workflow.id}`,
      disabled: true,
      label: <span className="min-w-0 flex-1 whitespace-normal break-words">{workflow.name}</span>,
      trailing: (
        <span data-testid="task-context-disabled-reason" className="ml-2 text-[10px]">
          {t("kanban:noSteps")}
        </span>
      ),
    };
  }

  return {
    kind: "submenu",
    key: `workflow-${workflow.id}`,
    testId: `task-context-workflow-${workflow.id}`,
    label: <span className="min-w-0 whitespace-normal break-words">{workflow.name}</span>,
    disabled,
    className: TASK_MOVE_MENU_WIDTH,
    stepTarget:
      steps === undefined
        ? { workflowId: workflow.id, onSelect: (stepId) => onSendToWorkflow(workflow.id, stepId) }
        : undefined,
    children: (steps ?? []).map((step) =>
      buildStepEntry(step, null, (stepId) => onSendToWorkflow(workflow.id, stepId)),
    ),
  };
}

function buildSendToWorkflowSubmenu({
  currentWorkflowId,
  workflows,
  stepsByWorkflowId,
  disabled,
  onSendToWorkflow,
}: {
  currentWorkflowId?: string | null;
  workflows: TaskMoveWorkflow[];
  stepsByWorkflowId: Record<string, TaskMoveStep[]>;
  disabled?: boolean;
  onSendToWorkflow?: (workflowId: string, stepId: string) => void;
}): KanbanCardMenuEntry | null {
  const targets = workflows.filter((workflow) => workflow.id !== currentWorkflowId);
  if (!onSendToWorkflow || !currentWorkflowId || targets.length === 0) return null;
  return {
    kind: "submenu",
    key: "change-workflow-selection",
    testId: "task-context-change-workflow-selection",
    icon: <IconLogicBuffer className="mr-2 h-4 w-4" />,
    label: t("task:changeWorkflowForSelectedTasks"),
    disabled,
    className: "w-56",
    children: targets.map((workflow) =>
      buildWorkflowTargetEntry({
        workflow,
        steps: stepsByWorkflowId[workflow.id],
        disabled,
        onSendToWorkflow,
      }),
    ),
  };
}

export function buildWorkflowMenuEntry({
  currentWorkflowId,
  workflows,
  stepsByWorkflowId,
  disabled,
  onChangeWorkflow,
  onSendToWorkflow,
  isBulkSelection,
}: Pick<
  BuildKanbanCardMenuEntriesArgs,
  | "currentWorkflowId"
  | "workflows"
  | "stepsByWorkflowId"
  | "onChangeWorkflow"
  | "onSendToWorkflow"
  | "isBulkSelection"
> & { disabled: boolean }): KanbanCardMenuEntry | null {
  const visibleWorkflows = workflows.filter((workflow) => !workflow.hidden);
  if (isBulkSelection) {
    return buildSendToWorkflowSubmenu({
      currentWorkflowId,
      workflows: visibleWorkflows,
      stepsByWorkflowId,
      disabled,
      onSendToWorkflow,
    });
  }
  return buildSingleTaskWorkflowEntry({
    currentWorkflowId,
    hasOtherWorkflows: visibleWorkflows.some((workflow) => workflow.id !== currentWorkflowId),
    disabled,
    onChangeWorkflow,
  });
}

export function buildCurrentWorkflowMoveEntry(
  currentSteps: TaskMoveStep[],
  currentStepId: string | null | undefined,
  disabled: boolean,
  onMoveToStep: ((stepId: string) => void) | undefined,
  nested = false,
) {
  return buildMoveToCurrentWorkflowSubmenu({
    steps: currentSteps,
    currentStepId,
    disabled,
    onMoveToStep,
    nested,
  });
}

/**
 * Single-task movement: one `Move to` parent whose children are a workflow
 * step, a different workflow, and a different workspace. Each child keeps its
 * own operation; the workspace choice stays available even when the current
 * workflow has a single step or no other workflow exists.
 */
export function buildSingleTaskMoveGroup({
  stepEntry,
  workflowEntry,
  disabled,
  onChangeWorkspace,
}: {
  stepEntry: KanbanCardMenuEntry | null;
  workflowEntry: KanbanCardMenuEntry | null;
  disabled: boolean;
  onChangeWorkspace?: () => void;
}): KanbanCardMenuEntry | null {
  const workspaceEntry: KanbanCardMenuEntry | null = onChangeWorkspace
    ? {
        kind: "item",
        key: "change-workspace",
        testId: "task-context-change-workspace",
        icon: <IconBuildingWarehouse className="mr-2 h-4 w-4" />,
        label: t("task:moveToDifferentWorkspace"),
        disabled,
        onSelect: onChangeWorkspace,
      }
    : null;
  const children = [stepEntry, workflowEntry, workspaceEntry].filter(
    (entry): entry is KanbanCardMenuEntry => entry !== null,
  );
  if (children.length === 0) return null;
  return {
    kind: "submenu",
    key: "move-to",
    testId: "task-context-move-to",
    icon: <IconArrowRight className="mr-2 h-4 w-4" />,
    label: t("kanban:moveTo"),
    disabled,
    className: "w-56",
    children,
  };
}

// A flat Edit surface cannot reuse plugin entries that include the card-only Edit group.
export function resolveCardPluginEntries({
  pluginEntries,
  forceFlatEdit,
  disabled,
  onEdit,
  nativeUnlinkEntries,
  loadingUnlinkLabel,
  pluginMenuContext,
}: Pick<
  BuildKanbanCardMenuEntriesArgs,
  | "pluginEntries"
  | "forceFlatEdit"
  | "onEdit"
  | "nativeUnlinkEntries"
  | "loadingUnlinkLabel"
  | "pluginMenuContext"
> & {
  disabled: boolean;
}): CardPluginEntries {
  if (pluginEntries && !forceFlatEdit) return pluginEntries;
  return buildCardPluginEntries({
    disabled,
    onEdit,
    forceFlatEdit,
    nativeUnlinkEntries,
    loadingUnlinkLabel,
    pluginMenuContext,
  });
}

export function buildArchiveEntry({
  isArchiving,
  isProcessing,
  onArchive,
}: {
  isArchiving?: boolean;
  isProcessing: boolean;
  onArchive?: () => void;
}): KanbanCardMenuEntry {
  return {
    kind: "item",
    key: "archive",
    icon: isArchiving ? (
      <IconLoader className="mr-2 h-4 w-4 animate-spin" />
    ) : (
      <IconArchive className="mr-2 h-4 w-4" />
    ),
    label: t("kanban:archive"),
    disabled: isProcessing || !onArchive,
    onSelect: onArchive,
  };
}

export function buildDeleteEntry({
  isDeleting,
  isProcessing,
  onDelete,
}: {
  isDeleting?: boolean;
  isProcessing: boolean;
  onDelete?: () => void;
}): KanbanCardMenuEntry {
  return {
    kind: "item",
    key: "delete",
    icon: isDeleting ? (
      <IconLoader className="mr-2 h-4 w-4 animate-spin" />
    ) : (
      <IconTrash className="mr-2 h-4 w-4" />
    ),
    label: t("kanban:delete"),
    destructive: true,
    disabled: isProcessing || !onDelete,
    onSelect: onDelete,
  };
}

export function buildUnarchiveEntry({
  isUnarchiving,
  isProcessing,
  onUnarchive,
}: {
  isUnarchiving?: boolean;
  isProcessing: boolean;
  onUnarchive?: () => void;
}): KanbanCardMenuEntry {
  return {
    kind: "item",
    key: "unarchive",
    testId: "task-action-unarchive",
    icon: isUnarchiving ? (
      <IconLoader className="mr-2 h-4 w-4 animate-spin" />
    ) : (
      <IconArchiveOff className="mr-2 h-4 w-4" />
    ),
    label: t("task:unarchive"),
    disabled: isProcessing || !onUnarchive,
    onSelect: onUnarchive,
  };
}
