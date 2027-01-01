import { describe, expect, it } from "vitest";

import type { TaskEnvironment } from "@/lib/api/domains/task-environment-api";
import { shouldShowResetEnvironmentAction } from "./executor-environment-reset";

function environment(executorType: string, status: string): TaskEnvironment {
  return {
    id: "environment-1",
    task_id: "task-1",
    repository_id: "repository-1",
    executor_type: executorType,
    executor_id: "executor-1",
    executor_profile_id: "profile-1",
    agent_execution_id: "",
    control_port: 0,
    status,
    created_at: "2026-12-31T00:00:00Z",
  };
}

describe("shouldShowResetEnvironmentAction", () => {
  it("shows Reset Environment for a failed Kubernetes task environment", () => {
    expect(shouldShowResetEnvironmentAction(environment("k8s", "failed"))).toBe(true);
  });

  it("keeps Kubernetes reset hidden while its environment is not failed", () => {
    expect(shouldShowResetEnvironmentAction(environment("k8s", "ready"))).toBe(false);
  });

  it("preserves reset visibility for other and not-yet-created environments", () => {
    expect(shouldShowResetEnvironmentAction(environment("docker", "failed"))).toBe(true);
    expect(shouldShowResetEnvironmentAction(null)).toBe(true);
  });
});
