import type { ApiClient } from "../../helpers/api-client";
import type { Page } from "@playwright/test";
import { createHash } from "node:crypto";
import { parse } from "yaml";
import {
  test as sandboxTest,
  expect,
  kubernetesExecutorConfig,
} from "../../fixtures/kubernetes-test-base";
import type { KubernetesCluster } from "../../fixtures/kubernetes-tools";
import { execInKubernetesPod, waitForKubernetesResourceAbsent } from "../../helpers/kubernetes";
import {
  fetchPrivateGitInSessionTerminal,
  startKubernetesPrivateGit,
  type KubernetesPrivateGit,
} from "../../helpers/kubernetes-private-git";
import { waitForLatestSessionDone, waitForSessionDone } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

const test = sandboxTest.extend<{ privateGit: KubernetesPrivateGit }>({
  privateGit: [
    async ({ cluster, apiClient }, use) => {
      const remote = await startKubernetesPrivateGit(cluster, apiClient);
      try {
        await use(remote);
      } finally {
        await remote.close();
      }
    },
    { timeout: 120_000 },
  ],
});

const release = "v1.0.12";
const bundleHash = "1fe83dff2536a643edf7d001c4585d77155176f6d570204f408159d9ac9d0fe5";
const core = "agents.x-k8s.io/v1beta1";
const extensions = "extensions.agents.x-k8s.io/v1beta1";
const prepareMarker = "/workspace/sandbox-prepare-marker";

async function installController(cluster: KubernetesCluster) {
  const response = await fetch(
    `https://github.com/kubernetes-sigs/agent-sandbox/releases/download/${release}/sandbox-with-extensions.yaml`,
  );
  expect(response.ok).toBe(true);
  const manifest = Buffer.from(await response.arrayBuffer());
  expect(createHash("sha256").update(manifest).digest("hex")).toBe(bundleHash);
  cluster.kubectl(["apply", "--server-side", "-f", "-"], { input: manifest.toString("utf8") });
  cluster.kubectl(
    [
      "-n",
      "agent-sandbox-system",
      "rollout",
      "status",
      "deployment/agent-sandbox-controller",
      "--timeout=180s",
    ],
    { timeoutMs: 190000 },
  );
  cluster.kubectl([
    "-n",
    cluster.namespace,
    "create",
    "role",
    "kandev-sandbox",
    "--verb=get,create,patch,delete",
    "--resource=sandboxes.agents.x-k8s.io,sandboxclaims.extensions.agents.x-k8s.io,sandboxtemplates.extensions.agents.x-k8s.io,sandboxwarmpools.extensions.agents.x-k8s.io",
  ]);
  cluster.kubectl([
    "-n",
    cluster.namespace,
    "create",
    "rolebinding",
    "kandev-sandbox",
    "--role=kandev-sandbox",
    `--serviceaccount=${cluster.controlNamespace}:kandev-host`,
  ]);
}

type SandboxSpec = {
  podTemplate: {
    metadata?: Record<string, unknown>;
    spec: {
      volumes?: { name: string }[];
      containers: { volumeMounts?: { mountPath: string; subPath?: string }[] }[];
    };
  };
  volumeClaimTemplates: { metadata: { name: string }; spec: unknown }[];
};

function configurePool(
  cluster: KubernetesCluster,
  spec: SandboxSpec,
  gitFixtureLabels: Record<string, string>,
) {
  const workspace = spec.volumeClaimTemplates[0];
  const pod = structuredClone(spec.podTemplate);
  pod.metadata = {};
  pod.spec.volumes = pod.spec.volumes?.filter((v) => v.name !== workspace.metadata.name);
  for (const container of pod.spec.containers) {
    container.volumeMounts = container.volumeMounts?.filter(
      (mount) => mount.mountPath !== "/var/lib/kandev",
    );
    for (const mount of container.volumeMounts ?? []) {
      if (mount.mountPath === "/workspace") delete mount.subPath;
    }
  }
  const apply = (kind: string, name: string, object: unknown) =>
    cluster.kubectl(["-n", cluster.namespace, "apply", "-f", "-"], {
      input: JSON.stringify({ apiVersion: extensions, kind, metadata: { name }, spec: object }),
    });
  apply("SandboxTemplate", "pool-worker", {
    podTemplate: pod,
    volumeClaimTemplates: [{ metadata: { name: workspace.metadata.name }, spec: workspace.spec }],
    networkPolicy: {
      egress: [
        {
          to: [
            {
              namespaceSelector: { matchLabels: { "kubernetes.io/metadata.name": "kube-system" } },
              podSelector: { matchLabels: { "k8s-app": "kube-dns" } },
            },
          ],
          ports: [
            { protocol: "UDP", port: 53 },
            { protocol: "TCP", port: 53 },
          ],
        },
        {
          to: [{ podSelector: { matchLabels: gitFixtureLabels } }],
          ports: [{ protocol: "TCP", port: 8080 }],
        },
      ],
    },
  });
  apply("SandboxWarmPool", "ready-workers", {
    replicas: 1,
    sandboxTemplateRef: { name: "pool-worker" },
  });
}

async function readyPoolWorker(cluster: KubernetesCluster) {
  const findReadyWorker = () =>
    cluster
      .json<{
        items: {
          metadata: {
            name: string;
            uid: string;
            ownerReferences?: { kind: string; name: string; controller: boolean }[];
          };
          status?: { conditions?: { type: string; status: string }[] };
        }[];
      }>(["-n", cluster.namespace, "get", "sandboxes"])
      .items.find(
        (sandbox) =>
          sandbox.metadata.ownerReferences?.some(
            (owner) =>
              owner.kind === "SandboxWarmPool" &&
              owner.name === "ready-workers" &&
              owner.controller,
          ) &&
          sandbox.status?.conditions?.some(
            (condition) => condition.type === "Ready" && condition.status === "True",
          ),
      );
  await expect.poll(findReadyWorker, { timeout: 90000 }).toBeDefined();
  const worker = findReadyWorker()!.metadata;
  const pod = cluster.json<{
    metadata: { uid: string };
    spec: { volumes: { name: string; persistentVolumeClaim?: { claimName: string } }[] };
  }>(["-n", cluster.namespace, "get", "pod", worker.name]);
  const workspace = pod.spec.volumes.find((volume) => volume.name === "kandev-workspace");
  const pvc = cluster.json<{ metadata: { uid: string } }>([
    "-n",
    cluster.namespace,
    "get",
    "pvc",
    workspace!.persistentVolumeClaim!.claimName,
  ]);
  return {
    name: worker.name,
    sandboxUID: worker.uid,
    podUID: pod.metadata.uid,
    pvcUID: pvc.metadata.uid,
  };
}

async function stopWithTerminalReconnect(
  api: ApiClient,
  backendURL: string,
  taskID: string,
  sessionID: string,
) {
  const env = await api.getTaskEnvironment(taskID);
  expect(env?.id).toBeTruthy();
  const scope = { task_id: taskID, task_environment_id: env!.id };
  const { terminal_id: terminalID } = await api.wsRequest<{ terminal_id: string }>(
    "user_shell.create",
    scope,
  );
  const url = new URL(`/terminal/environment/${encodeURIComponent(env!.id)}`, backendURL);
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  url.searchParams.set("terminalId", terminalID);
  const terminal = new WebSocket(url);
  try {
    expect(await terminalOpenResult(terminal)).toBe("open");
    await api.stopSession({ session_id: sessionID });
    const retry = new WebSocket(url);
    try {
      expect(await terminalOpenResult(retry)).toBe("rejected");
    } finally {
      retry.close();
    }
  } finally {
    terminal.close();
    await api.wsRequest("user_shell.destroy", { ...scope, terminal_id: terminalID });
  }
}

async function openTerminalExplicitly(api: ApiClient, taskID: string) {
  const env = await api.getTaskEnvironment(taskID);
  expect(env?.id).toBeTruthy();
  const scope = { task_id: taskID, task_environment_id: env!.id };
  const shell = await api.wsRequest<{ terminal_id: string }>(
    "user_shell.create",
    { ...scope, activate_workspace: true },
    120_000,
  );
  expect(shell.terminal_id).toBeTruthy();
  await api.wsRequest("user_shell.destroy", { ...scope, terminal_id: shell.terminal_id });
}

function terminalOpenResult(socket: WebSocket): Promise<"open" | "rejected"> {
  return new Promise<"open" | "rejected">((resolve, reject) => {
    const timeout = setTimeout(() => reject(new Error("Terminal attach timed out")), 30_000);
    socket.addEventListener(
      "open",
      () => {
        clearTimeout(timeout);
        resolve("open");
      },
      { once: true },
    );
    socket.addEventListener(
      "error",
      () => {
        clearTimeout(timeout);
        resolve("rejected");
      },
      { once: true },
    );
  });
}

async function checkSessionTools(api: ApiClient, taskID: string, sessionID: string) {
  const env = await api.getTaskEnvironment(taskID);
  expect(env?.id).toBeTruthy();
  const shell = await api.wsRequest<{ terminal_id: string }>("user_shell.create", {
    task_id: taskID,
    task_environment_id: env!.id,
  });
  expect(shell.terminal_id).toBeTruthy();
  await api.wsRequest("user_shell.destroy", {
    task_id: taskID,
    task_environment_id: env!.id,
    terminal_id: shell.terminal_id,
  });
  const editor = await api.wsRequest<{ status: string }>("vscode.status", {
    session_id: sessionID,
  });
  expect(editor.status).toBe("stopped");
}

async function expectSandboxTaskState(
  page: Page,
  taskID: string,
  sessionID: string,
  state: "Paused" | "Running",
) {
  await page.goto(`/t/${taskID}?sessionId=${sessionID}`);
  const session = new SessionPage(page);
  await session.waitForLoad(30_000);
  await page.getByTestId("executor-settings-button").click();
  const summary = page.getByTestId("kubernetes-environment-summary");
  await expect(summary.locator('[data-slot="badge"]')).toHaveText(state);
  await page.getByTestId("executor-settings-button").click();
  await expect(summary).toBeHidden();
  return session;
}

async function checkResumedEditor(page: Page, session: SessionPage) {
  await session.addPanelButton().click({ timeout: 10_000 });
  await page.getByRole("menuitem", { name: "VS Code" }).click({ timeout: 10_000 });
  await expect(session.vscodeIframe()).toBeVisible({ timeout: 120_000 });
  await expect(session.vscodeIframe().contentFrame().locator(".monaco-workbench")).toBeVisible({
    timeout: 120_000,
  });
}

test.afterEach(async ({ apiClient, cluster, seedData }, testInfo) => {
  if (testInfo.status !== testInfo.expectedStatus) {
    try {
      const policies = cluster.kubectl(
        ["-n", cluster.namespace, "get", "networkpolicies", "-o", "json"],
        { timeoutMs: 10_000, quiet: true },
      );
      await testInfo.attach("sandbox-network-policies", {
        body: policies,
        contentType: "application/json",
      });
    } catch {
      // Teardown must continue when the failed cluster is already unreachable.
    }
  }
  const poolAPI = cluster.kubectl([
    "get",
    "crd",
    "sandboxwarmpools.extensions.agents.x-k8s.io",
    "--ignore-not-found",
    "-o",
    "name",
  ]);
  if (poolAPI.trim()) {
    cluster.kubectl([
      "-n",
      cluster.namespace,
      "delete",
      "sandboxwarmpool",
      "ready-workers",
      "--ignore-not-found",
      "--cascade=foreground",
      "--timeout=90s",
    ]);
  }
  await apiClient.updateExecutor(seedData.executorId, {
    config: kubernetesExecutorConfig(cluster),
  });
});

test("Sandbox profiles restore the workspace after suspension and release owned resources", async ({
  cluster,
  backend,
  testPage,
  apiClient,
  seedData,
  privateGit,
}) => {
  test.setTimeout(900_000);
  const control = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Pod-only control",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      executor_id: seedData.executorId,
      executor_profile_id: seedData.executorProfileId,
    },
  );
  await waitForLatestSessionDone(
    apiClient,
    control.id,
    1,
    "Pod task on a cluster without Sandbox CRDs",
    180000,
  );
  await apiClient.archiveTask(control.id);
  await installController(cluster);
  await apiClient.updateExecutor(seedData.executorId, {
    config: kubernetesExecutorConfig(cluster, { request_timeout_seconds: "120" }),
  });
  const podTemplate = parse(cluster.podTemplate()).template;
  const blueprint = { podTemplate };
  cluster.kubectl(["-n", cluster.namespace, "apply", "-f", "-"], {
    input: JSON.stringify({
      apiVersion: extensions,
      kind: "SandboxTemplate",
      metadata: { name: "task-worker" },
      spec: { ...blueprint, networkPolicyManagement: "Unmanaged" },
    }),
  });
  const sources: Record<string, string>[] = [
    {
      sandbox_manifest_yaml: JSON.stringify({ apiVersion: core, kind: "Sandbox", spec: blueprint }),
    },
    { sandbox_template_name: "task-worker" },
    { sandbox_warm_pool_name: "ready-workers" },
  ];
  for (const [index, source] of sources.entries()) {
    const sourceLabel = ["Inline Sandbox", "SandboxTemplate reference", "Warm pool"][index];
    const warmWorker = source.sandbox_warm_pool_name ? await readyPoolWorker(cluster) : undefined;
    const profile = await apiClient.createExecutorProfile(seedData.executorId, {
      name: `Sandbox ${index}`,
      prepare_script: `printf prepared > "${prepareMarker}"`,
      cleanup_script: "",
      env_vars: privateGit.envVars,
      config: {
        workload_type: "sandbox",
        platform: "linux/amd64",
        main_container: "kandev-agent",
        "workspace.mode": "managed_pvc",
        "workspace.size": "1Gi",
        "workspace.access_modes": '["ReadWriteOnce"]',
        ...source,
      },
    });
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Sandbox persistence",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        executor_id: seedData.executorId,
        executor_profile_id: profile.id,
      },
    );
    await waitForLatestSessionDone(apiClient, task.id, 1, "Sandbox workspace ready", 180000);
    const sessionID = task.session_id!;
    const row = async () =>
      (await apiClient.listKubernetesSessions(seedData.executorId)).find(
        (item) => item.session_id === sessionID,
      );
    await expect.poll(row, { timeout: 90000 }).toMatchObject({ sandbox_state: "running" });
    const podName = (await row())!.pod_name!;
    expect(execInKubernetesPod(cluster, podName, ["cat", prepareMarker])).toBe("prepared");
    const getPod = () =>
      cluster.json<{
        metadata: { uid: string };
        spec: { volumes: { name: string; persistentVolumeClaim?: { claimName: string } }[] };
      }>(["-n", cluster.namespace, "get", "pod", podName]);
    const first = getPod();
    const claim = first.spec.volumes.find((v) => v.name === "kandev-workspace")!
      .persistentVolumeClaim!.claimName;
    const pvcUID = () =>
      cluster.json<{ metadata: { uid: string } }>(["-n", cluster.namespace, "get", "pvc", claim])
        .metadata.uid;
    const initialUID = pvcUID();
    if (warmWorker) {
      expect(podName).toBe(warmWorker.name);
      expect(first.metadata.uid).toBe(warmWorker.podUID);
      expect(initialUID).toBe(warmWorker.pvcUID);
      const claimed = cluster.json<{ metadata: { uid: string; labels: Record<string, string> } }>([
        "-n",
        cluster.namespace,
        "get",
        "sandbox",
        podName,
      ]);
      expect(claimed.metadata.uid).toBe(warmWorker.sandboxUID);
      expect(claimed.metadata.labels["agents.x-k8s.io/launch-type"]).toBe("warm");
    }
    await test.step(`${sourceLabel}: authenticated Git fetch before pause`, () =>
      fetchPrivateGitInSessionTerminal(
        apiClient,
        backend.baseUrl,
        task.id,
        privateGit.fetchScript,
      ));
    if (index === 0)
      configurePool(
        cluster,
        cluster.json<{ spec: SandboxSpec }>(["-n", cluster.namespace, "get", "sandbox", podName])
          .spec,
        privateGit.podLabels,
      );
    await checkSessionTools(apiClient, task.id, sessionID);
    execInKubernetesPod(cluster, podName, [
      "sh",
      "-c",
      "git init -q /workspace/sandbox-git && echo retained > /workspace/sandbox-git/sandbox-marker",
    ]);
    if (index === 0) {
      const sibling = await apiClient.launchSession(
        {
          task_id: task.id,
          executor_id: seedData.executorId,
          executor_profile_id: profile.id,
          agent_profile_id: seedData.agentProfileId,
          prompt: "/e2e:simple-message",
        },
        90000,
      );
      await waitForSessionDone(apiClient, task.id, sibling.session_id, "Second Sandbox session");
      await apiClient.stopSession({ session_id: sibling.session_id, force: true });
      expect((await row())?.sandbox_state).toBe("running");
      expect(getPod().metadata.uid).toBe(first.metadata.uid);
    }
    if (index === 0) {
      await stopWithTerminalReconnect(apiClient, backend.baseUrl, task.id, sessionID);
    } else {
      await apiClient.stopSession({ session_id: sessionID, force: true });
    }
    await expect.poll(row, { timeout: 90000 }).toMatchObject({ sandbox_state: "paused" });
    await waitForKubernetesResourceAbsent(cluster, "pod", podName);
    expect(pvcUID()).toBe(initialUID);
    const reset = await apiClient.rawRequest(
      "POST",
      `/api/v1/tasks/${task.id}/environment/reset`,
      {},
    );
    expect(reset.ok).toBe(true);
    if (index === 0) {
      await expect.poll(row, { timeout: 90000 }).toMatchObject({ sandbox_state: "paused" });
      await expectSandboxTaskState(testPage, task.id, sessionID, "Paused");
      expect(await row()).toMatchObject({ sandbox_state: "paused" });
      await openTerminalExplicitly(apiClient, task.id);
      await expect.poll(row, { timeout: 90000 }).toMatchObject({ sandbox_state: "running" });
      expect(getPod().metadata.uid).not.toBe(first.metadata.uid);
      expect(pvcUID()).toBe(initialUID);
    }
    await apiClient.launchSession(
      { task_id: task.id, intent: "resume", session_id: sessionID },
      120000,
    );
    await waitForSessionDone(apiClient, task.id, sessionID, "Resumed Sandbox session is ready");
    await expect.poll(row, { timeout: 90000 }).toMatchObject({ sandbox_state: "running" });
    expect(getPod().metadata.uid).not.toBe(first.metadata.uid);
    expect(pvcUID()).toBe(initialUID);
    expect(execInKubernetesPod(cluster, podName, ["cat", prepareMarker])).toBe("prepared");
    await test.step(`${sourceLabel}: authenticated Git fetch after resume`, () =>
      fetchPrivateGitInSessionTerminal(
        apiClient,
        backend.baseUrl,
        task.id,
        privateGit.fetchScript,
      ));
    expect(
      execInKubernetesPod(cluster, podName, [
        "git",
        "-C",
        "/workspace/sandbox-git",
        "status",
        "--porcelain",
      ]).trim(),
    ).toBe("?? sandbox-marker");
    expect(
      execInKubernetesPod(cluster, podName, [
        "cat",
        "/workspace/sandbox-git/sandbox-marker",
      ]).trim(),
    ).toBe("retained");
    await checkSessionTools(apiClient, task.id, sessionID);
    if (index === 0) {
      const session = await expectSandboxTaskState(testPage, task.id, sessionID, "Running");
      await checkResumedEditor(testPage, session);
      await testPage.goto("/");
    }
    if (index === 1) await apiClient.deleteTask(task.id, { discardWorktreeChanges: true });
    else await apiClient.archiveTask(task.id);
    await waitForKubernetesResourceAbsent(cluster, "pod", podName);
    await waitForKubernetesResourceAbsent(cluster, "persistentvolumeclaim", claim);
  }
  expect(
    cluster.kubectl([
      "-n",
      cluster.namespace,
      "get",
      "sandboxwarmpool",
      "ready-workers",
      "-o",
      "name",
    ]),
  ).toContain("ready-workers");
});
