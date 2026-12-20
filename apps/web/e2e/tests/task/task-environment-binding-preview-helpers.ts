import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { cleanupEnvironmentTask, type EnvironmentFixture } from "./task-environment-panel-helpers";

export type EnvironmentSelectionFixture = {
  environment: EnvironmentFixture;
  repositoryName: string;
  agentProfileId: string;
  executorProfileId: string;
};

type IncompleteSelectionSeed = {
  workspaceSecretIds: string[];
  globalSecretIds: string[];
  taskId?: string;
  agentProfileId?: string;
  executorProfileId?: string;
};

type PreviewMode = "passthrough" | "sources" | "unavailable";
type EnvironmentPreviewSource = {
  key: string;
  origin: { kind: "repository" | "agent_profile" | "executor_profile"; name?: string };
  disposition: "selected" | "excluded" | "overridden" | "conflicting";
};

export const PREVIEW_SECRET_PLACEHOLDER = "__task_environment_preview_secret__";

type EnvironmentPreviewRequest = {
  repositoryId: string;
  secretBindings: Array<{ key: string; secretId: string }>;
};

type PreviewRequestFrame = {
  id?: string;
  payload?: { draft?: { repository_id?: unknown; secret_bindings?: unknown } };
};

function parsePreviewRequestFrame(part: string): PreviewRequestFrame | undefined {
  try {
    const frame = JSON.parse(part) as PreviewRequestFrame & { type?: string; action?: string };
    return frame.type === "request" && frame.action === "task.environment.conflicts"
      ? frame
      : undefined;
  } catch {
    return undefined;
  }
}

function recordPreviewRequest(frame: PreviewRequestFrame, requests: EnvironmentPreviewRequest[]) {
  const repositoryId = frame.payload?.draft?.repository_id;
  const bindings = frame.payload?.draft?.secret_bindings;
  if (typeof repositoryId !== "string" || !Array.isArray(bindings)) return;
  requests.push({
    repositoryId,
    secretBindings: bindings.flatMap((binding) => {
      if (!binding || typeof binding !== "object") return [];
      const candidate = binding as { key?: unknown; secret_id?: unknown };
      return typeof candidate.key === "string" && typeof candidate.secret_id === "string"
        ? [{ key: candidate.key, secretId: candidate.secret_id }]
        : [];
    }),
  });
}

export function expectBindingPreviewRequest(
  requests: EnvironmentPreviewRequest[],
  repositoryId: string,
  key: string,
  secretId: string,
): void {
  const request = [...requests]
    .reverse()
    .find((candidate) => candidate.repositoryId === repositoryId);
  expect(request).toEqual({
    repositoryId,
    secretBindings: expect.arrayContaining([{ key, secretId }]),
  });
}

/** Proxies the gateway and can return a credential-free synthetic preview or a generic failure. */
export async function routeEnvironmentPreview(page: Page) {
  let mode: PreviewMode = "passthrough";
  let sources: EnvironmentPreviewSource[] = [];
  let conflicts: Array<{ key: string; origins: EnvironmentPreviewSource["origin"][] }> = [];
  let requestCount = 0;
  const previewRequests: EnvironmentPreviewRequest[] = [];

  await page.routeWebSocket(/\/ws$/, (browserSocket) => {
    const server = browserSocket.connectToServer();
    browserSocket.onMessage((message) => {
      if (typeof message !== "string") {
        server.send(message);
        return;
      }
      const forwarded: string[] = [];
      for (const part of message.split("\n")) {
        const trimmed = part.trim();
        if (!trimmed) continue;
        const frame = parsePreviewRequestFrame(trimmed);
        if (!frame) {
          forwarded.push(part);
          continue;
        }
        requestCount += 1;
        recordPreviewRequest(frame, previewRequests);
        if (mode === "passthrough") {
          forwarded.push(part);
          continue;
        }
        if (!frame.id)
          throw new Error("Environment preview request did not include a correlation id");
        if (mode === "unavailable") {
          browserSocket.send(
            JSON.stringify({
              id: frame.id,
              type: "error",
              action: frame.action,
              payload: {
                code: "internal_error",
                message: "Environment conflicts could not be checked",
              },
            }),
          );
        } else {
          browserSocket.send(
            JSON.stringify({
              id: frame.id,
              type: "response",
              action: frame.action,
              payload: { conflicts, sources },
            }),
          );
        }
      }
      if (forwarded.length) server.send(forwarded.join("\n"));
    });
    server.onMessage((message) => browserSocket.send(message));
  });

  return {
    setSources(next: EnvironmentPreviewSource[], nextConflicts: typeof conflicts = []) {
      sources = next;
      conflicts = nextConflicts;
      mode = "sources";
    },
    setUnavailable() {
      mode = "unavailable";
    },
    setPassthrough() {
      mode = "passthrough";
    },
    requestCount: () => requestCount,
    requests: () => previewRequests,
  };
}

async function cleanupIncompleteSelectionSeed(context: {
  apiClient: ApiClient;
  seedData: SeedData;
  repositoryId: string;
  baselineBindings: EnvironmentFixture["baselineBindings"];
  created: IncompleteSelectionSeed;
}): Promise<void> {
  const { apiClient, seedData, repositoryId, baselineBindings, created } = context;
  if (created.taskId) {
    await apiClient
      .deleteTask(created.taskId, { discardWorktreeChanges: true })
      .catch(() => undefined);
  }
  if (created.agentProfileId) {
    await apiClient.deleteAgentProfile(created.agentProfileId, true).catch(() => undefined);
  }
  if (created.executorProfileId) {
    await apiClient.deleteExecutorProfile(created.executorProfileId).catch(() => undefined);
  }
  await apiClient
    .updateRepository(repositoryId, { secret_bindings: baselineBindings })
    .catch(() => undefined);
  await Promise.all(
    created.workspaceSecretIds.map((id) =>
      apiClient.deleteSecretIfPresent(id, seedData.workspaceId).catch(() => undefined),
    ),
  );
  await Promise.all(
    created.globalSecretIds.map((id) => apiClient.deleteSecretIfPresent(id).catch(() => undefined)),
  );
}

/** Seeds colliding source definitions and a prepared task used to review dispositions. */
export async function seedEnvironmentSelectionFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<EnvironmentSelectionFixture> {
  const repository = await apiClient.getRepository(seedData.repositoryId);
  const baselineBindings = repository.secret_bindings ?? [];
  const secretNames = [
    `${title} repository source`,
    `${title} agent source`,
    `${title} executor source`,
    `${title} repository conflict source`,
    `${title} profile conflict source`,
  ];
  const created: IncompleteSelectionSeed = {
    workspaceSecretIds: [],
    globalSecretIds: [],
  };
  try {
    const secrets: Array<{ id: string; name: string }> = [];
    for (const [index, name] of secretNames.entries()) {
      const isGlobal = [1, 2, 4].includes(index);
      const secret = await apiClient.createSecret(name, `synthetic-selection-value-${index}`, {
        scope: isGlobal ? "global" : "workspace",
        ...(isGlobal ? {} : { workspaceId: seedData.workspaceId }),
      });
      secrets.push(secret);
      (isGlobal ? created.globalSecretIds : created.workspaceSecretIds).push(secret.id);
    }
    await apiClient.updateRepository(seedData.repositoryId, {
      secret_bindings: [
        ...baselineBindings,
        { key: "E2E_SELECTION_REPOSITORY", secret_id: secrets[0].id },
        { key: "E2E_SELECTION_CONFLICT", secret_id: secrets[3].id },
      ],
    });

    const { agents } = await apiClient.listAgents();
    const agent = agents.find((candidate) =>
      candidate.profiles?.some((profile) => profile.id === seedData.agentProfileId),
    );
    if (!agent) throw new Error("The selection fixture agent profile owner was not found");
    const agentProfile = await apiClient.createAgentProfile(
      agent.id,
      `${title} agent source profile`,
      {
        model: "mock-fast",
        env_vars: [
          { key: "ANTHROPIC_API_KEY", secret_id: secrets[1].id },
          { key: "E2E_SELECTION_CONFLICT", secret_id: secrets[4].id },
        ],
      },
    );
    created.agentProfileId = agentProfile.id;

    const { executors } = await apiClient.listExecutors();
    const worktree = executors.find((executor) => executor.type === "worktree");
    if (!worktree) throw new Error("The selection fixture worktree executor was not found");
    const executorProfile = await apiClient.createExecutorProfile(worktree.id, {
      name: `${title} executor source profile`,
      env_vars: [
        { key: "E2E_SELECTION_EXECUTOR", secret_id: secrets[2].id },
        { key: "E2E_SELECTION_CONFLICT", secret_id: secrets[4].id },
      ],
    });
    created.executorProfileId = executorProfile.id;

    const task = await apiClient.createTaskWithAgent(seedData.workspaceId, title, agentProfile.id, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: executorProfile.id,
      start_agent: false,
      prepare_session: true,
    });
    created.taskId = task.id;
    if (!task.session_id) throw new Error("The selection fixture did not return a session id");
    return {
      environment: {
        taskId: task.id,
        sessionId: task.session_id,
        workspacePath: "",
        envFilePath: "",
        secretId: secrets[0].id,
        secretName: secrets[0].name,
        secretValue: "synthetic-selection-value-0",
        baselineBindings,
        additionalSecretIds: [secrets[3].id],
        additionalGlobalSecretIds: [secrets[1].id, secrets[2].id, secrets[4].id],
      },
      repositoryName: repository.name,
      agentProfileId: agentProfile.id,
      executorProfileId: executorProfile.id,
    };
  } catch (error) {
    await cleanupIncompleteSelectionSeed({
      apiClient,
      seedData,
      repositoryId: seedData.repositoryId,
      baselineBindings,
      created,
    });
    throw error;
  }
}

export async function cleanupEnvironmentSelectionFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  fixture: EnvironmentSelectionFixture | undefined,
): Promise<void> {
  if (!fixture) return;
  await apiClient
    .deleteTask(fixture.environment.taskId, { discardWorktreeChanges: true })
    .catch(() => undefined);
  await apiClient.deleteAgentProfile(fixture.agentProfileId, true).catch(() => undefined);
  await apiClient.deleteExecutorProfile(fixture.executorProfileId).catch(() => undefined);
  await cleanupEnvironmentTask(apiClient, seedData, fixture.environment);
}
