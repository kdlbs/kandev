import { describe, expect, it } from "vitest";
import { resolveSpaRoute } from "./spa-routes";
import { CONTROL_VIEWS } from "@/lib/navigation/integrated-control";

describe("Integrated control route admission", () => {
  it.each(["/control", ...CONTROL_VIEWS.map((view) => `/control/${view}`)])(
    "follows the running Coordinator level for %s",
    (path) => {
      expect(resolveSpaRoute(path, new URLSearchParams()).kind).not.toBe("integratedControl");
      expect(
        resolveSpaRoute(path, new URLSearchParams(), { coordinatorEnabled: false }).kind,
      ).not.toBe("integratedControl");
      expect(resolveSpaRoute(path, new URLSearchParams(), { coordinatorEnabled: true })).toEqual({
        kind: "integratedControl",
      });
    },
  );
  it("admits the Kanban overview independently of the Coordinator level", () => {
    expect(resolveSpaRoute("/control/workspace-overview", new URLSearchParams()).kind).toBe(
      "integratedControl",
    );
    expect(
      resolveSpaRoute("/control/workspace-overview", new URLSearchParams(), {
        coordinatorEnabled: false,
      }),
    ).toEqual({ kind: "integratedControl" });
  });
  it.each(["/controls", "/tasks", "/workspaces/ws/coordinator"])(
    "retains ordinary route ownership for %s",
    (path) => {
      const options = { coordinatorEnabled: true };
      expect(resolveSpaRoute(path, new URLSearchParams(), options)).toEqual(
        resolveSpaRoute(path, new URLSearchParams(), options),
      );
    },
  );
});
