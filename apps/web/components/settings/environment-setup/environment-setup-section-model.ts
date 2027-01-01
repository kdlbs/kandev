import type {
  EnvironmentSetupCheck,
  EnvironmentSetupRevision,
  EnvironmentSetupRun,
  EnvironmentSetupSnapshot,
} from "@/lib/api/domains/environment-setup-api";
import type { SettingsStatusTone } from "@/components/settings/settings-status-dot";
import type { SetupStage } from "@/components/task/environment-setup/setup-stage-progress";

type Translate = (key: string) => string;
export type SetupStatusBadge = {
  label: string;
  tone: SettingsStatusTone;
};

export function isFailedCheckStatus(status: string | undefined): boolean {
  return status === "failed" || status === "cancelled" || status === "interrupted";
}

function isVerifyFailure(
  active: EnvironmentSetupRevision | undefined,
  latestCheck?: EnvironmentSetupCheck,
) {
  if (!active || !latestCheck) return false;
  return (
    latestCheck.kind === "verify" &&
    latestCheck.status === "failed" &&
    latestCheck.revision_id === active.id
  );
}

function isFailedOpenCheck(check?: EnvironmentSetupCheck): boolean {
  return check?.status === "failed";
}

export function getSetupStatusBadge(
  t: Translate,
  state: {
    active?: EnvironmentSetupRevision;
    open?: EnvironmentSetupRevision;
    activeRun?: EnvironmentSetupRun;
    failedRun?: EnvironmentSetupRun;
    cleanupErrorRun?: EnvironmentSetupRun;
    latestCheck?: EnvironmentSetupCheck;
    failedOpenCheck?: EnvironmentSetupCheck;
  },
): SetupStatusBadge {
  if (state.failedRun || state.cleanupErrorRun) {
    return { label: t("executors:environmentSetupStatusNeedsAttention"), tone: "attention" };
  }
  if (state.active) {
    if (
      isVerifyFailure(state.active, state.latestCheck) ||
      isFailedOpenCheck(state.failedOpenCheck)
    ) {
      return { label: t("executors:environmentSetupStatusNeedsAttention"), tone: "attention" };
    }
    return { label: t("executors:environmentSetupStatusVerified"), tone: "success" };
  }
  if (isFailedOpenCheck(state.failedOpenCheck) || state.open?.status === "failed") {
    return { label: t("executors:environmentSetupStatusNeedsAttention"), tone: "attention" };
  }
  if (
    state.open ||
    state.activeRun?.status === "starting" ||
    state.activeRun?.status === "active"
  ) {
    return { label: t("executors:environmentSetupStatusSettingUp"), tone: "progress" };
  }
  return { label: t("executors:environmentSetupStatusNotSetUp"), tone: "muted" };
}

function openRunningCheck(
  open: EnvironmentSetupRevision | undefined,
  runningCheck?: EnvironmentSetupCheck,
) {
  if (!open || !runningCheck) return undefined;
  return runningCheck.revision_id === open.id ? runningCheck : undefined;
}

function openFinishedCheck(
  open: EnvironmentSetupRevision | undefined,
  latestCheck?: EnvironmentSetupCheck,
) {
  if (!open || !latestCheck || latestCheck.status === "running") return undefined;
  return latestCheck.revision_id === open.id ? latestCheck : undefined;
}

function failedOpenCheck(
  open: EnvironmentSetupRevision | undefined,
  latestCheck?: EnvironmentSetupCheck,
) {
  const finished = openFinishedCheck(open, latestCheck);
  return finished && isFailedCheckStatus(finished.status) ? finished : undefined;
}

function verifyFailedCheck(
  active: EnvironmentSetupRevision | undefined,
  latestCheck?: EnvironmentSetupCheck,
) {
  if (!active || !latestCheck || latestCheck.kind !== "verify") return undefined;
  if (latestCheck.revision_id !== active.id) return undefined;
  return isFailedCheckStatus(latestCheck.status) ? latestCheck : undefined;
}

function activeRunMatchesOpen(
  open: EnvironmentSetupRevision | undefined,
  activeRun?: EnvironmentSetupRun,
) {
  if (!open?.run_id || !activeRun || activeRun.status !== "active") return false;
  return activeRun.id === open.run_id;
}

function failedRun(snapshot: EnvironmentSetupSnapshot | null): EnvironmentSetupRun | undefined {
  const run = snapshot?.latest_run;
  if (run?.status !== "failed") return undefined;
  // A setup written after the failed launch supersedes it.
  const startedAt = Date.parse(run.created_at);
  const superseded = [snapshot?.open_revision, snapshot?.active_revision].some(
    (revision) => revision && Date.parse(revision.created_at) > startedAt,
  );
  return superseded ? undefined : run;
}

function runCleanupError(
  snapshot: EnvironmentSetupSnapshot | null,
): EnvironmentSetupRun | undefined {
  const run = snapshot?.latest_run;
  return run && ["finished", "failed", "cancelled"].includes(run.status) && run.cleanup_error
    ? run
    : undefined;
}

function deriveSectionStage({
  open,
  openRunning,
  failedOpen,
  activeRun,
}: {
  open?: EnvironmentSetupRevision;
  openRunning?: EnvironmentSetupCheck;
  failedOpen?: EnvironmentSetupCheck;
  activeRun?: EnvironmentSetupRun;
}): SetupStage | null {
  if (open) return openRunning || failedOpen?.status === "failed" ? "check" : "review";
  if (activeRun?.status === "starting" || activeRun?.status === "active") return "agent";
  return null;
}

export function deriveSectionSetup(snapshot: EnvironmentSetupSnapshot | null) {
  const active = snapshot?.active_revision;
  const open = snapshot?.open_revision;
  const activeRun = snapshot?.active_run;
  const failed = failedRun(snapshot);
  const cleanupErrorRun = runCleanupError(snapshot);
  const latestCheck = snapshot?.latest_check;
  const runningCheck = latestCheck?.status === "running" ? latestCheck : undefined;
  const openRunning = openRunningCheck(open, runningCheck);
  const failedOpen = failedOpenCheck(open, latestCheck);
  const verifyFailed = verifyFailedCheck(active, latestCheck);
  const runningAgentCheck = runningCheck?.kind === "agents" ? runningCheck : undefined;
  const agentResults = snapshot?.agent_results ?? [];
  return {
    active,
    open,
    activeRun,
    failedRun: failed,
    cleanupErrorRun,
    latestCheck,
    runningCheck,
    openRunningCheck: openRunning,
    failedOpenCheck: failedOpen,
    verifyFailedCheck: verifyFailed,
    runningAgentCheck,
    activeRunMatchesOpen: activeRunMatchesOpen(open, activeRun),
    stage: deriveSectionStage({ open, openRunning, failedOpen, activeRun }),
    agentResults,
    hasAgentContent: agentResults.length > 0 || Boolean(runningAgentCheck),
    untouched: ![active, open, activeRun, failed, cleanupErrorRun].some(Boolean),
  };
}

export function getFallbackAgentIds(
  agentProfiles: Array<{ id: string; enabled?: boolean; cli_passthrough?: boolean }>,
  agentIds: string[],
): string[] {
  if (agentIds.length > 0) return agentIds;
  return agentProfiles
    .filter((profile) => profile.enabled !== false && !profile.cli_passthrough)
    .map((profile) => profile.id);
}
