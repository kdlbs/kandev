import { beforeEach, describe, expect, it, vi } from "vitest";

const checkMock = vi.fn();
const triggerUrlDownloadMock = vi.fn();

vi.mock("@/lib/api/domains/workspace-file-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/workspace-file-api")>()),
  checkWorkspaceFileDownload: (...args: unknown[]) => checkMock(...args),
}));
vi.mock("@/lib/utils/file-download", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/utils/file-download")>()),
  triggerUrlDownload: (...args: unknown[]) => triggerUrlDownloadMock(...args),
}));

import { downloadWorkspaceFile } from "./use-file-operations";

beforeEach(() => {
  checkMock.mockReset();
  triggerUrlDownloadMock.mockReset();
});

describe("downloadWorkspaceFile", () => {
  it("hands the selected repository's file to the browser once it can start", async () => {
    checkMock.mockResolvedValueOnce(undefined);

    await expect(downloadWorkspaceFile("sess-1", "backups/prod.dump", "second-repo")).resolves.toBe(
      true,
    );

    expect(checkMock).toHaveBeenCalledWith("sess-1", "backups/prod.dump", "second-repo");
    expect(triggerUrlDownloadMock).toHaveBeenCalledWith(
      expect.stringContaining(
        "/api/v1/task-sessions/sess-1/workspace/files/content?path=backups%2Fprod.dump&repo=second-repo",
      ),
      "prod.dump",
    );
  });

  it("saves nothing when the download cannot start", async () => {
    checkMock.mockRejectedValueOnce(new Error("missing"));

    await expect(downloadWorkspaceFile("sess-1", "gone.dump")).resolves.toBe(false);

    expect(triggerUrlDownloadMock).not.toHaveBeenCalled();
  });
});
