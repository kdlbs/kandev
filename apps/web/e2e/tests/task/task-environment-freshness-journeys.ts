import type { Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { waitForSessionDone } from "../../helpers/session";

export const FRESHNESS_KEYS = {
  rotated: "E2E_FRESH_ROTATED",
  rebound: "E2E_FRESH_REBOUND",
  removed: "E2E_FRESH_REMOVED",
  stable: "E2E_FRESH_STABLE",
  added: "E2E_FRESH_ADDED",
  shadowed: "E2E_FRESH_SHADOWED",
} as const;
export const LIVE_REFRESH_KEYS = {
  profile: "E2E_FRESH_PROFILE_LIVE",
  repository: "E2E_FRESH_REPOSITORY_LIVE",
} as const;

export type FreshnessSecret = { id: string; name: string; value: string };
type FreshnessSecretName = keyof typeof FRESHNESS_KEYS | "replacement" | "unrelated";

export type FreshnessFixture = {
  taskId?: string;
  sessionId?: string;
  repositoryId?: string;
  workspaceId?: string;
  baselineBindings?: Array<{ key: string; secret_id: string }>;
  initialBindings?: Array<{ key: string; secret_id: string }>;
  secretIds: string[];
  globalSecretIds: string[];
  secrets: Partial<Record<FreshnessSecretName, FreshnessSecret>>;
  personalSecretId?: string;
  personalSecretValue?: string;
  agentEnvVars?: Array<{ key: string; value?: string; secret_id?: string }>;
  agentProfileId?: string;
  executorId?: string;
  executorProfileId?: string;
  environmentId?: string;
};

export type PendingEnvironmentResponse = {
  environment: boolean;
  recorded: boolean;
  untracked?: boolean;
  keys: { key: string; change: "added" | "removed" | "changed"; cause?: string }[];
  error?: boolean;
};

const SECRET_VALUES = {
  rotated: "E2E_SECRET_ROTATED_BEFORE_SENTINEL",
  rebound: "E2E_SECRET_REBOUND_BEFORE_SENTINEL",
  replacement: "E2E_SECRET_REBOUND_AFTER_SENTINEL",
  removed: "E2E_SECRET_REMOVED_SENTINEL",
  stable: "E2E_SECRET_STABLE_SENTINEL",
  added: "E2E_SECRET_ADDED_SENTINEL",
  unrelated: "E2E_SECRET_UNRELATED_SENTINEL",
} as const;

const SECRET_AFTER_ROTATION = "E2E_SECRET_ROTATED_AFTER_SENTINEL";
const UNRELATED_SECRET_AFTER_ROTATION = "E2E_SECRET_UNRELATED_AFTER_SENTINEL";
const PERSONAL_SECRET_AFTER_ROTATION = "E2E_SECRET_PERSONAL_AFTER_SENTINEL";

const FRESHNESS_SECRET_DEFINITIONS = Object.entries(SECRET_VALUES) as Array<
  [FreshnessSecretName, string]
>;

async function createFreshnessSecrets(
  apiClient: ApiClient,
  workspaceId: string,
  title: string,
  fixture: FreshnessFixture,
): Promise<void> {
  for (const [name, value] of FRESHNESS_SECRET_DEFINITIONS) {
    const secret = await apiClient.createSecret(`${title} ${name}`, value, {
      scope: "workspace",
      workspaceId,
    });
    fixture.secretIds.push(secret.id);
    fixture.secrets[name] = { ...secret, value };
  }
}

async function createPersonalFreshnessSecret(
  apiClient: ApiClient,
  title: string,
  fixture: FreshnessFixture,
): Promise<FreshnessSecret> {
  const value = "E2E_SECRET_PERSONAL_BEFORE_SENTINEL";
  const secret = await apiClient.createSecret(`${title} personal credential`, value, {
    scope: "global",
  });
  fixture.globalSecretIds.push(secret.id);
  fixture.personalSecretId = secret.id;
  fixture.personalSecretValue = value;
  return { ...secret, value };
}

async function createFreshnessProfiles(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  fixture: FreshnessFixture,
  personalSecret?: FreshnessSecret,
): Promise<void> {
  const { agents } = await apiClient.listAgents();
  const agent = agents.find((candidate) =>
    candidate.profiles?.some((profile) => profile.id === seedData.agentProfileId),
  );
  if (!agent) throw new Error("seed agent profile owner was not found");
  fixture.agentEnvVars = [
    { key: FRESHNESS_KEYS.shadowed, value: "shadowed-agent-before" },
    ...(personalSecret ? [{ key: "E2E_FRESH_PERSONAL", secret_id: personalSecret.id }] : []),
  ];
  const agentProfile = await apiClient.createAgentProfile(agent.id, `${title} agent profile`, {
    model: "mock-fast",
    auto_approve: true,
    cli_passthrough: false,
    env_vars: fixture.agentEnvVars,
  });
  fixture.agentProfileId = agentProfile.id;

  const { executors } = await apiClient.listExecutors();
  const worktree = executors.find((executor) => executor.type === "worktree");
  if (!worktree) throw new Error("worktree executor was not found");
  fixture.executorId = worktree.id;
  const executorProfile = await apiClient.createExecutorProfile(worktree.id, {
    name: `${title} executor profile`,
    env_vars: [{ key: FRESHNESS_KEYS.shadowed, value: "shadowed-executor-stable" }],
  });
  fixture.executorProfileId = executorProfile.id;
}

async function launchFreshnessTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  fixture: FreshnessFixture,
): Promise<void> {
  if (!fixture.agentProfileId || !fixture.executorProfileId) {
    throw new Error("freshness profiles were incomplete");
  }
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    fixture.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: fixture.executorProfileId,
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
  fixture.taskId = task.id;
  fixture.sessionId = task.session_id;
  await waitForSessionDone(apiClient, task.id, task.session_id, "initial freshness turn", 60_000);
  const environment = await apiClient.getTaskEnvironment(task.id);
  fixture.environmentId = environment?.id;
  if (!fixture.environmentId) throw new Error("freshness task did not create an environment");
}

/** Provisions a disposable worktree task with selected, shadowed, and unrelated inputs. */
export async function seedFreshnessTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  fixture: FreshnessFixture,
  options: { includePersonalSecret?: boolean } = {},
): Promise<void> {
  fixture.workspaceId = seedData.workspaceId;
  fixture.repositoryId = seedData.repositoryId;
  fixture.secretIds = [];
  fixture.globalSecretIds = [];
  fixture.secrets = {};
  fixture.baselineBindings =
    (await apiClient.getRepository(seedData.repositoryId)).secret_bindings ?? [];
  await createFreshnessSecrets(apiClient, seedData.workspaceId, title, fixture);

  const secrets = fixture.secrets;
  if (
    !secrets.rotated ||
    !secrets.rebound ||
    !secrets.removed ||
    !secrets.stable ||
    !secrets.added
  ) {
    throw new Error("freshness secret fixture was incomplete");
  }
  fixture.initialBindings = [
    ...fixture.baselineBindings,
    { key: FRESHNESS_KEYS.rotated, secret_id: secrets.rotated.id },
    { key: FRESHNESS_KEYS.rebound, secret_id: secrets.rebound.id },
    { key: FRESHNESS_KEYS.removed, secret_id: secrets.removed.id },
    { key: FRESHNESS_KEYS.stable, secret_id: secrets.stable.id },
  ];
  await apiClient.updateRepository(seedData.repositoryId, {
    secret_bindings: fixture.initialBindings,
  });

  const personalSecret = options.includePersonalSecret
    ? await createPersonalFreshnessSecret(apiClient, title, fixture)
    : undefined;
  await createFreshnessProfiles(apiClient, seedData, title, fixture, personalSecret);
  await launchFreshnessTask(apiClient, seedData, title, fixture);
}

export function requireCompleteFreshnessFixture(
  fixture: FreshnessFixture,
): asserts fixture is FreshnessFixture & {
  taskId: string;
  sessionId: string;
  repositoryId: string;
  workspaceId: string;
  baselineBindings: Array<{ key: string; secret_id: string }>;
  initialBindings: Array<{ key: string; secret_id: string }>;
  agentProfileId: string;
  executorId: string;
  executorProfileId: string;
  environmentId: string;
} {
  if (
    !fixture.taskId ||
    !fixture.sessionId ||
    !fixture.repositoryId ||
    !fixture.workspaceId ||
    !fixture.baselineBindings ||
    !fixture.initialBindings ||
    !fixture.agentProfileId ||
    !fixture.executorId ||
    !fixture.executorProfileId ||
    !fixture.environmentId
  ) {
    throw new Error("freshness fixture was incomplete");
  }
}

/** Applies one selected rotation, binding replacement, add/remove, and shadowed edit. */
export async function changeFreshnessInputs(
  apiClient: ApiClient,
  fixture: FreshnessFixture,
): Promise<void> {
  requireCompleteFreshnessFixture(fixture);
  const { rotated, replacement, unrelated } = fixture.secrets;
  if (!rotated || !replacement || !unrelated) {
    throw new Error("freshness secret fixture was incomplete");
  }
  await apiClient.updateSecretValue(rotated.id, SECRET_AFTER_ROTATION, fixture.workspaceId);
  await apiClient.updateSecretValue(
    unrelated.id,
    UNRELATED_SECRET_AFTER_ROTATION,
    fixture.workspaceId,
  );
  const nextBindings = fixture.initialBindings.filter(
    (binding) => binding.key !== FRESHNESS_KEYS.removed,
  );
  const rebound = nextBindings.find((binding) => binding.key === FRESHNESS_KEYS.rebound);
  if (!rebound) throw new Error("freshness binding fixture was incomplete");
  rebound.secret_id = replacement.id;
  nextBindings.push({ key: FRESHNESS_KEYS.added, secret_id: fixture.secrets.added!.id });
  await apiClient.updateRepository(fixture.repositoryId, { secret_bindings: nextBindings });
  fixture.agentEnvVars = [
    { key: FRESHNESS_KEYS.shadowed, value: "shadowed-agent-after" },
    ...(fixture.personalSecretId
      ? [{ key: "E2E_FRESH_PERSONAL", secret_id: fixture.personalSecretId }]
      : []),
  ];
  await apiClient.updateAgentProfile(fixture.agentProfileId, {
    env_vars: fixture.agentEnvVars,
  });
}

/** Changes each subscribed source while the Environment panel stays closed. */
export async function changeInputsWhilePanelClosed(
  apiClient: ApiClient,
  fixture: FreshnessFixture,
): Promise<void> {
  requireCompleteFreshnessFixture(fixture);
  if (!fixture.personalSecretId || !fixture.agentEnvVars) {
    throw new Error("personal secret fixture was incomplete");
  }
  const bindings = [
    ...fixture.initialBindings,
    {
      key: LIVE_REFRESH_KEYS.repository,
      secret_id: fixture.secrets.added!.id,
    },
  ];
  await apiClient.updateRepository(fixture.repositoryId, { secret_bindings: bindings });
  await apiClient.updateAgentProfile(fixture.agentProfileId, {
    env_vars: [
      ...fixture.agentEnvVars,
      { key: LIVE_REFRESH_KEYS.profile, value: "profile-live-value" },
    ],
  });
  await apiClient.updateSecretValue(fixture.personalSecretId, PERSONAL_SECRET_AFTER_ROTATION);
}

export async function cleanupFreshnessTask(
  apiClient: ApiClient,
  seedData: SeedData,
  fixture: FreshnessFixture,
): Promise<void> {
  if (fixture.taskId) {
    await apiClient.deleteTask(fixture.taskId, { discardWorktreeChanges: true });
  }
  if (fixture.baselineBindings) {
    await apiClient.updateRepository(seedData.repositoryId, {
      secret_bindings: fixture.baselineBindings,
    });
  }
  if (fixture.agentProfileId) await apiClient.deleteAgentProfile(fixture.agentProfileId, true);
  if (fixture.executorProfileId) await apiClient.deleteExecutorProfile(fixture.executorProfileId);
  for (const secretId of fixture.secretIds) {
    await apiClient.deleteSecretIfPresent(secretId, seedData.workspaceId);
  }
  for (const secretId of fixture.globalSecretIds) {
    await apiClient.deleteSecretIfPresent(secretId);
  }
}

/** Replaces pending-check responses only; all unrelated WebSocket traffic stays live. */
export async function routePendingEnvironmentResponses(
  page: Page,
  initial: PendingEnvironmentResponse,
): Promise<{
  setResponse: (response: PendingEnvironmentResponse) => void;
  requestCount: () => number;
}> {
  let response = initial;
  let requests = 0;
  await page.routeWebSocket(/\/ws(?:\?.*)?$/, (socket) => {
    const server = socket.connectToServer();
    socket.onMessage((message) => {
      if (typeof message !== "string") {
        server.send(message);
        return;
      }
      const forwarded: string[] = [];
      for (const part of message.split("\n")) {
        if (!part) continue;
        let frame: { id?: unknown; type?: unknown; action?: unknown } | null = null;
        try {
          frame = JSON.parse(part) as typeof frame;
        } catch {
          forwarded.push(part);
          continue;
        }
        if (
          frame?.type !== "request" ||
          frame.action !== "task.environment.pending" ||
          typeof frame.id !== "string"
        ) {
          forwarded.push(part);
          continue;
        }
        requests += 1;
        socket.send(
          JSON.stringify({
            id: frame.id,
            type: response.error ? "error" : "response",
            action: "task.environment.pending",
            payload: response.error
              ? { code: "internal_error", message: "Environment changes could not be checked" }
              : {
                  environment: response.environment,
                  recorded: response.recorded,
                  untracked: response.untracked,
                  keys: response.keys,
                },
            timestamp: new Date().toISOString(),
          }),
        );
      }
      if (forwarded.length > 0) server.send(forwarded.join("\n"));
    });
    server.onMessage((message) => socket.send(message));
  });
  return {
    setResponse: (next) => {
      response = next;
    },
    requestCount: () => requests,
  };
}

/** Audits only safe event summaries and whether any fixture secret value crossed the socket. */
type FreshnessTrafficState = {
  pendingRequests: Array<{ sessionId?: string; otherFields: boolean }>;
  pendingResponses: Array<{ recorded: boolean; keyCount: number }>;
  pendingChanges: Array<{ key: string; change: string; cause?: string }>;
  actions: string[];
};

type FreshnessFrame = {
  type?: string;
  action?: string;
  payload?: {
    session_id?: string;
    recorded?: unknown;
    keys?: Array<{ key?: unknown; change?: unknown; cause?: unknown }>;
  };
};

function recordFreshnessResponse(
  payload: FreshnessFrame["payload"],
  state: FreshnessTrafficState,
): void {
  state.pendingResponses.push({
    recorded: payload?.recorded === true,
    keyCount: payload?.keys?.length ?? 0,
  });
  for (const change of payload?.keys ?? []) {
    if (typeof change.key !== "string" || typeof change.change !== "string") continue;
    state.pendingChanges.push({
      key: change.key,
      change: change.change,
      ...(typeof change.cause === "string" ? { cause: change.cause } : {}),
    });
  }
}

function recordFreshnessFrame(frame: FreshnessFrame, state: FreshnessTrafficState): void {
  if (typeof frame.action === "string") state.actions.push(frame.action);
  if (frame.action !== "task.environment.pending") return;
  if (frame.type === "request") {
    state.pendingRequests.push({
      sessionId: frame.payload?.session_id,
      otherFields: Object.keys(frame.payload ?? {}).some((key) => key !== "session_id"),
    });
  } else if (frame.type === "response") {
    recordFreshnessResponse(frame.payload, state);
  }
}

export function observeFreshnessTraffic(page: Page, fixture: FreshnessFixture) {
  const secretValues = [
    ...Object.values(fixture.secrets)
      .map((secret) => secret?.value)
      .filter((value): value is string => Boolean(value)),
    SECRET_AFTER_ROTATION,
    UNRELATED_SECRET_AFTER_ROTATION,
    ...(fixture.personalSecretValue ? [fixture.personalSecretValue] : []),
    PERSONAL_SECRET_AFTER_ROTATION,
  ];
  const state: FreshnessTrafficState = {
    pendingRequests: [],
    pendingResponses: [],
    pendingChanges: [],
    actions: [],
  };
  let leakedSecretValue = false;
  const inspectPayload = (payload: string | Buffer) => {
    if (typeof payload !== "string") return;
    if (secretValues.some((value) => payload.includes(value))) leakedSecretValue = true;
    for (const part of payload.split("\n")) {
      try {
        recordFreshnessFrame(JSON.parse(part), state);
      } catch {
        // Ignore non-JSON and unrelated frames without retaining their payloads.
      }
    }
  };

  page.on("websocket", (socket) => {
    if (new URL(socket.url()).pathname !== "/ws") return;
    socket.on("framesent", (frame) => inspectPayload(frame.payload));
    socket.on("framereceived", (frame) => inspectPayload(frame.payload));
  });
  return {
    actions: state.actions,
    pendingRequests: state.pendingRequests,
    pendingResponses: state.pendingResponses,
    pendingChanges: state.pendingChanges,
    leakedSecretValue: () => leakedSecretValue,
  };
}
