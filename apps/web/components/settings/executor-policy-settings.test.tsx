import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import type { ExecutorPolicy } from "@/lib/api/domains/executor-policy-api";
import { ExecutorPolicySettings } from "./executor-policy-settings";
import { SettingsSaveProvider } from "./settings-save-provider";

const mutateAsync = vi.fn();
let status: ExecutorPolicy["status"];
vi.mock("@/hooks/domains/system/use-executor-policy", () => ({
  useExecutorPolicy: () => ({
    policy: {
      data: { revision: 3, types: ["ssh"], disabled: [], locked: [], effective: {}, status },
    },
    save: { mutateAsync, isPending: false },
  }),
}));

afterEach(cleanup);

it("retries an uncertain save with the selected restrictions", async () => {
  status = "active";
  mutateAsync.mockRejectedValueOnce(new Error("storage unavailable")).mockResolvedValueOnce({});
  const editor = () => (
    <StateProvider>
      <SettingsSaveProvider>
        <ExecutorPolicySettings />
      </SettingsSaveProvider>
    </StateProvider>
  );
  const view = render(editor());
  fireEvent.click(screen.getByRole("switch"));
  fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
  await waitFor(() => expect(mutateAsync).toHaveBeenCalledTimes(1));
  status = "unavailable";
  view.rerender(editor());
  fireEvent.click(screen.getByRole("button", { name: "Retry cleanup" }));
  await waitFor(() =>
    expect(mutateAsync).toHaveBeenNthCalledWith(2, { revision: 3, disabled: ["ssh"] }),
  );
});
