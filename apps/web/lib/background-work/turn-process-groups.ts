import type {
  TurnProcessGroupListResponse,
  WorkloadCapabilities,
  WorkloadRunObservation,
} from "@/lib/types/background-work";

const TURN_PROCESS_GROUP_WORK_ID_PREFIX = "turn-process-group:";
const TURN_PROCESS_GROUP_STOP_DATA_PREFIX = "kandev_process_group:";

export type TurnProcessGroupProjection = {
  workloads: WorkloadRunObservation[];
  handleByWorkId: Record<string, string>;
  unreportedWorkIds: ReadonlySet<string>;
  status: TurnProcessGroupListResponse["status"];
  holdRevision?: string;
};

function withProcessGroupStop(capabilities: WorkloadCapabilities): WorkloadCapabilities {
  return {
    ...capabilities,
    actions: {
      ...capabilities.actions,
      stop: { supported: true, available: true },
    },
  };
}

function unreportedProcessGroupWorkload(
  workId: string,
  command: string,
  startedAt: string,
  stopAvailable: boolean,
): WorkloadRunObservation {
  const actions = stopAvailable ? { stop: { supported: true, available: true } } : undefined;
  return {
    work_id: workId,
    kind: "shell",
    title: command,
    command,
    state: "running",
    capabilities: {
      discovery: "snapshot",
      output: "none",
      transcript: false,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
      ...(actions ? { actions } : {}),
    },
    output: "",
    started_at: startedAt,
    revision: 0,
  };
}

export function projectTurnProcessGroups(
  workloads: WorkloadRunObservation[],
  response: TurnProcessGroupListResponse,
): TurnProcessGroupProjection {
  const projected = [...workloads];
  const handleByWorkId: Record<string, string> = {};
  const unreportedWorkIds = new Set<string>();

  if (response.status === "known" || response.status === "unknown") {
    const indexesByWorkId = new Map(projected.map((work, index) => [work.work_id, index]));
    for (const group of response.groups ?? [])
      addProjectedProcessGroup({
        group,
        response,
        projected,
        indexesByWorkId,
        handleByWorkId,
        unreportedWorkIds,
      });
  }

  return {
    workloads: projected,
    handleByWorkId,
    unreportedWorkIds,
    status: response.status,
    holdRevision: response.hold_revision,
  };
}

function addProjectedProcessGroup({
  group,
  response,
  projected,
  indexesByWorkId,
  handleByWorkId,
  unreportedWorkIds,
}: {
  group: NonNullable<TurnProcessGroupListResponse["groups"]>[number];
  response: TurnProcessGroupListResponse;
  projected: WorkloadRunObservation[];
  indexesByWorkId: Map<string, number>;
  handleByWorkId: Record<string, string>;
  unreportedWorkIds: Set<string>;
}) {
  if (!group.handle || !group.command) return;
  const canStop = group.stop_available && Boolean(response.hold_revision);
  const matchedIndex = group.matched_work_id
    ? indexesByWorkId.get(group.matched_work_id)
    : undefined;
  if (matchedIndex !== undefined) {
    const matched = projected[matchedIndex];
    if (matched && canStop) {
      projected[matchedIndex] = {
        ...matched,
        capabilities: withProcessGroupStop(matched.capabilities),
      };
      handleByWorkId[matched.work_id] = group.handle;
    }
    return;
  }

  const workId = `${TURN_PROCESS_GROUP_WORK_ID_PREFIX}${group.handle}`;
  projected.push(unreportedProcessGroupWorkload(workId, group.command, group.started_at, canStop));
  unreportedWorkIds.add(workId);
  if (canStop) handleByWorkId[workId] = group.handle;
}

export function turnProcessGroupStopData(handle: string): string {
  return `${TURN_PROCESS_GROUP_STOP_DATA_PREFIX}${handle.trim()}`;
}
