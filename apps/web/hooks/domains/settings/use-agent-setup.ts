import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type Dispatch,
  type MutableRefObject,
  type SetStateAction,
} from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { installAgent, listInstallJobs, probeAgentCapabilities, type InstallJob } from "@/lib/api";
import type { AvailableAgent, HostSetup } from "@/lib/types/http";
import { isHandledApiError } from "@/lib/api/client";
import { isHostSetupAgent } from "@/lib/host-setup-agent";

export type AgentSetupCheck = {
  status: "checking" | "checked" | "failed";
  /** The result of this check, or of the last settled one while checking or after a failure. */
  setup?: HostSetup;
  runtimeRevision?: string;
};

export function hasPostInstallReadiness(
  job: InstallJob | undefined,
  setup: HostSetup | undefined,
): boolean {
  if (job?.status !== "succeeded" || !job.finished_at || !setup?.checked_at) return false;
  const finishedAt = Date.parse(job.finished_at);
  const checkedAt = Date.parse(setup.checked_at);
  return Number.isFinite(finishedAt) && Number.isFinite(checkedAt) && checkedAt > finishedAt;
}

export function isWaitingForPostInstallReadiness(
  agentName: string,
  job: InstallJob | undefined,
  initiatedJobId: string | undefined,
  setup: HostSetup | undefined,
): boolean {
  return (
    isHostSetupAgent(agentName) &&
    initiatedJobId !== undefined &&
    job?.job_id === initiatedJobId &&
    job.status === "succeeded" &&
    !hasPostInstallReadiness(job, setup)
  );
}

function statusRank(status: InstallJob["status"]): number {
  switch (status) {
    case "queued":
      return 0;
    case "running":
      return 1;
    default:
      return 2;
  }
}

function installSnapshotIsCurrent(snapshot: InstallJob, current?: InstallJob): boolean {
  if (!current) return true;
  if (snapshot.job_id !== current.job_id) {
    const snapshotStarted = Date.parse(snapshot.started_at);
    const currentStarted = Date.parse(current.started_at);
    return Number.isFinite(snapshotStarted) && snapshotStarted > currentStarted;
  }
  if (statusRank(current.status) > statusRank(snapshot.status)) return false;
  if ((current.output?.length ?? 0) > (snapshot.output?.length ?? 0)) return false;
  if (current.status === "succeeded" || current.status === "failed") {
    return current.status === snapshot.status;
  }
  return true;
}

export async function enqueueAgentInstall(
  name: string,
  upsertInstallJob: (job: InstallJob) => void,
  getCurrentJob?: () => InstallJob | undefined,
): Promise<void> {
  const previousJobId = getCurrentJob?.()?.job_id;
  try {
    const job = await installAgent(name);
    if (installSnapshotIsCurrent(job, getCurrentJob?.())) upsertInstallJob(job);
  } catch (error) {
    if (isHandledApiError(error)) return;
    const currentJob = getCurrentJob?.();
    if (currentJob && currentJob.job_id !== previousJobId) return;
    upsertInstallJob({
      job_id: `local-error-${name}`,
      agent_name: name,
      status: "failed",
      error: error instanceof Error ? error.message : String(error),
      started_at: new Date().toISOString(),
    });
  }
}

/** Shares install subscriptions and explicit host setup checks across setup surfaces. */
export function useAgentSetup(onRefresh: () => Promise<unknown>) {
  const store = useAppStoreApi();
  const installJobs = useAppStore((state) => state.installJobs.byAgent);
  const availableAgents = useAppStore((state) => state.availableAgents.items);
  const upsertInstallJob = useAppStore((state) => state.upsertInstallJob);
  const [checks, setChecks] = useState<Record<string, AgentSetupCheck>>({});
  const [initiatedInstallJobIds, setInitiatedInstallJobIds] = useState<Record<string, string>>({});
  const checkGenerations = useRef(new Map<string, number>());
  const seenSuccessJobs = useRef(new Set<string>());
  const pendingInstallAttempts = useRef(new Map<string, string | undefined>());
  const refreshRef = useRef(onRefresh);
  refreshRef.current = onRefresh;

  useRehydrateInstallJobs(store, upsertInstallJob);
  useTrackInstallCompletion(
    installJobs,
    pendingInstallAttempts,
    seenSuccessJobs,
    setInitiatedInstallJobIds,
    refreshRef,
  );
  useInvalidateManualChecks(availableAgents, checkGenerations, setChecks);
  const checkSignIn = useSignInCheck(store, checkGenerations, setChecks, refreshRef);

  const install = useCallback(
    async (name: string) => {
      const previousJobId = store.getState().installJobs.byAgent[name]?.job_id;
      pendingInstallAttempts.current.set(name, previousJobId);
      try {
        await enqueueAgentInstall(
          name,
          upsertInstallJob,
          () => store.getState().installJobs.byAgent[name],
        );
      } finally {
        const job = store.getState().installJobs.byAgent[name];
        if (job && job.job_id !== previousJobId) {
          setInitiatedInstallJobIds((current) => ({ ...current, [name]: job.job_id }));
        }
        pendingInstallAttempts.current.delete(name);
      }
    },
    [store, upsertInstallJob],
  );

  return { installJobs, initiatedInstallJobIds, install, checkSignIn, checks };
}

/** Probes one agent and records the result, unless a newer check or runtime replaced it. */
function useSignInCheck(
  store: AppStoreApi,
  checkGenerations: MutableRefObject<Map<string, number>>,
  setChecks: Dispatch<SetStateAction<Record<string, AgentSetupCheck>>>,
  refreshRef: MutableRefObject<() => Promise<unknown>>,
) {
  return useCallback(
    async (name: string) => {
      const generation = (checkGenerations.current.get(name) ?? 0) + 1;
      checkGenerations.current.set(name, generation);
      const isCurrent = () => checkGenerations.current.get(name) === generation;
      const requestRuntimeRevision = currentHostSetup(store, name)?.runtime_revision;
      setChecks((current) => ({
        ...current,
        [name]: {
          status: "checking",
          setup: current[name]?.setup,
          runtimeRevision: requestRuntimeRevision,
        },
      }));

      try {
        const snapshot = await probeAgentCapabilities(name);
        if (!isCurrent()) return snapshot.host_setup;
        const currentRuntimeRevision = currentHostSetup(store, name)?.runtime_revision;
        if (
          !checkMatchesCurrentRuntime(
            requestRuntimeRevision,
            currentRuntimeRevision,
            snapshot.host_setup?.runtime_revision,
          ) ||
          (snapshot.host_setup &&
            hasNewerHostSetup(currentHostSetup(store, name), snapshot.host_setup))
        ) {
          clearCheckIfCurrent(name, setChecks);
          await refreshRef.current().catch(() => {});
          return undefined;
        }
        setChecks((current) => ({
          ...current,
          [name]: {
            status: "checked",
            setup: snapshot.host_setup,
            runtimeRevision: snapshot.host_setup?.runtime_revision ?? requestRuntimeRevision,
          },
        }));
        await refreshRef.current().catch(() => {});
        return snapshot.host_setup;
      } catch {
        if (!isCurrent()) return undefined;
        const currentRuntimeRevision = currentHostSetup(store, name)?.runtime_revision;
        if (
          !checkMatchesCurrentRuntime(requestRuntimeRevision, currentRuntimeRevision, undefined)
        ) {
          clearCheckIfCurrent(name, setChecks);
          return undefined;
        }
        setChecks((current) => ({
          ...current,
          [name]: {
            status: "failed",
            setup: current[name]?.setup,
            runtimeRevision: requestRuntimeRevision,
          },
        }));
        await refreshRef.current().catch(() => {});
        return undefined;
      }
    },
    [store, checkGenerations, setChecks, refreshRef],
  );
}

function currentHostSetup(store: AppStoreApi, agentName: string): HostSetup | undefined {
  return store.getState().availableAgents.items.find((agent) => agent.name === agentName)
    ?.host_setup;
}

type AppStoreApi = ReturnType<typeof useAppStoreApi>;

function useRehydrateInstallJobs(store: AppStoreApi, upsertInstallJob: (job: InstallJob) => void) {
  useEffect(() => {
    let cancelled = false;
    listInstallJobs()
      .then((response) => {
        if (cancelled) return;
        for (const job of response.jobs) {
          const current = store.getState().installJobs.byAgent[job.agent_name];
          if (installSnapshotIsCurrent(job, current)) upsertInstallJob(job);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [store, upsertInstallJob]);
}

function useTrackInstallCompletion(
  installJobs: Record<string, InstallJob>,
  pendingInstallAttempts: MutableRefObject<Map<string, string | undefined>>,
  seenSuccessJobs: MutableRefObject<Set<string>>,
  setInitiatedInstallJobIds: Dispatch<SetStateAction<Record<string, string>>>,
  refreshRef: MutableRefObject<() => Promise<unknown>>,
) {
  useEffect(() => {
    for (const [agentName, previousJobId] of pendingInstallAttempts.current) {
      const job = installJobs[agentName];
      if (job && job.job_id !== previousJobId) {
        setInitiatedInstallJobIds((current) => ({ ...current, [agentName]: job.job_id }));
      }
    }

    for (const job of Object.values(installJobs)) {
      if (job.status !== "succeeded" || seenSuccessJobs.current.has(job.job_id)) continue;
      seenSuccessJobs.current.add(job.job_id);
      void refreshRef.current().catch(() => {});
    }
  }, [installJobs, pendingInstallAttempts, refreshRef, seenSuccessJobs, setInitiatedInstallJobIds]);
}

function useInvalidateManualChecks(
  availableAgents: AvailableAgent[],
  checkGenerations: MutableRefObject<Map<string, number>>,
  setChecks: Dispatch<SetStateAction<Record<string, AgentSetupCheck>>>,
) {
  useEffect(() => {
    setChecks((current) => {
      let changed = false;
      const next = { ...current };
      for (const [agentName, check] of Object.entries(current)) {
        const hostSetup = availableAgents.find((agent) => agent.name === agentName)?.host_setup;
        const runtimeChanged =
          check.runtimeRevision !== undefined &&
          hostSetup?.runtime_revision !== undefined &&
          hostSetup.runtime_revision !== check.runtimeRevision;
        const newerSnapshot =
          check.status === "checked" &&
          check.setup !== undefined &&
          hasNewerHostSetup(hostSetup, check.setup);
        if (!runtimeChanged && !newerSnapshot) continue;

        const generation = checkGenerations.current.get(agentName) ?? 0;
        checkGenerations.current.set(agentName, generation + 1);
        delete next[agentName];
        changed = true;
      }
      return changed ? next : current;
    });
  }, [availableAgents, checkGenerations, setChecks]);
}

function checkMatchesCurrentRuntime(
  requestRevision: string | undefined,
  currentRevision: string | undefined,
  resultRevision: string | undefined,
): boolean {
  if (
    requestRevision !== undefined &&
    currentRevision !== undefined &&
    requestRevision !== currentRevision
  ) {
    return false;
  }
  if (
    resultRevision !== undefined &&
    currentRevision !== undefined &&
    resultRevision !== currentRevision
  ) {
    return false;
  }
  if (
    requestRevision !== undefined &&
    resultRevision !== undefined &&
    requestRevision !== resultRevision
  ) {
    return false;
  }
  if (
    requestRevision === undefined &&
    currentRevision !== undefined &&
    resultRevision !== currentRevision
  ) {
    return false;
  }
  return true;
}

function hasNewerHostSetup(current: HostSetup | undefined, check: HostSetup): boolean {
  if (!current?.checked_at || !check.checked_at) return false;
  const currentCheckedAt = Date.parse(current.checked_at);
  const checkCheckedAt = Date.parse(check.checked_at);
  return (
    Number.isFinite(currentCheckedAt) &&
    Number.isFinite(checkCheckedAt) &&
    currentCheckedAt > checkCheckedAt
  );
}

function clearCheckIfCurrent(
  agentName: string,
  setChecks: Dispatch<SetStateAction<Record<string, AgentSetupCheck>>>,
) {
  setChecks((current) => {
    if (current[agentName]?.status !== "checking") return current;
    const next = { ...current };
    delete next[agentName];
    return next;
  });
}
