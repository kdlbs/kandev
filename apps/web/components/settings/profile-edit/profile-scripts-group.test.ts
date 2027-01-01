import { describe, expect, it } from "vitest";
import { scriptState } from "./profile-scripts-group";

const DEFAULT_SCRIPT = "#!/bin/sh\necho default";

describe("scriptState", () => {
  it.each([
    ["a changed script", "#!/bin/sh\necho custom", DEFAULT_SCRIPT, "custom"],
    ["the default script", DEFAULT_SCRIPT, DEFAULT_SCRIPT, "default"],
    ["an empty script that falls back to the default", "  \n", DEFAULT_SCRIPT, "default"],
    ["an empty script without a default", "", "", "unset"],
    ["a script without a default", "echo custom", "", "custom"],
  ])("reports %s", (_label, value, defaultValue, expected) => {
    expect(scriptState(value, defaultValue)).toBe(expected);
  });
});
