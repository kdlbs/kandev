import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import Link from "@/components/routing/app-link";
import { SettingsSaveProvider } from "../settings-save-provider";
import { clearNavigationBlockerForTests } from "@/lib/routing/navigation-guard";
import { ApiError } from "@/lib/api/client";
import { WorkspaceProfileCredentials } from "./workspace-profile-credentials";

const FLOATING_SAVE = "settings-floating-save";
const SAVE_CHANGES = "Save changes";

const api = vi.hoisted(() => ({ list: vi.fn(), patch: vi.fn(), secrets: vi.fn() }));
vi.mock("@/lib/api/domains/workspace-profile-bindings-api", () => ({
  listWorkspaceProfileBindings: api.list,
  patchWorkspaceProfileBindings: api.patch,
}));
vi.mock("@/lib/api/domains/secrets-api", () => ({ listSecrets: api.secrets }));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (state: unknown) => unknown) => select({ auth: { mode: "disabled" } }),
}));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFinePointer: true }),
}));
vi.mock("@/components/combobox", () => ({
  Combobox: ({
    options,
    value,
    onValueChange,
    ariaLabel,
    disabled,
  }: {
    options: { value: string; label: string }[];
    value: string;
    onValueChange: (value: string) => void;
    ariaLabel: string;
    disabled: boolean;
  }) => (
    <select
      aria-label={ariaLabel}
      value={value}
      disabled={disabled}
      onChange={(event) => onValueChange(event.target.value)}
    >
      <option value="">Not configured</option>
      {options.map((option) => (
        <option key={option.value} value={option.value}>
          {option.label}
        </option>
      ))}
    </select>
  ),
}));
const slot = {
  slot_id: "slot",
  profile_kind: "agent",
  profile_id: "profile",
  profile_name: "Agent",
  key: "TOKEN",
  revision: 1,
  secret_id: "a",
  state: "bound",
  can_manage: true,
};
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  clearNavigationBlockerForTests();
});
function open() {
  return render(
    <SettingsSaveProvider>
      <WorkspaceProfileCredentials workspaceId="ws" />
      <Link href="/settings/other">Other settings</Link>
    </SettingsSaveProvider>,
  );
}
it("registers a draft with shared navigation, preserves failed saves, and discards explicitly", async () => {
  api.list.mockResolvedValue({ slots: [slot] });
  api.secrets.mockResolvedValue([
    { id: "b", name: "Shared token", owner_kind: "workspace", workspace_id: "ws", has_value: true },
  ]);
  api.patch.mockRejectedValue(new ApiError("conflict", 409, { slot_id: "slot" }));
  open();
  const picker = await screen.findByRole("combobox");
  await waitFor(() => expect((picker as HTMLSelectElement).disabled).toBe(false));
  fireEvent.change(picker, { target: { value: "b" } });
  fireEvent.click(screen.getByRole("link", { name: "Other settings" }));
  expect(await screen.findByRole("button", { name: "Save and leave" })).toBeTruthy();
  await act(async () => fireEvent.click(screen.getByRole("button", { name: "Save and leave" })));
  expect(api.patch).toHaveBeenCalledTimes(1);
  expect((picker as HTMLSelectElement).value).toBe("b");
  expect(screen.getByRole("button", { name: "Save and leave" })).toBeTruthy();
  await act(async () => fireEvent.click(screen.getByRole("button", { name: "Discard and leave" })));
  expect((picker as HTMLSelectElement).value).toBe("a");
});
it("renders server availability independently from catalog metadata and supports older Map implementations", async () => {
  api.list.mockResolvedValue({
    slots: [
      { ...slot, can_manage: false, secret_id: undefined, state: "unbound" },
      { ...slot, slot_id: "missing-metadata" },
    ],
  });
  api.secrets.mockResolvedValue([]);
  const groupBy = Map.groupBy;
  Map.groupBy = undefined as unknown as typeof Map.groupBy;
  try {
    open();
    expect(await screen.findByText("Not configured", { selector: "span" })).toBeTruthy();
    const picker = (await screen.findByRole("combobox")) as HTMLSelectElement;
    expect(await screen.findByRole("link", { name: /No eligible credentials/ })).toBeTruthy();
    expect(picker.textContent).toContain("Configured");
    expect(picker.disabled).toBe(true);
    expect(screen.queryByText("Unavailable credential")).toBeNull();
  } finally {
    Map.groupBy = groupBy;
  }
});

it("marks and focuses the authorized input that blocks an atomic save", async () => {
  api.list.mockResolvedValue({ slots: [slot, { ...slot, slot_id: "second", key: "SECOND" }] });
  api.secrets.mockResolvedValue([
    { id: "b", name: "Shared token", owner_kind: "workspace", workspace_id: "ws", has_value: true },
  ]);
  api.patch.mockRejectedValue(new ApiError("unavailable", 400, { slot_id: "second" }));
  open();
  const pickers = await screen.findAllByRole("combobox");
  await waitFor(() => expect((pickers[0] as HTMLSelectElement).disabled).toBe(false));
  for (const picker of pickers) fireEvent.change(picker, { target: { value: "b" } });
  await act(async () =>
    fireEvent.click(
      within(screen.getByTestId(FLOATING_SAVE)).getByRole("button", {
        name: SAVE_CHANGES,
      }),
    ),
  );
  const invalid = document.querySelectorAll('[aria-invalid="true"]');
  expect(invalid).toHaveLength(1);
  expect(invalid[0].getAttribute("aria-label")).toBe("Choose credential for SECOND");
  expect(document.activeElement).toBe(invalid[0]);
  expect(pickers.map((picker) => (picker as HTMLSelectElement).value)).toEqual(["b", "b"]);
});

it("disables Reload while an unbind saves after a catalog failure", async () => {
  const acknowledged = { ...slot, secret_id: undefined, state: "unbound", revision: 2 };
  api.list.mockResolvedValueOnce({ slots: [slot] }).mockResolvedValue({ slots: [acknowledged] });
  api.secrets.mockRejectedValueOnce(new ApiError("catalog failed", 500, {})).mockResolvedValue([]);
  let acknowledge!: (response: unknown) => void;
  api.patch.mockReturnValue(
    new Promise((resolve) => {
      acknowledge = resolve;
    }),
  );
  open();
  const reload = await screen.findByRole("button", { name: "Reload and review" });
  fireEvent.click(screen.getByRole("button", { name: "Remove" }));
  fireEvent.click(
    within(screen.getByTestId(FLOATING_SAVE)).getByRole("button", {
      name: SAVE_CHANGES,
    }),
  );
  try {
    await waitFor(() => expect(api.patch).toHaveBeenCalledTimes(1));
    expect((reload as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(reload);
    expect(api.list).toHaveBeenCalledTimes(1);
  } finally {
    await act(async () => acknowledge({ slots: [acknowledged] }));
  }
});

it("retries a conflict after reloading with the fresh revision and preserved choice", async () => {
  const refreshed = { ...slot, revision: 2 };
  const acknowledged = { ...slot, revision: 3, secret_id: "b" };
  api.list
    .mockResolvedValueOnce({ slots: [slot] })
    .mockResolvedValueOnce({ slots: [refreshed] })
    .mockResolvedValue({ slots: [acknowledged] });
  api.secrets.mockResolvedValue([
    { id: "b", name: "Shared token", owner_kind: "workspace", workspace_id: "ws", has_value: true },
  ]);
  api.patch
    .mockRejectedValueOnce(new ApiError("conflict", 409, { slot_id: "slot" }))
    .mockResolvedValue({ slots: [acknowledged] });
  open();
  const picker = await screen.findByRole("combobox");
  await waitFor(() => expect((picker as HTMLSelectElement).disabled).toBe(false));
  fireEvent.change(picker, { target: { value: "b" } });
  await act(async () =>
    fireEvent.click(
      within(screen.getByTestId(FLOATING_SAVE)).getByRole("button", {
        name: SAVE_CHANGES,
      }),
    ),
  );
  expect(screen.getByRole("button", { name: "Retry save" })).toBeTruthy();
  await act(async () => fireEvent.click(screen.getByRole("button", { name: "Reload and review" })));
  expect((picker as HTMLSelectElement).value).toBe("b");
  const retry = within(screen.getByTestId(FLOATING_SAVE)).getByRole("button", {
    name: "Retry save",
  }) as HTMLButtonElement;
  expect(retry.disabled).toBe(false);
  await act(async () => fireEvent.click(retry));
  expect(api.patch).toHaveBeenLastCalledWith("ws", [
    expect.objectContaining({ slot_id: "slot", secret_id: "b", expected_revision: 2 }),
  ]);
  expect((picker as HTMLSelectElement).value).toBe("b");
  expect(screen.getByTestId(FLOATING_SAVE).getAttribute("data-status")).toBe("saved");
});
