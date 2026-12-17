import { z } from "zod";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { defaultOfficeState } from "@/lib/state/slices/office/office-slice";

const defaults = defaultOfficeState.office.tasks;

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
});

function readPreferences(key: string) {
  try {
    const raw = localStorage.getItem(key);
    return schema.parse(raw ? JSON.parse(raw) : {});
  } catch {
    return schema.parse({});
  }
}

export function bindTaskViewPreferences(store: StoreApi<AppState>, workspaceId: string) {
  const key = "kandev-office-task-view-v1-" + workspaceId;
  const saved = readPreferences(key);
  store.setState((state) => ({
    office: {
      ...state.office,
      tasks: { ...state.office.tasks, ...saved },
    },
  }));
  return store.subscribe((state, previous) => {
    if (state.workspaces.activeId !== workspaceId) return;
    const { groupBy, viewMode, nestingEnabled, sortField, sortDir } = state.office.tasks;
    const prev = previous.office.tasks;
    if (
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
