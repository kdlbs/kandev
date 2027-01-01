import { cleanup, render, screen } from "@testing-library/react";
import { fireEvent, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { SecretListItem } from "@/lib/types/http-secrets";

let finePointer = true;
let isMobile = false;

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isFinePointer: finePointer, isMobile }),
}));

import { SecretListItemRow } from "./secrets-list-item-row";

const secret: SecretListItem = {
  id: "secret-1",
  name: "API Key",
  scope: "global",
  has_value: true,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

/** Renders the row with test fakes and returns the spies. */
function renderRow(overrides: Partial<Parameters<typeof SecretListItemRow>[0]> = {}) {
  const onEdit = vi.fn();
  const onDelete = vi.fn();
  const onDeleteCancel = vi.fn();
  const onDeleteConfirm = vi.fn();
  const onCopyMove = vi.fn();
  const onViewUsage = vi.fn();
  render(
    <SecretListItemRow
      secret={secret}
      onEdit={onEdit}
      onDelete={onDelete}
      onDeleteCancel={onDeleteCancel}
      onDeleteConfirm={onDeleteConfirm}
      onCopyMove={onCopyMove}
      onViewUsage={onViewUsage}
      isBusy={false}
      showCreate={false}
      isDeleteConfirming={false}
      {...overrides}
    />,
  );
  return { onEdit, onDelete, onDeleteCancel, onDeleteConfirm, onCopyMove, onViewUsage };
}

afterEach(() => {
  finePointer = true;
  isMobile = false;
  cleanup();
});

const COPY_MOVE_BUTTON = "Copy or move API Key";
const DELETE_BUTTON = "Delete secret API Key";
const EDIT_BUTTON = "Edit secret API Key";
const REVEAL_BUTTON = "Reveal secret API Key";
const CONFIRM_POPOVER_TEST_ID = "secret-delete-confirm-popover";
const CONFIRM_TEST_ID = "secret-delete-confirm";

/** Returns whether the copy/move button is currently disabled. */
function copyMoveDisabled(): boolean {
  return (screen.getByRole("button", { name: COPY_MOVE_BUTTON }) as HTMLButtonElement).disabled;
}

// @covers AC-WORKSPACES-ORG-SECRETS-005.1
describe("Org secret row authority", () => {
  it.each([undefined, false])(
    "requires explicit management permission for org actions (%s)",
    (can_manage) => {
      renderRow({ secret: { ...secret, owner_kind: "org", access_policy: "org", can_manage } });
      expect(screen.getByText("Read only")).toBeDefined();
      expect(screen.getByText("Organization members")).toBeDefined();
      expect(screen.queryByRole("button")).toBeNull();
    },
  );

  it("offers org management and usage without ownership transfer", async () => {
    renderRow({
      secret: { ...secret, owner_kind: "org", access_policy: "admins_only", can_manage: true },
    });
    fireEvent.click(screen.getByRole("button", { name: "Actions for API Key" }));
    const menu = await screen.findByRole("menu");
    expect(within(menu).getByText("Edit secret")).toBeDefined();
    expect(within(menu).getByText("View usage")).toBeDefined();
    expect(within(menu).queryByText("Copy/Move")).toBeNull();
  });
});

describe("SecretListItemRow", () => {
  it("uses a named phone sheet while keeping the original row controls mounted", async () => {
    isMobile = true;
    finePointer = false;
    const { onDeleteCancel } = renderRow({ isDeleteConfirming: true });
    const sheet = screen.getByRole("dialog", { name: DELETE_BUTTON });
    expect(sheet.getAttribute("data-slot")).toBe("drawer-content");
    expect(screen.getByRole("button", { name: COPY_MOVE_BUTTON, hidden: true }).isConnected).toBe(
      true,
    );
    fireEvent.click(within(sheet).getByRole("button", { name: "Cancel" }));
    expect(onDeleteCancel).toHaveBeenCalledTimes(1);
  });
  it("keeps delete trigger target-aware and touch-sized", () => {
    const { onDelete } = renderRow();
    const deleteButton = screen.getByRole("button", { name: DELETE_BUTTON });

    expect(deleteButton.className).toContain("size-7");
    expect(deleteButton.className).toContain("max-md:size-11");
    expect(deleteButton.className).toContain("[@media(pointer:coarse)]:size-11");
    fireEvent.click(deleteButton);

    expect(onDelete).toHaveBeenCalledWith(secret);
  });

  it("anchors fine-pointer confirmation to this row", async () => {
    const { onDeleteConfirm } = renderRow({ isDeleteConfirming: true });
    const popover = screen.getByTestId(CONFIRM_POPOVER_TEST_ID);

    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(within(popover).getByRole("button", { name: DELETE_BUTTON })).not.toBeNull();
    fireEvent.click(within(popover).getByTestId(CONFIRM_TEST_ID));

    await waitFor(() => expect(onDeleteConfirm).toHaveBeenCalledTimes(1));
  });

  it("morphs into inline touch confirmation on coarse pointers", async () => {
    finePointer = false;
    const { onDeleteCancel, onDeleteConfirm } = renderRow({ isDeleteConfirming: true });
    const inline = screen.getByTestId("secret-delete-inline-confirmation");

    expect(screen.queryByTestId(CONFIRM_POPOVER_TEST_ID)).toBeNull();
    expect(screen.queryByRole("button", { name: COPY_MOVE_BUTTON })).toBeNull();
    expect(screen.queryByRole("button", { name: REVEAL_BUTTON })).toBeNull();
    expect(screen.queryByRole("button", { name: EDIT_BUTTON })).toBeNull();
    expect(inline.getAttribute("aria-label")).toBe(DELETE_BUTTON);
    expect(within(inline).getByTestId(CONFIRM_TEST_ID).className).toContain("h-11");
    expect(within(inline).getByTestId(CONFIRM_TEST_ID).className).toContain("min-w-11");

    fireEvent.click(within(inline).getByRole("button", { name: "Cancel" }));
    expect(onDeleteCancel).toHaveBeenCalledTimes(1);
    fireEvent.click(within(inline).getByTestId(CONFIRM_TEST_ID));
    await waitFor(() => expect(onDeleteConfirm).toHaveBeenCalledTimes(1));
  });

  it("runs the copy/move action", () => {
    const { onCopyMove } = renderRow();
    screen.getByRole("button", { name: COPY_MOVE_BUTTON }).click();
    expect(onCopyMove).toHaveBeenCalledWith(secret);
  });

  it("disables copy/move while a create draft is open", () => {
    renderRow({ showCreate: true });
    expect(copyMoveDisabled()).toBe(true);
  });

  it("disables copy/move while a transfer is busy", () => {
    renderRow({ isBusy: true });
    expect(copyMoveDisabled()).toBe(true);
  });

  it("keeps actions on a collaborator's own personal secret", () => {
    renderRow({ secret: { ...secret, can_manage: true } });
    expect(screen.getByRole("button", { name: EDIT_BUTTON })).toBeDefined();
    expect(screen.getByRole("button", { name: REVEAL_BUTTON })).toBeDefined();
    expect(screen.getByRole("button", { name: DELETE_BUTTON })).toBeDefined();
  });

  it("shows Shared rows as read-only without management authority", () => {
    renderRow({
      secret: {
        ...secret,
        owner_kind: "workspace",
        use_policy: "collaborators",
        can_manage: false,
      },
    });
    expect(screen.getByText("Shared")).toBeDefined();
    expect(screen.getByText("Owner and collaborators")).toBeDefined();
    expect(screen.queryByRole("button", { name: COPY_MOVE_BUTTON })).toBeNull();
    expect(screen.queryByRole("button", { name: DELETE_BUTTON })).toBeNull();
  });

  it("replaces copy/move with View usage for a managed Shared row", async () => {
    const { onViewUsage } = renderRow({
      secret: { ...secret, owner_kind: "workspace", can_manage: true },
    });
    const trigger = screen.getByRole("button", { name: "Actions for API Key" });
    fireEvent.keyDown(trigger, { key: "Enter" });
    const menu = await screen.findByRole("menu", { name: "Actions for API Key" });
    expect(within(menu).queryByRole("menuitem", { name: "Copy / Move" })).toBeNull();
    fireEvent.click(within(menu).getByRole("menuitem", { name: "View usage" }));
    await waitFor(() =>
      expect(onViewUsage).toHaveBeenCalledWith(expect.objectContaining({ id: secret.id }), trigger),
    );
  });
});
