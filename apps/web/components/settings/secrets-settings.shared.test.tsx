import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { SecretsOwnershipFields } from "./secrets-shared-fields";
import { SecretsShareConfirmation } from "./secrets-share-confirmation";

afterEach(cleanup);

describe("SecretsOwnershipFields", () => {
  it("offers Personal and Shared ownership to a manager", () => {
    const onOwnerKindChange = vi.fn();
    render(
      <SecretsOwnershipFields
        ownerKind="user"
        usePolicy="owner"
        canCreateShared
        editing={false}
        editingShared={false}
        onOwnerKindChange={onOwnerKindChange}
        onUsePolicyChange={() => undefined}
      />,
    );
    expect(screen.getByText("Ownership")).toBeDefined();
    expect(screen.getByLabelText("Shared").closest("div")?.className).toContain("min-h-11");
    fireEvent.click(screen.getByLabelText("Shared"));
    expect(onOwnerKindChange).toHaveBeenCalledWith("workspace");
  });

  it("hides ownership from a non-manager and when editing", () => {
    const { rerender } = render(
      <SecretsOwnershipFields
        ownerKind="user"
        usePolicy="owner"
        canCreateShared={false}
        editing={false}
        editingShared={false}
        onOwnerKindChange={() => undefined}
        onUsePolicyChange={() => undefined}
      />,
    );
    expect(screen.queryByText("Ownership")).toBeNull();
    rerender(
      <SecretsOwnershipFields
        ownerKind="workspace"
        usePolicy="owner"
        canCreateShared
        editing
        editingShared
        onOwnerKindChange={() => undefined}
        onUsePolicyChange={() => undefined}
      />,
    );
    expect(screen.queryByText("Ownership")).toBeNull();
    expect(screen.getByText("Who can use it")).toBeDefined();
  });

  it("reports a collaborators policy change", () => {
    const onUsePolicyChange = vi.fn();
    render(
      <SecretsOwnershipFields
        ownerKind="workspace"
        usePolicy="owner"
        canCreateShared
        editing={false}
        editingShared
        onOwnerKindChange={() => undefined}
        onUsePolicyChange={onUsePolicyChange}
      />,
    );
    fireEvent.click(screen.getByLabelText("Owner and collaborators"));
    expect(onUsePolicyChange).toHaveBeenCalledWith("collaborators");
  });
});

describe("SecretsShareConfirmation", () => {
  it("confirms and cancels the collaborator share", () => {
    const onConfirm = vi.fn();
    const onCancel = vi.fn();
    render(<SecretsShareConfirmation open onCancel={onCancel} onConfirm={onConfirm} />);
    expect(screen.getByText("Share with collaborators?")).toBeDefined();
    expect(screen.getByText(/can read it through an agent/)).toBeDefined();
    fireEvent.click(screen.getByTestId("secret-share-confirm"));
    expect(onConfirm).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onCancel).toHaveBeenCalled();
  });
});
