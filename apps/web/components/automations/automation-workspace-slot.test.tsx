import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { PersonalCredentialFields } from "./automation-personal-credential-controls";
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFinePointer: true }),
}));
afterEach(cleanup);
it("shows a workspace-controlled input and requires explicit removal of an incompatible personal choice", () => {
  const onChange = vi.fn();
  render(
    <PersonalCredentialFields
      profileId="profile"
      fields={[{ key: "TOKEN", secretId: "", workspaceProvided: true }]}
      bindings={[
        { profile_id: "profile", key: "TOKEN", secret_id: "private" },
        { profile_id: "other", key: "TOKEN", secret_id: "keep" },
      ]}
      choices={[]}
      secrets={[]}
      loaded
      canEdit
      onChange={onChange}
    />,
  );
  expect(screen.getByRole("alert").textContent).toContain("Remove the saved personal choice");
  expect(screen.queryByRole("combobox")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Remove personal choice" }));
  expect(onChange).toHaveBeenCalledWith([{ profile_id: "other", key: "TOKEN", secret_id: "keep" }]);
});

it("shows redacted saved conflicts only for read-only controls", () => {
  const props = {
    profileId: "profile",
    fields: [{ key: "TOKEN", secretId: "", workspaceProvided: true }],
    bindings: [],
    choices: [
      {
        kind: "personal" as const,
        state: "selected" as const,
        profile_id: "profile",
        key: "TOKEN",
      },
    ],
    secrets: [],
    loaded: true,
    onChange: vi.fn(),
  };
  const view = render(<PersonalCredentialFields {...props} canEdit={false} />);
  expect(screen.getByRole("alert")).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
  view.rerender(<PersonalCredentialFields {...props} canEdit />);
  expect(screen.queryByRole("alert")).toBeNull();
});
