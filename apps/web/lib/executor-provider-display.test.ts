import { describe, expect, it } from "vitest";
import { executorProfilePolicyReason } from "./executor-provider-display";

describe("executor profile policy", () => {
  const first = { executor_type: "plugin_remote", executor_id: "provider-a" } as const;
  const second = { executor_type: "plugin_remote", executor_id: "provider-b" } as const;

  it("restricts only profiles of the selected provider", () => {
    const policy = { "provider-a": "administrator" } as const;
    expect(executorProfilePolicyReason(first, policy)).toBe("administrator");
    expect(executorProfilePolicyReason(second, policy)).toBeUndefined();
  });

  it("gives deployment locks priority across provider and group restrictions", () => {
    expect(
      executorProfilePolicyReason(first, {
        plugin_remote: "administrator",
        "provider-a": "deployment",
      }),
    ).toBe("deployment");
    expect(
      executorProfilePolicyReason(first, {
        plugin_remote: "deployment",
        "provider-a": "administrator",
      }),
    ).toBe("deployment");
    expect(executorProfilePolicyReason(second, { plugin_remote: "deployment" })).toBe("deployment");
  });
});
