import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/config", () => ({
  getBackendConfig: () => ({ apiBaseUrl: "http://backend.test" }),
}));

import { registerRemoteRepositoryAction } from "./workspaces";

describe("registerRemoteRepositoryAction", () => {
  beforeEach(() => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({ id: "repo-1", remote_url: "https://github.com/acme/api.git" }),
            {
              status: 201,
              headers: { "Content-Type": "application/json" },
            },
          ),
      ),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("posts the locator to the workspace remote repository endpoint", async () => {
    const result = await registerRemoteRepositoryAction("ws-1", {
      remote_url: "https://github.com/acme/api",
      default_branch: "main",
    });

    const fetchMock = fetch as unknown as ReturnType<typeof vi.fn>;
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("http://backend.test/api/v1/workspaces/ws-1/repositories/remote");
    expect(init.method).toBe("POST");
    expect(JSON.parse(String(init.body))).toEqual({
      remote_url: "https://github.com/acme/api",
      default_branch: "main",
    });
    expect(result).toMatchObject({ ok: true, repository: { id: "repo-1" } });
  });

  it("returns the stable repository selection error code without throwing across the action boundary", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              error: "The selected repository could not be verified.",
              error_code: "repository_selection_insecure_http",
            }),
            { status: 400, headers: { "Content-Type": "application/json" } },
          ),
      ),
    );

    const result = await registerRemoteRepositoryAction("ws-1", {
      remote_url: "http://forge.internal:3000/team/widgets",
    });
    expect(result).toMatchObject({
      ok: false,
      errorCode: "repository_selection_insecure_http",
    });
  });
});
