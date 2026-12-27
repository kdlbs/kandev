import type { KeyboardEvent } from "react";
import { isCompositionEvent, matchesShortcut, formatShortcut } from "@/lib/keyboard/utils";
import { getShortcut, isUnboundShortcut } from "@/lib/keyboard/shortcut-overrides";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import type { CommandPanelViewProps } from "@/components/command-panel-footer";
import type { ConversationTask } from "@/lib/types/conversation-search";
import { useResponsiveBreakpoint } from "./use-responsive-breakpoint";
import { fetchTask } from "@/lib/api/domains/kanban-api";
import { ApiError } from "@/lib/api/client";
import { toKanbanTask } from "@/lib/kanban/map-task";
import { getTaskResultValue } from "@/components/command-panel-results";

type PaletteProps = Pick<
  CommandPanelViewProps,
  | "open"
  | "setOpen"
  | "mode"
  | "search"
  | "modeRequestVersion"
  | "selectedValue"
  | "setSelectedValue"
  | "taskResults"
  | "commands"
>;

type Target = {
  task: ConversationTask;
  workspaceId: string;
  mode: string;
  version?: number;
  search: string;
  scroll: number;
  dispatched: boolean;
};

function eligibleResult(props: PaletteProps, workspaceId: string | null, desktop: boolean) {
  const { open, mode, taskResults, selectedValue } = props;
  const enabled =
    desktop &&
    open &&
    (mode === "commands" || mode === "search-tasks") &&
    Boolean(workspaceId) &&
    !props.commands.some((command) => command.confirmation);
  const matches = enabled
    ? taskResults.filter(
        (task) => task.workspace_id === workspaceId && getTaskResultValue(task) === selectedValue,
      )
    : [];
  const selected = matches.length === 1 ? matches[0] : undefined;
  return { enabled, selected };
}

function currentResult(
  props: PaletteProps,
  target: Target | undefined,
  workspaceId: string | null,
) {
  if (!target || target.workspaceId !== workspaceId || target.dispatched) return;
  if (
    target.mode !== props.mode ||
    target.version !== props.modeRequestVersion ||
    target.search !== props.search
  )
    return;
  return props.taskResults.find(
    (task) => task.id === target.task.id && task.workspace_id === workspaceId,
  );
}

export function usePaletteTaskActions(props: PaletteProps) {
  const { mode, search, modeRequestVersion, selectedValue, setSelectedValue } = props;
  const { usesDesktopWorkbench } = useResponsiveBreakpoint();
  const workspaceId = useAppStore((state) => state.workspaces.activeId);
  const [target, setTarget] = useState<Target>();
  const root = useRef<HTMLDivElement>(null);
  const { enabled, selected } = eligibleResult(props, workspaceId, usesDesktopWorkbench);
  const current = enabled ? currentResult(props, target, workspaceId) : undefined;
  const active = Boolean(current);
  const liveValue = current && getTaskResultValue(current);
  const close = useCallback(() => setTarget(undefined), []);
  useLayoutEffect(() => {
    if (!target || target.dispatched) return;
    if (!active) close();
    else if (liveValue && liveValue !== selectedValue) setSelectedValue(liveValue);
  }, [target, active, liveValue, selectedValue, setSelectedValue, close]);

  function show(task: ConversationTask) {
    if (!enabled || !workspaceId || target || task.workspace_id !== workspaceId) return;
    const scroll = root.current?.querySelector('[data-slot="command-list"]')?.scrollTop ?? 0;
    setSelectedValue(getTaskResultValue(task));
    setTarget({
      task,
      workspaceId,
      mode,
      version: modeRequestVersion,
      search,
      scroll,
      dispatched: false,
    });
  }
  function restore(event: Event) {
    event.preventDefault();
    // Radix runs this callback after unmount. The closing palette can still be
    // present during its exit animation, underneath the newly focused editor.
    if (!target || !root.current?.closest('[data-slot="dialog-content"][data-state="open"]'))
      return;
    root.current
      .querySelector<HTMLInputElement>('[data-slot="command-input"]')
      ?.focus({ preventScroll: true });
    const list = root.current.querySelector('[data-slot="command-list"]');
    if (list) list.scrollTop = target.scroll;
  }
  function dispatch(action: () => void) {
    if (!active || !target) return;
    setTarget({ ...target, dispatched: true });
    props.setOpen(false);
    action();
  }
  const overrides = useAppStore((state) => state.userSettings.keyboardShortcuts);
  const chord = getShortcut("PALETTE_TASK_ACTIONS", overrides);
  const hint = isUnboundShortcut(chord) ? undefined : formatShortcut(chord);
  function shortcut(event: KeyboardEvent) {
    const native = event.nativeEvent;
    if (event.defaultPrevented || isCompositionEvent(native) || !matchesShortcut(native, chord))
      return;
    if (!active && !selected) return;
    event.preventDefault();
    event.stopPropagation();
    if (event.repeat) return;
    if (active) close();
    else if (selected) show(selected);
  }
  return {
    root,
    shortcut,
    hint,
    selected: active ? current : selected,
    show: enabled ? show : undefined,
    active,
    target: target?.workspaceId === workspaceId ? target : undefined,
    close,
    restore,
    dispatch,
  };
}

type Status = "loading" | "ready" | "error" | "unavailable";

// Each menu owns a retained row so a search hit outside the loaded page receives live updates.
export function usePaletteTaskDetail(taskId: string, workspaceId: string) {
  const store = useAppStoreApi();
  const row = useAppStore((state) => state.taskOverview.byId[taskId]);
  const [attempt, setAttempt] = useState(0);
  const [status, setStatus] = useState<Status>("loading");
  useEffect(() => {
    const owner = "palette-task-actions";
    const controller = new AbortController();
    const { signal } = controller;
    const state = store.getState();
    const cached = state.taskOverview.byId[taskId];
    const read = cached?.projection === "full" ? undefined : state.beginTaskOverviewRead();
    async function resolve() {
      try {
        const task =
          cached?.projection === "full"
            ? cached
            : toKanbanTask(await fetchTask(taskId, { cache: "no-store", init: { signal } }), {
                defaultProjection: "full",
              });
        if (signal.aborted) return;
        if (task.id !== taskId || task.workspaceId !== workspaceId) {
          setStatus("unavailable");
          return;
        }
        const accepted = store.getState().retainTaskOverviews(owner, [task], read);
        setStatus(accepted ? "ready" : "error");
      } catch (error) {
        if (signal.aborted) return;
        setStatus(
          error instanceof ApiError && [401, 403, 404].includes(error.status)
            ? "unavailable"
            : "error",
        );
      } finally {
        if (read) store.getState().finishTaskOverviewRead(read);
      }
    }
    void resolve();
    return () => {
      controller.abort();
      store.getState().releaseTaskOverviews(owner);
    };
  }, [taskId, workspaceId, store, attempt]);
  const unavailable =
    status === "unavailable" || (status === "ready" && row?.workspaceId !== workspaceId);
  return {
    row: status === "ready" && !unavailable ? row : undefined,
    status,
    unavailable,
    retry: () => {
      setStatus("loading");
      setAttempt((value) => value + 1);
    },
  };
}
