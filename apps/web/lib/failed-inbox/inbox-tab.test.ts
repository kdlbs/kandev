import { describe, expect, it } from "vitest";
import { INBOX_TAB_QUERY_PARAM, buildInboxTabHref, resolveInboxTab } from "./inbox-tab";

describe("resolveInboxTab", () => {
  it("selects snoozed for exactly one tab=snoozed value", () => {
    expect(resolveInboxTab(new URLSearchParams("tab=snoozed"))).toBe("snoozed");
  });

  it("defaults absent, empty, repeated, Failed, and unknown values to Needs you", () => {
    for (const search of ["", "tab=", "tab=failed", "tab=wat", "tab=history&tab=history"]) {
      expect(resolveInboxTab(new URLSearchParams(search))).toBe("needs-you");
    }
  });

  it("selects Updates for its saved link", () => {
    expect(resolveInboxTab(new URLSearchParams("tab=updates"))).toBe("updates");
  });

  it("selects History for its saved link", () => {
    expect(resolveInboxTab(new URLSearchParams("tab=history"))).toBe("history");
  });
});

describe("buildInboxTabHref", () => {
  it("replaces the selected tab while preserving other parameters", () => {
    expect(
      buildInboxTabHref("/needs-you-inbox?other=1", "snoozed", new URLSearchParams("other=1")),
    ).toBe(`/needs-you-inbox?other=1&${INBOX_TAB_QUERY_PARAM}=snoozed`);
  });
});
