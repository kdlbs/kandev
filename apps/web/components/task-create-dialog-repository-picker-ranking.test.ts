import { expect, it } from "vitest";
import type { RemoteRepository } from "@/hooks/domains/integrations/use-remote-repositories";
import type { Repository, LocalRepository } from "@/lib/types/http";
import { rankRepositoryPickerChoices } from "./task-create-dialog-repository-picker-ranking";

const READY_PROVIDERS = ["github", "gitlab", "bitbucket"];
const GITHUB_HOST = "github.com";
const DEFAULT_TIMESTAMP = "2026-01-01T00:00:00Z";
const INSTALLATION_SCOPE = "installation-1";

function workspaceRepository(overrides: Record<string, unknown>): Repository {
  return {
    id: "repo-default",
    workspace_id: "workspace-1",
    name: "default",
    source_type: "provider",
    local_path: "",
    provider: "",
    provider_repo_id: "",
    provider_host: "",
    provider_scope: "",
    provider_owner: "",
    provider_name: "",
    remote_url: "",
    default_branch: "main",
    worktree_branch_prefix: "",
    pull_before_worktree: false,
    setup_script: "",
    cleanup_script: "",
    dev_script: "",
    copy_files: "",
    created_at: DEFAULT_TIMESTAMP,
    updated_at: DEFAULT_TIMESTAMP,
    ...overrides,
  } as Repository;
}

function remoteRepository(overrides: Record<string, unknown>): RemoteRepository {
  return {
    provider: "github",
    id: "remote-default",
    owner: "acme",
    name: "default",
    fullName: "acme/default",
    url: `https://${GITHUB_HOST}/acme/default.git`,
    providerHost: `https://${GITHUB_HOST}`,
    defaultBranch: "main",
    private: false,
    ...overrides,
  } as RemoteRepository;
}

function choiceIds(choices: ReturnType<typeof rankRepositoryPickerChoices>): string[] {
  return choices.map((choice) =>
    choice.kind === "remote"
      ? `remote:${choice.repository.id}`
      : `local:${choice.choice.repositoryId ?? choice.choice.localPath}`,
  );
}

// @covers AC-TASKS-REPO-PICKER-RANKING-002.1, AC-TASKS-REPO-PICKER-RANKING-002.2
it("orders exact, prefix, segment-prefix, name-substring, and path matches before recency ties", () => {
  const choices = rankRepositoryPickerChoices({
    repositories: [
      workspaceRepository({
        id: "prefix-recent",
        name: "core-tools",
        provider: "github",
        provider_host: GITHUB_HOST,
        provider_owner: "acme",
        provider_name: "core-tools",
        managed_clone: true,
      }),
    ],
    discoveredRepositories: [
      { path: "/repos/core-path-only", name: "path-only" } as LocalRepository,
    ],
    remoteRepositories: [
      remoteRepository({
        id: "path-only-remote",
        owner: "acme",
        name: "other",
        fullName: "acme/other",
        url: `https://${GITHUB_HOST}/acme/core-url.git`,
      }),
      remoteRepository({
        id: "substring",
        owner: "acme",
        name: "mycorelib",
        fullName: "acme/mycorelib",
      }),
      remoteRepository({
        id: "segment",
        owner: "acme",
        name: "feature_core",
        fullName: "acme/feature_core",
      }),
      remoteRepository({
        id: "prefix-other",
        owner: "acme",
        name: "core-utils",
        fullName: "acme/core-utils",
      }),
      remoteRepository({
        id: "prefix-recent",
        owner: "acme",
        name: "core-tools",
        fullName: "acme/core-tools",
      }),
      remoteRepository({ id: "exact", owner: "acme", name: "core", fullName: "core" }),
    ],
    activeSource: "",
    readyProviderIds: READY_PROVIDERS,
    query: "core",
    userRecentRepositoryIds: ["prefix-recent"],
  });

  expect(choiceIds(choices)).toEqual([
    "remote:exact",
    "remote:prefix-recent",
    "remote:prefix-other",
    "remote:segment",
    "remote:substring",
    "remote:path-only-remote",
    "local:/repos/core-path-only",
  ]);
});

// @covers AC-TASKS-REPO-PICKER-RANKING-002.1, AC-TASKS-REPO-PICKER-RANKING-002.2
it("treats underscore and hyphen as segment separators before recency ties", () => {
  const repositories = [
    workspaceRepository({
      id: "snake",
      name: "my_kandev_tool",
      provider: "github",
      provider_owner: "acme",
      provider_name: "my_kandev_tool",
      managed_clone: true,
    }),
    workspaceRepository({
      id: "hyphen",
      name: "my-kandev-tool",
      provider: "github",
      provider_owner: "acme",
      provider_name: "my-kandev-tool",
      managed_clone: true,
    }),
    workspaceRepository({
      id: "substring",
      name: "superkandevtool",
      provider: "github",
      provider_owner: "acme",
      provider_name: "superkandevtool",
      managed_clone: true,
    }),
  ];

  const choices = rankRepositoryPickerChoices({
    repositories,
    discoveredRepositories: [],
    remoteRepositories: [
      remoteRepository({ id: "snake", name: "my_kandev_tool", fullName: "acme/my_kandev_tool" }),
      remoteRepository({ id: "hyphen", name: "my-kandev-tool", fullName: "acme/my-kandev-tool" }),
      remoteRepository({
        id: "substring",
        name: "superkandevtool",
        fullName: "acme/superkandevtool",
      }),
    ],
    activeSource: "",
    readyProviderIds: READY_PROVIDERS,
    query: "kandev",
    userRecentRepositoryIds: ["snake"],
  });

  expect(choiceIds(choices)).toEqual(["remote:snake", "remote:hyphen", "remote:substring"]);
});

// @covers AC-TASKS-REPO-PICKER-RANKING-001.2
it("ranks user history, workspace task use, provider activity, registered updates, then fallback rows", () => {
  const repositories = [
    workspaceRepository({
      id: "user-repo",
      provider: "github",
      provider_owner: "acme",
      provider_name: "user",
      managed_clone: true,
    }),
    workspaceRepository({
      id: "task-repo",
      provider: "github",
      provider_owner: "acme",
      provider_name: "task",
      managed_clone: true,
      last_used_at: "2026-01-02T00:00:00Z",
    }),
    workspaceRepository({
      id: "activity-repo",
      provider: "github",
      provider_owner: "acme",
      provider_name: "activity",
      managed_clone: true,
      updated_at: "2026-12-17T00:00:00Z",
    }),
    workspaceRepository({
      id: "unused-repo",
      provider: "github",
      provider_owner: "acme",
      provider_name: "unused",
      managed_clone: true,
      updated_at: "2026-12-16T00:00:00Z",
    }),
  ];
  const choices = rankRepositoryPickerChoices({
    repositories,
    discoveredRepositories: [
      { path: "/repos/z-discovered", name: "Z discovered" } as LocalRepository,
    ],
    remoteRepositories: [
      remoteRepository({ id: "user", name: "user", fullName: "acme/user" }),
      remoteRepository({ id: "task", name: "task", fullName: "acme/task" }),
      remoteRepository({
        id: "registered-activity",
        name: "activity",
        fullName: "acme/activity",
        activityAt: DEFAULT_TIMESTAMP,
      }),
      remoteRepository({
        id: "unregistered-activity",
        name: "unregistered",
        fullName: "acme/unregistered",
        activityAt: "2026-02-01T00:00:00Z",
      }),
      remoteRepository({ id: "unused", name: "unused", fullName: "acme/unused" }),
      remoteRepository({ id: "empty", name: "A empty", fullName: "acme/empty" }),
    ],
    activeSource: "",
    readyProviderIds: READY_PROVIDERS,
    query: "",
    userRecentRepositoryIds: ["user-repo"],
  });

  expect(choiceIds(choices)).toEqual([
    "remote:user",
    "remote:task",
    "remote:unregistered-activity",
    "remote:registered-activity",
    "remote:unused",
    "remote:empty",
    "local:/repos/z-discovered",
  ]);
});

// @covers AC-TASKS-REPO-PICKER-RANKING-004.3, AC-TASKS-REPO-PICKER-RANKING-004.4
it("filters only backend-flagged local clones while preserving provider recency and user checkouts", () => {
  const managed = workspaceRepository({
    id: "managed",
    name: "managed clone",
    local_path: "/home/dev/.kandev/repo-clone/managed",
    provider: "github",
    provider_owner: "acme",
    provider_name: "managed",
    managed_clone: true,
  });
  const taskWorktree = workspaceRepository({
    id: "task-worktree",
    name: "task worktree",
    local_path: "/home/dev/.kandev/worktrees/task-worktree",
    task_worktree: true,
  });
  const userCheckout = workspaceRepository({
    id: "user-checkout",
    name: "user checkout",
    local_path: "/home/dev/.kandev-tools/user-checkout",
    source_type: "provider",
    provider: "github",
    provider_host: GITHUB_HOST,
    provider_owner: "acme",
    provider_name: "user-checkout",
  });
  const remotes = [remoteRepository({ id: "managed", name: "managed", fullName: "acme/managed" })];
  const input = {
    repositories: [managed, taskWorktree, userCheckout],
    discoveredRepositories: [],
    remoteRepositories: remotes,
    readyProviderIds: READY_PROVIDERS,
    query: "",
    userRecentRepositoryIds: ["managed"],
  };

  expect(choiceIds(rankRepositoryPickerChoices({ ...input, activeSource: "local" }))).toEqual([
    "local:user-checkout",
  ]);
  expect(choiceIds(rankRepositoryPickerChoices({ ...input, activeSource: "github" }))).toEqual([
    "remote:managed",
  ]);
  expect(
    choiceIds(rankRepositoryPickerChoices({ ...input, activeSource: "", query: "kandev-tools" })),
  ).toEqual(["local:user-checkout"]);
});

// @covers AC-TASKS-REPO-PICKER-RANKING-004.4
it("matches legacy empty-host rows on the canonical default host and rejects host or scope collisions", () => {
  const repositories = [
    workspaceRepository({
      id: "legacy",
      provider: "github",
      provider_host: "",
      provider_owner: "acme",
      provider_name: "legacy",
      managed_clone: true,
    }),
    workspaceRepository({
      id: "host-mismatch",
      provider: "github",
      provider_host: "https://github.enterprise.test",
      provider_owner: "acme",
      provider_name: "same-name",
      managed_clone: true,
    }),
    workspaceRepository({
      id: "scope-mismatch",
      provider: "github",
      provider_host: GITHUB_HOST,
      provider_scope: "group-one",
      provider_repo_id: "repo-42",
      provider_owner: "acme",
      provider_name: "scoped",
      managed_clone: true,
    }),
  ];
  const choices = rankRepositoryPickerChoices({
    repositories,
    discoveredRepositories: [],
    remoteRepositories: [
      remoteRepository({
        id: "repo-42",
        name: "scope-match",
        fullName: "acme/scope-match",
        providerScope: "group-one",
      }),
      remoteRepository({
        id: "legacy",
        name: "legacy",
        fullName: "acme/legacy",
        providerHost: "https://GITHUB.COM:443",
      }),
      remoteRepository({
        id: "host-mismatch",
        name: "same-name",
        fullName: "acme/same-name",
        providerHost: `https://${GITHUB_HOST}`,
      }),
      remoteRepository({
        id: "scope-mismatch",
        name: "scoped",
        fullName: "acme/scoped",
        providerScope: "group-two",
      }),
    ],
    activeSource: "",
    readyProviderIds: READY_PROVIDERS,
    query: "",
    userRecentRepositoryIds: ["legacy", "host-mismatch", "scope-mismatch"],
  });

  expect(choiceIds(choices)).toEqual([
    "remote:legacy",
    "remote:repo-42",
    "remote:host-mismatch",
    "remote:scope-mismatch",
  ]);
});

// @covers AC-TASKS-REPO-PICKER-RANKING-001.2
it("ignores malformed and normalized-invalid timestamps in recency ranking", () => {
  const choices = rankRepositoryPickerChoices({
    repositories: [
      workspaceRepository({
        id: "valid-use",
        provider: "github",
        provider_host: GITHUB_HOST,
        provider_owner: "acme",
        provider_name: "valid-use",
        managed_clone: true,
        last_used_at: "2026-01-05T00:00:00Z",
      }),
      workspaceRepository({
        id: "invalid-use",
        provider: "github",
        provider_host: GITHUB_HOST,
        provider_owner: "acme",
        provider_name: "invalid-use",
        managed_clone: true,
        last_used_at: "2026-02-30T00:00:00Z",
        updated_at: DEFAULT_TIMESTAMP,
      }),
    ],
    discoveredRepositories: [],
    remoteRepositories: [
      remoteRepository({
        id: "valid-use-remote",
        name: "valid-use",
        fullName: "acme/valid-use",
        activityAt: "2024-01-01T00:00:00Z",
      }),
      remoteRepository({
        id: "valid-activity-remote",
        name: "valid",
        fullName: "acme/valid",
        activityAt: "2026-01-10T00:00:00Z",
      }),
      remoteRepository({
        id: "invalid-use-remote",
        name: "invalid-use",
        fullName: "acme/invalid-use",
        activityAt: "2024-01-01T00:00:00Z",
      }),
      remoteRepository({
        id: "malformed-activity-remote",
        name: "malformed",
        fullName: "acme/malformed",
        activityAt: "2026-02-30T00:00:00Z",
      }),
      remoteRepository({
        id: "missing-activity-remote",
        name: "missing",
        fullName: "acme/missing",
      }),
      remoteRepository({
        id: "zero-activity-remote",
        name: "zero",
        fullName: "acme/zero",
        activityAt: "0",
      }),
    ],
    activeSource: "",
    readyProviderIds: READY_PROVIDERS,
    query: "",
  });

  expect(choiceIds(choices)).toEqual([
    "remote:valid-use-remote",
    "remote:valid-activity-remote",
    "remote:invalid-use-remote",
    "remote:malformed-activity-remote",
    "remote:missing-activity-remote",
    "remote:zero-activity-remote",
  ]);
});

// @covers AC-TASKS-REPO-PICKER-RANKING-001.2, AC-TASKS-REPO-PICKER-RANKING-004.4
it("does not inherit recency across mismatched scoped provider IDs at the same name", () => {
  const choices = rankRepositoryPickerChoices({
    repositories: [
      workspaceRepository({
        id: "old-scoped",
        provider: "github",
        provider_host: GITHUB_HOST,
        provider_scope: INSTALLATION_SCOPE,
        provider_repo_id: "old-provider-id",
        provider_owner: "acme",
        provider_name: "replaced",
        managed_clone: true,
        last_used_at: "2026-12-17T00:00:00Z",
      }),
      workspaceRepository({
        id: "new-scoped",
        provider: "github",
        provider_host: GITHUB_HOST,
        provider_scope: INSTALLATION_SCOPE,
        provider_repo_id: "new-provider-id",
        provider_owner: "acme",
        provider_name: "replaced",
        managed_clone: true,
        updated_at: DEFAULT_TIMESTAMP,
      }),
    ],
    discoveredRepositories: [],
    remoteRepositories: [
      remoteRepository({
        id: "new-provider-id",
        providerScope: INSTALLATION_SCOPE,
        owner: "acme",
        name: "replaced",
        fullName: "acme/replaced",
        activityAt: "2026-02-01T00:00:00Z",
      }),
      remoteRepository({
        id: "other-provider-id",
        providerScope: INSTALLATION_SCOPE,
        owner: "acme",
        name: "other",
        fullName: "acme/other",
        activityAt: "2026-03-01T00:00:00Z",
      }),
    ],
    activeSource: "",
    readyProviderIds: READY_PROVIDERS,
    query: "",
    userRecentRepositoryIds: ["old-scoped"],
  });

  expect(choiceIds(choices)).toEqual(["remote:other-provider-id", "remote:new-provider-id"]);
});

// @covers AC-TASKS-REPO-PICKER-RANKING-004.4
it("resolves scoped provider IDs and canonical credential-free remote URLs", () => {
  const repositories = [
    workspaceRepository({
      id: "scoped-id-row",
      provider: "github",
      provider_host: GITHUB_HOST,
      provider_scope: INSTALLATION_SCOPE,
      provider_repo_id: "provider-repo-42",
      provider_owner: "wrong-owner",
      provider_name: "wrong-name",
      managed_clone: true,
    }),
    workspaceRepository({
      id: "url-row",
      provider: "github",
      provider_host: GITHUB_HOST,
      provider_owner: "",
      provider_name: "",
      remote_url: "https://user:token@GITHUB.COM:443/acme/url-row.git/",
      managed_clone: true,
    }),
    workspaceRepository({
      id: "url-case-row",
      provider: "github",
      provider_host: GITHUB_HOST,
      provider_owner: "different-owner",
      provider_name: "different-name",
      remote_url: "https://github.com/acme/Case-Only.git",
      managed_clone: true,
    }),
  ];
  const choices = rankRepositoryPickerChoices({
    repositories,
    discoveredRepositories: [],
    remoteRepositories: [
      remoteRepository({
        id: "url-case-remote",
        owner: "acme",
        name: "unrelated-name",
        fullName: "acme/unrelated-name",
        url: "https://github.com/acme/case-only.git",
      }),
      remoteRepository({
        id: "activity-after-recents",
        owner: "acme",
        name: "activity",
        fullName: "acme/activity",
        activityAt: "2026-12-17T00:00:00Z",
      }),
      remoteRepository({
        id: "provider-repo-42",
        providerScope: INSTALLATION_SCOPE,
        owner: "acme",
        name: "scoped-remote",
        fullName: "acme/scoped-remote",
      }),
      remoteRepository({
        id: "url-remote",
        owner: "acme",
        name: "other-name",
        fullName: "acme/other-name",
        url: `https://${GITHUB_HOST}/acme/url-row.git`,
      }),
    ],
    activeSource: "",
    readyProviderIds: READY_PROVIDERS,
    query: "",
    userRecentRepositoryIds: ["scoped-id-row", "url-row", "url-case-row"],
  });

  expect(choiceIds(choices)).toEqual([
    "remote:provider-repo-42",
    "remote:url-remote",
    "remote:url-case-remote",
    "remote:activity-after-recents",
  ]);
});

// @covers AC-TASKS-REPO-PICKER-RANKING-001.1
it("uses local first and the ready-provider order for otherwise equal fallback rows", () => {
  const choices = rankRepositoryPickerChoices({
    repositories: [],
    discoveredRepositories: [{ path: "/repos/same", name: "same" } as LocalRepository],
    remoteRepositories: [
      remoteRepository({ id: "github-same", name: "same", fullName: "same" }),
      remoteRepository({
        id: "gitlab-same",
        provider: "gitlab",
        name: "same",
        fullName: "same",
      }),
    ],
    activeSource: "",
    readyProviderIds: ["gitlab", "github"],
    query: "",
  });

  expect(choiceIds(choices)).toEqual([
    "local:/repos/same",
    "remote:gitlab-same",
    "remote:github-same",
  ]);
});
