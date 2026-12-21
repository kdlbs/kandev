import { fetchJson, type ApiRequestOptions } from "../client";

export type DismissTaskInterruptionResponse = {
  dismissed: boolean;
};

/** Acknowledges exactly the restart warning identity seen by the caller. */
export async function dismissTaskInterruption(
  taskId: string,
  stamp: string,
  options?: ApiRequestOptions,
) {
  return fetchJson<DismissTaskInterruptionResponse>(
    `/api/v1/tasks/${taskId}/interruption/dismiss`,
    {
      ...options,
      init: { ...(options?.init ?? {}), method: "POST", body: JSON.stringify({ stamp }) },
    },
  );
}
