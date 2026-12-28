import fs from "node:fs";
import path from "node:path";
import type { Page } from "@playwright/test";
import { test as localDockerTest } from "../../fixtures/docker-test-base";
import type { BackendContext } from "../../fixtures/backend";
import type { ApiClient } from "../../helpers/api-client";
import { execFileSync } from "node:child_process";
import { test, expect } from "../../fixtures/remote-docker-test-base";
import { dwell } from "../../helpers/causal-waits";
import { openTaskSession, waitForAgentMessage, waitForSessionDone } from "../../helpers/session";

test.afterEach(async ({ backend }, testInfo) => {
  if (testInfo.status !== testInfo.expectedStatus) {
    await testInfo.attach("docker-recovery-backend.log", {
      path: backend.logPath,
      contentType: "text/plain",
    });
  }
});

function containerCommand(id: string, command: string) {
  return execFileSync("docker", ["exec", id, "sh", "-c", command], { encoding: "utf8" }).trim();
}

async function runAccountFallback({
  apiClient,
  seedData,
  testPage,
  backend,
  executorProfileId,
  backendEnv = {},
}: {
  apiClient: ApiClient;
  seedData: {
    agentProfileId: string;
    workspaceId: string;
    workflowId: string;
    startStepId: string;
    repositoryId: string;
  };
  testPage: Page;
  backend: BackendContext;
  executorProfileId: string;
  backendEnv?: Record<string, string>;
}) {
  const releaseFeature = await backend.useEnv({
    ...backendEnv,
    KANDEV_DOCKER_HOST: execFileSync(
      "docker",
      ["context", "inspect", "--format", "{{.Endpoints.docker.Host}}"],
      { encoding: "utf8" },
    ).trim(),
    KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
    KANDEV_AGENTCTL_LINUX_ARM64_BINARY: path.resolve("../backend/bin/agentctl-linux-arm64"),
  });
  try {
    const original = await apiClient.getAgentProfile(seedData.agentProfileId);
    const first = await apiClient.createAgentProfile(original.agentId, "Docker fallback first", {
      model: "mock-fast",
    });
    const second = await apiClient.createAgentProfile(original.agentId, "Docker fallback second", {
      model: "mock-smart",
    });
    const dynamic = await apiClient.createDynamicAgentProfile("Docker recovery candidates", [
      {
        executionProfileId: first.id,
        enabled: true,
        unclassifiedEnabled: false,
        consecutiveFailureThreshold: 0,
        transientOnExhausted: "skip",
      },
      {
        executionProfileId: second.id,
        enabled: true,
        unclassifiedEnabled: false,
        consecutiveFailureThreshold: 0,
      },
    ]);
    let taskId = "";
    try {
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Docker fallback retention",
        dynamic.id,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
          executor_profile_id: executorProfileId,
        },
      );
      taskId = task.id;
      const sessionId = task.session_id!;
      await waitForSessionDone(apiClient, task.id, sessionId, "initial candidate ready");
      const containerId = (await apiClient.getTaskEnvironment(task.id))!.container_id!;
      containerCommand(containerId, "printf retained-work > /workspace/recovery-sentinel.txt");
      const session = await openTaskSession(testPage, task.id);
      await session.sendMessageViaButton("/e2e:dynamic-fallback-delivery");
      await expect
        .poll(async () => JSON.stringify(await apiClient.listSessionMessages(sessionId)), {
          timeout: 120_000,
        })
        .toContain("Dynamic fallback successor response.");
      await waitForSessionDone(apiClient, task.id, sessionId, "successor ready");
      expect((await apiClient.getTaskEnvironment(task.id))?.container_id).toBe(containerId);
      expect(containerCommand(containerId, "cat /workspace/recovery-sentinel.txt")).toBe(
        "retained-work",
      );
      await testPage.reload();
      await expect(
        testPage.getByText("Dynamic fallback successor response.", { exact: true }),
      ).toBeVisible();
      await apiClient.deleteTask(task.id);
      taskId = "";
      await expect
        .poll(
          () =>
            execFileSync("docker", ["ps", "-aq", "--filter", `id=${containerId}`], {
              encoding: "utf8",
            }).trim(),
          { timeout: 90_000 },
        )
        .toBe("");
    } finally {
      if (taskId) await apiClient.deleteTask(taskId);
      for (const id of [dynamic.id, first.id, second.id])
        await apiClient.deleteAgentProfile(id, true);
    }
  } finally {
    await releaseFeature();
  }
}

test("account fallback preserves uncommitted files in the original container (remote_docker)", async ({
  apiClient,
  seedData,
  testPage,
  backend,
}) => {
  test.setTimeout(300_000);
  await runAccountFallback({
    apiClient,
    seedData,
    testPage,
    backend,
    executorProfileId: seedData.remoteDockerExecutorProfileId,
  });
});

localDockerTest(
  "account fallback preserves uncommitted files in the original container (local_docker)",
  async ({ apiClient, seedData, testPage, backend }) => {
    localDockerTest.setTimeout(300_000);
    await runAccountFallback({
      apiClient,
      seedData,
      testPage,
      backend,
      executorProfileId: seedData.dockerExecutorProfileId,
      backendEnv: seedData.gitBackendEnv,
    });
  },
);

// @covers AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.4
for (const interruption of ["disconnect", "outage", "restart", "restart-disconnect"] as const) {
  test(`remote recovery returns one answer (${interruption})`, async ({
    apiClient,
    seedData,
    testPage,
    backend,
  }) => {
    test.setTimeout(300_000);
    const releaseHelper = await backend.useEnv({
      KANDEV_AGENTCTL_LINUX_ARM64_BINARY: path.resolve("../backend/bin/agentctl-linux-arm64"),
    });
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Docker tunnel recovery",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        executor_profile_id: seedData.remoteDockerExecutorProfileId,
      },
    );
    try {
      const sessionId = task.session_id!;
      await waitForSessionDone(apiClient, task.id, sessionId, "initial turn ready");
      const containerId = (await apiClient.getTaskEnvironment(task.id))!.container_id!;
      expect(containerCommand(containerId, "git -C /workspace rev-parse --verify HEAD")).toMatch(
        /^[a-f0-9]{40}$/,
      );
      const before = (await apiClient.getTaskSession(sessionId)).session.agent_execution_id;
      expect(before).toBeTruthy();
      const session = await openTaskSession(testPage, task.id);
      const started = "Remote Docker recovery turn started.";
      const answer = "Remote Docker recovery turn completed.";
      await session.sendMessageViaButton(
        [
          `e2e:message(${JSON.stringify(started + "\n\n")})`,
          "e2e:delay(45000)",
          `e2e:message(${JSON.stringify(answer)})`,
        ].join("\n"),
      );
      // The session enters RUNNING before the remote agent receives its prompt.
      await waitForAgentMessage(apiClient, sessionId, started, 30_000);
      if (interruption.startsWith("restart")) {
        await backend.restart();
        await expect
          .poll(
            () => recoveryLogged(backend, 0, "remote recovery stage changed", before!, "replaying"),
            { timeout: 30_000 },
          )
          .toBe(true);
        expect((await apiClient.getTaskSession(sessionId)).session.agent_execution_id).toBe(before);
      }
      if (interruption !== "restart") {
        expect((await apiClient.getTaskSession(sessionId)).session.state).toBe("RUNNING");
        await interruptRemoteDockerTransport(
          backend,
          seedData.remoteHost.containerId,
          before!,
          testPage,
          interruption === "outage",
        );
      }
      await waitForAgentMessage(apiClient, sessionId, answer, 180_000);
      await waitForSessionDone(apiClient, task.id, sessionId, "recovered turn ready");
      expect((await apiClient.getTaskSession(sessionId)).session.agent_execution_id).toBe(before);
      expect((await apiClient.getTaskEnvironment(task.id))?.container_id).toBe(containerId);
      const { messages } = await apiClient.listSessionMessages(sessionId);
      expect(
        messages
          .filter((message) => message.author_type === "agent")
          .flatMap((message) => message.content.split(answer).slice(1)),
      ).toHaveLength(1);
      await testPage.reload();
      await expect(session.activeChat().getByText(answer, { exact: true })).toHaveCount(1);
    } finally {
      await apiClient.deleteTask(task.id);
      await releaseHelper();
    }
  });
}

function recoveryLogged(backend: BackendContext, offset: number, ...fields: string[]): boolean {
  return fs
    .readFileSync(backend.logPath, "utf8")
    .slice(offset)
    .split("\n")
    .some((line) => fields.every((field) => line.includes(field)));
}

async function interruptRemoteDockerTransport(
  backend: BackendContext,
  host: string,
  executionId: string,
  page: Page,
  outage: boolean,
) {
  const offset = fs.readFileSync(backend.logPath, "utf8").length;
  // Kill only connected fixture SSH children, retaining the listening server.
  containerCommand(host, "pkill -KILL -f '[s]shd(-session)?: kandev'");
  if (outage) execFileSync("docker", ["pause", host]);
  try {
    await expect
      .poll(() => recoveryLogged(backend, offset, "remote docker: transport lost", executionId), {
        timeout: 30_000,
      })
      .toBe(true);
    if (outage)
      await dwell(
        page,
        60_000,
        "clock-separation",
        "Keep the SSH host unavailable for 60 seconds after observing transport loss.",
      );
  } finally {
    if (outage) execFileSync("docker", ["unpause", host]);
  }
}
