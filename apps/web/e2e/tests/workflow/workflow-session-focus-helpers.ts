import fs from "node:fs";
import path from "node:path";
import type { Page, WebSocketRoute } from "@playwright/test";
import { expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import {
  createWorkflowAgentProfiles,
  waitForWorkflowProfileSession,
} from "./workflow-agent-switch-helpers";

export type WorkflowSessionFocusScenario = {
  workflow: { id: string };
  source: { id: string; name: string };
  destination: { id: string; name: string };
  task: { id: string };
  sourceSessionId: string;
  secondarySessionId: string;
};

type WorkflowFocusAttachment = {
  type: string;
  data: string;
  mime_type: string;
  name?: string;
  delivery_mode?: "prompt" | "path";
};

export type WorkflowSessionFocusOptions = {
  description?: string;
  destinationPrompt?: string;
  attachments?: WorkflowFocusAttachment[];
  destinationProfile?: {
    require_exact_model?: boolean;
    env_vars?: Array<{ key: string; value?: string; secret_id?: string }>;
    command_prefix?: string;
  };
};

function destinationProfileOptions(target: "new" | "initial" | "profile", profileBId: string) {
  if (target === "new") {
    return {
      session_target: { kind: "initial" as const },
      profile_session_start_policy: "new" as const,
    };
  }
  if (target === "initial") return { session_target: { kind: "initial" as const } };
  return { agent_profile_id: profileBId, profile_session_start_policy: "new" as const };
}

export async function createWorkflowSessionFocusScenario(
  apiClient: ApiClient,
  seedData: SeedData,
  target: "new" | "initial" | "profile",
  options: WorkflowSessionFocusOptions = {},
): Promise<WorkflowSessionFocusScenario> {
  const { profileA, profileB } = await createWorkflowAgentProfiles(
    apiClient,
    seedData.agentProfileId,
  );
  if (options.destinationProfile) {
    await apiClient.updateAgentProfile(profileB.id, options.destinationProfile);
  }
  const workflow = await apiClient.createWorkflow(
    seedData.workspaceId,
    `Workflow session focus ${target}`,
  );
  const source = await apiClient.createWorkflowStep(workflow.id, "Source", 0, {
    is_start_step: true,
  });
  const destination = await apiClient.createWorkflowStep(workflow.id, "Destination", 1);

  await apiClient.updateWorkflowStep(source.id, {
    agent_profile_id: profileA.id,
    profile_session_end_policy: "park",
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  await apiClient.updateWorkflowStep(destination.id, {
    ...destinationProfileOptions(target, profileB.id),
    prompt: options.destinationPrompt ?? `e2e:message("workflow-focus-${target}")`,
    profile_session_end_policy: "park",
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });

  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    `Workflow session focus ${target} task`,
    profileA.id,
    {
      description: options.description ?? "",
      attachments: options.attachments,
      workflow_id: workflow.id,
      workflow_step_id: source.id,
      repository_ids: [seedData.repositoryId],
    },
  );
  const sourceSessionId = await waitForWorkflowProfileSession(
    apiClient,
    task.id,
    profileA.id,
    60_000,
  );

  const secondary = await apiClient.launchSession({
    task_id: task.id,
    agent_profile_id: profileA.id,
    executor_profile_id: seedData.worktreeExecutorProfileId,
    workflow_step_id: source.id,
    prompt: 'e2e:message("workflow-focus-secondary")',
  });
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(task.id);
        return sessions.find((session) => session.id === secondary.session_id)?.state;
      },
      { timeout: 30_000, message: "secondary focus session never became idle" },
    )
    .toBe("WAITING_FOR_INPUT");
  await apiClient.setPrimarySession(sourceSessionId);

  return {
    workflow,
    source: { ...source, name: "Source" },
    destination: { ...destination, name: "Destination" },
    task,
    sourceSessionId,
    secondarySessionId: secondary.session_id,
  };
}

export async function waitForNewWorkflowSession(
  apiClient: ApiClient,
  taskId: string,
  excludedSessionIds: readonly string[],
): Promise<string> {
  let sessionId = "";
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(taskId);
        sessionId =
          sessions.find((session) => !excludedSessionIds.includes(session.id) && session.is_primary)
            ?.id ?? "";
        return sessionId;
      },
      { timeout: 30_000, message: "workflow move did not create its destination session" },
    )
    .not.toBe("");
  return sessionId;
}

export function createWorkflowPromptGateWrapper(gateDirectory: string, gateFile: string): string {
  const directory = fs.mkdtempSync(path.join(gateDirectory, "workflow-prompt-gate-"));
  const wrapper = path.join(directory, "launcher");
  const quote = (value: string) => `'${value.replaceAll("'", "'\\''")}'`;
  fs.writeFileSync(
    wrapper,
    `#!/bin/sh
[ "$1" = "$PWD" ] || exit 2
shift
while [ ! -f ${quote(gateFile)} ]; do sleep 0.05; done
exec "$@"
`,
    { mode: 0o700 },
  );
  return `${JSON.stringify(wrapper)} "{{kandev.work_dir}}"`;
}

export type WorkflowFocusRowRecord = {
  sessionId: string;
  rowId: string;
  kind: "user" | "synthetic";
  text: string;
  accessibleText: string;
};

const FOCUS_ROWS_STORAGE_KEY = "kandev.e2e.workflowFocusRows";

/**
 * Records user-message rows for every session from before React mounts. The
 * browser persists the log in sessionStorage so reloads retain rows that were
 * added and later removed.
 */
export async function installWorkflowFocusRowObserver(page: Page): Promise<void> {
  await page.addInitScript(
    ({ storageKey }: { storageKey: string }) => {
      type RowRecord = {
        sessionId: string;
        rowId: string;
        kind: "user" | "synthetic";
        text: string;
        accessibleText: string;
      };
      type FocusWindow = Window & {
        __KANDEV_WORKFLOW_FOCUS_ROWS__?: RowRecord[];
        __KANDEV_WORKFLOW_FOCUS_OBSERVER__?: MutationObserver;
      };
      const focusWindow = window as FocusWindow;
      if (focusWindow.__KANDEV_WORKFLOW_FOCUS_OBSERVER__) return;
      let rows: RowRecord[] = [];
      try {
        const stored = JSON.parse(sessionStorage.getItem(storageKey) ?? "[]") as unknown;
        if (Array.isArray(stored)) rows = stored as RowRecord[];
      } catch {
        rows = [];
      }
      focusWindow.__KANDEV_WORKFLOW_FOCUS_ROWS__ = rows;
      const seen = new WeakSet<Element>();
      const persist = () => {
        try {
          sessionStorage.setItem(storageKey, JSON.stringify(rows));
        } catch {
          // Storage limits do not invalidate the in-memory row log.
        }
      };
      const sessionFor = (node: Node | null): string => {
        let element: Element | null = null;
        if (node instanceof Element) element = node;
        else if (node instanceof Node) element = node.parentElement;
        return (
          element?.closest('[data-testid="session-chat"]')?.getAttribute("data-session-id") ?? ""
        );
      };
      const matchesIn = (root: Element, selector: string): Element[] =>
        root.matches(selector) ? [root] : Array.from(root.querySelectorAll(selector));
      const recordRow = (row: RowRecord) => {
        rows.push(row);
        persist();
      };
      const recordBubble = (bubble: Element, targetSession: string) => {
        if (seen.has(bubble)) return;
        seen.add(bubble);
        const row = bubble.closest("[data-chat-motion-item]");
        if (row) seen.add(row);
        const rowId = row?.getAttribute("data-chat-motion-item") ?? "user-message";
        const kind = rowId === "task-description" ? "synthetic" : "user";
        recordRow({
          sessionId: targetSession || sessionFor(bubble),
          rowId,
          kind,
          text: bubble.textContent ?? "",
          accessibleText: row?.textContent ?? bubble.textContent ?? "",
        });
      };
      const recordSynthetic = (row: Element, targetSession: string) => {
        if (seen.has(row)) return;
        seen.add(row);
        recordRow({
          sessionId: targetSession || sessionFor(row),
          rowId: "task-description",
          kind: "synthetic",
          text: row.textContent ?? "",
          accessibleText: row.getAttribute("aria-label") ?? row.textContent ?? "",
        });
      };
      const recordAddedElement = (added: Element, targetSession: string) => {
        for (const bubble of matchesIn(added, '[data-testid="user-message-bubble"]')) {
          recordBubble(bubble, targetSession);
        }
        for (const row of matchesIn(added, '[data-chat-motion-item="task-description"]')) {
          recordSynthetic(row, targetSession);
        }
      };
      const recordNode = (record: MutationRecord) => {
        const targetSession = sessionFor(record.target);
        for (const added of Array.from(record.addedNodes)) {
          if (added instanceof Element) recordAddedElement(added, targetSession);
        }
      };
      const observer = new MutationObserver((records) => records.forEach(recordNode));
      observer.observe(document, { childList: true, subtree: true });
      focusWindow.__KANDEV_WORKFLOW_FOCUS_OBSERVER__ = observer;
    },
    { storageKey: FOCUS_ROWS_STORAGE_KEY },
  );
}

export async function readWorkflowFocusRows(page: Page): Promise<WorkflowFocusRowRecord[]> {
  return page.evaluate((storageKey: string) => {
    try {
      const stored = JSON.parse(sessionStorage.getItem(storageKey) ?? "[]") as unknown;
      return Array.isArray(stored) ? stored : [];
    } catch {
      return [];
    }
  }, FOCUS_ROWS_STORAGE_KEY) as Promise<WorkflowFocusRowRecord[]>;
}

function asRecord(value: unknown): Record<string, unknown> | null {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : null;
}

function parseWireFrame(part: string): Record<string, unknown> | null {
  try {
    return asRecord(JSON.parse(part));
  } catch {
    return null;
  }
}

function isUserMessagePayload(payload: Record<string, unknown> | null): boolean {
  return payload?.author_type === "user";
}

function hasUserConversationOperation(payload: Record<string, unknown> | null): boolean {
  if (!payload || !Array.isArray(payload.operations)) return false;
  return payload.operations.some((entry) => {
    const operation = asRecord(entry);
    if (!operation || operation.kind !== "upsert" || operation.entity !== "message") {
      return false;
    }
    return isUserMessagePayload(asRecord(operation.message));
  });
}

function sanitizedHistoryPayload(
  payload: Record<string, unknown>,
): { payload: Record<string, unknown>; removedIds: Set<string> } | null {
  // A timeline read carries rows; a raw read carries messages.
  const key = Array.isArray(payload.rows) ? "rows" : "messages";
  const entries = payload[key];
  if (!Array.isArray(entries)) return null;
  const removedIds = new Set<string>();
  const kept = entries.filter((entry) => {
    const message = key === "rows" ? asRecord(asRecord(entry)?.message) : asRecord(entry);
    if (message?.author_type !== "user") return true;
    if (typeof message.id === "string") removedIds.add(message.id);
    return false;
  });
  if (removedIds.size === 0) return null;
  const sanitized: Record<string, unknown> = { ...payload, [key]: kept };
  const coverage = asRecord(payload.turn_coverage);
  if (coverage && Array.isArray(coverage.message_ids)) {
    sanitized.turn_coverage = {
      ...coverage,
      message_ids: coverage.message_ids.filter(
        (id) => typeof id !== "string" || !removedIds.has(id),
      ),
    };
  }
  return { payload: sanitized, removedIds };
}

type HeldFrame = { socket: WebSocketRoute; frame: string };

const WORKFLOW_GATE_ARMED_KEY = "kandev.e2e.workflowUserMessageGateArmed";

async function installWorkflowBootPayloadSanitizer(
  page: Page,
  knownSessionIds: readonly string[],
): Promise<void> {
  await page.addInitScript(
    ({ armedKey, knownIds }: { armedKey: string; knownIds: string[] }) => {
      const known = new Set(knownIds);
      const isRecord = (value: unknown): value is Record<string, unknown> =>
        Boolean(value) && typeof value === "object" && !Array.isArray(value);
      const stripSessionRows = (state: unknown) => {
        if (!isRecord(state)) return;
        const boot = isRecord(state.timelineBoot) ? state.timelineBoot : null;
        const window = boot && isRecord(boot.window) ? boot.window : null;
        if (window && Array.isArray(window.rows) && !known.has(String(boot?.sessionId))) {
          window.rows = window.rows.filter(
            (row) =>
              !(isRecord(row) && isRecord(row.message) && row.message.author_type === "user"),
          );
        }
        if (!isRecord(state.messages)) return;
        const messages = state.messages;
        if (!isRecord(messages.bySession)) return;
        for (const sessionId of Object.keys(messages.bySession)) {
          if (known.has(sessionId)) continue;
          const rows = messages.bySession[sessionId];
          if (!Array.isArray(rows)) continue;
          messages.bySession[sessionId] = rows.filter(
            (row) => !(isRecord(row) && row.author_type === "user"),
          );
        }
      };
      const sanitize = (value: unknown): unknown => {
        if (!isRecord(value) || window.sessionStorage.getItem(armedKey) !== "1") return value;
        stripSessionRows(value.initialState);
        const routeData = isRecord(value.routeData) ? value.routeData : null;
        const taskDetail = isRecord(routeData?.taskDetail) ? routeData.taskDetail : null;
        stripSessionRows(taskDetail?.initialState);
        return value;
      };
      let stored: unknown;
      Object.defineProperty(window, "__KANDEV_BOOT_PAYLOAD__", {
        configurable: true,
        enumerable: true,
        get: () => stored,
        set: (value: unknown) => {
          stored = sanitize(value);
        },
      });
    },
    { armedKey: WORKFLOW_GATE_ARMED_KEY, knownIds: [...knownSessionIds] },
  );
}

export type WorkflowUserMessageGate = {
  arm: () => Promise<void>;
  heldUserMessageCount: () => number;
  heldHistoryCount: () => number;
  release: () => void;
};

/**
 * Holds destination user-message rows across boot payload, message-list
 * history, and live transcript updates while status and control frames continue
 * to flow.
 */
export async function installWorkflowUserMessageGate(
  page: Page,
  existingSessionIds: readonly string[],
): Promise<WorkflowUserMessageGate> {
  const knownSessions = new Set(existingSessionIds);
  const pendingListRequests = new Map<string, string>();
  const blockedOrderedSessions = new Set<string>();
  const blockedConversationSessions = new Set<string>();
  const held: HeldFrame[] = [];
  let armed = false;
  let heldUserMessages = 0;
  let heldHistories = 0;

  const isCandidate = (sessionId: unknown): sessionId is string =>
    armed && typeof sessionId === "string" && sessionId !== "" && !knownSessions.has(sessionId);
  const hold = (socket: WebSocketRoute, frame: string) => {
    held.push({ socket, frame });
  };

  const handleHistoryResponse = (
    socket: WebSocketRoute,
    part: string,
    frame: Record<string, unknown>,
  ): boolean => {
    if (frame.action !== "message.list" || typeof frame.id !== "string") return false;
    if (frame.type !== "response" && frame.type !== "error") return false;
    const sessionId = pendingListRequests.get(frame.id);
    pendingListRequests.delete(frame.id);
    if (!isCandidate(sessionId)) return false;
    const payload = asRecord(frame.payload);
    const sanitized = payload ? sanitizedHistoryPayload(payload) : null;
    if (!sanitized) return false;
    heldHistories += 1;
    socket.send(JSON.stringify({ ...frame, payload: sanitized.payload }));
    return true;
  };

  const handleConversationChange = (
    socket: WebSocketRoute,
    part: string,
    frame: Record<string, unknown>,
  ): boolean => {
    if (frame.type !== "notification" || frame.action !== "session.conversation.changed") {
      return false;
    }
    const payload = asRecord(frame.payload);
    const sessionId = payload?.session_id;
    if (!isCandidate(sessionId)) return false;
    const hasUserMessage = hasUserConversationOperation(payload);
    if (!blockedConversationSessions.has(sessionId) && !hasUserMessage) return false;
    blockedConversationSessions.add(sessionId);
    if (hasUserMessage) heldUserMessages += 1;
    hold(socket, part);
    return true;
  };

  const handleSessionEvent = (
    socket: WebSocketRoute,
    part: string,
    frame: Record<string, unknown>,
  ): boolean => {
    if (frame.type !== "session.event") return false;
    const sessionId = frame.session_id;
    if (!isCandidate(sessionId)) return false;
    const payload = asRecord(frame.payload);
    const isUserMutation =
      (frame.event_type === "message.added" || frame.event_type === "message.updated") &&
      isUserMessagePayload(payload);
    if (!blockedOrderedSessions.has(sessionId) && !isUserMutation) return false;
    blockedOrderedSessions.add(sessionId);
    if (isUserMutation) heldUserMessages += 1;
    hold(socket, part);
    return true;
  };

  const handleLegacyMessage = (
    socket: WebSocketRoute,
    part: string,
    frame: Record<string, unknown>,
  ): boolean => {
    if (
      frame.type !== "notification" ||
      (frame.action !== "session.message.added" && frame.action !== "session.message.updated")
    ) {
      return false;
    }
    const payload = asRecord(frame.payload);
    if (!isCandidate(payload?.session_id) || !isUserMessagePayload(payload)) return false;
    heldUserMessages += 1;
    hold(socket, part);
    return true;
  };

  const handleServerFrame = (
    socket: WebSocketRoute,
    part: string,
    frame: Record<string, unknown>,
  ): boolean =>
    handleHistoryResponse(socket, part, frame) ||
    handleConversationChange(socket, part, frame) ||
    handleSessionEvent(socket, part, frame) ||
    handleLegacyMessage(socket, part, frame);

  await installWorkflowBootPayloadSanitizer(page, existingSessionIds);

  await page.routeWebSocket(/\/ws(?:\?.*)?$/, (socket) => {
    const server = socket.connectToServer();
    socket.onMessage((message) => {
      if (typeof message === "string" && armed) {
        for (const part of message.split("\n").filter(Boolean)) {
          const frame = parseWireFrame(part);
          const payload = asRecord(frame?.payload);
          if (
            frame?.type === "request" &&
            frame.action === "message.list" &&
            typeof frame.id === "string" &&
            isCandidate(payload?.session_id)
          ) {
            pendingListRequests.set(frame.id, payload.session_id);
          }
        }
      }
      server.send(message);
    });
    server.onMessage((message) => {
      if (typeof message !== "string" || !armed) {
        socket.send(message);
        return;
      }
      for (const part of message.split("\n").filter((entry) => entry.trim() !== "")) {
        const frame = parseWireFrame(part);
        if (frame && handleServerFrame(socket, part, frame)) continue;
        socket.send(part);
      }
    });
  });

  return {
    arm: async () => {
      armed = true;
      await page.evaluate(
        (key: string) => sessionStorage.setItem(key, "1"),
        WORKFLOW_GATE_ARMED_KEY,
      );
    },
    heldUserMessageCount: () => heldUserMessages,
    heldHistoryCount: () => heldHistories,
    release: () => {
      armed = false;
      blockedOrderedSessions.clear();
      blockedConversationSessions.clear();
      pendingListRequests.clear();
      void page
        .evaluate((key: string) => sessionStorage.removeItem(key), WORKFLOW_GATE_ARMED_KEY)
        .catch(() => undefined);
      for (const entry of held.splice(0)) {
        try {
          entry.socket.send(entry.frame);
        } catch {
          // A reloaded page may close the previous socket before release.
        }
      }
    },
  };
}
