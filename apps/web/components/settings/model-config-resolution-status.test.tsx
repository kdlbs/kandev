import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ModelConfigResolutionStatus } from "./model-config-resolution-status";

const ERROR_TEST_ID = "model-config-resolution-error";

afterEach(cleanup);

describe("ModelConfigResolutionStatus", () => {
  it("renders nothing while resolution is loading or probing", () => {
    const { rerender } = render(
      <ModelConfigResolutionStatus
        status="probing"
        error={null}
        isLoading
        onRetry={vi.fn(async () => {})}
      />,
    );

    expect(screen.queryByTestId("model-config-resolution-loading")).toBeNull();
    expect(screen.queryByText("Loading model options…")).toBeNull();

    rerender(
      <ModelConfigResolutionStatus
        status="probing"
        error={null}
        isLoading={false}
        onRetry={vi.fn(async () => {})}
      />,
    );
    expect(screen.queryByTestId(ERROR_TEST_ID)).toBeNull();
  });

  it("shows a localized failure and retries resolution", () => {
    const onRetry = vi.fn(async () => {});
    render(
      <ModelConfigResolutionStatus
        status="failed"
        error="raw provider stderr"
        isLoading={false}
        onRetry={onRetry}
      />,
    );

    expect(screen.getByTestId(ERROR_TEST_ID)).toBeTruthy();
    expect(screen.getByText("Model options could not be loaded.")).toBeTruthy();
    expect(screen.queryByText("raw provider stderr")).toBeNull();
    expect(screen.getByTestId(ERROR_TEST_ID).className).not.toContain("flex-wrap");
    expect(screen.getByRole("button", { name: "Retry" }).className).toContain("shrink-0");

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it("shows policy recovery inline and falls back for an unknown reason", () => {
    const { rerender } = render(
      <ModelConfigResolutionStatus
        status="unsupported"
        reasonCode="policy_unverified"
        error="model option resolution failed"
        isLoading={false}
        onRetry={vi.fn(async () => {})}
      />,
    );

    expect(screen.getByTestId(ERROR_TEST_ID).textContent).toContain(
      "Model options are blocked by this plugin selection. Uncheck plugins, Save, then retry model options.",
    );
    expect(screen.queryByText("Model options could not be loaded.")).toBeNull();

    rerender(
      <ModelConfigResolutionStatus
        status="unsupported"
        reasonCode="native_output"
        error="model option resolution failed"
        isLoading={false}
        onRetry={vi.fn(async () => {})}
      />,
    );
    expect(screen.getByText("Model options could not be loaded.")).toBeTruthy();
  });
});
