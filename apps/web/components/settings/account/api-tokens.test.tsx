import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SettingsSaveProvider } from "@/components/settings/settings-save-provider";
import { SettingsTargetProvider } from "@/components/settings/settings-target-provider";
import { formatDateTime } from "@/lib/i18n/formats";
import { ApiTokens } from "./api-tokens";

const api = vi.hoisted(() => ({
  listTokens: vi.fn(),
  mintToken: vi.fn(),
  mintExternalAgentToken: vi.fn(),
  revokeToken: vi.fn(),
}));
vi.mock("@/lib/api/domains/auth-api", () => api);

const NAME_FIELD = "api-tokens-name";
const SUBMIT_FIELD = "api-tokens-mint-submit";
const RAW_VALUE_FIELD = "api-tokens-raw-value";
const MINT_ERROR_FIELD = "api-tokens-mint-error";
const EXPIRATION_FIELD = "api-tokens-expiration";
const EXPIRATION_SUMMARY_FIELD = "api-tokens-expiration-summary";
const EXPIRATION_DAYS_FIELD = "api-tokens-expiration-days";
const EXPIRATION_ERROR_FIELD = "api-tokens-expiration-error";
const CREATED_AT = "2026-01-01T00:00:00Z";
const TEST_USER = "user";
const EXPIRING_NAME = "Expiring CLI";
const NO_EXPIRATION = "No expiration";
const VALID_UNTIL_REVOKED = "Valid until revoked.";
const ESTIMATED_EXPIRY = "Estimated expiry";

function openDialog() {
  fireEvent.click(screen.getByTestId("api-tokens-create"));
  return screen.getByRole("dialog");
}

async function mint(name: string) {
  fireEvent.change(screen.getByTestId(NAME_FIELD), { target: { value: name } });
  fireEvent.click(screen.getByTestId(SUBMIT_FIELD));
  return screen.findByTestId(RAW_VALUE_FIELD);
}

beforeEach(async () => {
  api.listTokens.mockResolvedValue({ tokens: [] });
  api.mintToken.mockImplementation(async ({ name }: { name: string }) => ({
    token: `dummy-${name}`,
    record: { id: name, user_id: TEST_USER, name, created_at: CREATED_AT },
  }));
  render(
    <SettingsTargetProvider>
      <SettingsSaveProvider>
        <TooltipProvider>
          <ApiTokens />
        </TooltipProvider>
      </SettingsSaveProvider>
    </SettingsTargetProvider>,
  );
  await screen.findByTestId("api-tokens-empty");
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe("API token creation", () => {
  it("shows the first result and closes it with Done", async () => {
    openDialog();
    expect(((await mint("first")) as HTMLInputElement).value).toBe("dummy-first");
    fireEvent.click(screen.getByRole("button", { name: "Done" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("starts a fresh second creation after Done", async () => {
    openDialog();
    await mint("first");
    fireEvent.click(screen.getByRole("button", { name: "Done" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    openDialog();
    expect(screen.queryByTestId(RAW_VALUE_FIELD)).toBeNull();
    expect((screen.getByTestId(NAME_FIELD) as HTMLInputElement).value).toBe("");
    expect(((await mint("second")) as HTMLInputElement).value).toBe("dummy-second");
    expect(api.mintToken).toHaveBeenNthCalledWith(2, { name: "second" });
  });

  it("clears a creation error when Cancel closes the form", async () => {
    api.mintToken.mockRejectedValueOnce(new Error("fixture failure"));
    openDialog();
    fireEvent.change(screen.getByTestId(NAME_FIELD), { target: { value: "failed" } });
    fireEvent.click(screen.getByTestId(SUBMIT_FIELD));
    await screen.findByTestId(MINT_ERROR_FIELD);
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    openDialog();
    expect(screen.queryByTestId(MINT_ERROR_FIELD)).toBeNull();
    expect((screen.getByTestId(NAME_FIELD) as HTMLInputElement).value).toBe("");
  });

  it("starts a new result without the previous copied indication", async () => {
    vi.spyOn(navigator.clipboard, "writeText").mockResolvedValue();
    openDialog();
    await mint("first");
    fireEvent.click(screen.getByTestId("api-tokens-copy"));
    await waitFor(() =>
      expect(
        screen.getByTestId("api-tokens-copy").querySelector(".tabler-icon-check"),
      ).not.toBeNull(),
    );
    fireEvent.click(screen.getByRole("button", { name: "Done" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    openDialog();
    await mint("second");
    expect(screen.getByTestId("api-tokens-copy").querySelector(".tabler-icon-copy")).not.toBeNull();
  });

  it.each(["Cancel", "Close", "Escape"])("clears a dismissed form via %s", async (method) => {
    const dialog = openDialog();
    fireEvent.change(screen.getByTestId(NAME_FIELD), { target: { value: "discard me" } });
    if (method === "Escape") fireEvent.keyDown(document, { key: "Escape" });
    else fireEvent.click(within(dialog).getByRole("button", { name: method }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    openDialog();
    expect((screen.getByTestId(NAME_FIELD) as HTMLInputElement).value).toBe("");
  });
});

async function chooseExpiration(optionName: string) {
  fireEvent.click(screen.getByTestId(EXPIRATION_FIELD));
  fireEvent.click(await screen.findByRole("option", { name: optionName }));
}

// @covers AC-AUTH-AUTH-001.18
// @covers AC-AUTH-AUTH-001.19
describe("personal token expiration", () => {
  it("validates and resets expiration", async () => {
    openDialog();
    expect(screen.getByTestId(EXPIRATION_FIELD).textContent).toContain(NO_EXPIRATION);
    expect(screen.getByTestId(EXPIRATION_SUMMARY_FIELD).textContent).toBe(VALID_UNTIL_REVOKED);
    fireEvent.change(screen.getByTestId(NAME_FIELD), { target: { value: EXPIRING_NAME } });

    await chooseExpiration("Custom days");
    const days = screen.getByTestId(EXPIRATION_DAYS_FIELD) as HTMLInputElement;
    fireEvent.change(days, { target: { value: "0" } });
    const error = screen.getByTestId(EXPIRATION_ERROR_FIELD);
    expect(error.getAttribute("role")).toBe("alert");
    expect(error.textContent).toBe("Enter a whole number from 1 to 365.");
    expect(days.getAttribute("aria-invalid")).toBe("true");
    expect(days.getAttribute("aria-describedby")).toContain(error.id);
    expect(screen.getByTestId(SUBMIT_FIELD).hasAttribute("disabled")).toBe(true);
    fireEvent.click(screen.getByTestId(SUBMIT_FIELD));
    expect(api.mintToken).not.toHaveBeenCalled();

    fireEvent.change(days, { target: { value: "14" } });
    expect(screen.queryByTestId(EXPIRATION_ERROR_FIELD)).toBeNull();
    expect(days.getAttribute("aria-invalid")).toBe("false");
    expect(screen.getByTestId(EXPIRATION_SUMMARY_FIELD).textContent).toContain(ESTIMATED_EXPIRY);
    expect(screen.getByTestId(SUBMIT_FIELD).hasAttribute("disabled")).toBe(false);

    api.mintToken.mockRejectedValueOnce(new Error("temporary failure"));
    fireEvent.click(screen.getByTestId(SUBMIT_FIELD));
    expect(await screen.findByTestId(MINT_ERROR_FIELD)).not.toBeNull();
    expect((screen.getByTestId(NAME_FIELD) as HTMLInputElement).value).toBe(EXPIRING_NAME);
    expect(screen.getByTestId(EXPIRATION_FIELD).textContent).toContain("Custom days");
    expect((screen.getByTestId(EXPIRATION_DAYS_FIELD) as HTMLInputElement).value).toBe("14");

    const savedExpiry = "2026-02-01T10:00:00Z";
    api.mintToken.mockResolvedValueOnce({
      token: "dummy-expiring",
      record: {
        id: "expiring",
        user_id: TEST_USER,
        name: EXPIRING_NAME,
        created_at: CREATED_AT,
        expires_at: savedExpiry,
      },
    });
    fireEvent.click(screen.getByTestId(SUBMIT_FIELD));
    await screen.findByTestId(RAW_VALUE_FIELD);
    expect(api.mintToken).toHaveBeenLastCalledWith({ name: EXPIRING_NAME, ttl_hours: 336 });
    expect(screen.getByTestId("api-tokens-result-expiration").textContent).toContain(
      formatDateTime(savedExpiry),
    );
    expect(screen.getByTestId("api-tokens-result-expiration").textContent).toContain("Expires");

    fireEvent.click(screen.getByRole("button", { name: "Done" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    openDialog();
    expect(screen.getByTestId(EXPIRATION_FIELD).textContent).toContain(NO_EXPIRATION);
    expect(screen.queryByTestId(EXPIRATION_DAYS_FIELD)).toBeNull();
    expect(screen.getByTestId(EXPIRATION_SUMMARY_FIELD).textContent).toBe(VALID_UNTIL_REVOKED);
    expect((screen.getByTestId(NAME_FIELD) as HTMLInputElement).value).toBe("");
  });
});

// @covers AC-AUTH-AUTH-001.18
describe("personal token list expiration", () => {
  it("shows saved expiration and No expiration on personal token rows", async () => {
    cleanup();
    api.listTokens.mockResolvedValue({
      tokens: [
        {
          id: "unlimited",
          user_id: TEST_USER,
          name: "Unlimited CLI",
          kind: "personal_access",
          created_at: CREATED_AT,
          expires_at: null,
        },
        {
          id: "finite",
          user_id: TEST_USER,
          name: "Finite CLI",
          kind: "personal_access",
          created_at: CREATED_AT,
          expires_at: "2026-02-01T10:00:00Z",
        },
      ],
    });
    render(
      <SettingsTargetProvider>
        <SettingsSaveProvider>
          <TooltipProvider>
            <ApiTokens />
          </TooltipProvider>
        </SettingsSaveProvider>
      </SettingsTargetProvider>,
    );
    const rows = await screen.findAllByTestId("api-tokens-row");
    const unlimited = rows.find((row) => row.textContent?.includes("Unlimited CLI"));
    const finite = rows.find((row) => row.textContent?.includes("Finite CLI"));
    expect(unlimited?.querySelector('[data-testid="api-tokens-row-expiration"]')?.textContent).toBe(
      NO_EXPIRATION,
    );
    expect(
      finite?.querySelector('[data-testid="api-tokens-row-expiration"]')?.textContent,
    ).toContain(formatDateTime("2026-02-01T10:00:00Z"));
  });
});
