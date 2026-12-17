import { useMemo, useState } from "react";
import { z } from "zod";
import type { StoreApi } from "zustand";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { t } from "@/lib/i18n";
import { mapLatestUserSettingsResponse } from "@/lib/ssr/user-settings";
import type { TaskFilterState } from "@/lib/state/slices/office/types";
import type { AppState } from "@/lib/state/store";
import { toast } from "@/lib/toast/sonner";
import type { OfficeTaskFiltersPatch } from "@/lib/types/http-user-settings";
import { createQueuedUserSettingsSyncWithResponse } from "@/lib/user-settings-sync";
import { PRIORITY_LABEL_KEYS, STATUS_LABEL_KEYS } from "../lib/label-keys";

type TaskFilters = Omit<TaskFilterState, "search">;
type Store = StoreApi<AppState>;

const filterId = z.string().trim().min(1).max(255);
const filterSchema = z.object({
  statuses: z
    .array(z.enum(Object.keys(STATUS_LABEL_KEYS) as (keyof typeof STATUS_LABEL_KEYS)[]))
    .max(Object.keys(STATUS_LABEL_KEYS).length)
    .catch([]),
  priorities: z
    .array(z.enum(Object.keys(PRIORITY_LABEL_KEYS) as (keyof typeof PRIORITY_LABEL_KEYS)[]))
    .max(Object.keys(PRIORITY_LABEL_KEYS).length)
    .catch([]),
  assigneeIds: z.array(filterId).max(100).catch([]),
  projectIds: z.array(filterId).max(1).catch([]),
});

const writes = new WeakMap<
  Store,
  ReturnType<typeof createQueuedUserSettingsSyncWithResponse<OfficeTaskFiltersPatch>>
>();

async function saveTaskFilters(store: Store, patch: OfficeTaskFiltersPatch) {
  let write = writes.get(store);
  if (!write) {
    write = createQueuedUserSettingsSyncWithResponse((value: OfficeTaskFiltersPatch) => ({
      office_task_filters: value,
    }));
    writes.set(store, write);
  }
  const response = await write(patch);
  const state = store.getState();
  state.setUserSettings(mapLatestUserSettingsResponse(response, state.userSettings));
}

function filterPatch(workspaceId: string, filters: Partial<TaskFilters>): OfficeTaskFiltersPatch {
  return {
    workspace_id: workspaceId,
    statuses: filters.statuses,
    priorities: filters.priorities,
    assignee_ids: filters.assigneeIds,
    project_ids: filters.projectIds,
  };
}

function hasSavedFilters(store: Store, workspaceId: string) {
  return Object.hasOwn(
    store.getState().userSettings.officeTaskFiltersByWorkspace ?? {},
    workspaceId,
  );
}

export function importLegacyTaskFilters(store: Store, workspaceId: string) {
  if (hasSavedFilters(store, workspaceId)) return;
  const key = "kandev-tasks-filters-" + workspaceId;
  let filters: TaskFilters;
  try {
    const raw = localStorage.getItem(key);
    if (!raw) return;
    filters = filterSchema.parse(JSON.parse(raw));
  } catch {
    return;
  }
  if (Object.values(filters).every((values) => values.length === 0)) return;
  return saveTaskFilters(store, {
    ...filterPatch(workspaceId, filters),
    import_if_absent: true,
  }).then(() => {
    if (!hasSavedFilters(store, workspaceId)) return;
    try {
      localStorage.removeItem(key);
    } catch {
      // The saved workspace entry prevents another import.
    }
  });
}

export function useOfficeTaskFilters(workspaceId: string) {
  const store = useAppStoreApi();
  const saved = useAppStore((s) => s.userSettings.officeTaskFiltersByWorkspace?.[workspaceId]);
  const [pending, setPending] = useState<Partial<TaskFilters>[]>([]);
  const filters = useMemo(() => {
    const confirmed = filterSchema.parse({
      statuses: saved?.statuses,
      priorities: saved?.priorities,
      assigneeIds: saved?.assignee_ids,
      projectIds: saved?.project_ids,
    });
    return Object.assign(confirmed, ...pending);
  }, [saved, pending]);

  const changeFilters = (patch: Partial<TaskFilters>) => {
    const change = { ...patch };
    setPending((current) => [...current, change]);
    void saveTaskFilters(store, filterPatch(workspaceId, change))
      .catch(() => toast.error(t("office:failedToSaveSettings")))
      .finally(() => setPending((current) => current.filter((entry) => entry !== change)));
  };
  return { filters, changeFilters };
}
