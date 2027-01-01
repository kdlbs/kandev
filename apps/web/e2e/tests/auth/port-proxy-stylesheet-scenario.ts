import http from "node:http";
import type { AddressInfo } from "node:net";
import {
  expect,
  type APIResponse,
  type Browser,
  type BrowserContext,
  type Page,
  type Response,
} from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import { login, setupAdmin } from "../../helpers/auth";
import { dwell } from "../../helpers/causal-waits";

export const PORT_PROXY_STYLESHEET_TEST_NAME =
  "loads the original stylesheet once across the shim capability change";

const ADMIN = {
  email: "port-proxy-stylesheet@e2e.dev",
  password: "adminpass123",
  displayName: "Port Proxy Stylesheet Admin",
};

const STYLESHEET_BACKGROUND = "rgb(12, 34, 56)";
const STYLESHEET_CSS = `html, body { background-color: ${STYLESHEET_BACKGROUND}; }`;
const FETCH_MARKER = "port-proxy-stylesheet-fetch";

const DOCUMENT_HTML = `<!doctype html>
<html>
  <head>
    <meta charset="utf-8">
    <title>Port proxy stylesheet fixture</title>
    <link rel="stylesheet" href="/stylesheet.css">
  </head>
  <body>
    <h1>Port proxy stylesheet fixture</h1>
    <script>
      fetch("/credential-less-fetch?kandev_cap=app-owned", { credentials: "omit" })
        .then(async (response) => {
          const marker = await response.text();
          document.body.dataset.fetchStatus = String(response.status);
          document.body.dataset.fetchMarker = marker;
        })
        .catch(() => { document.body.dataset.fetchStatus = "error"; });
    </script>
  </body>
</html>`;

const CAPABILITY_COOKIE_PATTERN = /(?:^|;\s*)kandev_port_proxy=([^;]+)/;

type StyleFixture = {
  port: number;
  close: () => Promise<void>;
};

type WorkspaceResponse = { id: string };
type WorkflowResponse = { id: string };
type StepsResponse = { steps: Array<{ id: string; position: number; is_start_step?: boolean }> };
type AgentsResponse = {
  agents: Array<{
    id: string;
    profiles?: Array<{ id: string; cli_passthrough?: boolean }>;
  }>;
};
type TaskResponse = { id: string; session_id?: string };
type SessionsResponse = { sessions: Array<{ id: string; state: string }> };

const ACTIVE_SESSION_STATES = new Set(["RUNNING", "IDLE", "WAITING_FOR_INPUT"]);

function assertProxyPath(url: URL, expectedPath: string, label: string): void {
  if (url.pathname !== expectedPath) {
    throw new Error(`${label} did not target the session port-proxy path ${expectedPath}`);
  }
}

function hasCapability(url: URL, capability: string): boolean {
  return url.searchParams.getAll("kandev_cap").includes(capability);
}

async function readShimCapabilities(
  page: Page,
  shimResponse: Response,
): Promise<{ document: string; fresh: string }> {
  const setCookieHeaders = await shimResponse.headerValues("set-cookie");
  const freshCapability = setCookieHeaders
    .map((value) => CAPABILITY_COOKIE_PATTERN.exec(value)?.[1])
    .find((value): value is string => Boolean(value));
  const shimScriptSrc = await page
    .locator('script[src*="__kandev_runtime_shim.js"]')
    .getAttribute("src");
  const documentCapability = shimScriptSrc
    ? new URL(shimScriptSrc, page.url()).searchParams.get("kandev_cap")
    : null;
  if (!freshCapability || !documentCapability) {
    throw new Error("the runtime shim or its document URL is missing a capability");
  }
  if (documentCapability === freshCapability) {
    throw new Error("the delayed document and shim capabilities did not differ");
  }
  return { document: documentCapability, fresh: freshCapability };
}

function assertStylesheetRequests(
  requests: string[],
  stylesheetPath: string,
  documentCapability: string,
): void {
  if (requests.length !== 1) {
    throw new Error(
      `expected exactly one stylesheet request across the shim capability change, got ${requests.length}`,
    );
  }
  const stylesheetURL = new URL(requests[0]);
  assertProxyPath(stylesheetURL, stylesheetPath, "stylesheet");
  const capabilities = stylesheetURL.searchParams.getAll("kandev_cap");
  if (capabilities.length !== 1 || capabilities[0] !== documentCapability) {
    throw new Error("the stylesheet request did not keep the document capability");
  }
}

async function expectJSON<T>(response: APIResponse, operation: string): Promise<T> {
  const body = await response.text();
  if (!response.ok()) {
    throw new Error(`${operation} failed (${response.status()}): ${body}`);
  }
  return JSON.parse(body) as T;
}

async function startStyleFixture(): Promise<StyleFixture> {
  const server = http.createServer((request, response) => {
    if (request.url?.startsWith("/stylesheet.css")) {
      response.writeHead(200, {
        "Content-Type": "text/css; charset=utf-8",
        "Cache-Control": "no-store",
      });
      response.end(STYLESHEET_CSS);
      return;
    }
    if (request.url?.startsWith("/credential-less-fetch")) {
      response.writeHead(200, { "Content-Type": "text/plain; charset=utf-8" });
      response.end(FETCH_MARKER);
      return;
    }
    if (request.url?.startsWith("/dynamic-asset.png")) {
      response.writeHead(200, { "Content-Type": "image/gif" });
      response.end();
      return;
    }
    if (request.url !== "/" && !request.url?.startsWith("/?")) {
      response.writeHead(404);
      response.end();
      return;
    }
    setTimeout(() => {
      response.writeHead(200, {
        "Content-Type": "text/html; charset=utf-8",
        "Cache-Control": "no-store",
      });
      response.end(DOCUMENT_HTML);
    }, 1_200);
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address() as AddressInfo;
  return {
    port,
    close: () =>
      new Promise<void>((resolve, reject) =>
        server.close((error) => (error ? reject(error) : resolve())),
      ),
  };
}

async function createReadySession(
  context: BrowserContext,
  backend: BackendContext,
): Promise<{ taskId: string; sessionId: string }> {
  const workspace = await expectJSON<WorkspaceResponse>(
    await context.request.post(`${backend.baseUrl}/api/v1/workspaces`, {
      data: { name: `Port Proxy Stylesheet ${Date.now()}` },
    }),
    "create workspace",
  );
  const workflow = await expectJSON<WorkflowResponse>(
    await context.request.post(`${backend.baseUrl}/api/v1/workflows`, {
      data: {
        workspace_id: workspace.id,
        name: "Port Proxy Stylesheet Workflow",
        workflow_template_id: "simple",
      },
    }),
    "create workflow",
  );
  const steps = await expectJSON<StepsResponse>(
    await context.request.get(`${backend.baseUrl}/api/v1/workflows/${workflow.id}/workflow/steps`),
    "load workflow steps",
  );
  const startStep =
    steps.steps.find((step) => step.is_start_step) ??
    [...steps.steps].sort((left, right) => left.position - right.position)[0];
  if (!startStep) throw new Error("the simple workflow template has no start step");

  const agents = await expectJSON<AgentsResponse>(
    await context.request.get(`${backend.baseUrl}/api/v1/agents`),
    "load agents",
  );
  const agentProfile = agents.agents
    .filter((agent) => agent.id !== "dynamic")
    .flatMap((agent) => agent.profiles ?? [])
    .find((profile) => !profile.cli_passthrough);
  if (!agentProfile) throw new Error("no launchable mock agent profile is available");

  const task = await expectJSON<TaskResponse>(
    await context.request.post(`${backend.baseUrl}/api/v1/tasks`, {
      data: {
        workspace_id: workspace.id,
        title: "Port Proxy Stylesheet Stability",
        description: "/e2e:simple-message",
        start_agent: true,
        agent_profile_id: agentProfile.id,
        workflow_id: workflow.id,
        workflow_step_id: startStep.id,
      },
    }),
    "create task",
  );
  if (!task.session_id) throw new Error("the task did not start a session");

  await expect
    .poll(
      async () => {
        const response = await context.request.get(
          `${backend.baseUrl}/api/v1/tasks/${task.id}/sessions`,
        );
        if (!response.ok()) return false;
        const sessions = (await response.json()) as SessionsResponse;
        const session = sessions.sessions.find((candidate) => candidate.id === task.session_id);
        return Boolean(session && ACTIVE_SESSION_STATES.has(session.state));
      },
      {
        timeout: 90_000,
        message: "the mock-agent session never became ready for the port proxy",
      },
    )
    .toBe(true);

  return { taskId: task.id, sessionId: task.session_id };
}

export async function runPortProxyStylesheetScenario({
  browser,
  backend,
  device,
}: {
  browser: Browser;
  backend: BackendContext;
  device: NonNullable<Parameters<Browser["newContext"]>[0]>;
}): Promise<void> {
  const context = await browser.newContext({ ...device, baseURL: backend.frontendUrl });
  try {
    await setupAdmin(context, backend.baseUrl, ADMIN);
    await login(context, backend.baseUrl, ADMIN);
    const fixture = await startStyleFixture();
    try {
      const { sessionId } = await createReadySession(context, backend);
      const page = await context.newPage();
      const proxyPath = `/port-proxy/${sessionId}/${fixture.port}`;
      const documentPath = `${proxyPath}/`;
      const shimPath = `${proxyPath}/__kandev_runtime_shim.js`;
      const stylesheetPath = `${proxyPath}/stylesheet.css`;
      const fetchPath = `${proxyPath}/credential-less-fetch`;
      const dynamicPath = `${proxyPath}/dynamic-asset.png`;
      const stylesheetRequests: string[] = [];
      page.on("request", (request) => {
        if (new URL(request.url()).pathname === stylesheetPath) {
          stylesheetRequests.push(request.url());
        }
      });

      const shimResponsePromise = page.waitForResponse(
        (response) => new URL(response.url()).pathname === shimPath,
        { timeout: 20_000 },
      );
      const initialFetchRequestPromise = page.waitForRequest(
        (request) => new URL(request.url()).pathname === fetchPath,
        { timeout: 20_000 },
      );
      const initialFetchResponsePromise = page.waitForResponse(
        (response) => new URL(response.url()).pathname === fetchPath,
        { timeout: 20_000 },
      );
      await page.goto(documentPath, { waitUntil: "load" });
      const shimResponse = await shimResponsePromise;
      const { document: documentCapability, fresh: freshCapability } = await readShimCapabilities(
        page,
        shimResponse,
      );

      const initialFetchURL = new URL((await initialFetchRequestPromise).url());
      assertProxyPath(initialFetchURL, fetchPath, "cookie-less fetch");
      if (!hasCapability(initialFetchURL, freshCapability)) {
        throw new Error("the cookie-less fetch did not receive the fresh capability");
      }
      const initialFetchResponse = await initialFetchResponsePromise;
      if (initialFetchResponse.status() !== 200) {
        throw new Error(
          `the cookie-less fetch returned HTTP ${initialFetchResponse.status()} instead of 200`,
        );
      }
      if ((await initialFetchResponse.text()) !== FETCH_MARKER) {
        throw new Error("the cookie-less fetch did not reach the fixture response marker");
      }
      await expect(page.locator("body")).toHaveAttribute("data-fetch-status", "200");
      await expect(page.locator("body")).toHaveAttribute("data-fetch-marker", FETCH_MARKER);

      const documentCapFetchRequestPromise = page.waitForRequest(
        (request) => {
          const url = new URL(request.url());
          return url.pathname === fetchPath && hasCapability(url, documentCapability);
        },
        { timeout: 15_000 },
      );
      const documentCapFetchResponsePromise = page.waitForResponse(
        (response) => new URL(response.url()).pathname === fetchPath && response.status() === 200,
        { timeout: 15_000 },
      );
      await page.evaluate(async (capability) => {
        const search = new URLSearchParams({ kandev_cap: capability });
        const response = await fetch(`/credential-less-fetch?${search.toString()}`, {
          credentials: "omit",
        });
        document.body.dataset.documentCapFetchStatus = String(response.status);
        document.body.dataset.documentCapFetchMarker = await response.text();
      }, documentCapability);
      const documentCapFetchURL = new URL((await documentCapFetchRequestPromise).url());
      assertProxyPath(documentCapFetchURL, fetchPath, "document-capability fetch");
      if (!hasCapability(documentCapFetchURL, freshCapability)) {
        throw new Error("the document-capability fetch did not receive the fresh capability");
      }
      const documentCapFetchResponse = await documentCapFetchResponsePromise;
      if (documentCapFetchResponse.status() !== 200) {
        throw new Error(
          `the document-capability fetch returned HTTP ${documentCapFetchResponse.status()} instead of 200`,
        );
      }
      if ((await documentCapFetchResponse.text()) !== FETCH_MARKER) {
        throw new Error("the document-capability fetch did not reach the fixture response marker");
      }

      const dynamicRequestPromise = page.waitForRequest(
        (request) => new URL(request.url()).pathname === dynamicPath,
        { timeout: 15_000 },
      );
      const dynamicResponsePromise = page.waitForResponse(
        (response) => new URL(response.url()).pathname === dynamicPath && response.status() === 200,
        { timeout: 15_000 },
      );
      await page.evaluate(() => {
        const image = document.createElement("img");
        image.id = "dynamic-asset";
        image.src = "/dynamic-asset.png?kandev_cap=app-owned";
        document.body.appendChild(image);
      });
      const dynamicRequestURL = new URL((await dynamicRequestPromise).url());
      assertProxyPath(dynamicRequestURL, dynamicPath, "dynamic asset");
      if (
        !hasCapability(dynamicRequestURL, "app-owned") ||
        !hasCapability(dynamicRequestURL, freshCapability)
      ) {
        throw new Error("the dynamic asset did not receive the fresh capability");
      }
      const dynamicResponse = await dynamicResponsePromise;
      if (dynamicResponse.status() !== 200) {
        throw new Error(
          `the dynamic asset returned HTTP ${dynamicResponse.status()} instead of 200`,
        );
      }
      await expect
        .poll(async () => {
          const src = await page.locator("#dynamic-asset").getAttribute("src");
          return Boolean(
            src &&
            src.includes("kandev_cap=app-owned") &&
            src.includes(`kandev_cap=${freshCapability}`),
          );
        })
        .toBe(true);

      await expect(page.locator("body")).toHaveCSS("background-color", STYLESHEET_BACKGROUND);

      await dwell(
        page,
        500,
        "negative-assertion",
        "the duplicate stylesheet request, if any, is dispatched by the shim's MutationObserver before the document load event; this window proves no later retry arrives",
      );
      assertStylesheetRequests(stylesheetRequests, stylesheetPath, documentCapability);
    } finally {
      await fixture.close();
    }
  } finally {
    await context.close();
  }
}
