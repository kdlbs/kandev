import { describe, expect, it } from "vitest";
import {
  buildSaveConfig,
  getExecutorProfileRuntimeFlags,
  type ExecutorProfileConfigForm,
} from "./serialize-executor-config";
import {
  createDefaultKubernetesProfileConfig,
  replaceKubernetesProfileConfig,
} from "../kubernetes-config";

function form(overrides: Partial<ExecutorProfileConfigForm> = {}): ExecutorProfileConfigForm {
  return {
    isSprites: false,
    networkPolicyRules: [],
    isRemote: true,
    remoteCredentials: [],
    configBundleIds: [],
    agentEnvVars: {},
    gitIdentityMode: "override",
    localGitIdentity: { userName: "", userEmail: "" },
    gitUserName: "",
    gitUserEmail: "",
    isDocker: false,
    isLocalDocker: false,
    dockerfile: "",
    imageTag: "",
    allowUserNamespaces: false,
    useDevcontainer: false,
    devcontainerRebuild: "",
    isSSH: false,
    sshShell: "",
    sshReclaimTaskDir: false,
    primaryNetwork: "",
    primaryGwPriority: "",
    additionalNetworks: [],
    dockerMemoryLimit: "",
    dockerMemoryLimitDirty: false,
    dockerTmpSize: "",
    dockerTmpSizeDirty: false,
    dockerLogMaxSize: "",
    dockerLogMaxSizeDirty: false,
    dockerLogMaxFiles: "",
    dockerLogMaxFilesDirty: false,
    ...overrides,
  };
}

describe("buildSaveConfig", () => {
  it("classifies Kubernetes profiles as remote without Docker-only behavior", () => {
    expect(getExecutorProfileRuntimeFlags("k8s")).toEqual({
      isRemote: true,
      isDocker: false,
      isSprites: false,
      isKubernetes: true,
    });
  });

  it("preserves unrelated profile keys while saving Kubernetes and remote fields", () => {
    const shared = buildSaveConfig(
      form({
        remoteCredentials: ["git-auth"],
        configBundleIds: ["codex.settings"],
        gitUserName: "Kandev Agent",
        gitUserEmail: "agent@kandev.ai",
      }),
      { custom_key: "keep", "workspace.mode": "empty_dir" },
    );
    const config = replaceKubernetesProfileConfig(shared, {
      ...createDefaultKubernetesProfileConfig(),
      platform: "linux/arm64",
      workspaceMode: "existing_claim",
      claimName: "shared-workspace",
    });

    expect(config).toMatchObject({
      custom_key: "keep",
      remote_credentials: '["git-auth"]',
      agent_config_bundles: '["codex.settings"]',
      git_user_name: "Kandev Agent",
      git_user_email: "agent@kandev.ai",
      platform: "linux/arm64",
      "workspace.mode": "existing_claim",
      "workspace.claim_name": "shared-workspace",
    });
  });

  it("persists selected configuration without requiring authentication", () => {
    const config = buildSaveConfig(form({ configBundleIds: ["mock.settings"] }), {
      remote_credentials: "stale",
      keep: "yes",
    });

    expect(config).toEqual({
      agent_config_bundles: '["mock.settings"]',
      keep: "yes",
    });
  });

  it("persists authentication without requiring configuration", () => {
    const config = buildSaveConfig(form({ remoteCredentials: ["codex-auth"] }));

    expect(config).toEqual({ remote_credentials: '["codex-auth"]' });
  });

  it("keeps a requested rebuild only while the switch is on", () => {
    const request = { isDocker: true, devcontainerRebuild: "2026-12-26T00:00:00.000Z" };
    expect(buildSaveConfig(form({ ...request, useDevcontainer: true }))?.devcontainer_rebuild).toBe(
      request.devcontainerRebuild,
    );
    expect(buildSaveConfig(form(request))?.devcontainer_rebuild).toBeUndefined();
  });

  it("persists the development container switch for both Docker runtimes only", () => {
    for (const isLocalDocker of [true, false]) {
      const config = buildSaveConfig(
        form({ isDocker: true, isLocalDocker, useDevcontainer: true }),
      );
      expect(config?.devcontainer).toBe("true");
    }
    expect(buildSaveConfig(form({ isDocker: true }))?.devcontainer).toBeUndefined();
    expect(
      buildSaveConfig(form({ isDocker: false, useDevcontainer: true }))?.devcontainer,
    ).toBeUndefined();
  });

  it("persists allowUserNamespaces when enabled on a Docker profile", () => {
    const config = buildSaveConfig(
      form({ isDocker: true, isLocalDocker: true, allowUserNamespaces: true }),
    );
    expect(config.allow_user_namespaces).toBe("true");
  });

  it("removes allowUserNamespaces key when disabled", () => {
    const config = buildSaveConfig(
      form({ isDocker: true, isLocalDocker: true, allowUserNamespaces: false }),
    );
    expect(config.allow_user_namespaces).toBeUndefined();
  });

  it("removes allowUserNamespaces when not a Docker profile", () => {
    const config = buildSaveConfig(form({ isDocker: false, allowUserNamespaces: true }));
    expect(config.allow_user_namespaces).toBeUndefined();
  });

  it("removes allowUserNamespaces from a remote Docker profile", () => {
    const config = buildSaveConfig(
      form({ isDocker: true, isLocalDocker: false, allowUserNamespaces: true }),
      { allow_user_namespaces: "true" },
    );
    expect(config.allow_user_namespaces).toBeUndefined();
  });
});

describe("buildSaveConfig authentication mode", () => {
  it("omits an inherited mode on an unrelated save", () => {
    const config = buildSaveConfig(form({ isSSH: true }), {
      auth_mode: "executor",
      custom_key: "keep",
    });

    expect(config.auth_mode).toBeUndefined();
    expect(config.custom_key).toBe("keep");
  });

  it("drops an omitted or malformed inherited key on an unrelated save", () => {
    expect(buildSaveConfig(form(), { auth_mode: "managed" }).auth_mode).toBeUndefined();
    expect(buildSaveConfig(form(), { auth_mode: "unexpected" }).auth_mode).toBeUndefined();
    expect(buildSaveConfig(form()).auth_mode).toBeUndefined();
  });

  it("writes a changed explicit choice and preserves hidden selections", () => {
    const config = buildSaveConfig(
      form({
        isSSH: true,
        remoteCredentials: ["agent:codex-acp:files:0"],
        agentEnvVars: { "agent:codex-acp:env:OPENAI_API_KEY": "secret-1" },
        configBundleIds: ["codex.settings"],
      }),
      { auth_mode: "executor", custom_key: "keep" },
      { baseline: "executor", draft: "managed" },
    );

    expect(config).toMatchObject({
      auth_mode: "managed",
      remote_credentials: '["agent:codex-acp:files:0"]',
      remote_auth_secrets: '{"agent:codex-acp:env:OPENAI_API_KEY":"secret-1"}',
      agent_config_bundles: '["codex.settings"]',
      custom_key: "keep",
    });
  });

  it("removes an inherited explicit mode when the user resets to automatic", () => {
    const config = buildSaveConfig(
      form({ isSSH: true }),
      { auth_mode: "executor" },
      { baseline: "executor", draft: null },
    );

    expect(config.auth_mode).toBeUndefined();
  });

  it("does not write an untouched saved choice again", () => {
    const config = buildSaveConfig(
      form({ isSSH: true }),
      { auth_mode: "executor" },
      { baseline: "executor", draft: "executor" },
    );

    expect(config.auth_mode).toBeUndefined();
  });

  it("leaves the key alone outside the built-in remote types", () => {
    const config = buildSaveConfig(form({ isRemote: false }), { auth_mode: "managed" });

    expect(config.auth_mode).toBe("managed");
  });
});

describe("buildSaveConfig LLM proxy bindings", () => {
  const binding = {
    mode: "a1_static" as const,
    credentials: [
      {
        routeId: "/openai",
        authKind: "authorization_bearer",
        source: "secret" as const,
        secretId: "secret-1",
        handleId: "",
        workspaceId: "",
      },
    ],
  };

  it("writes a nonempty binding with an explicit managed mode", () => {
    const config = buildSaveConfig(
      form({ isSSH: true }),
      { auth_mode: "executor" },
      { baseline: "executor", draft: "executor" },
      {
        storedRaw: "",
        storedPresent: false,
        baseline: {},
        draft: { "codex-acp": binding },
      },
    );

    expect(config.auth_mode).toBe("managed");
    expect(config.llm_proxy_bindings).toBe(
      '{"codex-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","auth_kind":"authorization_bearer","secret_id":"secret-1"}]}}',
    );
  });

  it("carries the exact stored string and managed mode on an unrelated save", () => {
    const stored =
      '{"codex-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"secret-1"}]}}';
    const config = buildSaveConfig(
      form({ isSSH: true }),
      { llm_proxy_bindings: stored, custom_key: "keep" },
      undefined,
      {
        storedRaw: stored,
        storedPresent: true,
        baseline: { "codex-acp": binding },
        draft: { "codex-acp": binding },
      },
    );

    expect(config.llm_proxy_bindings).toBe(stored);
    expect(config.auth_mode).toBe("managed");
    expect(config.custom_key).toBe("keep");
  });

  it("writes the explicit empty document when the last saved binding clears", () => {
    const config = buildSaveConfig(
      form({ isSSH: true }),
      {
        llm_proxy_bindings:
          '{"codex-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"s"}]}}',
      },
      undefined,
      {
        storedRaw:
          '{"codex-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"s"}]}}',
        storedPresent: true,
        baseline: { "codex-acp": binding },
        draft: {},
      },
    );

    expect(config.llm_proxy_bindings).toBe("{}");
  });

  it("omits the proxy key for a profile that never had a binding", () => {
    const config = buildSaveConfig(form({ isSSH: true }), { custom_key: "keep" }, undefined, {
      storedRaw: "",
      storedPresent: false,
      baseline: {},
      draft: {},
    });

    expect(config.llm_proxy_bindings).toBeUndefined();
  });
});

describe("buildSaveConfig ssh_reclaim_task_dir", () => {
  it("writes an explicit false for an SSH profile that leaves reclamation off", () => {
    const config = buildSaveConfig(form({ isSSH: true, sshReclaimTaskDir: false }));

    expect(config.ssh_reclaim_task_dir).toBe("false");
  });

  it("writes the exact string the backend compares when reclamation is on", () => {
    const config = buildSaveConfig(form({ isSSH: true, sshReclaimTaskDir: true }));

    expect(config.ssh_reclaim_task_dir).toBe("true");
  });

  it("never arms reclamation on a non-SSH profile, even from a stale stored value", () => {
    const config = buildSaveConfig(form({ isSSH: false, sshReclaimTaskDir: true }), {
      ssh_reclaim_task_dir: "true",
    });

    expect(config.ssh_reclaim_task_dir).toBeUndefined();
  });
});

const DOCKER_PRIMARY_NETWORK = "lab-bridge";

describe("buildSaveConfig docker networks", () => {
  it("persists the primary network and its gateway priority", () => {
    const config = buildSaveConfig(
      form({
        isDocker: true,
        primaryNetwork: ` ${DOCKER_PRIMARY_NETWORK} `,
        primaryGwPriority: " 0 ",
      }),
    );

    expect(config.docker_network).toBe(DOCKER_PRIMARY_NETWORK);
    expect(config.docker_network_gw_priority).toBe("0");
  });

  it("persists additional networks in order, omitting an unset priority", () => {
    const config = buildSaveConfig(
      form({
        isDocker: true,
        additionalNetworks: [
          { name: " lan-macvlan ", gwPriority: "-10" },
          { name: "metrics-internal", gwPriority: "" },
        ],
      }),
    );

    expect(JSON.parse(config.docker_additional_networks)).toEqual([
      { name: "lan-macvlan", gw_priority: -10 },
      { name: "metrics-internal" },
    ]);
  });

  it("drops a row the operator added but never named", () => {
    const config = buildSaveConfig(
      form({ isDocker: true, additionalNetworks: [{ name: "  ", gwPriority: "3" }] }),
    );

    expect(config.docker_additional_networks).toBeUndefined();
  });

  it("persists nothing for a profile that configures no network", () => {
    const config = buildSaveConfig(form({ isDocker: true }));

    expect(config.docker_network).toBeUndefined();
    expect(config.docker_network_gw_priority).toBeUndefined();
    expect(config.docker_additional_networks).toBeUndefined();
  });

  it("clears stored network keys when the profile is not a Docker profile", () => {
    const config = buildSaveConfig(
      form({ isDocker: false, primaryNetwork: DOCKER_PRIMARY_NETWORK }),
      {
        docker_network: DOCKER_PRIMARY_NETWORK,
        docker_network_gw_priority: "0",
        docker_additional_networks: '[{"name":"lan-macvlan"}]',
      },
    );

    expect(config.docker_network).toBeUndefined();
    expect(config.docker_network_gw_priority).toBeUndefined();
    expect(config.docker_additional_networks).toBeUndefined();
  });

  // A priority with no network is refused by the backend, so the editor must
  // not save one: the operator would get a launch failure for a field the
  // editor let them leave in an impossible state.
  it("drops a gateway priority left behind without a primary network", () => {
    const config = buildSaveConfig(form({ isDocker: true, primaryGwPriority: "5" }));

    expect(config.docker_network_gw_priority).toBeUndefined();
  });
});

describe("buildSaveConfig docker storage limits", () => {
  it("trims and preserves independent limits for both Docker profiles", () => {
    for (const isLocalDocker of [true, false]) {
      const config = buildSaveConfig(
        {
          ...form({ isDocker: true, isLocalDocker }),
          dockerMemoryLimit: " 10g ",
          dockerMemoryLimitDirty: true,
          dockerTmpSize: " 2g ",
          dockerTmpSizeDirty: true,
          dockerLogMaxSize: " 100m ",
          dockerLogMaxSizeDirty: true,
          dockerLogMaxFiles: " 3 ",
          dockerLogMaxFilesDirty: true,
        } as ExecutorProfileConfigForm,
        { custom_key: "keep" },
      );

      expect(config).toMatchObject({
        docker_memory_limit: "10g",
        docker_tmp_size: "2g",
        docker_log_max_size: "100m",
        docker_log_max_files: "3",
        custom_key: "keep",
      });
    }
  });

  it("omits each cleared limit without removing unrelated profile values", () => {
    const config = buildSaveConfig(
      {
        ...form({ isDocker: true }),
        dockerMemoryLimit: " ",
        dockerMemoryLimitDirty: true,
        dockerTmpSize: " ",
        dockerTmpSizeDirty: true,
        dockerLogMaxSize: " 100m ",
        dockerLogMaxSizeDirty: true,
        dockerLogMaxFiles: "",
        dockerLogMaxFilesDirty: true,
      } as ExecutorProfileConfigForm,
      {
        docker_memory_limit: "8g",
        docker_tmp_size: "2g",
        docker_log_max_size: "50m",
        docker_log_max_files: "5",
        custom_key: "keep",
      },
    );

    expect(config).toEqual({ docker_log_max_size: "100m", custom_key: "keep" });
  });

  it("clears Docker storage values from a non-Docker profile", () => {
    const config = buildSaveConfig(
      {
        ...form({ isDocker: false }),
        dockerMemoryLimit: "10g",
        dockerMemoryLimitDirty: true,
        dockerTmpSize: "4g",
        dockerLogMaxSize: "200m",
        dockerLogMaxFiles: "7",
      } as ExecutorProfileConfigForm,
      {
        docker_memory_limit: "8g",
        docker_tmp_size: "2g",
        docker_log_max_size: "50m",
        docker_log_max_files: "5",
      },
    );

    expect(config.docker_memory_limit).toBeUndefined();
    expect(config.docker_tmp_size).toBeUndefined();
    expect(config.docker_log_max_size).toBeUndefined();
    expect(config.docker_log_max_files).toBeUndefined();
  });
});

it("round trips only explicit Sprite host consent and preserves unrelated methods", async () => {
  const { parseRemoteCredentials } = await import("./executor-profile-baselines");
  const original = { sprites_github_login: "alex", remote_credentials: '["agent:files"]' };
  const ids = parseRemoteCredentials(original);
  expect(buildSaveConfig(form({ isSprites: true, remoteCredentials: ids }))).toMatchObject(
    original,
  );
  expect(
    buildSaveConfig(form({ isSprites: true, remoteCredentials: ["agent:files"] }), original),
  ).not.toHaveProperty("sprites_github_login");
  const stale = { remote_credentials: '["gh_cli_token","sprites-host:alex"]' };
  expect(
    buildSaveConfig(form({ isSprites: true, remoteCredentials: parseRemoteCredentials(stale) })),
  ).not.toHaveProperty("sprites_github_login");
});
