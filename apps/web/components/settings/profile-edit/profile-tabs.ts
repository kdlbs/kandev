export type ExecutorProfileTab = "general" | "environment" | "credentials" | "advanced";

type ExecutorProfileControl =
  | "profile-name"
  | "executor-ownership"
  | "profile-ownership"
  | "environment-setup"
  | "environment-variables"
  | "prepare-script"
  | "cleanup-script"
  | "remote-docker-connection"
  | "dockerfile-build"
  | "docker-containers"
  | "docker-user-namespaces"
  | "docker-networks"
  | "docker-storage-limits"
  | "sprites-api-key"
  | "sprite-resources"
  | "running-sprites"
  | "ssh-readiness"
  | "ssh-task-retention"
  | "kubernetes-connection"
  | "kubernetes-diagnostics"
  | "kubernetes-sessions"
  | "kubernetes-workload"
  | "kubernetes-workspace"
  | "git-identity"
  | "remote-auth"
  | "agent-credentials"
  | "llm-proxy-bindings"
  | "network-policy"
  | "mcp-policy"
  | "delete-profile";

type BuiltInExecutorType =
  | "local"
  | "worktree"
  | "local_docker"
  | "remote_docker"
  | "sprites"
  | "ssh"
  | "k8s";
export type ExecutorProfileEditorType = BuiltInExecutorType | "mock_remote";

const GENERAL_TAB: ExecutorProfileTab = "general";
const ENVIRONMENT_TAB: ExecutorProfileTab = "environment";
const CREDENTIALS_TAB: ExecutorProfileTab = "credentials";
const ADVANCED_TAB: ExecutorProfileTab = "advanced";
const COMMON_GENERAL: readonly ExecutorProfileControl[] = [
  "profile-name",
  "executor-ownership",
  "profile-ownership",
];

type ProfileTabMap = Readonly<
  Partial<Record<ExecutorProfileTab, readonly ExecutorProfileControl[]>>
>;

const COMMON_ENVIRONMENT: readonly ExecutorProfileControl[] = [
  "environment-setup",
  "environment-variables",
  "prepare-script",
  "cleanup-script",
];

const COMMON_ADVANCED: readonly ExecutorProfileControl[] = ["mcp-policy", "delete-profile"];

const REMOTE_CREDENTIALS: readonly ExecutorProfileControl[] = [
  "git-identity",
  "remote-auth",
  "agent-credentials",
  "llm-proxy-bindings",
];

const PROFILE_TAB_MAP: Readonly<Record<ExecutorProfileEditorType, ProfileTabMap>> = {
  local: {
    [GENERAL_TAB]: COMMON_GENERAL,
    [ENVIRONMENT_TAB]: COMMON_ENVIRONMENT,
    [ADVANCED_TAB]: COMMON_ADVANCED,
  },
  worktree: {
    [GENERAL_TAB]: COMMON_GENERAL,
    [ENVIRONMENT_TAB]: COMMON_ENVIRONMENT,
    [ADVANCED_TAB]: COMMON_ADVANCED,
  },
  local_docker: {
    [GENERAL_TAB]: [
      ...COMMON_GENERAL,
      "dockerfile-build",
      "docker-containers",
      "docker-user-namespaces",
    ],
    [ENVIRONMENT_TAB]: COMMON_ENVIRONMENT,
    [CREDENTIALS_TAB]: REMOTE_CREDENTIALS,
    [ADVANCED_TAB]: [...COMMON_ADVANCED, "docker-networks", "docker-storage-limits"],
  },
  remote_docker: {
    [GENERAL_TAB]: [...COMMON_GENERAL, "remote-docker-connection", "dockerfile-build"],
    [ENVIRONMENT_TAB]: COMMON_ENVIRONMENT,
    [CREDENTIALS_TAB]: REMOTE_CREDENTIALS,
    [ADVANCED_TAB]: [...COMMON_ADVANCED, "docker-networks", "docker-storage-limits"],
  },
  sprites: {
    [GENERAL_TAB]: [...COMMON_GENERAL, "sprites-api-key", "sprite-resources", "running-sprites"],
    [ENVIRONMENT_TAB]: COMMON_ENVIRONMENT,
    [CREDENTIALS_TAB]: REMOTE_CREDENTIALS,
    [ADVANCED_TAB]: [...COMMON_ADVANCED, "network-policy"],
  },
  ssh: {
    [GENERAL_TAB]: [...COMMON_GENERAL, "ssh-readiness", "ssh-task-retention"],
    [ENVIRONMENT_TAB]: COMMON_ENVIRONMENT,
    [CREDENTIALS_TAB]: REMOTE_CREDENTIALS,
    [ADVANCED_TAB]: COMMON_ADVANCED,
  },
  k8s: {
    [GENERAL_TAB]: [
      "profile-name",
      "executor-ownership",
      "profile-ownership",
      "kubernetes-connection",
      "kubernetes-diagnostics",
      "kubernetes-sessions",
      "kubernetes-workload",
      "kubernetes-workspace",
    ],
    [ENVIRONMENT_TAB]: COMMON_ENVIRONMENT,
    [CREDENTIALS_TAB]: REMOTE_CREDENTIALS,
    [ADVANCED_TAB]: COMMON_ADVANCED,
  },
  mock_remote: {
    [GENERAL_TAB]: COMMON_GENERAL,
    [ENVIRONMENT_TAB]: COMMON_ENVIRONMENT,
    [ADVANCED_TAB]: COMMON_ADVANCED,
  },
};

const DISCOVERY_TARGET_TABS: Readonly<Record<string, ExecutorProfileTab>> = {
  "profile-details": GENERAL_TAB,
  "sprites-api-key": GENERAL_TAB,
  "environment-variables": ENVIRONMENT_TAB,
  "prepare-script": ENVIRONMENT_TAB,
  "mcp-policy": ADVANCED_TAB,
  "remote-credentials": CREDENTIALS_TAB,
  docker: GENERAL_TAB,
};

export function profileControlsByTab(type: ExecutorProfileEditorType): ProfileTabMap {
  return PROFILE_TAB_MAP[type];
}

export function profileTabsForExecutor(type: ExecutorProfileEditorType): ExecutorProfileTab[] {
  return Object.keys(PROFILE_TAB_MAP[type]) as ExecutorProfileTab[];
}

export function executorProfileTabForTarget(target: string): ExecutorProfileTab | null {
  return DISCOVERY_TARGET_TABS[target] ?? null;
}
