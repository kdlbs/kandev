import { useCallback, type Dispatch, type SetStateAction } from "react";
import { useToast } from "@/components/toast-provider";
import { ApiError } from "@/lib/api/client";
import { runStorageMaintenance } from "@/lib/api/domains/system-api";
import type { StorageBusyResource, StorageBusyResponse } from "@/lib/types/system";
import { t } from "@/lib/i18n";

export interface StorageBusyState {
  resources: StorageBusyResource[];
  forceAvailable: boolean;
  resourceSelection?: string[];
}

type PerformAction = (action: "run", work: () => Promise<void>) => Promise<void>;

function busyStateFromError(error: unknown, resourceSelection: string[]): StorageBusyState | null {
  if (!(error instanceof ApiError) || error.status !== 409) return null;
  const body = error.body as Partial<StorageBusyResponse> | null;
  if (!body || !Array.isArray(body.busy_resources)) return null;
  const resources = body.busy_resources.filter(
    (resource): resource is StorageBusyResource =>
      Boolean(resource) && typeof resource.kind === "string" && typeof resource.label === "string",
  );
  if (resources.length === 0) return null;
  return {
    resources,
    forceAvailable: body.force_available === true,
    resourceSelection,
  };
}

function normalizeResourceSelection(resources: string[]): string[] {
  return Array.from(new Set(resources.map((resource) => resource.trim()).filter(Boolean)));
}

export function useStorageRunActions({
  perform,
  toast,
  clearBusy,
  busy,
  setBusy,
  setCleanupJobId,
}: {
  perform: PerformAction;
  toast: ReturnType<typeof useToast>["toast"];
  clearBusy: () => void;
  busy: StorageBusyState | null;
  setBusy: Dispatch<SetStateAction<StorageBusyState | null>>;
  setCleanupJobId: Dispatch<SetStateAction<string | null>>;
}) {
  const runNow = useCallback(
    async (resources: string[]) => {
      const selected = normalizeResourceSelection(resources);
      if (selected.length === 0) return;
      setCleanupJobId(null);
      clearBusy();
      return perform("run", async () => {
        try {
          const accepted = await runStorageMaintenance(selected);
          setCleanupJobId(accepted.job_id);
          toast({ title: t("system:storageToastMaintenanceStarted"), variant: "success" });
        } catch (error) {
          const nextBusy = busyStateFromError(error, selected);
          if (nextBusy) {
            setBusy(nextBusy);
            return;
          }
          throw error;
        }
      });
    },
    [clearBusy, perform, setBusy, setCleanupJobId, toast],
  );

  const runAnyway = useCallback(async () => {
    if (!busy?.forceAvailable) return;
    const resources = normalizeResourceSelection(busy.resourceSelection ?? []);
    if (resources.length === 0) return;
    clearBusy();
    setCleanupJobId(null);
    return perform("run", async () => {
      try {
        const accepted = await runStorageMaintenance(resources, true);
        setCleanupJobId(accepted.job_id);
        toast({ title: t("system:storageToastMaintenanceStarted"), variant: "success" });
      } catch (error) {
        const nextBusy = busyStateFromError(error, resources);
        if (nextBusy) {
          setBusy(nextBusy);
          return;
        }
        throw error;
      }
    });
  }, [busy, clearBusy, perform, setBusy, setCleanupJobId, toast]);

  return { runNow, runAnyway };
}
