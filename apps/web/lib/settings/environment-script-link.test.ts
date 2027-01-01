import { describe, expect, it } from "vitest";
import { environmentScriptLink } from "./environment-script-link";

describe("environmentScriptLink", () => {
  it("targets the prepare script card", () => {
    expect(environmentScriptLink("profile / one", { kind: "prepare" })).toBe(
      "/settings/executors/profile%20%2F%20one#setting-executor-profile-profile%20%2F%20one-prepare-script",
    );
  });

  it("opens the setup editor on the requested saved script", () => {
    expect(environmentScriptLink("profile-1", { kind: "shared" })).toBe(
      "/settings/executors/profile-1?tab=environment&setup_script=shared",
    );
    expect(
      environmentScriptLink("profile-1", { kind: "repository", repositoryId: "repo / one" }),
    ).toBe("/settings/executors/profile-1?tab=environment&setup_script=repo%20%2F%20one");
  });
});
