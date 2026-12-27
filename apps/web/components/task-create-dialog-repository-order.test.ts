import { expect, it } from "vitest";
import type { Repository } from "@/lib/types/http";
import { createRepositoryOrder } from "./task-create-dialog-repository-order";

const history = [
  { repository_id: "a", task_count: 3, last_used_at: "2026-03-01T10:00:00Z" },
  { repository_id: "b", task_count: 1, last_used_at: "2026-03-02T10:00:00Z" },
  { repository_id: "c", task_count: 1, last_used_at: "2026-03-01T10:00:00Z" },
];
const provider = {
  provider: "github",
  provider_host: "github.com",
  provider_owner: "team",
  provider_name: "api",
};
const catalog = [
  { id: "a", local_path: "/api" },
  { id: "b", ...provider, provider_repo_id: "123" },
  {
    id: "c",
    provider: "plugin",
    provider_repo_id: "opaque",
    provider_scope: "org",
    provider_host: "https://site",
  },
] as unknown as Repository[];
const remote = {
  provider: "github",
  providerHost: "https://github.com",
  id: "123",
  fullName: "team/api",
};

// @covers AC-TASKS-REPO-ORDER-002.2, AC-TASKS-REPO-ORDER-002.3
it("ranks mixed matches with stable ties without changing source order", () => {
  const items = Object.freeze([
    { label: "api-10" },
    { label: "API-2" },
    { label: "api-2" },
    { label: "wiki", localPath: "/api/" },
    { label: remote.fullName, remote },
  ]);
  const sorted = (mode: "recent" | "frequent" | "alphabetical") =>
    createRepositoryOrder(mode, "en", catalog, history).sort(items, (x) => x);
  const [ten, two, tie, local, team] = items;
  expect(sorted("recent")).toEqual([team, local, ten, two, tie]);
  expect(sorted("frequent")).toEqual([local, team, ten, two, tie]);
  expect(sorted("alphabetical")).toEqual([two, tie, ten, team, local]);
});

it("resolves exact identities and rejects ambiguous paths, conflicting hosts, scopes and IDs", () => {
  const plugin = {
    provider: "plugin",
    id: "opaque",
    providerScope: "org",
    providerHost: "https://SITE/bitbucket",
    fullName: "p/api",
  };
  const items = [
    { label: "unused" },
    { label: "duplicate", localPath: "/api" },
    { label: "host", remote: { ...remote, providerHost: "elsewhere" } },
    { label: "scope", remote: { ...plugin, providerScope: "other" } },
    { label: "plugin case", remote: { ...plugin, id: "OPAQUE" } },
    { label: "id", remote: { ...remote, id: "other" } },
    { label: "plugin", remote: plugin },
    { label: "saved", repositoryId: "a" },
  ];
  const order = createRepositoryOrder(
    "frequent",
    "en",
    [...catalog, { id: "d", local_path: "/api/" } as Repository],
    history,
  );
  expect(order.sort(items, (x) => x).map((x) => x.label)).toEqual([
    "saved",
    "plugin",
    "unused",
    "duplicate",
    "host",
    "scope",
    "plugin case",
    "id",
  ]);
  const legacy = createRepositoryOrder(
    "recent",
    "en",
    [{ ...catalog[1], provider_repo_id: "", provider_owner: "TEAM", provider_name: "API" }],
    history,
  );
  expect(legacy.sort([{ label: "none" }, { label: "team", remote }], (x) => x)[0].label).toBe(
    "team",
  );
});

it("orders equal counts by the full timestamp in both usage modes", () => {
  const usage = ["a", "b"].map((repository_id, i) => ({
    repository_id,
    task_count: 1,
    last_used_at: "2026-03-01T10:00:00.123" + i + "Z",
  }));
  for (const mode of ["recent", "frequent"] as const) {
    const order = createRepositoryOrder(mode, "en", [], usage);
    expect(order.sort(["a", "b"], (id) => ({ label: id, repositoryId: id }))).toEqual(["b", "a"]);
  }
});
