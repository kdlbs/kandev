import { describe, expect, it } from "vitest";
import {
  defaultTokenExpiration,
  estimatedExpiration,
  expirationTtlHours,
  parseCustomExpirationDays,
  resolveTokenExpiration,
} from "./api-tokens-expiration";

describe("token expiration values", () => {
  it("maps default lifetimes by token type", () => {
    expect(defaultTokenExpiration("personal_access")).toBe("none");
    expect(defaultTokenExpiration("external_agent")).toBe("30");
  });

  it.each([
    ["7", 168],
    ["30", 720],
    ["90", 2160],
  ] as const)("maps the %s-day preset to hours", (choice, hours) => {
    const resolved = resolveTokenExpiration(choice, "");
    expect(resolved).toEqual({ valid: true, days: Number(choice) });
    expect(resolved.valid && expirationTtlHours(resolved.days)).toBe(hours);
  });

  it.each(["1", "7", "365", "014"])("accepts whole-day count %s", (raw) => {
    expect(parseCustomExpirationDays(raw)).toBe(Number(raw));
  });

  it.each(["", "0", "366", "-1", "1.5", "1e2", " 1", "abc"])(
    "rejects invalid whole-day count %j",
    (raw) => {
      expect(parseCustomExpirationDays(raw)).toBeNull();
      expect(resolveTokenExpiration("custom", raw)).toEqual({ valid: false, days: null });
    },
  );

  it("resolves unlimited without TTL hours and estimates elapsed days in milliseconds", () => {
    expect(resolveTokenExpiration("none", "ignored")).toEqual({ valid: true, days: null });
    expect(expirationTtlHours(null)).toBeNull();
    const now = Date.parse("2026-01-01T00:00:00Z");
    expect(estimatedExpiration(14, now).toISOString()).toBe("2026-01-15T00:00:00.000Z");
  });
});
