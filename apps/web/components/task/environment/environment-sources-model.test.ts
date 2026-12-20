import { describe, expect, it } from "vitest";
import type { Repository } from "@/lib/types/http";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { TaskEnvironmentConflict } from "@/lib/types/task-environment";
import type { TaskEnvironmentSource } from "@/lib/types/task-environment";
import {
  buildProfileRows,
  buildRepositoryBindingGroups,
  type EnvironmentRepositoryRoot,
} from "./environment-sources-model";

const roots: EnvironmentRepositoryRoot[] = [
  { repositoryId: "repo-api", repositoryName: "api" },
  { repositoryId: "repo-web", repositoryName: "web" },
  { repositoryId: "repo-api", repositoryName: "api" },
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
      expect.objectContaining({ key: "GONE", missing: true, referenceStatus: "missing" }),
      expect.objectContaining({
        key: "DB_URL",
        scope: "global",
        conflict: [{ kind: "executor_profile" }, { kind: "repository", name: "api" }],
      }),
    ]);
    expect(api.rows[0].conflict).toBeUndefined();
    expect(web).toMatchObject({ status: "unavailable", unavailable: true, rows: [] });
  });

  it("keeps an unresolved secret unavailable when authorized metadata could not be read", () => {
    const [api] = buildRepositoryBindingGroups(roots, repositories, [], conflicts, {
      secretStatus: "not_visible",
    });

    expect(api.rows[0]).toMatchObject({ key: "NPM_TOKEN", referenceStatus: "not_visible" });
    expect(api.rows[1]).toMatchObject({ key: "GONE", referenceStatus: "not_visible" });
  });

  it("maps source dispositions by key and repository origin", () => {
    const sources: TaskEnvironmentSource[] = [
      { key: "NPM_TOKEN", origin: { kind: "repository", name: "api" }, disposition: "selected" },
      { key: "GONE", origin: { kind: "repository", name: "api" }, disposition: "excluded" },
      { key: "DB_URL", origin: { kind: "repository", name: "api" }, disposition: "conflicting" },
    ];
    const [api] = buildRepositoryBindingGroups(roots, repositories, secrets, conflicts, {
      sources,
    });

    expect(api.rows.map((row) => row.disposition)).toEqual(["selected", "excluded", "conflicting"]);
  });

  it("keeps a conflicting row visible when only source dispositions are available", () => {
    const sources: TaskEnvironmentSource[] = [
      {
        key: "DB_URL",
        origin: { kind: "repository", name: "api" },
        disposition: "conflicting",
      },
    ];
    const [api] = buildRepositoryBindingGroups(roots, repositories, secrets, [], { sources });

    expect(api.rows[2]).toMatchObject({
      key: "DB_URL",
      disposition: "conflicting",
      conflict: [{ kind: "repository", name: "api" }],
    });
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
      {
        key: "TOKEN",
        source: "secret",
        secretName: "db-dev",
        secretStatus: "ready",
      },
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

  it("does not reveal a secret name when authorized metadata omits the reference", () => {
    const [row] = buildProfileRows(
      [{ key: "TOKEN", secret_id: "not-visible" }],
      [],
      [],
      "agent_profile",
      { secretStatus: "not_visible" },
    );

    expect(row).toMatchObject({ key: "TOKEN", source: "secret", secretStatus: "not_visible" });
    expect(row.secretName).toBeUndefined();
  });

  it("maps a disposition to the matching profile source", () => {
    const sources: TaskEnvironmentSource[] = [
      {
        key: "DB_URL",
        origin: { kind: "executor_profile" },
        disposition: "overridden",
      },
      { key: "DB_URL", origin: { kind: "repository", name: "api" }, disposition: "conflicting" },
    ];
    const [row] = buildProfileRows(
      [{ key: "DB_URL", value: "postgres://" }],
      secrets,
      conflicts,
      "executor_profile",
      { sources },
    );

    expect(row.disposition).toBe("overridden");
  });
});
