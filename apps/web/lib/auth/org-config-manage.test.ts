import { describe, expect, it } from "vitest";
import { canManageOrgConfig } from "./org-config-manage";

describe("canManageOrgConfig", () => {
  it("allows the synthetic disabled-auth operator", () => {
    expect(canManageOrgConfig({ mode: "disabled" })).toBe(true);
  });

  it("allows local admins and effective mapped org admins", () => {
    expect(canManageOrgConfig({ mode: "enabled", user: { role: "admin" } })).toBe(true);
    expect(
      canManageOrgConfig({
        mode: "enabled",
        user: { role: "member" },
        orgScopes: ["org.members.manage", "org.config.manage"],
      }),
    ).toBe(true);
  });

  it("rejects members and revoked mapped elevation", () => {
    expect(canManageOrgConfig({ mode: "enabled", user: { role: "member" } })).toBe(false);
    expect(
      canManageOrgConfig({
        mode: "enabled",
        user: { role: "member" },
        orgScopes: ["org.members.manage", "org.settings.manage"],
      }),
    ).toBe(false);
  });
});
