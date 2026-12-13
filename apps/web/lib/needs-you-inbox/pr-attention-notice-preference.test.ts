import { afterEach, expect, it } from "vitest";
import {
  isPRAttentionNoticeHidden,
  prAttentionNoticeKey,
  setPRAttentionNoticeHidden,
} from "./pr-attention-notice-preference";
afterEach(() => sessionStorage.clear());
it("scopes explanation preference to user, workspace, notice class and browser session", () => {
  const key = prAttentionNoticeKey("user:a", "w1", "rate_limited");
  setPRAttentionNoticeHidden(key, true);
  expect(isPRAttentionNoticeHidden(key)).toBe(true);
  for (const other of [
    prAttentionNoticeKey("user:b", "w1", "rate_limited"),
    prAttentionNoticeKey("user:a", "w2", "rate_limited"),
    prAttentionNoticeKey("user:a", "w1", "auth_required"),
  ])
    expect(isPRAttentionNoticeHidden(other)).toBe(false);
  setPRAttentionNoticeHidden(key, false);
  expect(isPRAttentionNoticeHidden(key)).toBe(false);
  setPRAttentionNoticeHidden(key, true);
  sessionStorage.clear();
  expect(isPRAttentionNoticeHidden(key)).toBe(false);
});
