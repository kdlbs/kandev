import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { useSettingsSaveContributor } from "@/components/settings/settings-save-provider";
import { createSentryInstance, updateSentryInstance } from "@/lib/api/domains/sentry-api";
import { SentryInstanceForm } from "./sentry-instance-form";
import type { SentryConfig } from "@/lib/types/sentry";

vi.mock("@/components/settings/settings-save-provider", () => ({
  useSettingsSaveContributor: vi.fn(),
}));
vi.mock("@/components/toast-provider", () => ({ useToast: () => ({ toast: vi.fn() }) }));
vi.mock("@/lib/api/domains/sentry-api", () => ({
  createSentryInstance: vi.fn(),
  updateSentryInstance: vi.fn(),
}));
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});
const saved: SentryConfig = {
  id: "one",
  workspaceId: "ws",
  name: "Production",
  url: "https://sentry.example",
  authMethod: "auth_token",
  hasSecret: true,
  lastOk: true,
  createdAt: "",
  updatedAt: "",
};
for (const instance of [null, saved]) {
  it(`retains a ${instance ? "saved" : "new"} Sentry draft and Cancel after authority is revoked`, async () => {
    const onCancel = vi.fn();
    const form = (canManage: boolean) => (
      <TooltipProvider>
        <SentryInstanceForm
          canManage={canManage}
          workspaceId="ws"
          instance={instance}
          idPrefix="authority"
          onSaved={vi.fn()}
          onCancel={onCancel}
        />
      </TooltipProvider>
    );
    const view = render(form(true));
    fireEvent.change(screen.getByTestId("authority-name-input"), { target: { value: "My draft" } });
    fireEvent.change(screen.getByTestId("authority-secret-input"), {
      target: { value: "new-token" },
    });
    expect(vi.mocked(useSettingsSaveContributor).mock.lastCall?.[0].canSave).toBe(true);
    view.rerender(form(false));
    const contributor = vi.mocked(useSettingsSaveContributor).mock.lastCall![0];
    expect(contributor.isDirty).toBe(false);
    expect(contributor.canSave).toBe(false);
    await contributor.save(contributor.revision);
    expect(createSentryInstance).not.toHaveBeenCalled();
    expect(updateSentryInstance).not.toHaveBeenCalled();
    expect(screen.getByTestId("authority-name-input")).toHaveProperty("value", "My draft");
    expect(screen.getByTestId("authority-name-input")).toHaveProperty("disabled", true);
    expect(screen.getByTestId("authority-test-button")).toHaveProperty("disabled", true);
    fireEvent.click(screen.getByTestId("authority-cancel-button"));
    expect(onCancel).toHaveBeenCalledTimes(1);
  });
}
