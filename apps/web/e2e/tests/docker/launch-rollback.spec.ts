import fs from "node:fs";
import { randomUUID } from "node:crypto";
import { test, expect, type DockerSeedData } from "../../fixtures/docker-test-base";
import type { ApiClient } from "../../helpers/api-client";
import { dockerExec, dockerFileContent, dockerState } from "../../helpers/docker";
import {
  waitForAgentMessage,
  waitForLatestSessionDone,
  waitForSessionDone,
  waitForSessionState,
} from "../../helpers/session";

type DockerReconnectEvidence = {
  container_id?: string;
};

function dockerReconnectEvidence(logPath: string, containerID: string): DockerReconnectEvidence[] {
  if (!fs.existsSync(logPath)) return [];
  return fs
    .readFileSync(logPath, "utf8")
    .split("\n")
    .filter(Boolean)
    .flatMap((line) => {
      if (!line.includes("reconnected to existing docker container")) return [];
      try {
        const entry = JSON.parse(line) as DockerReconnectEvidence & { msg?: string };
        if (entry.msg !== "reconnected to existing docker container") return [];
        if (entry.container_id !== containerID) return [];
        return [entry];
      } catch {
        return line.includes(containerID) ? [{}] : [];
      }
    });
}

function findNewSession(
  sessions: Array<{ id: string; state: string }>,
  known: Set<string>,
): { id: string; state: string } | undefined {
  return sessions.find((session) => !known.has(session.id));
}

type DockerParent = {
  taskID: string;
  sessionID: string;
  containerID: string;
  gatePath: string;
  sentinelPath: string;
  sentinelValue: string;
};

async function waitForContainer(apiClient: ApiClient, taskID: string): Promise<string> {
  let containerID = "";
  await expect
    .poll(
      async () => {
        containerID = (await apiClient.getTaskEnvironment(taskID))?.container_id ?? "";
        return containerID;
      },
      { timeout: 120_000, message: "Waiting for the Docker task environment" },
    )
    .not.toBe("");
  return containerID;
}

async function createActiveDockerParent(
  apiClient: ApiClient,
  seedData: DockerSeedData,
  gatePath: string,
  sentinelPath: string,
  sentinelValue: string,
): Promise<DockerParent> {
  const parent = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Docker Rollback Parent",
    seedData.agentProfileId,
    {
      description: [
        'e2e:message("parent-started turn")',
        `e2e:await_file("${gatePath}")`,
        'e2e:message("parent-completed turn")',
      ].join("\n"),
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: seedData.dockerExecutorProfileId,
    },
  );
  if (!parent.session_id) throw new Error("Docker parent session was not created");
  const containerID = await waitForContainer(apiClient, parent.id);
  expect((await apiClient.getTaskEnvironment(parent.id))?.executor_type).toBe("local_docker");
  await waitForAgentMessage(apiClient, parent.session_id, "parent-started turn");
  await waitForSessionState(apiClient, {
    taskId: parent.id,
    sessionId: parent.session_id,
    expectedState: "RUNNING",
    message: "Parent turn must stay active while the sibling launch fails",
  });
  const write = dockerExec(
    containerID,
    "sh",
    "-c",
    `printf '${sentinelValue}' > '${sentinelPath}'`,
  );
  expect(write.status, write.stderr).toBe(0);
  return {
    taskID: parent.id,
    sessionID: parent.session_id,
    containerID,
    gatePath,
    sentinelPath,
    sentinelValue,
  };
}

type PreservedSiblingCheck = {
  apiClient: ApiClient;
  logPath: string;
  parent: DockerParent;
  beforeReconnects: number;
  beforeSessions: Set<string>;
};

async function verifyFailedSiblingPreservedContainer(check: PreservedSiblingCheck): Promise<void> {
  // Attachment is the precondition for the retention claim: the launch must
  // reconnect to the parent's container before its bootstrap fails.
  await expect
    .poll(() => dockerReconnectEvidence(check.logPath, check.parent.containerID).length, {
      timeout: 60_000,
      message: "Waiting for proof that the sibling attached to the parent container",
    })
    .toBeGreaterThan(check.beforeReconnects);

  let failedSessionID = "";
  await expect
    .poll(
      async () => {
        const { sessions } = await check.apiClient.listTaskSessions(check.parent.taskID);
        const candidate = findNewSession(sessions, check.beforeSessions);
        if (!candidate) return "missing";
        failedSessionID = candidate.id;
        return candidate.state;
      },
      { timeout: 90_000, message: "Waiting for the sibling bootstrap failure to settle" },
    )
    .toBe("FAILED");

  expect(await dockerState(check.parent.containerID)).toBe("running");
  expect(dockerFileContent(check.parent.containerID, check.parent.sentinelPath)).toBe(
    check.parent.sentinelValue,
  );
  expect((await check.apiClient.getTaskEnvironment(check.parent.taskID))?.container_id).toBe(
    check.parent.containerID,
  );
  const failedSession = (await check.apiClient.getTaskSession(failedSessionID)).session;
  expect(failedSession.container_id).toBe(check.parent.containerID);
  expect(failedSession.execution_runtime).toBe("docker");
}

async function completeParentTurnAndResume(
  apiClient: ApiClient,
  seedData: DockerSeedData,
  parent: DockerParent,
): Promise<void> {
  const release = dockerExec(parent.containerID, "sh", "-c", `touch '${parent.gatePath}'`);
  expect(release.status, release.stderr).toBe(0);
  await waitForAgentMessage(apiClient, parent.sessionID, "parent-completed turn", 60_000);
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(parent.taskID);
        return sessions.find((session) => session.id === parent.sessionID)?.state ?? "";
      },
      { timeout: 60_000, message: "The original parent turn must complete after rollback" },
    )
    .toMatch(/^(COMPLETED|WAITING_FOR_INPUT)$/);

  await apiClient.stopSession({ session_id: parent.sessionID });
  await waitForSessionState(apiClient, {
    taskId: parent.taskID,
    sessionId: parent.sessionID,
    expectedState: "CANCELLED",
    message: "Stopping the original session before resume",
  });

  const resumed = await apiClient.launchSession(
    {
      task_id: parent.taskID,
      session_id: parent.sessionID,
      agent_profile_id: seedData.agentProfileId,
      executor_profile_id: seedData.dockerExecutorProfileId,
      intent: "resume",
    },
    120_000,
  );
  expect(resumed.session_id).toBe(parent.sessionID);
  await waitForSessionDone(
    apiClient,
    parent.taskID,
    parent.sessionID,
    "Waiting for the original session to resume",
  );
  await apiClient.addUserMessage(parent.taskID, parent.sessionID, "/e2e:simple-message");
  await waitForAgentMessage(apiClient, parent.sessionID, "simple mock response", 60_000);
  await waitForSessionDone(
    apiClient,
    parent.taskID,
    parent.sessionID,
    "Waiting for the resumed follow-up turn",
  );
  expect((await apiClient.getTaskEnvironment(parent.taskID))?.container_id).toBe(
    parent.containerID,
  );
  expect(await dockerState(parent.containerID)).toBe("running");
  expect(dockerFileContent(parent.containerID, parent.sentinelPath)).toBe(parent.sentinelValue);
}

async function runFailedSiblingBootstrapScenario(
  apiClient: ApiClient,
  backend: { logPath: string },
  seedData: DockerSeedData,
): Promise<void> {
  const gatePath = `/workspace/uncommitted-gate-${randomUUID()}`;
  const sentinelPath = `/workspace/uncommitted-sentinel-${randomUUID()}`;
  const sentinelValue = `preserve-${randomUUID()}`;
  const parent = await createActiveDockerParent(
    apiClient,
    seedData,
    gatePath,
    sentinelPath,
    sentinelValue,
  );

  const { agents } = await apiClient.listAgents();
  const mock = agents.find((agent) => agent.name === "mock-agent");
  if (!mock) throw new Error("mock-agent is required");
  const badProfile = await apiClient.createAgentProfile(mock.id, "E2E missing wrapper", {
    model: "mock-fast",
    auto_approve: true,
    command_prefix: `/usr/local/bin/kandev-e2e-missing-${randomUUID()}`,
  });

  try {
    const beforeReconnects = dockerReconnectEvidence(backend.logPath, parent.containerID).length;
    const beforeSessions = new Set(
      (await apiClient.listTaskSessions(parent.taskID)).sessions.map((session) => session.id),
    );
    try {
      await apiClient.launchSession({
        task_id: parent.taskID,
        agent_profile_id: badProfile.id,
        executor_profile_id: seedData.dockerExecutorProfileId,
        workflow_step_id: seedData.startStepId,
        prompt: "/e2e:simple-message",
      });
    } catch {
      // The bootstrap failure can surface the launch error after the session
      // row and attached execution were created.
    }

    await verifyFailedSiblingPreservedContainer({
      apiClient,
      logPath: backend.logPath,
      parent,
      beforeReconnects,
      beforeSessions,
    });
    await completeParentTurnAndResume(apiClient, seedData, parent);
  } finally {
    await apiClient.deleteAgentProfile(badProfile.id, true).catch(() => {});
  }
}

async function runOmittedModeSubtaskScenario(
  apiClient: ApiClient,
  seedData: DockerSeedData,
): Promise<void> {
  const subtaskTitle = `Docker Rollback Subtask ${Date.now()}`;

  const parent = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Docker Rollback Parent With Subtask",
    seedData.agentProfileId,
    {
      description: [
        'e2e:thinking("Creating subtask...")',
        "e2e:delay(100)",
        `e2e:mcp:kandev:create_task_kandev({"parent_id":"self","title":"${subtaskTitle}","description":"/e2e:simple-message"})`,
        "e2e:delay(100)",
        'e2e:message("Done.")',
      ].join("\n"),
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: seedData.dockerExecutorProfileId,
    },
  );
  await waitForLatestSessionDone(
    apiClient,
    parent.id,
    1,
    "Waiting for the MCP subtask parent session",
  );
  const parentEnvironment = await apiClient.getTaskEnvironment(parent.id);
  expect(parentEnvironment?.container_id).toBeTruthy();

  let childTaskID = "";
  await expect
    .poll(
      async () => {
        const { tasks } = await apiClient.listTasks(seedData.workspaceId);
        const child = tasks.find((task) => task.title === subtaskTitle);
        if (!child) return false;
        childTaskID = child.id;
        return (await apiClient.getTask(child.id)).parent_id === parent.id;
      },
      { timeout: 90_000, message: "Waiting for the MCP subtask to persist under its parent" },
    )
    .toBe(true);

  let childContainerID = "";
  await expect
    .poll(
      async () => {
        const environment = await apiClient.getTaskEnvironment(childTaskID);
        childContainerID = environment?.container_id ?? "";
        return childContainerID;
      },
      { timeout: 120_000, message: "Waiting for the MCP subtask's own Docker environment" },
    )
    .not.toBe("");

  const childEnvironment = await apiClient.getTaskEnvironment(childTaskID);
  expect(childEnvironment).not.toBeNull();
  expect(childEnvironment!.id).not.toBe(parentEnvironment!.id);
  expect(childContainerID).not.toBe(parentEnvironment!.container_id);
  expect(await dockerState(parentEnvironment!.container_id!)).toBe("running");
}

test.describe("Docker executor — launch rollback protection", () => {
  test("failed sibling bootstrap preserves the attached container and its work", async ({
    apiClient,
    backend,
    seedData,
  }) => {
    test.setTimeout(240_000);
    await runFailedSiblingBootstrapScenario(apiClient, backend, seedData);
  });

  test("MCP-created subtask with omitted mode uses its own environment", async ({
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await runOmittedModeSubtaskScenario(apiClient, seedData);
  });
});
