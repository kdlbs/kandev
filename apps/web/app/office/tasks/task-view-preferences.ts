import { z } from "zod";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { defaultOfficeState } from "@/lib/state/slices/office/office-slice";
import { PRIORITY_LABEL_KEYS, STATUS_LABEL_KEYS } from "../lib/label-keys";

const defaults = defaultOfficeState.office.tasks;
const filters = z
  .object({
    statuses: z
      .array(z.enum(Object.keys(STATUS_LABEL_KEYS) as (keyof typeof STATUS_LABEL_KEYS)[]))
      .catch([]),
    priorities: z
      .array(z.enum(Object.keys(PRIORITY_LABEL_KEYS) as (keyof typeof PRIORITY_LABEL_KEYS)[]))
      .catch([]),
    projectIds: z.array(z.string()).max(1).catch([]),
    assigneeIds: z.array(z.string()).catch([]),
  })
  .catch(defaults.filters);

const schema = z.object({
  sortField: z
    .enum(["updated", "created", "title", "priority", "status"])
    .catch(defaults.sortField),
  sortDir: z.enum(["asc", "desc"]).catch(defaults.sortDir),
  viewMode: z.enum(["list", "board"]).catch(defaults.viewMode),
  groupBy: z
    .enum(["none", "project", "parent", "status", "priority", "assignee"])
    .catch(defaults.groupBy),
  nestingEnabled: z.boolean().catch(defaults.nestingEnabled),
  filters,
});

function readPreferences(key: string, workspaceId: string) {
  try {
    const raw = localStorage.getItem(key);
    const saved = raw
      ? JSON.parse(raw)
      : {
          filters: JSON.parse(
            localStorage.getItem("kandev-tasks-filters-" + workspaceId) ?? "null",
          ),
        };
    return schema.parse(saved);
  } catch {
    return schema.parse({});
  }
}

export function bindTaskViewPreferences(store: StoreApi<AppState>, workspaceId: string) {
  const key = "kandev-office-task-view-v1-" + workspaceId;
  const saved = readPreferences(key, workspaceId);
  store.setState((state) => ({
    office: {
      ...state.office,
      tasks: { ...state.office.tasks, ...saved, filters: { ...saved.filters, search: "" } },
    },
  }));
  return store.subscribe((state, previous) => {
    if (state.workspaces.activeId !== workspaceId) return;
    const { filters, groupBy, viewMode, nestingEnabled, sortField, sortDir } = state.office.tasks;
    const prev = previous.office.tasks;
    if (
      filters === prev.filters &&
      groupBy === prev.groupBy &&
      viewMode === prev.viewMode &&
      nestingEnabled === prev.nestingEnabled &&
      sortField === prev.sortField &&
      sortDir === prev.sortDir
    )
      return;
    try {
      localStorage.setItem(
        key,
        JSON.stringify({
          filters: { ...filters, search: undefined },
          groupBy,
          viewMode,
          nestingEnabled,
          sortField,
          sortDir,
        }),
      );
    } catch {
      // Storage can be unavailable in private or embedded browsers.
    }
  });
}
