import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import type {
  ContainerLiveStatus,
  SSHLiveStatus,
  TaskEnvironment,
} from "@/lib/api/domains/task-environment-api";
import type { KubernetesSession } from "@/lib/types/http-kubernetes";
import { EnvironmentInfo } from "./executor-environment-info";

const ENVIRONMENT: TaskEnvironment = {
  id: "environment-1",
  task_id: "task-1",
  repository_id: "repository-1",
  executor_type: "k8s",
  executor_id: "executor-1",
  executor_profile_id: "profile-1",
  agent_execution_id: "execution-1",
  control_port: 8765,
  status: "ready",
  workspace_path: "/workspace",
  created_at: "2026-08-25T09:30:00Z",
};

const SESSION: KubernetesSession = {
  session_id: "session-1",
  task_id: "task-1",
  pod_name: "kandev-pod-1",
  pod_phase: "Running",
  container_state: "running",
  restarts: 0,
  workspace_kind: "empty_dir",
  created_at: "2026-08-25T09:31:00Z",
};

afterEach(cleanup);

describe("EnvironmentInfo Kubernetes details", () => {
  it("renders exact Pod details instead of the empty-resource fallback", () => {
    const KubernetesEnvironmentInfo = EnvironmentInfo as unknown as React.ComponentType<{
      env: TaskEnvironment;
      container: null;
      ssh: null;
      kubernetes: KubernetesSession;
      kubernetesLoaded: boolean;
      kubernetesError: string | null;
      loading: boolean;
    }>;

    render(
      <KubernetesEnvironmentInfo
        env={ENVIRONMENT}
        container={null}
        ssh={null}
        kubernetes={SESSION}
        kubernetesLoaded
        kubernetesError={null}
        loading={false}
      />,
    );

    expect(screen.getByTestId("kubernetes-environment-summary")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Kubernetes Pod" })).toBeTruthy();
    expect(screen.getByText("kandev-pod-1")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Copy Pod" })).toBeTruthy();
    expect(screen.getByTestId("kubernetes-restart-count").textContent).toBe("0");
    expect(screen.getAllByText("Running")).toHaveLength(2);
    expect(screen.getByText("running")).toBeTruthy();
    expect(screen.getByText("empty_dir")).toBeTruthy();
    expect(screen.queryByText("No resource details available.")).toBeNull();
  });
});

it("omits the empty resource message for a Sprite without an assigned sandbox ID", () => {
  render(
    <EnvironmentInfo
      env={{ ...ENVIRONMENT, executor_type: "sprites" }}
      container={null}
      loading={false}
    />,
  );
  expect(screen.getByText("Sprites sandbox")).toBeTruthy();
  expect(screen.queryByText("No resource details available.")).toBeNull();
});

const CONTAINER_ID = "326694a5666a0a9b896749ef19b85396";
const SHORT_ID = CONTAINER_ID.slice(0, 12);

function environment(executorType: string): TaskEnvironment {
  return {
    id: "environment-1",
    task_id: "task-1",
    repository_id: "repository-1",
    executor_type: executorType,
    executor_id: "executor-1",
    executor_profile_id: "profile-1",
    agent_execution_id: "execution-1",
    control_port: 8765,
    status: "ready",
    container_id: CONTAINER_ID,
    created_at: "2026-09-17T09:30:00Z",
  };
}

const RUNNING: ContainerLiveStatus = {
  container_id: CONTAINER_ID,
  state: "running",
  status: "Up 21 minutes",
};

const REMOTE_SSH: SSHLiveStatus = { host: "10.8.4.206", user: "root", port: 22 };

type RemoteDockerInfoProps = {
  env: TaskEnvironment;
  container: ContainerLiveStatus | null;
  ssh: SSHLiveStatus | null;
  kubernetes: null;
};
const RemoteDockerInfo = EnvironmentInfo as unknown as React.ComponentType<RemoteDockerInfoProps>;

function shellValue(): string {
  const match = screen
    .getAllByText(/docker exec/)
    .map((node) => node.textContent ?? "")
    .find((text) => text.includes(SHORT_ID));
  return match ?? "";
}

describe("EnvironmentInfo shell hint", () => {
  it("routes the command through SSH for a remote Docker environment", () => {
    render(
      <RemoteDockerInfo
        env={environment("remote_docker")}
        container={RUNNING}
        ssh={REMOTE_SSH}
        kubernetes={null}
      />,
    );

    expect(shellValue()).toBe(`ssh -t root@10.8.4.206 docker exec -it ${SHORT_ID} sh`);
  });

  it("omits the user when the connection did not report one", () => {
    render(
      <RemoteDockerInfo
        env={environment("remote_docker")}
        container={RUNNING}
        ssh={{ host: "10.8.4.206" }}
        kubernetes={null}
      />,
    );

    expect(shellValue()).toBe(`ssh -t 10.8.4.206 docker exec -it ${SHORT_ID} sh`);
  });

  it("includes a non-default port so the command reaches the right host", () => {
    render(
      <RemoteDockerInfo
        env={environment("remote_docker")}
        container={RUNNING}
        ssh={{ host: "10.8.4.206", user: "root", port: 2222 }}
        kubernetes={null}
      />,
    );

    expect(shellValue()).toBe(`ssh -t -p 2222 root@10.8.4.206 docker exec -it ${SHORT_ID} sh`);
  });

  it("falls back to the plain command when no host is known", () => {
    render(
      <RemoteDockerInfo
        env={environment("remote_docker")}
        container={RUNNING}
        ssh={null}
        kubernetes={null}
      />,
    );

    expect(shellValue()).toBe(`docker exec -it ${SHORT_ID} sh`);
  });

  it("leaves a local Docker environment unchanged", () => {
    render(
      <RemoteDockerInfo
        env={environment("local_docker")}
        container={RUNNING}
        ssh={null}
        kubernetes={null}
      />,
    );

    expect(shellValue()).toBe(`docker exec -it ${SHORT_ID} sh`);
  });
});
