import { readFileSync } from "node:fs";
import path from "node:path";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";

export type CursorKind = "older-cursor" | "newer-cursor" | "around" | "latest-window";

export type ShortRecipe = {
  id: string;
  rowCount: number;
  promptMarker: string;
  latestMarker: string;
  createdAt: string;
  rowSpacingMs: number;
};

export type ToolHeavyRecipe = {
  id: string;
  runId: string;
  operationCount: number;
  promptMarker: string;
  runningMarker: string;
  latestMarker: string;
};

export type TimelineRun = {
  id: string;
  turnId: string;
  firstMessageId: string;
  lastMessageId: string;
  operationCount: number;
  startOffsetMs: number;
  intervalMs: number;
  tailOffsetMs: number;
  status: "running" | "complete";
  activeOrdinal: number;
};

export type HiddenRow = {
  id: string;
  type: string;
  content: string;
  createdAtOffsetMs: number;
  visible: boolean;
};

export type TimelineFixture = {
  version: 1;
  anchorAt: string;
  viewport: { width: number; height: number };
  bootWindowRows: number;
  operationMix: string[];
  short: ShortRecipe[];
  toolHeavy: ToolHeavyRecipe[];
  runs: TimelineRun[];
  proseBoundaries: Array<{
    id: string;
    kind: string;
    turnId: string;
    offsetMs: number;
    marker: string;
  }>;
  nested: Array<{
    id: string;
    parentMessageId: string;
    createdAtOffsetMs: number;
    firstChildMessageId: string;
    lastChildMessageId: string;
    childCount: number;
    childStartOffsetMs: number;
    childIntervalMs: number;
    status: string;
    latestAction: string;
  }>;
  hiddenRows: HiddenRow[];
  orderedTimeline: Array<{ kind: string; id: string; offsetMs: number }>;
};

export type SentinelEvidence = {
  eventId: number;
  relation: "top-intersection";
  atMs: number;
  isIntersecting: boolean;
};

export type SentinelEvent = {
  eventId: number;
  atMs: number;
  sessionId: string;
  target: string;
  rootMargin: string;
  isIntersecting: boolean;
  ratio: number;
  top: number;
  bottom: number;
  callbackStack: string[];
};

export type ScrollInputEvent = { type: string; atMs: number; key?: string };

export type PageCallerEvent = {
  transport: "http" | "websocket";
  atMs: number;
  method?: string;
  url?: string;
  id?: string;
  action?: string;
  sessionId?: string;
  payload?: Record<string, unknown>;
  stack: string[];
  sentinel?: SentinelEvidence | null;
};

export type FrameSample = {
  elapsedMs: number;
  listPresent: boolean;
  targetPresent: boolean;
  targetVisible: boolean;
  targetTop: number | null;
  targetBottom: number | null;
  listTop: number | null;
  listBottom: number | null;
  bottomGap: number | null;
  scrollTop: number | null;
  correctPlacement: boolean;
};

export type FrameProbeState = {
  marker: string;
  sessionId: string;
  phase: string;
  phaseStartedAtMs: number;
  running: boolean;
  bootRowCount: number | null;
  bootPayloadBytes: number | null;
  bootHistoryPayloadBytes: number | null;
  bootAtMs: number | null;
  firstPaint: { elapsedMs: number; rowIds: string[]; bottomGap: number | null } | null;
  firstCorrectMs: number | null;
  samples: FrameSample[];
  httpCalls: PageCallerEvent[];
  websocketCalls: PageCallerEvent[];
  sentinelEvents: SentinelEvent[];
  scrollInputEvents: ScrollInputEvent[];
  activeLoads: Map<string, SentinelEvidence>;
  requestedPage: { sessionId: string; before: string } | null;
};

export type ConversationFrameReport = {
  phase: string;
  bootRowCount: number | null;
  bootPayloadBytes: number | null;
  bootHistoryPayloadBytes: number | null;
  bootAtMs: number | null;
  firstCorrectMs: number | null;
  firstPaint: FrameProbeState["firstPaint"];
  targetVisibleFrames: number;
  targetAbsentFrames: number;
  anchorTop: number | null;
  maxDisplacement: number;
  scrollInputEvents: ScrollInputEvent[];
  samples: FrameSample[];
};

export type BaselineHttpExchange = {
  requestId: string;
  atMs: number;
  method: string;
  url: string;
  absoluteUrl: string;
  sessionId: string | null;
  query: Record<string, string>;
  kind: CursorKind;
  before: string | null;
  after: string | null;
  around: string | null;
  callerStack: string[];
  initiatorType: string | null;
  initiatorStack: string[];
  trigger: string;
  sentinel: SentinelEvidence | null;
  status?: number;
  responseAtMs?: number;
  responseBytes?: number;
  rowPayloadBytes?: number | null;
  rowCount?: number | null;
  hasMore?: boolean | null;
  nextCursor?: string | null;
  firstRowId?: string | null;
  lastRowId?: string | null;
  responseError?: string;
};

export type BaselineWebSocketExchange = {
  id: string;
  atMs: number;
  action: string;
  sessionId: string | null;
  kind: CursorKind;
  payload: Record<string, unknown>;
  callerStack: string[];
  trigger: string;
  sentinel: SentinelEvidence | null;
  responseAtMs?: number;
  responseBytes?: number;
  rowPayloadBytes?: number | null;
  rowCount?: number | null;
  hasMore?: boolean | null;
  nextCursor?: string | null;
  firstRowId?: string | null;
  lastRowId?: string | null;
  responseError?: string;
};

export type BaselineTrafficSnapshot = {
  phase: string;
  startedAt: string;
  networkSettled: boolean;
  pendingRequests: string[];
  documentBytes: number;
  httpHistory: BaselineHttpExchange[];
  websocketHistory: BaselineWebSocketExchange[];
  historyPayloadBytes: { boot: number; http: number; websocket: number; total: number };
  httpResponseBytes: number;
  websocketResponseBytes: number;
  responseCaptureErrors: string[];
  sentinelEvents: SentinelEvent[];
  scrollInputEvents: ScrollInputEvent[];
};

export type ConversationPhase = {
  frame: ConversationFrameReport;
  traffic: BaselineTrafficSnapshot;
};

export type BaselineTrafficCapture = {
  beginPhase(name: string): void;
  waitForSettled(timeoutMs?: number): Promise<boolean>;
  snapshot(bootHistoryPayloadBytes: number | null): Promise<BaselineTrafficSnapshot>;
  close(): Promise<void>;
};

export type ConversationMeasurement = {
  kind: "short-direct" | "tool-reload" | "tool-switch";
  fixtureId: string;
  taskId: string;
  sessionId: string;
  latestMarker: string;
  persistedRowCount: number;
  frame: ConversationFrameReport;
  traffic: BaselineTrafficSnapshot;
  switchAway?: ConversationPhase & { taskId: string; sessionId: string };
};

export type SeededToolHeavyTimeline = {
  promptMessageId: string;
  runningMessageId: string;
  turnId: string;
  run: TimelineRun;
  initialMessageIds: string[];
  messageIds: Record<string, string>;
  toolMessageIds: string[];
  toolMessageCount: number;
  hiddenMessageIds: string[];
  expectedPersistedRows: number;
};

function resolveTimelineFixturePath(): string {
  const candidates = [
    path.resolve(process.cwd(), "apps/backend/internal/task/service/testdata/timeline.json"),
    path.resolve(process.cwd(), "../backend/internal/task/service/testdata/timeline.json"),
  ];
  for (const candidate of candidates) {
    try {
      readFileSync(candidate);
      return candidate;
    } catch {
      continue;
    }
  }
  throw new Error("Could not resolve apps/backend/internal/task/service/testdata/timeline.json");
}

function operationMessageId(run: TimelineRun, index: number): string {
  const width = run.operationCount.toString().length;
  return `${run.firstMessageId.slice(0, -width)}${index.toString().padStart(width, "0")}`;
}

export function loadTimelineFixture(): TimelineFixture {
  const fixture = JSON.parse(readFileSync(resolveTimelineFixturePath(), "utf8")) as TimelineFixture;
  if (fixture.version !== 1 || fixture.bootWindowRows < 1 || fixture.operationMix.length === 0) {
    throw new Error("Unsupported conversation timeline fixture");
  }
  for (const recipe of fixture.toolHeavy) {
    const run = fixture.runs.find((candidate) => candidate.id === recipe.runId);
    if (
      !run ||
      run.operationCount !== recipe.operationCount ||
      run.status !== "running" ||
      operationMessageId(run, run.operationCount) !== run.lastMessageId
    ) {
      throw new Error(`Invalid running tool recipe ${recipe.id}`);
    }
  }
  return fixture;
}

export async function createCompletedTimelineTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  startedAt?: string,
) {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      start_agent: false,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const now = new Date().toISOString();
  const response = await apiClient.rawRequest("POST", "/api/v1/_test/task-sessions", {
    task_id: task.id,
    state: "COMPLETED",
    started_at: startedAt ?? now,
    completed_at: now,
  });
  if (!response.ok) {
    throw new Error(`Could not create completed session for ${title} (${response.status})`);
  }
  const session = (await response.json()) as { session_id?: string };
  if (!session.session_id) throw new Error(`Completed task ${title} did not return a session_id`);
  return { ...task, session_id: session.session_id };
}

export async function createRunningTimelineTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  recipe: ToolHeavyRecipe,
  releaseFile: string,
) {
  const description = [
    `e2e:message(${JSON.stringify(recipe.runningMarker)})`,
    `# ${recipe.promptMarker}`,
    `e2e:await_file(${JSON.stringify(releaseFile)})`,
  ].join("\n");
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error(`Running task ${title} did not return a session_id`);
  return task;
}

function timestampAt(base: string, offsetMs: number): string {
  const time = Date.parse(base);
  if (!Number.isFinite(time) || offsetMs < 0) throw new Error("Invalid fixture timestamp");
  return new Date(time + offsetMs).toISOString();
}

export async function seedShortTimeline(
  apiClient: ApiClient,
  sessionId: string,
  recipe: ShortRecipe,
) {
  if (recipe.rowCount < 2 || recipe.rowSpacingMs < 1) {
    throw new Error(`Invalid prose-only recipe ${recipe.id}`);
  }
  const messageIds: string[] = [];
  const prompt = await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    authorType: "user",
    content: recipe.promptMarker,
    createdAt: timestampAt(recipe.createdAt, 0),
    newTurn: true,
    turnStartedAt: timestampAt(recipe.createdAt, 0),
  });
  if (!prompt.turnId) throw new Error(`Prose fixture ${recipe.id} did not create a turn`);
  messageIds.push(prompt.messageId);
  for (let index = 1; index < recipe.rowCount - 1; index += 1) {
    const message = await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      authorType: "agent",
      content: `BASELINE-SHORT-${recipe.rowCount}-ROW-${index}`,
      createdAt: timestampAt(recipe.createdAt, index * recipe.rowSpacingMs),
    });
    messageIds.push(message.messageId);
  }
  const latest = await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    authorType: "agent",
    content: recipe.latestMarker,
    createdAt: timestampAt(recipe.createdAt, (recipe.rowCount - 1) * recipe.rowSpacingMs),
  });
  messageIds.push(latest.messageId);
  await apiClient.completeSessionTurn(prompt.turnId);
  return { turnId: prompt.turnId, messageIds, expectedRowCount: recipe.rowCount };
}

export async function seedToolHeavyTimeline(
  apiClient: ApiClient,
  sessionId: string,
  recipe: ToolHeavyRecipe,
  fixture: TimelineFixture,
): Promise<SeededToolHeavyTimeline> {
  const run = fixture.runs.find((candidate) => candidate.id === recipe.runId);
  if (!run) throw new Error(`Timeline run ${recipe.runId} is missing`);
  const initial = await apiClient.listSessionMessages(sessionId);
  const prompt = initial.messages.find(
    (message) => message.author_type === "user" && message.content.includes(recipe.promptMarker),
  );
  const runningMessage = initial.messages.find(
    (message) => message.author_type === "agent" && message.content === recipe.runningMarker,
  );
  if (
    !prompt ||
    !prompt.created_at ||
    !prompt.turn_id ||
    !prompt.content.includes(recipe.promptMarker)
  ) {
    const observed = initial.messages.map(
      (message) =>
        `${message.type ?? "unknown"}:${message.author_type}:${message.content.slice(0, 60)}`,
    );
    throw new Error(
      `Running fixture ${recipe.id} has no matching active prompt: ${observed.join(" | ")}`,
    );
  }
  if (!runningMessage || runningMessage.turn_id !== prompt.turn_id) {
    throw new Error(`Running fixture ${recipe.id} has no active turn marker`);
  }
  const createdAtValues = initial.messages
    .map((message) => Date.parse(message.created_at ?? ""))
    .filter(Number.isFinite);
  const latestInitialAt = Math.max(...createdAtValues);
  if (!Number.isFinite(latestInitialAt))
    throw new Error(`Running fixture ${recipe.id} has no row time`);

  const entries: Array<{
    plannedId: string;
    offsetMs: number;
    type: string;
    content: string;
    metadata: Record<string, unknown>;
  }> = fixture.hiddenRows
    .filter(
      (row) => row.createdAtOffsetMs < run.startOffsetMs + run.operationCount * run.intervalMs,
    )
    .map((row) => ({
      plannedId: row.id,
      offsetMs: row.createdAtOffsetMs,
      type: row.type,
      content: row.content,
      metadata: {},
    }));
  for (let index = 1; index <= run.operationCount; index += 1) {
    const operation = fixture.operationMix[(index - 1) % fixture.operationMix.length];
    entries.push({
      plannedId: operationMessageId(run, index),
      offsetMs: run.startOffsetMs + (index - 1) * run.intervalMs,
      type: operation,
      content: `synthetic ${operation} operation ${index}`,
      metadata: {
        status: index === run.activeOrdinal ? "running" : "complete",
        tool_call_id: `${recipe.id}-${index}`,
        title: recipe.id,
        normalized: { operation, index },
      },
    });
  }
  entries.sort(
    (left, right) =>
      left.offsetMs - right.offsetMs || left.plannedId.localeCompare(right.plannedId),
  );

  const anchor = latestInitialAt;
  const messageIds: Record<string, string> = {};
  const toolMessageIds: string[] = [];
  for (const entry of entries) {
    const seeded = await apiClient.seedSessionMessage(sessionId, {
      type: entry.type,
      content: entry.content,
      metadata: entry.metadata,
      createdAt: timestampAt(new Date(anchor).toISOString(), entry.offsetMs),
    });
    messageIds[entry.plannedId] = seeded.messageId;
    if (
      entry.plannedId.startsWith(run.firstMessageId.slice(0, -run.operationCount.toString().length))
    ) {
      toolMessageIds.push(seeded.messageId);
    }
  }
  const latest = await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    authorType: "agent",
    content: recipe.latestMarker,
    createdAt: timestampAt(
      new Date(anchor).toISOString(),
      run.startOffsetMs + (run.operationCount - 1) * run.intervalMs + run.tailOffsetMs,
    ),
  });
  messageIds[`${recipe.id}-latest`] = latest.messageId;
  return {
    promptMessageId: prompt.id,
    runningMessageId: runningMessage.id,
    turnId: prompt.turn_id,
    run,
    initialMessageIds: initial.messages.map((message) => message.id),
    messageIds,
    toolMessageIds,
    toolMessageCount: toolMessageIds.length,
    hiddenMessageIds: fixture.hiddenRows
      .filter((row) => messageIds[row.id] !== undefined)
      .map((row) => messageIds[row.id]),
    expectedPersistedRows: initial.messages.length + entries.length + 1,
  };
}

export async function seedSiblingTimeline(apiClient: ApiClient, sessionId: string, marker: string) {
  const prompt = await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    authorType: "user",
    content: `${marker}-PROMPT`,
    newTurn: true,
  });
  const latest = await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    authorType: "agent",
    content: marker,
  });
  if (prompt.turnId) await apiClient.completeSessionTurn(prompt.turnId);
  return { messageIds: [prompt.messageId, latest.messageId], expectedRowCount: 2 };
}

export { attachBaselineTrafficCapture } from "./conversation-first-traffic";
export {
  captureConversationPhase,
  installConversationFrameProbe,
  resetConversationFrameProbe,
  stopConversationFrameProbe,
  waitForConversationStable,
} from "./conversation-first-frame";
