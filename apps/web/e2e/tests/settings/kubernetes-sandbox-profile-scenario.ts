import { devices, expect, type Browser, type Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import { ApiClient } from "../../helpers/api-client";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

const sandboxTaskTitle = "Review the inline Sandbox workspace after stopping the final session";

const POD_TEMPLATE = `apiVersion: v1
kind: PodTemplate
template:
  spec:
    containers:
      - name: kandev-agent
        image: example.test/kandev-agent:e2e
`;

const INLINE_SANDBOX = `apiVersion: agents.x-k8s.io/v1beta1
kind: Sandbox
spec:
  podTemplate:
    spec:
      containers:
        - name: kandev-agent
          image: example.test/kandev-agent:e2e
`;

async function selectSource(page: Page, source: string, mobile: boolean) {
  const trigger = page.getByRole("combobox", { name: "Source", exact: true });
  if (mobile) await trigger.tap();
  else await trigger.click();
  const option = page.getByRole("option", { name: source, exact: true });
  if (mobile) {
    await expect(option).toBeVisible();
    await expect
      .poll(async () => (await option.boundingBox())?.height ?? 0)
      .toBeGreaterThanOrEqual(44);
    await option.tap();
  } else {
    await option.click();
  }
}

export async function verifySandboxProfile(
  browser: Browser,
  backend: BackendContext,
  mobile: boolean,
) {
  const api = new ApiClient(backend.baseUrl);
  const executor = await api.createExecutor("Sandbox profile E2E", "k8s", {
    auth_mode: "in_cluster",
    namespace: "e2e-sandbox",
  });
  const page = await browser.newPage({
    baseURL: backend.frontendUrl,
    ...devices[mobile ? "Pixel 5" : "Desktop Chrome"],
  });
  await page.addInitScript((backendPort) => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    window.__KANDEV_API_PORT = backendPort;
  }, String(backend.port));

  try {
    const profile = await api.createExecutorProfile(executor.id, {
      name: "Sandbox example",
      config: {
        platform: "linux/amd64",
        main_container: "kandev-agent",
        pod_template_yaml: POD_TEMPLATE,
        "workspace.mode": "managed_pvc",
        "workspace.size": "10Gi",
      },
      prepare_script: "",
      cleanup_script: "",
      env_vars: [],
    });
    await page.route(`**/api/v1/kubernetes/executors/${executor.id}/sessions`, (route) =>
      route.fulfill({
        json: ["paused", "missing"].map((state) => ({
          session_id: `session-${state}`,
          task_id: `task-${state}`,
          task_title: state === "paused" ? sandboxTaskTitle : "Missing Sandbox task",
          workload_type: "sandbox",
          sandbox_state: state,
          session_state: "CANCELLED",
          restarts: 0,
        })),
      }),
    );
    await stubSandboxDiagnostic(page);
    await page.goto(`/settings/executors/${profile.id}`);
    await verifySourceFields(page, mobile);
    await saveWarmPoolAndReload(page, api, executor.id, profile.id);
    await expect(page.getByTestId("kubernetes-sandbox-compute-state")).toHaveText([
      "Sandbox: Paused",
      "Sandbox: Missing",
    ]);
    const sessionList = page.getByTestId(
      mobile ? "kubernetes-mobile-session-list" : "kubernetes-sessions-table",
    );
    await expect(sessionList.getByText("Session state: Cancelled", { exact: true })).toHaveCount(2);
    const taskLink = sessionList.getByRole("link", { name: new RegExp(sandboxTaskTitle) });
    await expect(taskLink).toHaveText(new RegExp(sandboxTaskTitle));
    await expect(taskLink).toHaveAttribute("href", "/t/task-paused");
    await expect(taskLink).toHaveCSS("white-space", "normal");
    if (mobile) await assertNoDocumentHorizontalOverflow(page);
  } finally {
    await page.close();
    await api.deleteExecutor(executor.id);
  }
}

async function verifySourceFields(page: Page, mobile: boolean) {
  const workload = page.getByRole("combobox", { name: "Workload type" });
  await expect(workload).toHaveText("Pod");
  if (mobile) {
    await workload.tap();
    await page.getByRole("option", { name: "Sandbox", exact: true }).tap();
  } else {
    await page.getByRole("combobox", { name: "Platform" }).focus();
    await page.keyboard.press("Shift+Tab");
    await expect(workload).toBeFocused();
    await page.keyboard.press("Enter");
    await page.keyboard.press("End");
    await expect(page.getByRole("option", { name: "Sandbox", exact: true })).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(workload).toBeFocused();
  }
  const manifest = page.getByRole("textbox", { name: "Sandbox manifest" });
  await expect(manifest).toHaveAttribute("aria-invalid", "true");
  await manifest.fill(INLINE_SANDBOX);
  await expect(manifest).toHaveAttribute("aria-invalid", "false");
  await selectSource(page, "Template reference", mobile);
  await page.getByRole("textbox", { name: "Template reference" }).fill("team-template");
  await selectSource(page, "Inline YAML", mobile);
  await expect(manifest).toHaveValue(INLINE_SANDBOX);
  await selectSource(page, "Warm pool", mobile);
  const warmPool = page.getByRole("textbox", { name: "Warm pool" });
  await warmPool.fill("other/pool");
  await expect(warmPool).toHaveAttribute("aria-invalid", "true");
  await expect(page.getByTestId("kubernetes-workload-card").getByRole("alert")).toHaveText(
    "Enter a valid Kubernetes resource name without a namespace.",
  );
  await warmPool.fill("team-workers");
  await expect(warmPool).toHaveAttribute("aria-invalid", "false");
  const accessModes = page.getByRole("group", { name: "Access modes" });
  const writable = accessModes.getByRole("checkbox", { name: "ReadWriteOnce", exact: true });
  const readOnly = accessModes.getByRole("checkbox", { name: "ReadOnlyMany", exact: true });
  await readOnly.check();
  await writable.uncheck();
  await expect(accessModes).toHaveAttribute("aria-invalid", "true");
  await expect(page.getByTestId("kubernetes-workspace-card").getByRole("alert")).toHaveText(
    "Select at least one writable access mode for a Sandbox workspace.",
  );
  await writable.check();
  await readOnly.uncheck();
  await expect(accessModes).toHaveAttribute("aria-invalid", "false");
  if (mobile) {
    const source = page.getByRole("combobox", { name: "Source", exact: true });
    const workloadBox = await workload.boundingBox();
    const sourceBox = await source.boundingBox();
    const warmPoolBox = await warmPool.boundingBox();
    expect(workloadBox!.height).toBeGreaterThanOrEqual(44);
    expect(sourceBox!.height).toBeGreaterThanOrEqual(44);
    expect(sourceBox!.y).toBeGreaterThan(workloadBox!.y);
    expect(warmPoolBox!.y).toBeGreaterThan(sourceBox!.y);
  }
}

async function stubSandboxDiagnostic(page: Page) {
  await page.route("**/api/v1/kubernetes/test", (route) =>
    route.fulfill({
      json: {
        success: false,
        steps: [
          {
            key: "sandbox.controller",
            success: false,
            duration_ms: 3,
            detail: "Controller readiness",
            error: "Agent Sandbox controller has no ready replica.",
          },
        ],
        warnings: [],
      },
    }),
  );
}

async function saveWarmPoolAndReload(
  page: Page,
  api: ApiClient,
  executorId: string,
  profileId: string,
) {
  const request = page.waitForRequest("**/api/v1/kubernetes/test");
  await page.getByTestId("kubernetes-test-button").click();
  const config = (await request).postDataJSON().profile_config;
  expect(config).toMatchObject({
    workload_type: "sandbox",
    sandbox_warm_pool_name: "team-workers",
  });
  expect(config).not.toHaveProperty("sandbox_manifest_yaml");
  expect(config).not.toHaveProperty("sandbox_template_name");
  expect(config).not.toHaveProperty("pod_template_yaml");
  await expect(page.getByTestId("kubernetes-test-result")).toContainText(
    "Agent Sandbox controller has no ready replica.",
  );
  await page
    .getByTestId("settings-floating-save")
    .getByRole("button", { name: /save changes/i })
    .click();
  await expect
    .poll(async () => (await api.getExecutorProfile(executorId, profileId)).config)
    .toMatchObject(config);
  await page.reload();
  await expect(page.getByRole("textbox", { name: "Warm pool" })).toHaveValue("team-workers");
}
