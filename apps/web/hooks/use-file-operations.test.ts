import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import { WebSocketRequestError } from "@/lib/ws/request-error";

const checkMock = vi.fn();
const triggerUrlDownloadMock = vi.fn();
const triggerBlobDownloadMock = vi.fn();
const requestFileContentMock = vi.fn();

vi.mock("@/lib/api/domains/workspace-file-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/workspace-file-api")>()),
  checkWorkspaceFileDownload: (...args: unknown[]) => checkMock(...args),
}));
vi.mock("@/lib/utils/file-download", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/utils/file-download")>()),
  triggerUrlDownload: (...args: unknown[]) => triggerUrlDownloadMock(...args),
  triggerBlobDownload: (...args: unknown[]) => triggerBlobDownloadMock(...args),
}));
vi.mock("@/lib/ws/workspace-files", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/ws/workspace-files")>()),
  requestFileContent: (...args: unknown[]) => requestFileContentMock(...args),
}));
vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({ request: vi.fn() }),
}));

import { downloadWorkspaceFile } from "./use-file-operations";

const UNSUPPORTED_HELPER = new ApiError("unsupported", 501, null);

beforeEach(() => {
  checkMock.mockReset();
  triggerUrlDownloadMock.mockReset();
  triggerBlobDownloadMock.mockReset();
  requestFileContentMock.mockReset();
});

describe("downloadWorkspaceFile", () => {
  it("hands the selected repository's file to the browser once it can start", async () => {
    checkMock.mockResolvedValueOnce({ version: null });

    await expect(downloadWorkspaceFile("sess-1", "backups/prod.dump", "second-repo")).resolves.toBe(
      "started",
    );

    expect(checkMock).toHaveBeenCalledWith("sess-1", "backups/prod.dump", "second-repo");
    expect(triggerUrlDownloadMock).toHaveBeenCalledWith(
      expect.stringContaining(
        "/api/v1/task-sessions/sess-1/workspace/files/content?path=backups%2Fprod.dump&repo=second-repo",
      ),
      "prod.dump",
    );
  });

  it("pins the checked version in the URL the browser downloads", async () => {
    checkMock.mockResolvedValueOnce({ version: '"v1"' });

    await downloadWorkspaceFile("sess-1", "backups/prod.dump");

    expect(triggerUrlDownloadMock).toHaveBeenCalledWith(
      expect.stringContaining("version=%22v1%22"),
      "prod.dump",
    );
  });

  it("saves nothing when the download cannot start", async () => {
    checkMock.mockRejectedValueOnce(new ApiError("gone", 404, null));

    await expect(downloadWorkspaceFile("sess-1", "gone.dump")).resolves.toBe("failed");

    expect(triggerUrlDownloadMock).not.toHaveBeenCalled();
    expect(requestFileContentMock).not.toHaveBeenCalled();
  });

  it("reads the file through the bounded path when the helper predates the download route", async () => {
    checkMock.mockRejectedValueOnce(UNSUPPORTED_HELPER);
    requestFileContentMock.mockResolvedValueOnce({
      content: "# Notes",
      is_binary: false,
    });

    await expect(downloadWorkspaceFile("sess-1", "notes/todo.md")).resolves.toBe("read");

    expect(triggerBlobDownloadMock).toHaveBeenCalledWith(expect.any(Blob), "todo.md");
    expect(triggerUrlDownloadMock).not.toHaveBeenCalled();
  });

  it("reports that the helper needs an update when an over-limit file meets a predating helper", async () => {
    checkMock.mockRejectedValueOnce(UNSUPPORTED_HELPER);
    requestFileContentMock.mockRejectedValueOnce(
      new WebSocketRequestError("file too large", "VALIDATION_ERROR", {
        reason: "file_too_large",
        size: 20_000_000,
      }),
    );

    await expect(downloadWorkspaceFile("sess-1", "big.dump")).resolves.toBe("too-large");

    expect(triggerBlobDownloadMock).not.toHaveBeenCalled();
  });
});
