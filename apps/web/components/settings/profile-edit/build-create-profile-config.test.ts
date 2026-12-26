import { parseSpriteResources } from "./sprite-resources";
import { describe, expect, it } from "vitest";
import {
  buildProfileConfig,
  buildRemoteProfileConfig,
  type BuildProfileConfigInput,
} from "./build-create-profile-config";

function input(overrides: Partial<BuildProfileConfigInput> = {}): BuildProfileConfigInput {
  return {
    isRemote: true,
    isSprites: false,
    isDocker: false,
    isLocalDocker: false,
    authMode: "managed",
    networkPolicyRules: [],
    spriteResources: parseSpriteResources(),
    remoteCredentials: [],
    configBundleIds: [],
    agentEnvVars: {},
    gitIdentityMode: "override",
    localGitIdentity: { userName: "", userEmail: "", detected: false },
    gitUserName: "",
    gitUserEmail: "",
    dockerfile: "",
    imageTag: "",
    allowUserNamespaces: false,
    primaryNetwork: "",
    primaryGwPriority: "",
    additionalNetworks: [],
    ...overrides,
  };
}

describe("buildProfileConfig authentication mode", () => {
  it("saves the managed create default explicitly", () => {
    expect(buildProfileConfig(input())?.auth_mode).toBe("managed");
  });

  it("saves an SSH executor create choice explicitly", () => {
    expect(buildProfileConfig(input({ authMode: "executor" }))?.auth_mode).toBe("executor");
  });

  it("omits auth mode for a local profile", () => {
    const config = buildProfileConfig(input({ isRemote: false, authMode: "managed" }));

    expect(config).toBeUndefined();
  });

  it("keeps method, bundle, and Git selections while the mode changes", () => {
    const config = buildProfileConfig(
      input({
        authMode: "executor",
        remoteCredentials: ["agent:codex-acp:files:0"],
        configBundleIds: ["codex.settings"],
        agentEnvVars: { "agent:codex-acp:env:OPENAI_API_KEY": "secret-1" },
        gitUserName: "Agent",
        gitUserEmail: "agent@example.com",
      }),
    );

    expect(config).toMatchObject({
      auth_mode: "executor",
      remote_credentials: '["agent:codex-acp:files:0"]',
      agent_config_bundles: '["codex.settings"]',
      remote_auth_secrets: '{"agent:codex-acp:env:OPENAI_API_KEY":"secret-1"}',
      git_user_name: "Agent",
      git_user_email: "agent@example.com",
    });
  });
});

describe("buildRemoteProfileConfig", () => {
  it("always records the displayed mode for dedicated create routes", () => {
    expect(buildRemoteProfileConfig(input({ authMode: "executor" }))).toMatchObject({
      auth_mode: "executor",
    });
  });

  it("writes an applied proxy binding with explicit managed auth", () => {
    const config = buildRemoteProfileConfig(
      input({
        authMode: "executor",
        llmProxyBindings: {
          "codex-acp": {
            mode: "a2",
            credentials: [
              {
                routeId: "/openai",
                authKind: "authorization_bearer",
                source: "secret",
                secretId: "secret-1",
                handleId: "",
                workspaceId: "",
              },
            ],
          },
        },
      }),
    );

    expect(config.auth_mode).toBe("managed");
    expect(config.llm_proxy_bindings).toBe(
      '{"codex-acp":{"mode":"a2","credentials":[{"route_id":"/openai","auth_kind":"authorization_bearer","secret_id":"secret-1"}]}}',
    );
  });

  it("omits the proxy key for an empty create draft", () => {
    expect(buildRemoteProfileConfig(input()).llm_proxy_bindings).toBeUndefined();
  });
});
