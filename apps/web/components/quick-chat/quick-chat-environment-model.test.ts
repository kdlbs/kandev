import { describe, expect, it } from "vitest";
import {
  resolveQuickChatEnvironmentPreference,
  shouldSwitchLocalToWorktree,
  shouldSwitchWorktreeToLocal,
} from "./quick-chat-environment-model";

const DOCKER_EXECUTOR_TYPE = "local_docker";
const DOCKER_EXECUTOR_ID = "docker-exec";
const profiles = [
  { id: "local-1", executor_id: "local-exec", executor_type: "local", name: "Local" },
  { id: "worktree-1", executor_id: "worktree-exec", executor_type: "worktree", name: "Worktree" },
  {
    id: "docker-1",
    executor_id: DOCKER_EXECUTOR_ID,
    executor_type: DOCKER_EXECUTOR_TYPE,
    name: "Docker",
  },
  {
    id: "docker-2",
    executor_id: DOCKER_EXECUTOR_ID,
    executor_type: DOCKER_EXECUTOR_TYPE,
    name: "Docker dev",
  },
];

describe("resolveQuickChatEnvironmentPreference", () => {
  it("uses a compatible remembered executor profile before workspace defaults", () => {
    expect(
      resolveQuickChatEnvironmentPreference({
        profiles,
        remembered: { executorId: DOCKER_EXECUTOR_ID, profileId: "docker-1" },
        workspaceDefaultExecutorId: "local-exec",
        hasRepositories: true,
        isUsable: () => true,
      }),
    ).toMatchObject({
      profile: { id: "docker-1" },
      source: "remembered",
      rememberedInvalid: false,
    });
  });

  it("leaves a multi-profile workspace default unresolved until the user chooses", () => {
    expect(
      resolveQuickChatEnvironmentPreference({
        profiles,
        workspaceDefaultExecutorId: DOCKER_EXECUTOR_ID,
        hasRepositories: false,
        isUsable: () => true,
      }),
    ).toMatchObject({ profile: undefined, source: "default", requiresProfile: true });
  });

  it("falls back after an unavailable remembered pair and reports it", () => {
    expect(
      resolveQuickChatEnvironmentPreference({
        profiles,
        remembered: { executorId: "missing", profileId: "missing-profile" },
        workspaceDefaultExecutorId: "local-exec",
        hasRepositories: true,
        isUsable: () => true,
      }),
    ).toMatchObject({ profile: { id: "local-1" }, source: "default", rememberedInvalid: true });
  });
});

describe("shouldSwitchLocalToWorktree", () => {
  it("switches a default or remembered Local selection when a repository is added", () => {
    expect(shouldSwitchLocalToWorktree("local", false)).toBe(true);
  });

  it("keeps Local when the user explicitly chose it in this setup", () => {
    expect(shouldSwitchLocalToWorktree("local", true)).toBe(false);
  });
});

describe("shouldSwitchWorktreeToLocal", () => {
  it("moves a folder-only setup from the automatic Worktree default to Local", () => {
    expect(shouldSwitchWorktreeToLocal("worktree", false)).toBe(true);
  });

  it("preserves a Worktree environment the user explicitly selected", () => {
    expect(shouldSwitchWorktreeToLocal("worktree", true)).toBe(false);
  });

  it("does not switch other executor kinds", () => {
    expect(shouldSwitchWorktreeToLocal(DOCKER_EXECUTOR_TYPE, false)).toBe(false);
  });
});
