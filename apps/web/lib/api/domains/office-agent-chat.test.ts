import { expect, it, vi } from "vitest";
import { fetchJson } from "../client";
import { agentChatPath, isOwnChatMessage, readAgentChat, sendAgentChat } from "./office-agent-chat";
vi.mock("../client", () => ({ fetchJson: vi.fn() }));
it("scopes reads and retry requests to the encoded conversation URL", async () => {
  const path = agentChatPath("space & co", "lead/qa");
  expect(path).toBe("/api/v1/office/workspaces/space%20%26%20co/agents/lead%2Fqa/chat");
  await readAgentChat(path, "a/b");
  expect(fetchJson).toHaveBeenCalledWith(
    path + "?before=a%2Fb",
    expect.objectContaining({ cache: "no-store" }),
  );
  await sendAgentChat(path, { retry_id: "saved" });
  expect(fetchJson).toHaveBeenCalledWith(path, {
    init: { method: "POST", body: '{"retry_id":"saved"}' },
  });
});

it("identifies only the original user sender as eligible to retry", () => {
  expect(isOwnChatMessage({ author_type: "user", author_id: "user-1" }, "user-1")).toBe(true);
  expect(isOwnChatMessage({ author_type: "user", author_id: "user-2" }, "user-1")).toBe(false);
  expect(isOwnChatMessage({ author_type: "agent", author_id: "user-1" }, "user-1")).toBe(false);
  expect(isOwnChatMessage({ author_type: "user", author_id: "user-1" }, "")).toBe(false);
});
