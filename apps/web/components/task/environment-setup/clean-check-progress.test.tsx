import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { EnvironmentSetupCheck } from "@/lib/api/domains/environment-setup-api";
import { CleanCheckProgress } from "./clean-check-progress";

afterEach(cleanup);

function stoppedCheck(status: "cancelled" | "interrupted"): EnvironmentSetupCheck {
  return {
    id: "check-1",
    executor_profile_id: "profile-1",
    revision_id: "revision-1",
    kind: "candidate",
    status,
    steps: [],
    created_at: "2026-12-24T00:00:00Z",
    updated_at: "2026-12-24T00:00:00Z",
  };
}

describe("CleanCheckProgress", () => {
  it.each(["cancelled", "interrupted"] as const)("allows retry after a %s check", (status) => {
    const onCheckAgain = vi.fn();
    render(<CleanCheckProgress check={stoppedCheck(status)} onCheckAgain={onCheckAgain} />);

    fireEvent.click(screen.getByTestId("environment-setup-check-again"));

    expect(onCheckAgain).toHaveBeenCalledOnce();
  });
});
