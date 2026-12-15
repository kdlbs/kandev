import { describe, expect, it } from "vitest";
import type { Repository } from "@/lib/types/http";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { EnvFile, TaskEnvironmentConflict } from "@/lib/types/task-environment";
import {
  buildEnvFileGroups,
  buildProfileRows,
  buildRepositoryBindingGroups,
  envFileImpact,
  type EnvironmentRepositoryRoot,
} from "./environment-sources-model";

const roots: EnvironmentRepositoryRoot[] = [
  { repositoryId: "repo-api", repositoryName: "api", trackerName: "api" },
  { repositoryId: "repo-web", repositoryName: "web", trackerName: "web" },
  { repositoryId: "repo-api", repositoryName: "api", trackerName: "api-2" },
];

const repositories = [
  {
    id: "repo-api",
    name: "api",
    secret_bindings: [
      { key: "NPM_TOKEN", secret_id: "s-workspace" },
      { key: "GONE", secret_id: "s-deleted" },
      { key: "DB_URL", secret_id: "s-global" },
    ],
  },
] as unknown as Repository[];

const secrets = [
  { id: "s-workspace", name: "npm-publish", scope: "workspace", has_value: true },
  { id: "s-global", name: "db-dev", scope: "global", has_value: true },
] as SecretListItem[];

const conflicts: TaskEnvironmentConflict[] = [
  { key: "DB_URL", origins: [{ kind: "executor_profile" }, { kind: "repository", name: "api" }] },
];

describe("buildRepositoryBindingGroups", () => {
  it("groups attached repositories once, resolving secrets, missing references, and conflicts", () => {
    const groups = buildRepositoryBindingGroups(roots, repositories, secrets, conflicts);
    expect(groups.map((group) => group.repositoryId)).toEqual(["repo-api", "repo-web"]);
    const [api, web] = groups;
    expect(api.rows).toEqual([
      expect.objectContaining({
        key: "NPM_TOKEN",
        secretName: "npm-publish",
        scope: "workspace",
        missing: false,
      }),
      expect.objectContaining({ key: "GONE", missing: true }),
      expect.objectContaining({
        key: "DB_URL",
        scope: "global",
        conflict: [{ kind: "executor_profile" }, { kind: "repository", name: "api" }],
      }),
    ]);
    expect(api.rows[0].conflict).toBeUndefined();
    expect(web).toMatchObject({ repositoryName: "web", unavailable: true, rows: [] });
  });
});

describe("buildEnvFileGroups", () => {
  const file = (overrides: Partial<EnvFile>): EnvFile => ({
    path: ".env",
    kind: "worktree",
    tracked: false,
    entries: [],
    ...overrides,
  });

  it("maps agentctl repository names to attached repositories", () => {
    const groups = buildEnvFileGroups(
      [file({ repository_name: "web", path: ".env.local" }), file({ repository_name: "api" })],
      roots,
    );
    expect(groups.map((group) => [group.repositoryId, group.file.path])).toEqual([
      ["repo-web", ".env.local"],
      ["repo-api", ".env"],
    ]);
  });

  it("uses the only repository for a single-repository workspace", () => {
    const [group] = buildEnvFileGroups([file({})], [roots[0]]);
    expect(group).toMatchObject({ repositoryId: "repo-api", repositoryName: "api" });
  });

  it("leaves an unmatched file without a repository", () => {
    const [group] = buildEnvFileGroups([file({ repository_name: "other" })], roots);
    expect(group.repositoryId).toBeNull();
    expect(group.repositoryName).toBe("other");
  });
});

describe("envFileImpact", () => {
  it("selects the kind statement and adds the tracked warning", () => {
    expect(envFileImpact({ kind: "worktree", tracked: false })).toEqual({
      kind: "worktree",
      tracked: false,
      editable: true,
      requiresConfirmation: false,
    });
    expect(envFileImpact({ kind: "shared", tracked: true })).toEqual({
      kind: "shared",
      tracked: true,
      editable: true,
      requiresConfirmation: true,
    });
    expect(envFileImpact({ kind: "external", tracked: false }).editable).toBe(false);
  });
});

describe("buildProfileRows", () => {
  it("labels literal and secret values and marks executor conflicts", () => {
    const rows = buildProfileRows(
      [
        { key: "DB_URL", value: "postgres://" },
        { key: "TOKEN", secret_id: "s-global" },
        { key: "SLOT", workspace_secret_slot_id: "slot-1" },
      ],
      secrets,
      conflicts,
      "executor_profile",
    );
    expect(rows).toEqual([
      { key: "DB_URL", source: "literal", conflict: conflicts[0].origins },
      { key: "TOKEN", source: "secret", secretId: "s-global", secretName: "db-dev" },
      { key: "SLOT", source: "workspace_slot" },
    ]);
  });

  it("marks agent profile rows only for conflicts that name the agent profile", () => {
    const agentConflicts = [
      {
        key: "DB_URL",
        origins: [{ kind: "agent_profile" as const }, { kind: "repository" as const, name: "api" }],
      },
    ];
    expect(
      buildProfileRows([{ key: "DB_URL", value: "x" }], secrets, agentConflicts, "agent_profile"),
    ).toEqual([{ key: "DB_URL", source: "literal", conflict: agentConflicts[0].origins }]);
    expect(
      buildProfileRows([{ key: "DB_URL", value: "x" }], secrets, conflicts, "agent_profile"),
    ).toEqual([{ key: "DB_URL", source: "literal" }]);
  });
});
