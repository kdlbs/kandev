import { describe, expect, it } from "vitest";
import { recoveryChoiceKinds } from "./session-recovery-choice-kinds";

describe("remote first-start retry", () => {
  const choices = (nativeIdentity: boolean | undefined, token?: boolean, phase = "bootstrap") =>
    recoveryChoiceKinds({
      model: {
        sessionId: "session",
        kind: "generic",
        error: { phase, message: "Failed to start" },
        metadata: { has_resume_token: token },
      },
      supplied: ["fresh_start"],
      managedCloneRelocation: false,
      authenticationRequired: false,
      nativeIdentity,
      allowFreshStart: false,
    });

  it("preserves an explicit first-start action only before a conversation exists", () => {
    expect(choices(false, false)).toEqual(["fresh_start"]);
    expect(choices(false, true)).toEqual([]);
    expect(choices(true, false)).toEqual([]);
    expect(choices(undefined, false)).toEqual([]);
    expect(choices(false)).toEqual([]);
    expect(choices(false, false, "turn")).toEqual([]);
  });
});
