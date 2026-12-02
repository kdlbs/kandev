import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { clearNavigationBlockerForTests } from "@/lib/routing/navigation-guard";
import type {
  ProviderAccountLimit,
  ProviderLimit,
  UpdateProviderLimitRequest,
} from "@/lib/api/domains/provider-limits-api";
import { SettingsSaveProvider, useSettingsSaveCoordinator } from "./settings-save-provider";
import { ProviderLimitsCard } from "./provider-limits-card";

const api = vi.hoisted(() => ({
  listProviderLimits: vi.fn(),
  updateProviderLimit: vi.fn(),
}));
const feature = vi.hoisted(() => ({ enabled: true }));

vi.mock("@/lib/api/domains/provider-limits-api", () => api);
vi.mock("@/hooks/domains/features/use-feature", () => ({ useFeature: () => feature.enabled }));

const ACCOUNT: ProviderAccountLimit = {
  account_id: "opencode-zen",
  account_kind: "opencode_zen",
  profiles: [{ id: "p1", name: "Zen free", tier: "free", model: "big-pickle" }],
  overrides: { tiers: {} },
  tiers: {
    free: {
      defaults: {},
      learned: {},
      override: {},
      effective: {
        requests_per_day: 200,
        scopes: [{ id: "group:zen", kind: "group", models: ["big-pickle"], requests_per_day: 500 }],
      },
      usage: {
        active_turns: 1,
        requests_minute: 2,
        requests_day: 40,
        scopes: { "group:zen": 120 },
      },
    },
  },
};

function providerLimit(): ProviderLimit {
  return { provider: "opencode", profile_count: 1, model_scoped: true, accounts: [ACCOUNT] };
}

function DirtyObserver() {
  const coordinator = useSettingsSaveCoordinator();
  return <output data-testid="observed-dirty">{String(coordinator.hasDirty)}</output>;
}

async function mountCard() {
  render(
    <SettingsSaveProvider>
      <ProviderLimitsCard />
      <DirtyObserver />
    </SettingsSaveProvider>,
  );
  await screen.findByTestId("provider-limit-opencode");
}

function expectDirty(value: boolean) {
  expect(screen.getByTestId("observed-dirty").textContent).toBe(String(value));
}

function input(id: string) {
  return document.getElementById(id) as HTMLInputElement;
}

beforeEach(() => {
  feature.enabled = true;
  api.listProviderLimits.mockResolvedValue({ providers: [providerLimit()] });
  api.updateProviderLimit.mockImplementation(
    async (provider: string, _request: UpdateProviderLimitRequest) => ({
      ...providerLimit(),
      provider,
    }),
  );
});

afterEach(() => {
  cleanup();
  clearNavigationBlockerForTests();
  vi.clearAllMocks();
});

describe("provider limits card", () => {
  it("renders nothing while the feature is off", () => {
    feature.enabled = false;
    render(
      <SettingsSaveProvider>
        <ProviderLimitsCard />
      </SettingsSaveProvider>,
    );
    expect(screen.queryByTestId("provider-limits-card")).toBeNull();
    expect(api.listProviderLimits).not.toHaveBeenCalled();
  });

  it("shows each account's effective limits and counted usage read-only", async () => {
    await mountCard();
    const tier = screen.getByTestId("provider-account-opencode-zen-free");
    expect(tier.textContent).toContain("200");
    expect(tier.textContent).toContain("big-pickle: 120 / 500");
    expect(screen.queryByRole("spinbutton")).toBeNull();
  });

  it("saves the provider block through the shared save and discards with the shared reset", async () => {
    await mountCard();
    expectDirty(false);
    fireEvent.change(input("provider-limit-block-opencode"), {
      target: { value: "2026-12-01T10:00" },
    });
    expectDirty(true);
    expect(api.updateProviderLimit).not.toHaveBeenCalled();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    });
    await waitFor(() => expectDirty(false));
    expect(api.updateProviderLimit).toHaveBeenCalledTimes(1);
    const [provider, request] = api.updateProviderLimit.mock.calls[0];
    expect(provider).toBe("opencode");
    expect(request.account_id).toBeUndefined();
    expect(request.monthly_reset_at).toBeNull();
    expect(request.block_until).toBe(new Date("2026-12-01T10:00").toISOString());

    fireEvent.change(input("provider-limit-block-opencode"), { target: { value: "" } });
    expectDirty(true);
    fireEvent.click(screen.getByRole("button", { name: "Reset" }));
    await waitFor(() => expectDirty(false));
    expect(input("provider-limit-block-opencode").value).toBe("2026-12-01T10:00");
  });

  it("keeps a failed save dirty", async () => {
    api.updateProviderLimit.mockRejectedValueOnce(new Error("rejected"));
    await mountCard();
    fireEvent.change(input("provider-limit-monthly-opencode"), {
      target: { value: "2026-12-05T09:00" },
    });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    });
    await waitFor(() => expect(api.updateProviderLimit).toHaveBeenCalledTimes(1));
    expectDirty(true);
  });
});

describe("provider limits card other profiles", () => {
  it("labels the profile bucket and shows no reset or block fields for it", async () => {
    api.listProviderLimits.mockResolvedValue({
      providers: [
        {
          provider: "profile",
          profile_count: 1,
          model_scoped: false,
          accounts: [
            {
              account_id: "profile:auto",
              account_kind: "profile",
              profiles: [{ id: "auto", name: "Auto", tier: "paid" }],
              overrides: { tiers: {} },
              tiers: {},
            },
          ],
        },
        providerLimit(),
      ],
    });
    render(
      <SettingsSaveProvider>
        <ProviderLimitsCard />
      </SettingsSaveProvider>,
    );
    const row = await screen.findByTestId("provider-limit-profile");
    expect(row.textContent).toContain("Other profiles");
    expect(row.textContent).not.toContain("profile:auto");
    expect(screen.getByTestId("provider-account-profile:auto").textContent).toContain("Auto");
    expect(document.getElementById("provider-limit-block-profile")).toBeNull();
    expect(document.getElementById("provider-limit-monthly-profile")).toBeNull();
    const rows = screen.getAllByTestId(/^provider-limit-(opencode|profile)$/);
    expect(rows.map((element) => element.dataset.testid)).toEqual([
      "provider-limit-opencode",
      "provider-limit-profile",
    ]);
  });
});

describe("provider limits card unnamed profile", () => {
  it("titles a profile account without a name by a translated label", async () => {
    api.listProviderLimits.mockResolvedValue({
      providers: [
        {
          provider: "profile",
          profile_count: 1,
          model_scoped: false,
          accounts: [
            {
              account_id: "profile:7478bafe",
              account_kind: "profile",
              profiles: [{ id: "7478bafe", name: "", tier: "subscription" }],
              overrides: { tiers: {} },
              tiers: {},
            },
          ],
        },
      ],
    });
    render(
      <SettingsSaveProvider>
        <ProviderLimitsCard />
      </SettingsSaveProvider>,
    );
    const account = await screen.findByTestId("provider-account-profile:7478bafe");
    expect(account.textContent).toContain("Unnamed profile");
    expect(account.textContent).not.toContain("profile:7478bafe");
  });
});
