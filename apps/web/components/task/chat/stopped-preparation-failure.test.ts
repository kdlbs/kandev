import { describe, expect, it } from "vitest";
import { isStoppedPreparationFailure } from "./stopped-preparation-failure";

const failedPrepareScript = [
  { name: "Run setup script", kind: "prepare_script", status: "failed" },
] as const;

describe("isStoppedPreparationFailure", () => {
  it("recognizes stopped required-step failures with a failed prepare script", () => {
    expect(
      isStoppedPreparationFailure("required environment steps failed: exit status 1", [
        ...failedPrepareScript,
      ]),
    ).toBe(true);
    expect(
      isStoppedPreparationFailure("environment_script_not_stopped", [...failedPrepareScript]),
    ).toBe(true);
  });

  it("keeps recovery surfaces for unrelated errors and non-script step failures", () => {
    expect(isStoppedPreparationFailure("agent process exited", [...failedPrepareScript])).toBe(
      false,
    );
    expect(
      isStoppedPreparationFailure("required environment steps failed: exit status 1", [
        { name: "Check repository", kind: "repository_check", status: "failed" },
      ]),
    ).toBe(false);
  });
});
