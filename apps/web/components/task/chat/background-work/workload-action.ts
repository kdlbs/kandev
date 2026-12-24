export type WorkloadActionRequest = {
  action: string;
  work_id?: string;
  data?: string;
};

export type WorkloadActionFailure = {
  error: string;
  uncertain: boolean;
};

export async function runWorkloadAction<T extends WorkloadActionRequest>(
  onAction: ((req: T) => Promise<unknown>) | undefined,
  req: T,
  fallback: string,
): Promise<WorkloadActionFailure | null> {
  if (!onAction) return null;
  try {
    const res = await onAction(req);
    if (
      res &&
      typeof res === "object" &&
      "success" in res &&
      !(res as { success: boolean }).success
    ) {
      const failure = res as { error?: unknown; uncertain?: unknown };
      return {
        error: typeof failure.error === "string" && failure.error ? failure.error : fallback,
        uncertain: failure.uncertain === true,
      };
    }
    return null;
  } catch (err) {
    return { error: err instanceof Error ? err.message : fallback, uncertain: false };
  }
}
