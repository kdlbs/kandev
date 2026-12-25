import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { getTaskAgentSubscriptions, removeAgentSubscription } from "./agent-subscriptions-api";

const fetchSpy = vi.fn<typeof fetch>();
const API_BASE_URL = "http://api.test";

beforeEach(() => {
  fetchSpy.mockReset();
  vi.stubGlobal("fetch", fetchSpy);
});

afterEach(() => vi.unstubAllGlobals());

it("reads the task subscription lists and PR automation summaries", async () => {
  const response = {
    watching: [],
    watched_by: [],
    history: [],
    pr_automation: [
      {
        provider: "github",
        number: 812,
        url: "https://github.test/acme/app/pull/812",
        switches: ["auto_fix"],
      },
    ],
  };
  fetchSpy.mockResolvedValueOnce(
    new Response(JSON.stringify(response), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    }),
  );

  await expect(getTaskAgentSubscriptions("task/1", { baseUrl: API_BASE_URL })).resolves.toEqual(
    response,
  );
  expect(fetchSpy.mock.calls[0]?.[0]).toBe(`${API_BASE_URL}/api/v1/tasks/task%2F1/subscriptions`);
});

it("removes a subscription with an idempotent DELETE request", async () => {
  fetchSpy.mockResolvedValueOnce(
    new Response(JSON.stringify({ ended: true }), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    }),
  );

  await expect(
    removeAgentSubscription("subscription/1", { baseUrl: API_BASE_URL }),
  ).resolves.toEqual({ ended: true });
  expect(fetchSpy.mock.calls[0]).toMatchObject([
    `${API_BASE_URL}/api/v1/agent-subscriptions/subscription%2F1`,
    { method: "DELETE" },
  ]);
});
