import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { OfficeTask } from "@/lib/state/slices/office/office-task-type";

type OfficeTaskSummaryRow = Pick<OfficeTask, "id" | "workspaceId" | "statusSummary">;

export function beginOfficeTaskSummaryRead(store: StoreApi<AppState>, owner: string) {
  const readId = store.getState().beginTaskOverviewRead();
  let finished = false;
  const finish = () => {
    if (finished) return;
    finished = true;
    store.getState().finishTaskOverviewRead(readId);
  };

  return {
    accept: (tasks: OfficeTaskSummaryRow[]) => {
      if (finished) return;
      store.getState().retainTaskOverviewStatusSummaries(
        owner,
        tasks.map(({ id, workspaceId, statusSummary }) => ({
          id,
          workspaceId,
          ...(statusSummary === undefined ? {} : { statusSummary }),
        })),
        readId,
      );
      finish();
    },
    finish,
  };
}

export function releaseOfficeTaskSummaryOwner(store: StoreApi<AppState>, owner: string) {
  store.getState().releaseTaskOverviewStatusSummaries(owner);
}
