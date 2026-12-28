import { describe, expect, it } from "vitest";
import { isTaskChatAtBottom } from "./chat-auto-scroll";

describe("isTaskChatAtBottom", () => {
  it("keeps the task body at the top when its initial overflow is within the threshold", () => {
    expect(isTaskChatAtBottom({ scrollTop: 0, scrollHeight: 857, clientHeight: 800 })).toBe(false);
  });

  it("follows new content when the task body does not overflow yet", () => {
    expect(isTaskChatAtBottom({ scrollTop: 0, scrollHeight: 800, clientHeight: 800 })).toBe(true);
  });

  it("recognizes the bottom after the user scrolls within the threshold", () => {
    expect(isTaskChatAtBottom({ scrollTop: 720, scrollHeight: 1200, clientHeight: 400 })).toBe(
      true,
    );
  });

  it("does not auto-scroll when the user is more than the threshold from the bottom", () => {
    expect(isTaskChatAtBottom({ scrollTop: 719, scrollHeight: 1200, clientHeight: 400 })).toBe(
      false,
    );
  });
});
