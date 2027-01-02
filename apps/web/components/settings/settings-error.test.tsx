import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { SettingsRow } from "./settings-group";
import { SettingsOperationError } from "./settings-error";
import { SettingsField } from "./settings-typography";

afterEach(cleanup);

describe("settings field errors", () => {
  it("associates a field error with its control", () => {
    render(
      <SettingsField label="Name" labelProps={{ htmlFor: "agent-name" }} error="Name is taken">
        <input id="agent-name" />
      </SettingsField>,
    );

    const input = screen.getByLabelText("Name");
    const error = screen.getByRole("alert");
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(input.getAttribute("aria-describedby")).toBe(error.id);
    expect(error.textContent).toContain("Name is taken");
  });

  it("renders row errors beside the control instead of replacing its label", () => {
    render(
      <SettingsRow
        label="Branch"
        control={<input id="branch-name" />}
        controlId="branch-name"
        error="Choose a branch"
      />,
    );

    const input = screen.getByLabelText("Branch");
    const error = screen.getByRole("alert");
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(input.getAttribute("aria-describedby")).toBe(error.id);
    expect(error.textContent).toContain("Choose a branch");
  });
});

describe("SettingsOperationError", () => {
  it("shows one announced failure with its cause and optional retry action", () => {
    const onRetry = vi.fn();
    render(
      <SettingsOperationError
        title="Could not create agent"
        cause="The server is unavailable."
        retryLabel="Try again"
        onRetry={onRetry}
      />,
    );

    const alert = screen.getByRole("alert");
    expect(alert.textContent).toContain("Could not create agent");
    expect(alert.textContent).toContain("The server is unavailable.");
    screen.getByRole("button", { name: "Try again" }).click();
    expect(onRetry).toHaveBeenCalledOnce();
  });
});
