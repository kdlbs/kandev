import { afterEach, describe, expect, it, vi } from "vitest";
import {
  acceptAgentProjectWorker,
  createAgentProjectWorker,
  listAgentProjectHistory,
  requestAgentProjectWorkerChanges,
} from "./agent-projects-api";

const API_BASE_URL = "http://kandev.test";

describe("agent project worker API", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("creates a worker with its archive choice and repository selection", async () => {
    const fetchMock = vi.fn().mockResolvedValue(Response.json({ worker_task_id: "worker-1" }));
    vi.stubGlobal("fetch", fetchMock);

    await createAgentProjectWorker(
      "ws-1",
      "project-1",
      {
        title: "Build feature",
        prompt: "Implement the API",
        tier: "frontier",
        repositories: [{ repositoryId: "repo-1", baseBranch: "main" }],
        autoArchive: true,
      },
      { baseUrl: API_BASE_URL },
    );

    expect(fetchMock).toHaveBeenCalledWith(
      `${API_BASE_URL}/api/v1/workspaces/ws-1/agent-projects/project-1/workers`,
      expect.objectContaining({ method: "POST" }),
    );
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({
      title: "Build feature",
      prompt: "Implement the API",
      tier: "frontier",
      repositories: [{ repository_id: "repo-1", base_branch: "main" }],
      auto_archive: true,
    });
  });

  it("encodes history cursors and revision-scoped acceptance identities", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(Response.json({ items: [], next_cursor: "next" }))
      .mockResolvedValueOnce(Response.json({ worker_task_id: "worker-1" }));
    vi.stubGlobal("fetch", fetchMock);

    await listAgentProjectHistory("ws-1", "project-1", "cursor / 1", { baseUrl: API_BASE_URL });
    await acceptAgentProjectWorker(
      "ws-1",
      "project-1",
      "worker / 1",
      { reportId: "report-1", generation: 2, requestId: "request-1" },
      { baseUrl: API_BASE_URL },
    );

    expect(fetchMock.mock.calls[0][0]).toContain("/history?cursor=cursor+%2F+1");
    expect(fetchMock.mock.calls[1][0]).toContain("/workers/worker%20%2F%201/accept");
    expect(JSON.parse(fetchMock.mock.calls[1][1].body as string)).toEqual({
      report_id: "report-1",
      generation: 2,
      request_id: "request-1",
    });
  });

  it("sends the requested change message with the worker revision", async () => {
    const fetchMock = vi.fn().mockResolvedValue(Response.json({ worker_task_id: "worker-1" }));
    vi.stubGlobal("fetch", fetchMock);

    await requestAgentProjectWorkerChanges(
      "ws-1",
      "project-1",
      "worker-1",
      { reportId: "report-1", generation: 2, requestId: "request-2", message: "Fix the tests" },
      { baseUrl: API_BASE_URL },
    );

    expect(fetchMock.mock.calls[0][0]).toContain("/workers/worker-1/request-changes");
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({
      report_id: "report-1",
      generation: 2,
      request_id: "request-2",
      message: "Fix the tests",
    });
  });
});
