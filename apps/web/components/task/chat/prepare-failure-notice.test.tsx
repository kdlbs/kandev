import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { PrepareStepInfo } from "@/lib/state/slices/session-runtime/types";
import { failedEnvironmentScripts, PrepareFailureNotice } from "./prepare-failure-notice";

afterEach(cleanup);

const MISSING_TOOL_OUTPUT = "missing tool";
const ASK_AGENT_TEST_ID = "prepare-failure-ask-agent";
const failedStep: PrepareStepInfo = {
  name: "Running prepare script",
  kind: "prepare_script",
  status: "failed",
  output: MISSING_TOOL_OUTPUT,
};

describe("failedEnvironmentScripts", () => {
  it("keeps nonfatal prepare script warnings visible", () => {
    expect(
      failedEnvironmentScripts([
        {
          name: "Run prepare script",
          kind: "prepare_script",
          status: "warning",
          output: "install failed",
          warning: "exit status 1",
        },
      ]),
    ).toMatchObject([{ step: { name: "Run prepare script", status: "warning" } }]);
  });

  it("links the local preparer's setup step to the profile prepare script", () => {
    expect(
      failedEnvironmentScripts([
        { name: "Run setup script", status: "failed", output: "install failed" },
      ]),
    ).toMatchObject([{ target: { kind: "prepare" } }]);
  });

  it("maps saved shared and repository script warnings to their exact targets", () => {
    expect(
      failedEnvironmentScripts([
        {
          name: "Shared tools",
          kind: "environment_setup",
          environmentSetupKind: "environment_setup_shared",
          status: "completed",
          warning: "Shared setup failed: exit status 1",
        },
        {
          name: "Repository setup: e2e-repo",
          kind: "environment_setup",
          environmentSetupKind: "environment_setup_repository",
          environmentSetupRepositoryId: "repo-1",
          status: "completed",
          warning: "Repository setup failed: exit status 1",
        },
      ]),
    ).toMatchObject([
      { target: { kind: "shared" } },
      { target: { kind: "repository", repositoryId: "repo-1" } },
    ]);
  });
});

describe("PrepareFailureNotice", () => {
  it("shows one output block and sends one normal message after a double click", async () => {
    let finish: (() => void) | undefined;
    const onSubmit = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve;
        }),
    );
    const scripts = failedEnvironmentScripts([failedStep]);
    render(
      <PrepareFailureNotice
        scripts={scripts}
        profileId="profile-1"
        stopped={false}
        canAskAgent
        onSubmit={onSubmit}
      />,
    );

    fireEvent.click(screen.getByTestId(ASK_AGENT_TEST_ID));
    fireEvent.click(screen.getByTestId(ASK_AGENT_TEST_ID));
    expect(onSubmit).toHaveBeenCalledTimes(1);
    expect(onSubmit).toHaveBeenCalledWith({ message: expect.stringContaining("fix") });
    expect(screen.getAllByText(MISSING_TOOL_OUTPUT)).toHaveLength(1);
    finish?.();
    await waitFor(() => expect(screen.getByTestId(ASK_AGENT_TEST_ID)).toBeTruthy());
  });

  it("does not offer an agent action when the task has no setup capability", () => {
    render(
      <PrepareFailureNotice
        scripts={failedEnvironmentScripts([failedStep])}
        stopped={false}
        canAskAgent={false}
        onSubmit={vi.fn()}
      />,
    );

    expect(screen.queryByTestId(ASK_AGENT_TEST_ID)).toBeNull();
  });

  it("offers Retry setup for a stopped launch", () => {
    const onRetry = vi.fn();
    const onStartFresh = vi.fn();
    render(
      <PrepareFailureNotice
        scripts={failedEnvironmentScripts([failedStep])}
        stopped
        canAskAgent={false}
        onRetry={onRetry}
        onStartFresh={onStartFresh}
      />,
    );

    fireEvent.click(screen.getByTestId("prepare-failure-retry"));
    expect(onRetry).toHaveBeenCalledOnce();
    fireEvent.click(screen.getByTestId("prepare-failure-start-fresh"));
    expect(onStartFresh).toHaveBeenCalledOnce();
  });

  it("shows the latest output after a stopped retry fails again", () => {
    const { rerender } = render(
      <PrepareFailureNotice
        scripts={failedEnvironmentScripts([
          { ...failedStep, output: "first required step output" },
        ])}
        profileId="profile-1"
        stopped
        canAskAgent={false}
      />,
    );

    rerender(
      <PrepareFailureNotice
        scripts={failedEnvironmentScripts([
          { ...failedStep, output: "second required step output" },
        ])}
        profileId="profile-1"
        stopped
        canAskAgent={false}
      />,
    );

    expect(screen.getAllByTestId("prepare-script-failure-notice")).toHaveLength(1);
    expect(screen.getByText("second required step output")).toBeTruthy();
    expect(screen.queryByText("first required step output")).toBeNull();
  });
});

describe("PrepareFailureNotice repair prompt", () => {
  it("asks for the exact failed setup script instead of always naming the prepare script", async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    const scripts = failedEnvironmentScripts([
      {
        name: "Repository setup: e2e-repo",
        kind: "environment_setup",
        environmentSetupKind: "environment_setup_repository",
        environmentSetupRepositoryId: "repo-1",
        status: "failed",
        output: "install failed",
      },
    ]);
    render(
      <PrepareFailureNotice scripts={scripts} stopped={false} canAskAgent onSubmit={onSubmit} />,
    );

    fireEvent.click(screen.getByTestId(ASK_AGENT_TEST_ID));

    await waitFor(() => expect(onSubmit).toHaveBeenCalledOnce());
    const message = onSubmit.mock.calls[0]?.[0].message as string;
    expect(message).not.toContain("prepare script");
    expect(message).toContain("script for that exact step");
  });
});
