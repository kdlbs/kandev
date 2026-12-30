import type { RunState, WorkloadRunObservation } from "@/lib/types/background-work";
import type { TaskSession } from "@/lib/types/http";
import type { SubagentRun } from "@/lib/types/subagent-run";

export type AgentState =
  | "running"
  | "waiting"
  | "completed"
  | "failed"
  | "stopped"
  | "started"
  | "unknown";

export type AgentView = {
  id: string;
  title?: string;
  state: AgentState;
  startedAt?: string;
  finishedAt?: string;
  durationMs?: number;
  model?: string;
  tokens?: number;
  toolUses?: number;
  subagentType?: string;
  resultPreview?: string;
  hasDetails: boolean;
  /** No launch call exists, so there are no messages to read. */
  workloadOnly?: boolean;
  sourceMessageId?: string;
  workload?: WorkloadRunObservation;
  depth: number;
  parentId?: string;
};

const LIVE_AGENT_STATUSES = new Set([
  "pending",
  "pendingInit",
  "started",
  "running",
  "async_launched",
  "in_progress",
  "waiting",
]);

function workloadState(state: RunState): AgentState {
  switch (state) {
    case "running":
      return "running";
    case "waiting":
      return "waiting";
    case "completed":
      return "completed";
    case "failed":
      return "failed";
    case "interrupted":
      return "stopped";
    case "ended":
    case "unknown":
    default:
      return "unknown";
  }
}

function outcomeFromStatus(status: string | undefined): AgentState | undefined {
  switch (status) {
    case "completed":
    case "complete":
    case "success":
      return "completed";
    case "failed":
    case "error":
    case "errored":
    case "notFound":
      return "failed";
    case "cancelled":
    case "canceled":
    case "interrupted":
    case "stopped":
    case "shutdown":
      return "stopped";
    case "unknown":
    case "ended":
      return "unknown";
    default:
      return undefined;
  }
}

function agentReportedOutcome(status: string | undefined): AgentState | undefined {
  if (!status) return undefined;
  const outcome = outcomeFromStatus(status);
  if (outcome) return outcome;
  if (LIVE_AGENT_STATUSES.has(status)) return undefined;
  return "unknown";
}

export function matchSubagentWorkload(
  run: SubagentRun | null | undefined,
  workload: WorkloadRunObservation | null | undefined,
): boolean {
  if (!run || !workload || workload.kind !== "subagent") return false;
  const workId = workload.work_id ?? "";
  const sourceCallId = workload.source_call_id ?? "";
  if (run.tool_call_id && (run.tool_call_id === sourceCallId || run.tool_call_id === workId)) {
    return true;
  }
  if (run.agent_id && (run.agent_id === workId || run.agent_id === sourceCallId)) {
    return true;
  }
  if (run.child_session_id && run.child_session_id === workId) {
    return true;
  }
  return false;
}

function matchingWorkload(
  run: SubagentRun | null | undefined,
  workload: WorkloadRunObservation | null | undefined,
): WorkloadRunObservation | undefined {
  if (!workload || workload.kind !== "subagent") return undefined;
  if (!run) return workload;
  return matchSubagentWorkload(run, workload) ? workload : undefined;
}

type AgentStateEvidence = {
  run?: SubagentRun | null;
  workload?: WorkloadRunObservation | null;
  turnActive?: boolean;
};

export function deriveAgentState(evidence: AgentStateEvidence): AgentState {
  const state = reportedAgentState(evidence);
  return evidence.run?.waiting && state === "running" ? "waiting" : state;
}

function reportedAgentState({ run, workload, turnActive = false }: AgentStateEvidence): AgentState {
  const matched = matchingWorkload(run, workload);
  if (matched) {
    const state = workloadState(matched.state);
    // A workload that stopped reporting does not retract the launch's outcome.
    return state === "unknown" ? (launchOutcome(run) ?? state) : state;
  }
  if (run?.is_async) {
    return agentReportedOutcome(run.agent_status) ?? "started";
  }
  // A pending request proves that the agent is still live.
  return launchOutcome(run) ?? (turnActive || run?.waiting ? "running" : "unknown");
}

// A detached launch's tool_status describes the launch, not the agent.
function launchOutcome(run: SubagentRun | null | undefined): AgentState | undefined {
  return run?.is_async
    ? agentReportedOutcome(run.agent_status)
    : outcomeFromStatus(run?.tool_status);
}

function nonEmpty(value: string | null | undefined): string | undefined {
  return value ? value : undefined;
}

const FINISHED_STATES = new Set<AgentState>(["completed", "failed", "stopped"]);

// A detached launch settles as soon as its agent starts, so settled_at is the
// agent's end only when the agent itself has finished.
export function runFinishedAt(
  run: SubagentRun,
  workload: WorkloadRunObservation | undefined,
  state: AgentState,
): string | undefined {
  // An ended or unknown workload's finish time is when tracking stopped.
  if (workload && workloadState(workload.state) !== "unknown") {
    return nonEmpty(workload.finished_at);
  }
  if (run.is_async || !FINISHED_STATES.has(state)) return undefined;
  return nonEmpty(run.settled_at);
}

function makeRunView(
  run: SubagentRun,
  workload: WorkloadRunObservation | undefined,
  turnActive: boolean,
): AgentView {
  const state = deriveAgentState({ run, workload, turnActive });
  return {
    id: run.tool_call_id,
    title: nonEmpty(run.title) ?? nonEmpty(workload?.title),
    state,
    startedAt: nonEmpty(run.observed_at) ?? nonEmpty(workload?.started_at),
    finishedAt: runFinishedAt(run, workload, state),
    durationMs: run.duration_ms ?? undefined,
    model: nonEmpty(run.model),
    tokens: run.total_tokens ?? undefined,
    toolUses: run.tool_use_count ?? undefined,
    subagentType: nonEmpty(run.subagent_type),
    resultPreview: nonEmpty(run.result_preview),
    hasDetails: run.has_details,
    sourceMessageId: nonEmpty(run.source_message_id),
    workload,
    depth: 0,
    parentId: nonEmpty(run.parent_tool_call_id),
  };
}

function makeWorkloadView(workload: WorkloadRunObservation, turnActive: boolean): AgentView {
  return {
    id: workload.work_id,
    title: nonEmpty(workload.title),
    state: deriveAgentState({ run: undefined, workload, turnActive }),
    startedAt: nonEmpty(workload.started_at),
    finishedAt: nonEmpty(workload.finished_at),
    hasDetails: Boolean(workload.output) || workload.capabilities.output !== "none",
    workloadOnly: true,
    workload,
    depth: 0,
    parentId: nonEmpty(workload.parent_work_id),
  };
}

function bestMatchingWorkload(
  run: SubagentRun,
  workloads: readonly WorkloadRunObservation[],
): WorkloadRunObservation | undefined {
  let match: WorkloadRunObservation | undefined;
  for (const workload of workloads) {
    if (!matchSubagentWorkload(run, workload)) continue;
    if (!match || workload.revision >= match.revision) match = workload;
  }
  return match;
}

function clearInvalidParents(views: AgentView[], byId: Map<string, AgentView>): void {
  for (const view of views) {
    if (!view.parentId || view.parentId === view.id || !byId.has(view.parentId)) {
      view.parentId = undefined;
    }
  }
}

function breakCycleFrom(start: AgentView, byId: Map<string, AgentView>, done: Set<string>): void {
  const path: AgentView[] = [];
  const positions = new Map<string, number>();
  let current: AgentView | undefined = start;
  while (current && !done.has(current.id)) {
    const seenAt = positions.get(current.id);
    if (seenAt !== undefined) {
      for (let index = seenAt; index < path.length; index++) {
        path[index]!.parentId = undefined;
      }
      break;
    }
    positions.set(current.id, path.length);
    path.push(current);
    current = current.parentId ? byId.get(current.parentId) : undefined;
  }
  for (const node of path) done.add(node.id);
}

function breakParentCycles(views: AgentView[]): Map<string, AgentView> {
  const byId = new Map(views.map((view) => [view.id, view]));
  clearInvalidParents(views, byId);
  const done = new Set<string>();
  for (const view of views) {
    if (!done.has(view.id)) breakCycleFrom(view, byId, done);
  }
  return byId;
}

function stateRank(state: AgentState): number {
  if (state === "running" || state === "waiting") return 0;
  if (state === "failed") return 1;
  return 2;
}

function timestampValue(value: string | undefined): number {
  if (!value) return Number.NEGATIVE_INFINITY;
  const parsed = Date.parse(value);
  return Number.isNaN(parsed) ? Number.NEGATIVE_INFINITY : parsed;
}

function compareAgentViews(left: AgentView, right: AgentView): number {
  const rank = stateRank(left.state) - stateRank(right.state);
  if (rank !== 0) return rank;
  return timestampValue(right.startedAt) - timestampValue(left.startedAt);
}

function attachChildren(views: AgentView[]): {
  roots: AgentView[];
  childrenById: Map<string, AgentView[]>;
} {
  const byId = breakParentCycles(views);
  const roots: AgentView[] = [];
  const childrenById = new Map<string, AgentView[]>();
  for (const view of views) {
    if (view.parentId && byId.has(view.parentId)) {
      const children = childrenById.get(view.parentId) ?? [];
      children.push(view);
      childrenById.set(view.parentId, children);
    } else {
      roots.push(view);
    }
  }
  const queue = [...roots];
  for (const root of roots) root.depth = 0;
  while (queue.length > 0) {
    const parent = queue.shift()!;
    for (const child of childrenById.get(parent.id) ?? []) {
      child.depth = parent.depth + 1;
      queue.push(child);
    }
  }
  return { roots, childrenById };
}

function flattenOrderedViews(
  roots: AgentView[],
  childrenById: Map<string, AgentView[]>,
): AgentView[] {
  const ordered: AgentView[] = [];
  const append = (view: AgentView) => {
    ordered.push(view);
    const children = [...(childrenById.get(view.id) ?? [])].sort(compareAgentViews);
    for (const child of children) append(child);
  };
  for (const root of [...roots].sort(compareAgentViews)) append(root);
  return ordered;
}

export function buildAgentViews({
  runs,
  workloads,
  turnActive = false,
  activeTurnId,
}: {
  runs?: readonly SubagentRun[];
  workloads?: readonly WorkloadRunObservation[];
  turnActive?: boolean;
  activeTurnId?: string | null;
}): AgentView[] {
  const inputRuns = runs ?? [];
  const subagentWorkloads = (workloads ?? []).filter((workload) => workload.kind === "subagent");
  const matchedWorkloadIds = new Set<string>();
  const views: AgentView[] = [];
  for (const run of inputRuns) {
    const workload = bestMatchingWorkload(run, subagentWorkloads);
    if (workload) matchedWorkloadIds.add(workload.work_id);
    // Only the turn that holds a launch can keep that launch running.
    const ownTurnActive = turnActive && (!run.turn_id || run.turn_id === activeTurnId);
    views.push(makeRunView(run, workload, ownTurnActive));
  }
  for (const workload of subagentWorkloads) {
    if (matchedWorkloadIds.has(workload.work_id)) continue;
    views.push(makeWorkloadView(workload, turnActive));
  }
  const { roots, childrenById } = attachChildren(views);
  return flattenOrderedViews(roots, childrenById);
}

// A request for the user parks the session in WAITING_FOR_INPUT mid-turn.
export function isTurnOpen(session: TaskSession | undefined): boolean {
  if (!session) return false;
  if (session.state === "STARTING" || session.state === "RUNNING") return true;
  return session.state === "WAITING_FOR_INPUT" && Boolean(session.pending_action);
}

/** Counts unfinished agents as running, including those that wait on the user. */
export function countAgents(views: readonly AgentView[]): { running: number; failed: number } {
  let running = 0;
  let failed = 0;
  for (const view of views) {
    if (view.state === "running" || view.state === "waiting") running++;
    else if (view.state === "failed") failed++;
  }
  return { running, failed };
}
