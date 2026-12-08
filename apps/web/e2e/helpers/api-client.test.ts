import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClient, removeRoutingProfileReferences } from "./api-client";
import { loadInterimSettingsInterlockToken } from "./interim-settings-interlock";
import type { Agent } from "../../lib/types/http-agents";

describe("ApiClient.createTaskWithAgent prepare_session", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it.each([true, false, undefined])(
    "forwards prepare_session=%s without starting the agent",
    async (prepareSession) => {
      let requestBody: Record<string, unknown> | undefined;
      vi.stubGlobal(
        "fetch",
        vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
          if (String(input).endsWith("/api/v1/app-state?path=%2Fsettings%2Fagents")) {
            return Response.json({ interimSettingsInterlockToken: "test-token" });
          }
          expect(String(input)).toBe("http://backend.test/api/v1/tasks");
          requestBody = JSON.parse(String(init?.body));
          return Response.json({ id: "task" });
        }),
      );
      const options = { start_agent: false, prepare_session: prepareSession };
      await new ApiClient("http://backend.test").createTaskWithAgent(
        "workspace",
        "Retained usage",
        "profile",
        options,
      );

      expect(requestBody).toEqual({
        workspace_id: "workspace",
        title: "Retained usage",
        description: "",
        agent_profile_id: "profile",
        start_agent: false,
        ...(prepareSession === undefined ? {} : { prepare_session: prepareSession }),
      });
    },
  );
});

describe("ApiClient.cleanupTestProfiles", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("uses the provided agent snapshot instead of fetching it again", async () => {
    const requests: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        requests.push(url);
        if (url.endsWith("/api/v1/app-state?path=%2Fsettings%2Fagents")) {
          return Response.json({ interimSettingsInterlockToken: "test-token" });
        }
        if (url.endsWith("/api/v1/agents")) {
          return Response.json({ agents: [], total: 0 });
        }
        if (url.endsWith("/api/v1/agent-profiles/profile-1?force=true")) {
          return new Response(null, { status: 204 });
        }
        throw new Error(`unexpected request: ${url}`);
      }),
    );
    const agents = [{ id: "mock-agent", profiles: [{ id: "profile-1" }] }] as unknown as Agent[];

    await new ApiClient("http://backend.test").cleanupTestProfiles(["keep"], agents);

    expect(requests).toEqual([
      "http://backend.test/api/v1/app-state?path=%2Fsettings%2Fagents",
      "http://backend.test/api/v1/agent-profiles/profile-1?force=true",
    ]);
  });

  it("treats a profile deleted since the snapshot as already cleaned", async () => {
    const requests: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        requests.push(url);
        if (url.endsWith("/api/v1/app-state?path=%2Fsettings%2Fagents")) {
          return Response.json({ interimSettingsInterlockToken: "test-token" });
        }
        if (url.endsWith("/api/v1/agent-profiles/stale-profile?force=true")) {
          return Response.json({ error: "agent profile not found" }, { status: 404 });
        }
        throw new Error(`unexpected request: ${url}`);
      }),
    );
    const agents = [
      { id: "mock-agent", profiles: [{ id: "stale-profile" }] },
    ] as unknown as Agent[];

    await expect(
      new ApiClient("http://backend.test").cleanupTestProfiles(["keep"], agents),
    ).resolves.toBeUndefined();
    expect(requests).toEqual([
      "http://backend.test/api/v1/app-state?path=%2Fsettings%2Fagents",
      "http://backend.test/api/v1/agent-profiles/stale-profile?force=true",
    ]);
  });
});

describe("ApiClient.createAgentProfile", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("forwards auto_approve while preserving the profile request contract", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/api/v1/app-state?path=%2Fsettings%2Fagents")) {
        return Response.json({ interimSettingsInterlockToken: "test-token" });
      }
      if (url.endsWith("/api/v1/agents/agent-1/profiles")) {
        const body = JSON.parse(String(init?.body)) as Record<string, unknown>;
        expect(body).toMatchObject({
          name: "TUI profile",
          model: "mock-fast",
          auto_approve: true,
          cli_passthrough: true,
        });
        expect(init?.headers).toMatchObject({
          Connection: "close",
          "Content-Type": "application/json",
          "X-Kandev-Interim-Settings-Interlock": "test-token",
        });
        return Response.json({
          id: "profile-1",
          name: "TUI profile",
          agent_id: "agent-1",
          model: "mock-fast",
          auto_approve: true,
          cli_passthrough: true,
        });
      }
      throw new Error(`unexpected request: ${url}`);
    });
    vi.stubGlobal("fetch", fetchMock);

    const profile = await new ApiClient("http://backend.test").createAgentProfile(
      "agent-1",
      "TUI profile",
      { model: "mock-fast", auto_approve: true, cli_passthrough: true },
    );

    expect(profile.id).toBe("profile-1");
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });
});

describe("ApiClient user settings", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  // Contract coverage for the existing settings restore flow.
  it("round-trips the startup choice and workspace scope", async () => {
    const baseline = {
      startup_page: "threads",
      workspace_id: "workspace-1",
      workflow_filter_id: "workflow-1",
    };
    let saved: unknown;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        if (url.endsWith("/api/v1/app-state?path=%2Fsettings%2Fagents")) {
          return Response.json({ interimSettingsInterlockToken: "test-token" });
        }
        if (url.endsWith("/api/v1/user/settings")) {
          if (init?.method === "PATCH") saved = JSON.parse(String(init.body));
          return Response.json({ settings: baseline });
        }
        throw new Error(`unexpected request: ${url}`);
      }),
    );
    const client = new ApiClient("http://backend.test");
    const { settings } = await client.getUserSettings();
    await client.saveUserSettings({
      startup_page: settings.startup_page,
      workspace_id: settings.workspace_id,
      workflow_filter_id: settings.workflow_filter_id,
    });
    expect(saved).toEqual(baseline);
  });
});

describe("ApiClient.deleteTask", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("refreshes the preview when the task changes before deletion", async () => {
    let preflightCount = 0;
    let deleteCount = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        if (url.endsWith("/api/v1/app-state?path=%2Fsettings%2Fagents")) {
          return Response.json({ interimSettingsInterlockToken: "test-token" });
        }
        if (url.endsWith("/api/v1/tasks/delete-preflight")) {
          preflightCount += 1;
          return Response.json({ confirmation_id: `confirmation-${preflightCount}` });
        }
        if (url.endsWith("/api/v1/tasks/task-1")) {
          deleteCount += 1;
          if (deleteCount === 1) {
            return Response.json(
              { error: "task deletion preview is no longer current" },
              { status: 409 },
            );
          }
          expect(init?.headers).toMatchObject({
            "X-Kandev-Task-Delete-Confirmation": "confirmation-2",
          });
          return Response.json({ success: true });
        }
        throw new Error(`unexpected request: ${url}`);
      }),
    );

    await expect(
      new ApiClient("http://backend.test").deleteTask("task-1"),
    ).resolves.toBeUndefined();

    expect(preflightCount).toBe(2);
    expect(deleteCount).toBe(2);
  });

  it("does not retry deletion for an unrelated conflict", async () => {
    let preflightCount = 0;
    let deleteCount = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.endsWith("/api/v1/app-state?path=%2Fsettings%2Fagents")) {
          return Response.json({ interimSettingsInterlockToken: "test-token" });
        }
        if (url.endsWith("/api/v1/tasks/delete-preflight")) {
          preflightCount += 1;
          return Response.json({ confirmation_id: "confirmation-1" });
        }
        if (url.endsWith("/api/v1/tasks/task-1")) {
          deleteCount += 1;
          return Response.json({ error: "task cannot be deleted" }, { status: 409 });
        }
        throw new Error(`unexpected request: ${url}`);
      }),
    );

    await expect(new ApiClient("http://backend.test").deleteTask("task-1")).rejects.toThrow(
      'API DELETE /api/v1/tasks/task-1 failed (409): {"error":"task cannot be deleted"}',
    );

    expect(preflightCount).toBe(1);
    expect(deleteCount).toBe(1);
  });
});

describe("loadInterimSettingsInterlockToken", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("retries the backend startup response before reading the token", async () => {
    let attempts = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        attempts += 1;
        if (attempts < 3) return new Response(null, { status: 503 });
        return Response.json({ interimSettingsInterlockToken: "ready-token" });
      }),
    );

    await expect(loadInterimSettingsInterlockToken("http://backend.test")).resolves.toBe(
      "ready-token",
    );
    expect(attempts).toBe(3);
  });
});

describe("removeRoutingProfileReferences", () => {
  it("removes role-tier overrides whose last execution profile was deleted", () => {
    const updated = removeRoutingProfileReferences(
      {
        enabled: true,
        provider_order: ["claude-acp", "codex-acp"],
        default_tier: "balanced",
        provider_profiles: {
          "claude-acp": {
            execution_profile_ids: { balanced: "profile-1", economy: "economy-1" },
            tier_map: { balanced: "balanced-model", economy: "economy-model" },
          },
          "codex-acp": {
            execution_profile_ids: { balanced: "profile-2" },
          },
        },
        role_tiers: { ceo: "balanced", worker: "economy" },
      },
      "profile-1",
    );

    expect(updated?.role_tiers).toEqual({ ceo: "balanced", worker: "economy" });
    expect(updated?.provider_profiles["claude-acp"]).toEqual({
      execution_profile_ids: { economy: "economy-1" },
      tier_map: { economy: "economy-model" },
    });
  });

  it("drops a role-tier override when no provider still maps that tier", () => {
    const updated = removeRoutingProfileReferences(
      {
        enabled: true,
        provider_order: ["claude-acp"],
        default_tier: "balanced",
        provider_profiles: {
          "claude-acp": {
            execution_profile_ids: { balanced: "profile-1" },
          },
        },
        role_tiers: { ceo: "balanced" },
      },
      "profile-1",
    );

    expect(updated?.role_tiers).toEqual({});
  });
});

describe("ApiClient.cleanupTestProfiles", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("preserves Office-owned and seed profiles while deleting test profiles", async () => {
    const deleted: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = new URL(String(input));
        if (url.pathname === "/api/v1/app-state") {
          return Response.json({ interimSettingsInterlockToken: "test-token" });
        }
        if (url.pathname === "/api/v1/agents") {
          return Response.json({
            agents: [
              {
                id: "mock-agent",
                name: "Mock Agent",
                profiles: [
                  { id: "office-snake", workspace_id: "office-workspace" },
                  { id: "office-camel", workspaceId: "office-workspace" },
                  { id: "seed" },
                  { id: "test-profile" },
                ],
              },
            ],
            total: 1,
          });
        }
        if (init?.method === "DELETE") {
          deleted.push(url.pathname);
          return Response.json({ success: true });
        }
        throw new Error(`unexpected request: ${url}`);
      }),
    );

    await new ApiClient("http://backend.test").cleanupTestProfiles(["seed"]);
    expect(deleted).toEqual(["/api/v1/agent-profiles/test-profile"]);
  });
});

describe("ApiClient.e2eReset", () => {
  afterEach(() => vi.restoreAllMocks());

  it("repeats an idempotent reset while a session transfer owns cleanup", async () => {
    const client = new ApiClient("http://backend.test");
    const request = vi
      .spyOn(client, "rawRequest")
      .mockResolvedValueOnce(
        Response.json({ error: "session transfer in progress" }, { status: 500 }),
      )
      .mockResolvedValueOnce(Response.json({ success: true }));
    await expect(client.e2eReset("workspace-1", ["workflow-1"])).resolves.toBeUndefined();
    expect(request).toHaveBeenCalledTimes(2);
    expect(request).toHaveBeenLastCalledWith(
      "DELETE",
      "/api/v1/e2e/reset/workspace-1?keep_workflows=workflow-1",
    );
  });

  it("does not repeat reset for an unrelated server failure", async () => {
    const client = new ApiClient("http://backend.test");
    const request = vi
      .spyOn(client, "rawRequest")
      .mockResolvedValue(Response.json({ error: "database unavailable" }, { status: 500 }));
    await expect(client.e2eReset("workspace-1")).rejects.toThrow("database unavailable");
    expect(request).toHaveBeenCalledTimes(1);
  });

  it("keeps the existing four-attempt reset bound for a persistent transfer", async () => {
    const client = new ApiClient("http://backend.test");
    const request = vi
      .spyOn(client, "rawRequest")
      .mockImplementation(async () =>
        Response.json({ error: "session transfer in progress" }, { status: 500 }),
      );
    await expect(client.e2eReset("workspace-1")).rejects.toThrow("session transfer in progress");
    expect(request).toHaveBeenCalledTimes(4);
  });
});

describe("explicit session detail inspection", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("keeps list reads compact and fetches rich data only for explicit detail inspection", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith("/tasks/task/sessions"))
        return Response.json({
          sessions: [
            {
              id: "session",
              task_id: "task",
              state: "RUNNING",
              queue_incarnation_id: "incarnation",
            },
          ],
          total: 1,
        });
      if (url.endsWith("/task-sessions/session"))
        return Response.json({
          session: {
            id: "session",
            task_id: "task",
            state: "RUNNING",
            metadata: { acp: { session_id: "native" } },
          },
        });
      throw new Error(`unexpected request: ${url}`);
    });
    vi.stubGlobal("fetch", fetchMock);
    const client = new ApiClient("http://backend.test");
    expect((await client.listTaskSessions("task")).sessions[0].metadata).toBeUndefined();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect((await client.listTaskSessionDetails("task")).sessions[0]).toMatchObject({
      queue_incarnation_id: "incarnation",
      metadata: { acp: { session_id: "native" } },
    });
    expect(fetchMock).toHaveBeenCalledTimes(3);
  });
});

describe("ApiClient.createSentryInstance", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  // The class previously declared this method twice. The retained (later)
  // implementation must keep its workspace scope, payload, and return value.
  it("scopes the request to the workspace and preserves the instance payload", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/api/v1/app-state?path=%2Fsettings%2Fagents")) {
        return Response.json({ interimSettingsInterlockToken: "test-token" });
      }
      if (url.endsWith("/api/v1/sentry/instances?workspace_id=workspace-1")) {
        expect(JSON.parse(String(init?.body))).toMatchObject({
          workspaceId: "workspace-1",
          name: "Primary Sentry",
          url: "https://sentry.acme.example.com",
          secret: "sntrys_token",
          authMethod: "auth_token",
        });
        return Response.json({ id: "instance-1", name: "Primary Sentry" });
      }
      throw new Error(`unexpected request: ${url}`);
    });
    vi.stubGlobal("fetch", fetchMock);

    const instance = await new ApiClient("http://backend.test").createSentryInstance({
      workspaceId: "workspace-1",
      name: "Primary Sentry",
      url: "https://sentry.acme.example.com",
      secret: "sntrys_token",
    });

    expect(instance).toMatchObject({ id: "instance-1" });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("defaults the instance URL when the caller omits it", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        if (url.endsWith("/api/v1/app-state?path=%2Fsettings%2Fagents")) {
          return Response.json({ interimSettingsInterlockToken: "test-token" });
        }
        expect(url).toBe("http://backend.test/api/v1/sentry/instances?workspace_id=workspace-1");
        expect(init?.method).toBe("POST");
        expect(JSON.parse(String(init?.body))).toMatchObject({ url: "https://sentry.io" });
        return Response.json({ id: "instance-2" });
      }),
    );

    const instance = await new ApiClient("http://backend.test").createSentryInstance({
      workspaceId: "workspace-1",
      name: "Default Sentry",
      secret: "sntrys_token",
    });

    expect(instance.id).toBe("instance-2");
  });
});
