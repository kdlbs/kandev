import {
  IconPin,
  IconPinFilled,
  IconPalette,
  IconFlag,
  IconEdit,
  IconPencil,
  IconCopy,
  IconSubtask,
  IconLink,
  IconUnlink,
  IconArrowRight,
  IconBuildingWarehouse,
  IconTrash,
} from "@tabler/icons-react";
import { taskRowActionAvailability } from "./task/task-row-action-availability";
import type { CommandItem } from "@/lib/commands/types";
import type { TaskSwitcherItem } from "./task/task-switcher-types";
import type { TFunction } from "i18next";
export type TaskCommandContext = {
  task: TaskSwitcherItem;
  t: TFunction;
  isPinned: boolean;
  disabled?: boolean;
  colors: CommandItem[];
  priorities: CommandItem[];
  links: CommandItem[];
  nesting: CommandItem[];
  steps: CommandItem[];
  workflows: CommandItem[];
  plugins: CommandItem[];
  /** Opens the single-task workspace transfer form. */
  onChangeWorkspace?: () => void;
  result?: {
    archive: CommandItem;
    graph: CommandItem;
    subtask: CommandItem;
    flag: CommandItem;
    dismiss?: CommandItem;
    unlink?: CommandItem[];
  };
  onPin: () => void;
  onEdit: () => void;
  onRename: () => void;
  onDetach: () => void;
  onDelete: () => void;
};
function commandGroup(ctx: TaskCommandContext, section: string) {
  const group = ctx.result ? section : ctx.t("common:commandGroupTasks");
  const items: CommandItem[] = [];
  const command = (
    id: string,
    label: string,
    Icon: typeof IconPin,
    action?: () => void,
  ): CommandItem => ({
    id,
    label,
    group,
    icon: <Icon className="size-3.5" />,
    action,
    disabled: ctx.disabled,
  });
  const choices = (id: string, label: string, Icon: typeof IconPin, children: CommandItem[]) => {
    if (children.length) items.push({ ...command(id, label, Icon), children });
  };
  return { items, command, choices };
}

function markActions(ctx: TaskCommandContext) {
  const { result, t } = ctx;
  const available = taskRowActionAvailability(ctx.task);
  const { items, command, choices } = commandGroup(ctx, "mark");
  if (!result || available.mark)
    items.push(
      command(
        "task-pin",
        t(ctx.isPinned ? "task:unpin" : "task:annotationPin"),
        ctx.isPinned ? IconPinFilled : IconPin,
        ctx.onPin,
      ),
    );
  if (available.mark) {
    choices("task-color", t("task:color"), IconPalette, ctx.colors);
    choices("task-priority", t("kanban:priority"), IconFlag, ctx.priorities);
  }
  if (result?.dismiss && available.mark) items.push(result.dismiss);
  return items;
}

function editActions(ctx: TaskCommandContext) {
  const { result, t } = ctx;
  const available = taskRowActionAvailability(ctx.task);
  const { items, command, choices } = commandGroup(ctx, "edit");
  if (available.edit) {
    const edit = command("task-edit", t("common:edit"), IconEdit, ctx.onEdit);
    if (result?.unlink?.length) {
      choices("task-edit-menu", edit.label, IconEdit, [
        { ...edit, label: t("common:editTask") },
        ...result.unlink,
      ]);
    } else items.push(edit);
  }
  if (!result || available.mark)
    items.push(command("task-rename", t("task:rename"), IconPencil, ctx.onRename));
  if (result && available.mark) items.push(result.flag);
  if (available.mark)
    items.push({ ...command("task-duplicate", t("settings:duplicate"), IconCopy), disabled: true });
  return items;
}

function relationshipActions(ctx: TaskCommandContext) {
  const { result, t } = ctx;
  const available = taskRowActionAvailability(ctx.task);
  const { items, command, choices } = commandGroup(ctx, "relationships");
  if (result && available.mark) {
    items.push(result.graph, result.subtask);
  }
  if (available.nest) choices("task-nest", t("task:nestUnder"), IconSubtask, ctx.nesting);
  choices("task-link", t("task:link"), IconLink, ctx.links);
  if (available.detach && (!result || available.mark))
    items.push(command("task-detach", t("task:detachFromParent"), IconUnlink, ctx.onDetach));
  return items;
}

export function buildSidebarTaskCommands(ctx: TaskCommandContext): CommandItem[] {
  const { task, t, result } = ctx;
  const available = taskRowActionAvailability(task);
  const move = commandGroup(ctx, "move");
  if (available.move)
    move.choices(
      "task-move",
      t("task:moveTo"),
      IconArrowRight,
      buildMoveChildren(ctx, move.command),
    );
  const { command } = commandGroup(ctx, "remove");
  const items = [
    ...markActions(ctx),
    ...editActions(ctx),
    ...relationshipActions(ctx),
    ...move.items,
    ...ctx.plugins,
  ];
  if (result && available.mark) items.push(result.archive);
  items.push({
    ...command("task-delete", t("task:delete"), IconTrash, ctx.onDelete),
    destructive: true,
  });
  return items.map((item) => ({
    ...item,
    priority: 0,
    disabled: item.disabled || ctx.disabled,
    // An item that names its own context keeps it (a plugin submenu child
    // carries the trigger it came from); the task title is only the default
    // second line for everything else.
    context: item.context ?? task.title,
  }));
}

type MakeCommand = (
  id: string,
  label: string,
  icon: typeof IconPin,
  action?: () => void,
) => CommandItem;
function buildMoveChildren(ctx: TaskCommandContext, command: MakeCommand) {
  const { t } = ctx;
  // One `Move to` group: a workflow step, a different workflow, and a
  // different workspace, each keeping its own operation.
  const moveChildren: CommandItem[] = [];
  if (ctx.steps.length)
    moveChildren.push({
      ...command("task-move-step", t("task:moveToWorkflowStep"), IconArrowRight),
      children: ctx.steps,
    });
  moveChildren.push(...ctx.workflows);
  if (ctx.onChangeWorkspace)
    moveChildren.push(
      command(
        "task-change-workspace",
        t("task:moveToDifferentWorkspace"),
        IconBuildingWarehouse,
        ctx.onChangeWorkspace,
      ),
    );
  return moveChildren;
}
