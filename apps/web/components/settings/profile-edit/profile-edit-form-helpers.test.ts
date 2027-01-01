import { describe, expect, it } from "vitest";
import {
  buildProfileEnvVars,
  prepareScriptSaveField,
  prepareScriptSaveFields,
  profileSaveValidation,
  profileSaveInvalidReason,
} from "./profile-edit-form-helpers";

describe("buildProfileEnvVars", () => {
  it("preserves SPRITES_API_TOKEN on non-Sprites profiles", () => {
    expect(
      buildProfileEnvVars(
        [
          {
            key: "SPRITES_API_TOKEN",
            mode: "secret",
            value: "",
            secretId: "existing-secret",
          },
        ],
        false,
        null,
      ),
    ).toEqual([{ key: "SPRITES_API_TOKEN", secret_id: "existing-secret" }]);
  });
});

describe("profileSaveInvalidReason", () => {
  const t = (key: string) => key;
  const base = {
    isKubernetes: false,
    name: "Docker",
    mcpPolicyErrorKey: null,
    isSprites: false,
    spritesSecretId: null,
    kubernetesProfile: {} as never,
    isDocker: true,
    primaryNetwork: "kandev",
    primaryGwPriority: "",
    additionalNetworks: [],
    dockerMemoryLimit: "",
    dockerTmpSize: "",
    dockerLogMaxSize: "",
    dockerLogMaxFiles: "",
  };

  it("blocks a save whose gateway priority the backend cannot read", () => {
    expect(profileSaveInvalidReason({ ...base, primaryGwPriority: "1.5" }, false, t)).toBe(
      "executors:gatewayPriorityMustBeAWholeNumber",
    );
  });

  it("allows a whole-number gateway priority", () => {
    expect(
      profileSaveInvalidReason({ ...base, primaryGwPriority: "10" }, false, t),
    ).toBeUndefined();
  });

  it("refuses an invalid environment variable name", () => {
    expect(
      profileSaveInvalidReason(
        {
          ...base,
          envVarRows: [{ key: "BAD NAME", mode: "value", value: "x", secretId: "" }],
        },
        false,
        t,
      ),
    ).toBe("executors:environmentVariableNameInvalid");
  });

  it("blocks a save with a container limit the backend cannot read", () => {
    expect(profileSaveInvalidReason({ ...base, dockerMemoryLimit: "lots" }, false, t)).toBe(
      "executors:dockerStorageInvalid",
    );
  });

  it("ignores container limits on executors without Docker", () => {
    expect(
      profileSaveInvalidReason({ ...base, isDocker: false, dockerMemoryLimit: "lots" }, false, t),
    ).toBeUndefined();
  });
});

describe("profileSaveValidation", () => {
  const translate = (key: string) => `localized:${key}`;
  const base = {
    isKubernetes: false,
    name: "Docker",
    mcpPolicyErrorKey: null,
    isSprites: false,
    spritesSecretId: null,
    kubernetesProfile: {} as never,
    isDocker: true,
    primaryNetwork: "kandev",
    primaryGwPriority: "",
    additionalNetworks: [],
    dockerMemoryLimit: "",
    dockerTmpSize: "",
    dockerLogMaxSize: "",
    dockerLogMaxFiles: "",
  };

  it("routes invalid fields from structured sections regardless of translated messages", () => {
    expect(
      profileSaveValidation(
        { ...base, mcpPolicyErrorKey: "executors:mcpInvalid" },
        false,
        translate,
      ),
    ).toMatchObject({
      message: "localized:executors:mcpInvalid",
      tab: "advanced",
    });
    expect(
      profileSaveValidation(
        { ...base, envVarRows: [{ key: "BAD NAME", mode: "value", value: "x", secretId: "" }] },
        false,
        translate,
      )?.tab,
    ).toBe("environment");
    expect(profileSaveValidation({ ...base, authModeInvalid: true }, false, translate)?.tab).toBe(
      "credentials",
    );
    expect(profileSaveValidation({ ...base, name: " " }, false, translate)?.tab).toBe("general");
  });
});

describe("prepareScriptSaveField", () => {
  it("omits an unchanged prepare script and includes an edited value", () => {
    expect(prepareScriptSaveField("current", "current")).toBeUndefined();
    expect(prepareScriptSaveField("edited", "current")).toBe("edited");
    expect(prepareScriptSaveField("", "current")).toBe("");
  });
});

describe("prepareScriptSaveFields", () => {
  it("keeps the script in the contribution revision while omitting an unchanged API field", () => {
    expect(prepareScriptSaveFields("echo saved", "echo saved")).toEqual({
      revision: "echo saved",
      request: undefined,
    });
    expect(prepareScriptSaveFields("echo new", "echo old")).toEqual({
      revision: "echo new",
      request: "echo new",
    });
  });
});
