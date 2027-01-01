import { describe, expect, it } from "vitest";
import {
  automaticAuthMode,
  defaultAuthMode,
  hasManagedAuthIntent,
  parseAuthMode,
  parseAuthModeDraft,
  parseAuthModeState,
} from "./executor-profile-baselines";

describe("parseAuthMode", () => {
  it.each([
    [{ auth_mode: "managed" }, "managed"],
    [{ auth_mode: "executor" }, "executor"],
    [{}, null],
    [undefined, null],
    [{ auth_mode: "MANAGED" }, null],
    [{ auth_mode: " managed " }, null],
    [{ auth_mode: "other" }, null],
  ])("treats %j as %j", (config, expected) => {
    expect(parseAuthMode(config as Record<string, string> | undefined)).toBe(expected);
  });
});

describe("parseAuthModeState", () => {
  it("keeps a present malformed value distinct from omission", () => {
    expect(parseAuthModeState(undefined)).toEqual({ mode: null, invalid: false });
    expect(parseAuthModeState({})).toEqual({ mode: null, invalid: false });
    expect(parseAuthModeState({ auth_mode: "" })).toEqual({ mode: null, invalid: true });
    expect(parseAuthModeState({ auth_mode: "inherit" })).toEqual({
      mode: null,
      invalid: true,
    });
    expect(parseAuthModeState({ auth_mode: "managed" })).toEqual({
      mode: "managed",
      invalid: false,
    });
  });

  it("uses an invalid draft sentinel only for stored invalid values", () => {
    expect(parseAuthModeDraft({})).toBeNull();
    expect(parseAuthModeDraft({ auth_mode: "executor" })).toBe("executor");
    expect(parseAuthModeDraft({ auth_mode: "invalid" })).toBe("invalid");
  });
});

describe("defaultAuthMode", () => {
  it.each([
    ["ssh", "executor"],
    ["k8s", "managed"],
    ["local_docker", "managed"],
    ["remote_docker", "managed"],
    ["sprites", "managed"],
  ] as const)("starts new %s profiles in %s", (executorType, expected) => {
    expect(defaultAuthMode(executorType)).toBe(expected);
  });
});

describe("automaticAuthMode", () => {
  it("uses managed for selected agent credential methods", () => {
    expect(automaticAuthMode("ssh", ["agent:codex-acp:files:0"], {})).toBe("managed");
    expect(automaticAuthMode("k8s", ["git-auth"], {})).toBe("managed");
  });

  it("uses managed for nonblank agent secret bindings", () => {
    expect(
      automaticAuthMode("ssh", [], {
        "agent:claude-acp:env:CLAUDE_CODE_OAUTH_TOKEN": "secret-1",
      }),
    ).toBe("managed");
  });

  it("ignores blank secrets, Git credentials, bundles, and unrelated environment", () => {
    expect(
      automaticAuthMode("ssh", ["git-auth"], {
        "agent:codex-acp:env:OPENAI_API_KEY": "  ",
      }),
    ).toBe("executor");
    expect(
      automaticAuthMode("k8s", ["agent:codex-acp:files:0"], {
        "agent:codex-acp:files:0": "secret-1",
      }),
    ).toBe("managed");
  });

  it("treats absent or malformed selections as empty", () => {
    expect(automaticAuthMode("ssh", null, null)).toBe("executor");
    expect(automaticAuthMode("ssh", { agent: "not-a-list" }, "not-a-map")).toBe("executor");
    expect(automaticAuthMode("k8s", undefined, undefined)).toBe("managed");
  });

  it("keeps non-agent method ids out of managed intent", () => {
    expect(hasManagedAuthIntent(["github-token"], { GITHUB_TOKEN: "secret-1" })).toBe(false);
  });
});
