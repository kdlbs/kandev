import { describe, expect, it } from "vitest";
import {
  executorProfileTabForTarget,
  profileControlsByTab,
  profileTabsForExecutor,
} from "./profile-tabs";
import { getExecutorProfileRuntimeFlags } from "./serialize-executor-config";

const BUILT_IN_TYPES = [
  "local",
  "worktree",
  "local_docker",
  "remote_docker",
  "sprites",
  "ssh",
  "k8s",
] as const;

const TAB = {
  general: "general",
  environment: "environment",
  credentials: "credentials",
  advanced: "advanced",
} as const;

const CONTROL = {
  profileName: "profile-name",
  executorOwnership: "executor-ownership",
  profileOwnership: "profile-ownership",
  setup: "environment-setup",
  variables: "environment-variables",
  prepare: "prepare-script",
  cleanup: "cleanup-script",
  mcp: "mcp-policy",
  remove: "delete-profile",
  dockerBuild: "dockerfile-build",
  dockerContainers: "docker-containers",
  dockerUserNamespaces: "docker-user-namespaces",
  dockerNetworks: "docker-networks",
  dockerStorage: "docker-storage-limits",
  remoteDocker: "remote-docker-connection",
  spritesKey: "sprites-api-key",
  spriteResources: "sprite-resources",
  runningSprites: "running-sprites",
  sshReadiness: "ssh-readiness",
  sshRetention: "ssh-task-retention",
  k8sConnection: "kubernetes-connection",
  k8sDiagnostics: "kubernetes-diagnostics",
  k8sSessions: "kubernetes-sessions",
  k8sWorkload: "kubernetes-workload",
  k8sWorkspace: "kubernetes-workspace",
  gitIdentity: "git-identity",
  remoteAuth: "remote-auth",
  agentCredentials: "agent-credentials",
  llmProxy: "llm-proxy-bindings",
  networkPolicy: "network-policy",
} as const;

const BASE_GENERAL = [CONTROL.profileName, CONTROL.executorOwnership, CONTROL.profileOwnership];
const ENVIRONMENT = [CONTROL.setup, CONTROL.variables, CONTROL.prepare, CONTROL.cleanup];
const ADVANCED = [CONTROL.mcp, CONTROL.remove];
const CREDENTIALS = [
  CONTROL.gitIdentity,
  CONTROL.remoteAuth,
  CONTROL.agentCredentials,
  CONTROL.llmProxy,
];

const EXPECTED: Record<(typeof BUILT_IN_TYPES)[number], string[]> = {
  local: [...BASE_GENERAL, ...ENVIRONMENT, ...ADVANCED],
  worktree: [...BASE_GENERAL, ...ENVIRONMENT, ...ADVANCED],
  local_docker: [
    ...BASE_GENERAL,
    CONTROL.dockerBuild,
    CONTROL.dockerContainers,
    CONTROL.dockerUserNamespaces,
    ...ENVIRONMENT,
    ...CREDENTIALS,
    ...ADVANCED,
    CONTROL.dockerNetworks,
    CONTROL.dockerStorage,
  ],
  remote_docker: [
    ...BASE_GENERAL,
    CONTROL.remoteDocker,
    CONTROL.dockerBuild,
    ...ENVIRONMENT,
    ...CREDENTIALS,
    ...ADVANCED,
    CONTROL.dockerNetworks,
    CONTROL.dockerStorage,
  ],
  sprites: [
    ...BASE_GENERAL,
    CONTROL.spritesKey,
    CONTROL.spriteResources,
    CONTROL.runningSprites,
    ...ENVIRONMENT,
    ...CREDENTIALS,
    ...ADVANCED,
    CONTROL.networkPolicy,
  ],
  ssh: [
    ...BASE_GENERAL,
    CONTROL.sshReadiness,
    CONTROL.sshRetention,
    ...ENVIRONMENT,
    ...CREDENTIALS,
    ...ADVANCED,
  ],
  k8s: [
    ...BASE_GENERAL,
    CONTROL.k8sConnection,
    CONTROL.k8sDiagnostics,
    CONTROL.k8sSessions,
    CONTROL.k8sWorkload,
    CONTROL.k8sWorkspace,
    ...ENVIRONMENT,
    ...CREDENTIALS,
    ...ADVANCED,
  ],
};

function assertUniqueTabMapping(type: (typeof BUILT_IN_TYPES)[number]) {
  const byTab = profileControlsByTab(type);
  const controls = Object.values(byTab).flat();
  expect(new Set(controls).size, `${type} has duplicate control assignments`).toBe(controls.length);
  expect(profileTabsForExecutor(type)).toEqual(Object.keys(byTab));
  expect(byTab[TAB.general]).toContain(CONTROL.profileName);
  expect(byTab[TAB.environment]).toEqual(
    expect.arrayContaining([CONTROL.setup, CONTROL.variables, CONTROL.prepare]),
  );
  expect(byTab[TAB.advanced]).toEqual(expect.arrayContaining(ADVANCED));
}

describe("executor profile tabs", () => {
  it("maps every existing built-in profile control to exactly one tab", () => {
    for (const type of BUILT_IN_TYPES) assertUniqueTabMapping(type);
  });

  it("keeps credentials on every executor type whose runtime is remote", () => {
    for (const type of BUILT_IN_TYPES) {
      if (!getExecutorProfileRuntimeFlags(type).isRemote) continue;
      expect(profileControlsByTab(type)[TAB.credentials], type).toEqual(CREDENTIALS);
    }
  });

  it("keeps the complete settings inventory reachable for each executor type", () => {
    for (const type of BUILT_IN_TYPES) {
      expect(Object.values(profileControlsByTab(type)).flat().sort(), type).toEqual(
        EXPECTED[type].sort(),
      );
    }
  });

  it("keeps the E2E remote executor profile routable", () => {
    expect(profileTabsForExecutor("mock_remote")).toEqual([
      TAB.general,
      TAB.environment,
      TAB.advanced,
    ]);
  });

  it("places remote and executor-specific controls in their owning tabs", () => {
    expect(profileControlsByTab("local")).not.toHaveProperty(TAB.credentials);
    expect(profileControlsByTab("worktree")).not.toHaveProperty(TAB.credentials);
    expect(profileControlsByTab("remote_docker")[TAB.general]).toContain(CONTROL.remoteDocker);
    expect(profileControlsByTab("local_docker")[TAB.advanced]).toContain(CONTROL.dockerNetworks);
    expect(profileControlsByTab("sprites")[TAB.general]).toEqual(
      expect.arrayContaining([CONTROL.spritesKey, CONTROL.spriteResources, CONTROL.runningSprites]),
    );
    expect(profileControlsByTab("ssh")[TAB.general]).toEqual(
      expect.arrayContaining([CONTROL.sshReadiness, CONTROL.sshRetention]),
    );
    expect(profileControlsByTab("k8s")[TAB.general]).toEqual(
      expect.arrayContaining([CONTROL.k8sConnection, CONTROL.k8sWorkload, CONTROL.k8sWorkspace]),
    );
  });

  it("maps each discovery target to one owning tab", () => {
    expect(
      [
        "profile-details",
        "environment-variables",
        "prepare-script",
        "mcp-policy",
        "remote-credentials",
        "docker",
        "sprites-api-key",
      ].map((target) => executorProfileTabForTarget(target)),
    ).toEqual([
      TAB.general,
      TAB.environment,
      TAB.environment,
      TAB.advanced,
      TAB.credentials,
      TAB.general,
      TAB.general,
    ]);
  });
});
