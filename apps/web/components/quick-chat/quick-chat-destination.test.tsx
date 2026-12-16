import { describe, expect, it } from "vitest";
import type { Executor } from "@/lib/types/http";
import { repositoryChoices } from "./quick-chat-destination";

const cluster = {
  id: "cluster",
  name: "Dev",
  type: "k8s",
  status: "active",
  profiles: [
    { id: "one", name: "One" },
    { id: "two", name: "Two" },
  ],
} as Executor;
const base = {
  executors: [cluster],
  defaultId: cluster.id,
  hostLabel: "Host",
  policy: {},
  compatible: () => true,
};
describe("repository destinations", () => {
  it("does not select an arbitrary profile or replace a missing selection", () => {
    expect(repositoryChoices(base).choice).toBeUndefined();
    expect(
      repositoryChoices({ ...base, explicit: { executorId: "unknown", profileId: "one" } }).choice,
    ).toBeUndefined();
    expect(repositoryChoices({ ...base, defaultId: "deleted" }).choice).toBeUndefined();
  });
  it("shows a single compatible cluster profile with host execution disabled", () => {
    const result = repositoryChoices({
      ...base,
      policy: { worktree: "administrator" },
      compatible: (p) => p.id === "two",
    });
    expect(result.options).toHaveLength(1);
    expect(result.choice?.value).toEqual({ executorId: "cluster", profileId: "two" });
  });
  it("keeps local worktree isolation and respects policy for both execution types", () => {
    const local = { ...base, defaultId: "exec-local" };
    expect(repositoryChoices(local).choice?.value.executorId).toBe("exec-worktree");
    expect(
      repositoryChoices({ ...local, policy: { local: "deployment", k8s: "administrator" } })
        .options,
    ).toHaveLength(0);
  });
  it.each(["ssh", "sprites"])("warns before using the host for %s", (type) => {
    const remote = { ...cluster, id: type, type, name: type } as Executor;
    const inputs = { ...base, executors: [remote, cluster], defaultId: type };
    expect(repositoryChoices(inputs).fallback).toBe(type);
    expect(
      repositoryChoices({ ...inputs, explicit: { executorId: "cluster", profileId: "one" } })
        .fallback,
    ).toBeUndefined();
  });
});
