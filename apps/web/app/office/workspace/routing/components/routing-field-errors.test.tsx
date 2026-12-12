import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { RoutingFieldErrors } from "./routing-field-errors";

afterEach(cleanup);

describe("RoutingFieldErrors", () => {
  it("offers a direct override action only for errors with an override group", () => {
    const onOpenOverrides = vi.fn();
    render(
      <RoutingFieldErrors
        errors={[
          { message: "invalid role tier", group: "role_tiers" },
          { message: "provider-alpha: invalid profile" },
        ]}
        onOpenOverrides={onOpenOverrides}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Open overrides" }));

    expect(onOpenOverrides).toHaveBeenCalledWith("role_tiers");
    expect(screen.getByText("provider-alpha: invalid profile")).toBeTruthy();
  });
});
