import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import {
  expect,
  kubernetesExecutorConfig,
  kubernetesProfileConfig,
  test,
} from "../../fixtures/kubernetes-test-base";
import type { ApiClient } from "../../helpers/api-client";
import { startHTTPGitFixture } from "../../helpers/http-git-server";
import {
  execInKubernetesPod,
  waitForKubernetesPod,
  waitForTaskSessionState,
} from "../../helpers/kubernetes";
import { waitForLatestSessionDone } from "../../helpers/session";

type GitFixture = Awaited<ReturnType<typeof startHTTPGitFixture>>;
type QuickChat = { task_id: string; session_id: string };

function git(checkout: string, args: string[]): string {
  return execFileSync("git", args, { cwd: checkout, encoding: "utf8" }).trim();
}

async function registerBranchRepository(
  apiClient: ApiClient,
  workspaceId: string,
  fixture: GitFixture,
) {
  const name = path.basename(fixture.checkoutPath).replace(/-checkout$/, "");
  git(fixture.checkoutPath, ["checkout", "-b", "context"]);
  fs.writeFileSync(
    path.join(fixture.checkoutPath, "remote-source.txt"),
    `${name} committed context\n`,
  );
  git(fixture.checkoutPath, ["add", "remote-source.txt"]);
  git(fixture.checkoutPath, [
    "-c",
    "user.name=E2E Test",
    "-c",
    "user.email=e2e@test.local",
    "commit",
    "-m",
    "context branch",
  ]);
  git(fixture.checkoutPath, [
    "push",
    path.join(path.dirname(fixture.checkoutPath), "fixture", `${name}.git`),
    "context",
  ]);
  const commit = git(fixture.checkoutPath, ["rev-parse", "HEAD"]);
  // A remote chat must read the committed branch, never these host-only edits.
  fs.writeFileSync(
    path.join(fixture.checkoutPath, "remote-source.txt"),
    "host-only dirty content\n",
  );
  fs.writeFileSync(path.join(fixture.checkoutPath, "host-only.txt"), "untracked host content\n");
  const repository = await apiClient.createRepository(workspaceId, fixture.checkoutPath, "main", {
    name,
    provider: "gitlab",
    provider_host: "https://gitlab.com",
    provider_owner: "fixture",
    provider_name: name,
  });
  return {
    id: repository.id,
    name,
    commit,
    status: git(fixture.checkoutPath, ["status", "--porcelain"]),
  };
}

async function postQuickChat(
  apiClient: ApiClient,
  workspaceId: string,
  body: object,
): Promise<QuickChat> {
  const response = await apiClient.rawRequest(
    "POST",
    `/api/v1/workspaces/${workspaceId}/quick-chat`,
    body,
  );
  expect(response.ok, await response.clone().text()).toBe(true);
  return response.json();
}

type QuickChatExecutorPolicy = { revision: number; disabled: string[]; status: string };

async function getExecutorPolicy(apiClient: ApiClient): Promise<QuickChatExecutorPolicy> {
  const response = await apiClient.rawRequest("GET", "/api/v1/instance/executor-policy");
  expect(response.ok, await response.clone().text()).toBe(true);
  return response.json();
}

async function setExecutorPolicy(apiClient: ApiClient, disabled: string[]) {
  const current = await getExecutorPolicy(apiClient);
  const response = await apiClient.rawRequest("PUT", "/api/v1/instance/executor-policy", {
    revision: current.revision,
    disabled,
  });
  expect(response.ok, await response.text()).toBe(true);
  await expect
    .poll(async () => (await getExecutorPolicy(apiClient)).status, { timeout: 30_000 })
    .toBe("active");
}

for (const selection of ["explicit", "workspace default"] as const) {
  const outcome = selection === "explicit" ? " and retains its binding across retry/resume" : "";
  test(`repository Quick Chat clones in Kubernetes using ${selection}${outcome}`, async ({
    apiClient,
    seedData,
    cluster,
    backend,
  }) => {
    test.setTimeout(360_000);
    const fixtures: GitFixture[] = [];
    const { workspaces } = await apiClient.listWorkspaces();
    const originalDefault =
      workspaces.find((workspace) => workspace.id === seedData.workspaceId)?.default_executor_id ??
      "";
    const { executors } = await apiClient.listExecutors();
    const hosts = executors.filter((executor) =>
      ["local", "local_pc", "worktree"].includes(executor.type),
    );
    const originalPolicy = await getExecutorPolicy(apiClient);
    const executor = await apiClient.createExecutor(
      `Quick Chat ${selection}`,
      "k8s",
      kubernetesExecutorConfig(cluster),
    );
    let profileId = "";
    let extraProfileId = "";
    try {
      const suffix = randomUUID().slice(0, 8);
      for (const name of [`quick-chat-primary-${suffix}`, `quick-chat-secondary-${suffix}`]) {
        fixtures.push(await startHTTPGitFixture(backend.tmpDir, name));
      }
      const repositories = [];
      for (const fixture of fixtures) {
        repositories.push(await registerBranchRepository(apiClient, seedData.workspaceId, fixture));
      }
      const profile = await apiClient.createExecutorProfile(executor.id, {
        name: `Quick Chat ${selection}`,
        config: kubernetesProfileConfig(
          cluster,
          selection === "explicit"
            ? {
                "workspace.mode": "managed_pvc",
                "workspace.size": "1Gi",
                "workspace.access_modes": JSON.stringify(["ReadWriteOnce"]),
              }
            : {},
        ),
        prepare_script: "",
        cleanup_script: "",
        // Both bare repositories live under backend.tmpDir, so the first
        // server serves both URLs through its common gitlab.com prefix rewrite.
        env_vars: fixtures[0]!.gitConfigEnvVars,
      });
      profileId = profile.id;
      expect(hosts.length).toBeGreaterThan(0);
      await apiClient.updateWorkspace(seedData.workspaceId, {
        default_executor_id: selection === "explicit" ? hosts[0]!.id : executor.id,
      });
      await setExecutorPolicy(apiClient, [
        ...new Set([...originalPolicy.disabled, "local", "worktree"]),
      ]);
      const body = {
        creation_id: randomUUID(),
        title: `Repository Quick Chat ${selection}`,
        agent_profile_id: seedData.agentProfileId,
        ...(selection === "explicit" ? { executor_id: executor.id } : {}),
        repositories: repositories.map((repository) => ({
          repository_id: repository.id,
          base_branch: "context",
        })),
        prompt: "/e2e:simple-message",
      };
      const chat = await postQuickChat(apiClient, seedData.workspaceId, body);
      await waitForLatestSessionDone(
        apiClient,
        chat.task_id,
        1,
        "Kubernetes repository Quick Chat opening turn",
      );
      const pod = await waitForKubernetesPod(cluster, chat.task_id, chat.session_id);
      const assertContext = () => {
        for (const [index, repository] of repositories.entries()) {
          const directory = index === 0 ? "/workspace" : `/workspace/${repository.name}-context`;
          expect(
            execInKubernetesPod(cluster, pod.metadata.name, [
              "cat",
              `${directory}/remote-source.txt`,
            ]),
          ).toBe(`${repository.name} committed context`);
          expect(
            execInKubernetesPod(cluster, pod.metadata.name, [
              "git",
              "-C",
              directory,
              "rev-parse",
              "HEAD",
            ]),
          ).toBe(repository.commit);
          expect(
            execInKubernetesPod(cluster, pod.metadata.name, [
              "test",
              "!",
              "-e",
              `${directory}/host-only.txt`,
            ]),
          ).toBe("");
        }
      };
      assertContext();
      const environment = await apiClient.getTaskEnvironment(chat.task_id);
      expect(environment).toMatchObject({ executor_type: "k8s", executor_profile_id: profile.id });
      expect(environment?.worktree_id ?? "").toBe("");
      const initialSessions = await apiClient.listTaskSessions(chat.task_id);
      expect(initialSessions.sessions).toHaveLength(1);
      expect(initialSessions.sessions[0]).toMatchObject({
        id: chat.session_id,
        executor_id: executor.id,
        executor_profile_id: profile.id,
      });
      for (const [index, fixture] of fixtures.entries()) {
        expect(git(fixture.checkoutPath, ["status", "--porcelain"])).toBe(
          repositories[index]!.status,
        );
        expect(git(fixture.checkoutPath, ["rev-parse", "HEAD"])).toBe(repositories[index]!.commit);
        expect(
          git(fixture.checkoutPath, ["worktree", "list", "--porcelain"]).match(/^worktree /gm),
        ).toHaveLength(1);
      }
      if (selection === "workspace default") return;
      // New submissions would now be ambiguous; accepted chats retain profile A.
      extraProfileId = (
        await apiClient.createExecutorProfile(executor.id, {
          name: "Later Kubernetes profile",
          config: kubernetesProfileConfig(cluster),
        })
      ).id;
      await apiClient.updateWorkspace(seedData.workspaceId, {
        default_executor_id: seedData.executorId,
      });
      const retry = await postQuickChat(apiClient, seedData.workspaceId, body);
      expect(retry).toMatchObject({ task_id: chat.task_id, session_id: chat.session_id });
      await apiClient.stopSession({ session_id: chat.session_id });
      await waitForTaskSessionState(apiClient, chat.task_id, chat.session_id, "CANCELLED");
      await backend.restart();
      const resumed = await apiClient.launchSession(
        { task_id: chat.task_id, intent: "resume", session_id: chat.session_id },
        90_000,
      );
      expect(resumed.session_id).toBe(chat.session_id);
      await waitForTaskSessionState(apiClient, chat.task_id, chat.session_id, "WAITING_FOR_INPUT");
      expect(
        (await waitForKubernetesPod(cluster, chat.task_id, chat.session_id)).metadata.uid,
      ).toBe(pod.metadata.uid);
      assertContext();
      await apiClient.addUserMessage(
        chat.task_id,
        chat.session_id,
        'e2e:message("resumed-context-ready")',
      );
      await expect
        .poll(
          async () => {
            const { messages } = await apiClient.listSessionMessages(chat.session_id);
            return messages.some(
              (message) =>
                message.author_type === "agent" &&
                message.content.includes("resumed-context-ready"),
            );
          },
          { timeout: 60_000 },
        )
        .toBe(true);
      const { sessions } = await apiClient.listTaskSessions(chat.task_id);
      expect(sessions).toHaveLength(1);
      expect(sessions[0]).toMatchObject({
        id: chat.session_id,
        executor_id: executor.id,
        executor_profile_id: profile.id,
      });
      const { messages } = await apiClient.listSessionMessages(chat.session_id);
      expect(
        messages.filter(
          (message) => message.author_type === "user" && message.content === body.prompt,
        ),
      ).toHaveLength(1);
      for (const [index, fixture] of fixtures.entries()) {
        expect(git(fixture.checkoutPath, ["status", "--porcelain"])).toBe(
          repositories[index]!.status,
        );
        expect(git(fixture.checkoutPath, ["rev-parse", "HEAD"])).toBe(repositories[index]!.commit);
        expect(
          git(fixture.checkoutPath, ["worktree", "list", "--porcelain"]).match(/^worktree /gm),
        ).toHaveLength(1);
      }
    } finally {
      try {
        await apiClient.e2eReset(seedData.workspaceId, [seedData.workflowId]);
      } finally {
        try {
          await setExecutorPolicy(apiClient, originalPolicy.disabled);
          await apiClient.updateWorkspace(seedData.workspaceId, {
            default_executor_id: originalDefault,
          });
          if (extraProfileId) await apiClient.deleteExecutorProfile(extraProfileId);
          if (profileId) await apiClient.deleteExecutorProfile(profileId);
          await apiClient.deleteExecutor(executor.id);
        } finally {
          await Promise.all(fixtures.map((fixture) => fixture.close()));
        }
      }
    }
  });
}
