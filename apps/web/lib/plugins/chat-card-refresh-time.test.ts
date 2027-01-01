import { describe, expect, it } from "vitest";
import { formatDateTime, formatTime } from "@/lib/i18n/formats";
import { formatChatCardRefreshTime } from "./chat-card-refresh-time";

describe("formatChatCardRefreshTime", () => {
  it("shows only the localized time today and month, day, and time on other days", () => {
    const now = new Date(2027, 4, 12, 12, 0);
    const today = new Date(2027, 4, 12, 14, 5);
    const yesterday = new Date(2027, 4, 11, 14, 5);

    expect(formatChatCardRefreshTime(today.toISOString(), now)).toBe(formatTime(today));
    expect(formatChatCardRefreshTime(yesterday.toISOString(), now)).toBe(
      formatDateTime(yesterday, {
        month: "short",
        day: "numeric",
        hour: "numeric",
        minute: "2-digit",
      }),
    );
  });

  it("returns an empty label for an invalid timestamp", () => {
    expect(formatChatCardRefreshTime("not-a-date")).toBe("");
  });
});
