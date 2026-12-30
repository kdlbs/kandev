import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DevcontainerCard } from "./devcontainer-card";

const auth = vi.hoisted(() => ({ isAdmin: true }));
vi.mock("@/hooks/domains/auth/use-is-admin", () => ({ useIsAdmin: () => auth.isAdmin }));

afterEach(cleanup);

function renderCard(isAdmin: boolean, enabled: boolean) {
  auth.isAdmin = isAdmin;
  render(
    <DevcontainerCard
      enabled={enabled}
      baselineEnabled={enabled}
      onChange={() => {}}
      onRebuild={() => {}}
    />,
  );
  return {
    canSwitch: !(screen.getByRole("switch") as HTMLButtonElement).disabled,
    canRebuild: screen.queryByTestId("devcontainer-rebuild") !== null,
  };
}

describe("DevcontainerCard", () => {
  it("offers what the caller may save", () => {
    expect(renderCard(true, false)).toEqual({ canSwitch: true, canRebuild: false });
    cleanup();
    expect(renderCard(true, true)).toEqual({ canSwitch: true, canRebuild: true });
    cleanup();
    expect(renderCard(false, false)).toEqual({ canSwitch: false, canRebuild: false });
    cleanup();
    expect(renderCard(false, true)).toEqual({ canSwitch: true, canRebuild: false });
  });
});
