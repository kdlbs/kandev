import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchCardState, postCardValue } from "./chat-card-api";
import { requestPage } from "./chat-card-page";

vi.mock("./chat-card-api", () => ({
  fetchCardState: vi.fn(),
  postCardValue: vi.fn(),
}));

afterEach(() => vi.resetAllMocks());

describe("requestPage", () => {
  it("posts the explicit page flag with the per-card revision", async () => {
    vi.mocked(postCardValue).mockResolvedValue({ revision: 3, canUndo: false });
    const body = {
      workspaceId: "ws-1",
      id: "chat-a",
      revision: 2,
      requestId: "request-1",
      page: true,
    };

    await expect(requestPage("ws-1", body)).resolves.toEqual({
      state: { revision: 3, canUndo: false },
      forbidden: false,
    });

    expect(postCardValue).toHaveBeenCalledWith("page", body);
  });

  it("does not repeat a page mutation after the state advanced", async () => {
    vi.mocked(postCardValue).mockRejectedValueOnce(new Error("connection lost"));
    vi.mocked(fetchCardState).mockResolvedValue({
      revision: 3,
      canUndo: false,
      cards: [{ id: "chat-a", revision: 3, canUndo: false, page: true }],
    });

    await requestPage("ws-1", {
      workspaceId: "ws-1",
      id: "chat-a",
      revision: 2,
      requestId: "request-1",
      page: true,
    });

    expect(postCardValue).toHaveBeenCalledTimes(1);
  });
});
