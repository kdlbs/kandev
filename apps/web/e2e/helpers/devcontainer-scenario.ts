import { expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import type { BackendContext } from "../fixtures/backend";
import type { ApiClient } from "./api-client";
import { makeGitEnv } from "./git-helper";
import { waitForLatestSessionDone } from "./session";

/** The image the repository describes, with a marker no other image has. */
const DOCKERFILE = `FROM docker.io/library/node:22-slim
ARG MARKER
RUN echo "$MARKER" > /etc/kandev-devcontainer-marker
RUN head -c 16 /dev/urandom | od -An -tx1 > /etc/kandev-devcontainer-build
`;

type Scenario = {
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: {
    workspaceId: string;
    workflowId: string;
    startStepId: string;
    repositoryId: string;
    agentProfileId: string;
  };
  executorId: string;
  /** Supplies the environment that lets the container clone the fixture. */
  baseProfileId: string;
};

function docker(...args: string[]): string {
  return execFileSync("docker", args, { encoding: "utf8" }).trim();
}

/**
 * Runs the development container journey on one Docker executor.
 * @covers AC-EXECUTORS-DEVCONTAINER-001.1, 001.5, 001.7, 002.1, 003.1, 003.3
 */
export async function verifyDevcontainerJourney(scenario: Scenario): Promise<void> {
  const { apiClient, backend, seedData, executorId } = scenario;
  // Both executors can use the same daemon. The marker keeps one journey from
  // passing with the images of another.
  const marker = randomUUID();
  const containerEnv = { DEVCONTAINER_E2E: marker };
  const config = {
    build: { dockerfile: "Dockerfile", args: { MARKER: marker } },
    containerEnv,
    postCreateCommand: "git rev-parse HEAD > /tmp/kandev-setup-ran",
  };
  const { repositories } = await apiClient.listRepositories(seedData.workspaceId);
  const repository = repositories.find((r) => r.id === seedData.repositoryId)!;
  const checkout = repository.local_path;
  const remote = path.join(backend.tmpDir, "fixture", `${path.basename(repository.name)}.git`);
  const git = (...args: string[]) =>
    execFileSync(
      "git",
      ["-C", checkout, "-c", "user.name=E2E", "-c", "user.email=e@test", ...args],
      {
        env: makeGitEnv(backend.tmpDir),
      },
    );
  const publish = (content: object) => {
    fs.mkdirSync(path.join(checkout, ".devcontainer"), { recursive: true });
    fs.writeFileSync(path.join(checkout, ".devcontainer/Dockerfile"), DOCKERFILE);
    fs.writeFileSync(
      path.join(checkout, ".devcontainer/devcontainer.json"),
      `// the parser accepts comments\n${JSON.stringify(content)}`,
    );
    git("add", ".devcontainer");
    git("commit", "-q", "-m", "change development container");
    // Pushing to the path leaves the checkout's own origin/main behind, as it is
    // when somebody else pushed. The launch has to fetch the new commit itself.
    git("push", "-q", remote, "HEAD:main");
  };

  const base = await apiClient.getExecutorProfile(executorId, scenario.baseProfileId);
  const profile = await apiClient.createExecutorProfile(executorId, {
    name: "Development container",
    config: { devcontainer: "true" },
    prepare_script: "",
    cleanup_script: "",
    env_vars: base.env_vars ?? [],
  });
  const create = (title: string) =>
    apiClient.createTaskWithAgent(seedData.workspaceId, title, seedData.agentProfileId, {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: profile.id,
    });
  // Deletes each task after its check: the shared reset would otherwise stop all
  // containers in one request, which exceeds the server's write timeout.
  const launch = async <T>(title: string, inspect: (container: string) => T): Promise<T> => {
    const task = await create(title);
    await waitForLatestSessionDone(apiClient, task.id, 1, `Wait for ${title}`, 400_000);
    const container = (await apiClient.getTaskEnvironment(task.id))!.container_id!;
    const result = inspect(container);
    await apiClient.deleteTask(task.id);
    await expect
      .poll(() => docker("ps", "-aq", "--no-trunc", "--filter", `id=${container}`), {
        timeout: 60_000,
      })
      .toBe("");
    return result;
  };
  const inspectBuild = (id: string) => ({
    id,
    image: docker("inspect", "--format", "{{.Image}}", id),
    build: docker("exec", id, "cat", "/etc/kandev-devcontainer-build"),
  });

  publish(config);
  const first = await launch("devcontainer first", (id) => {
    expect(docker("exec", id, "cat", "/etc/kandev-devcontainer-marker")).toBe(marker);
    expect(docker("exec", id, "printenv", "DEVCONTAINER_E2E")).toBe(marker);
    expect(docker("exec", id, "cat", "/tmp/kandev-setup-ran")).toMatch(/^[0-9a-f]{40}$/);
    return inspectBuild(id);
  });

  const second = await launch("devcontainer second", inspectBuild);
  expect(second.id, "each task gets its own container").not.toBe(first.id);
  expect(second.image, "the second task rebuilt the image").toBe(first.image);

  await apiClient.updateExecutorProfile(executorId, profile.id, {
    config: { devcontainer: "true", devcontainer_rebuild: "requested by test" },
  });
  const third = await launch("devcontainer rebuilt", inspectBuild);
  expect(third.build, "the rebuild reused cached layers").not.toBe(first.build);

  publish({ image: "docker.io/library/debian:trixie-slim", containerEnv });
  await launch("devcontainer plain image", (id) =>
    expect(docker("exec", id, "sh", "-c", "git --version && node --version")).toMatch(/v22\./),
  );

  publish({ ...config, privileged: true });
  const refused = await create("devcontainer refused");
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(refused.id);
        return `${sessions[0]?.state}: ${sessions[0]?.error_message}`;
      },
      { timeout: 60_000 },
    )
    .toMatch(/^FAILED: .*does not support: privileged/);
}
