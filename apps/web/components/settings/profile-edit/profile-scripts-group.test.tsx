import { render, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { ScriptPlaceholder } from "@/lib/api/domains/settings-api";

const { fetchDefaultScripts } = vi.hoisted(() => ({ fetchDefaultScripts: vi.fn() }));

vi.mock("@/lib/api/domains/executor-api", () => ({ fetchDefaultScripts }));

import { ProfileScriptsGroup } from "./profile-scripts-group";

describe("ProfileScriptsGroup", () => {
  it("requests the default script for the configured SSH shell", async () => {
    fetchDefaultScripts.mockResolvedValue({
      prepare_script: "Write-Output ready",
      cleanup_script: "",
    });
    render(
      <ProfileScriptsGroup
        executorType="ssh"
        shell="powershell"
        profileId="profile-1"
        scripts={{
          isRemote: true,
          prepareDescription: "",
          prepareValue: "",
          prepareBaseline: "",
          onPrepareChange: vi.fn(),
          cleanupValue: "",
          cleanupBaseline: "",
          onCleanupChange: vi.fn(),
          placeholders: [] as ScriptPlaceholder[],
        }}
      />,
    );

    await waitFor(() => expect(fetchDefaultScripts).toHaveBeenCalledWith("ssh", "powershell"));
  });
});
