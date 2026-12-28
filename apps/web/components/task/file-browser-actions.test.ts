import { beforeEach, describe, expect, it, vi } from "vitest";
import type { FileContentResponse, OpenFileTab } from "@/lib/types/backend";
import type { fetchAndOpenFile as FetchAndOpenFile } from "./file-browser-actions";

const getWebSocketClientMock = vi.fn(() => ({}));
const requestFileContentMock = vi.fn();

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => getWebSocketClientMock(),
}));

vi.mock("@/lib/ws/workspace-files", () => ({
  requestFileTree: vi.fn(),
  requestFileContent: (...args: unknown[]) => requestFileContentMock(...args),
}));

let fetchAndOpenFile: typeof FetchAndOpenFile;
const SESSION_ID = "session-1";
const FILE_PATH = "src/example.ts";
const REPO = "frontend";

beforeEach(async () => {
  vi.resetModules();
  getWebSocketClientMock.mockReset().mockReturnValue({});
  requestFileContentMock.mockReset();
  ({ fetchAndOpenFile } = await import("./file-browser-actions"));
});

function defer<T>() {
  let resolve: (value: T) => void = () => {};
  let reject: (reason?: unknown) => void = () => {};
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function response(content = "export const value = 1;"): FileContentResponse {
  return {
    path: FILE_PATH,
    content,
    is_binary: false,
    resolved_path: "target.ts",
  } as FileContentResponse;
}

describe("fetchAndOpenFile", () => {
  it("opens the requested repo-scoped file when the request is current", async () => {
    requestFileContentMock.mockResolvedValueOnce(response());
    const onOpenFile = vi.fn<(tab: OpenFileTab) => void>();
    const toast = vi.fn();

    await fetchAndOpenFile(SESSION_ID, FILE_PATH, onOpenFile, toast, { repo: REPO });

    expect(requestFileContentMock).toHaveBeenCalledWith(
      expect.anything(),
      SESSION_ID,
      FILE_PATH,
      REPO,
    );
    expect(onOpenFile).toHaveBeenCalledWith(
      expect.objectContaining({
        path: FILE_PATH,
        name: "example.ts",
        repo: REPO,
        content: "export const value = 1;",
        isDirty: false,
        resolvedPath: "target.ts",
      }),
    );
    expect(toast).not.toHaveBeenCalled();
  });

  it("does not open a stale file after the request is aborted", async () => {
    const pending = defer<FileContentResponse>();
    requestFileContentMock.mockReturnValueOnce(pending.promise);
    const onOpenFile = vi.fn();
    const toast = vi.fn();
    const controller = new AbortController();

    const opening = fetchAndOpenFile(SESSION_ID, FILE_PATH, onOpenFile, toast, {
      repo: REPO,
      signal: controller.signal,
    });
    expect(requestFileContentMock).toHaveBeenCalledTimes(1);

    controller.abort();
    pending.resolve(response("stale"));
    await opening;

    expect(onOpenFile).not.toHaveBeenCalled();
    expect(toast).not.toHaveBeenCalled();
  });
});

it("opens an STL selection without reading bytes through the text API", async () => {
  const open = vi.fn();
  const toast = vi.fn();
  await fetchAndOpenFile(SESSION_ID, "external-model.stl", open, toast, { repo: REPO });
  expect(requestFileContentMock).not.toHaveBeenCalled();
  expect(open).toHaveBeenCalledWith(
    expect.objectContaining({
      path: "external-model.stl",
      repo: REPO,
      previewOnly: true,
      content: "",
    }),
  );
  expect(toast).not.toHaveBeenCalled();
});

it("opens CSV in the editor when readable and uses its installed viewer after a failed read", async () => {
  const { pluginRegistry } = await import("@/lib/plugins/registry");
  pluginRegistry.setDeclaredFileViewers("csv", [
    { id: "csv", title: "CSV viewer", extensions: ["csv"] },
  ]);
  pluginRegistry.forPlugin("csv").registerFileViewer({ id: "csv", Component: () => null });
  pluginRegistry.markPluginReady("csv", 1);

  const open = vi.fn();
  const toast = vi.fn();
  const tooLarge = new Error("file too large");
  requestFileContentMock.mockResolvedValueOnce(response("name,count"));
  await fetchAndOpenFile(SESSION_ID, "data.csv", open, toast, { repo: REPO });
  expect(open).toHaveBeenLastCalledWith(expect.objectContaining({ content: "name,count" }));

  requestFileContentMock.mockRejectedValueOnce(tooLarge);
  await fetchAndOpenFile(SESSION_ID, "data.csv", open, toast, { repo: REPO });
  expect(open).toHaveBeenLastCalledWith(
    expect.objectContaining({ path: "data.csv", repo: REPO, previewOnly: true }),
  );
  expect(toast).not.toHaveBeenCalled();

  const pending = defer<FileContentResponse>();
  const controller = new AbortController();
  open.mockClear();
  requestFileContentMock.mockReturnValueOnce(pending.promise);
  const opening = fetchAndOpenFile(SESSION_ID, "data.csv", open, toast, {
    repo: REPO,
    signal: controller.signal,
  });
  controller.abort();
  pending.reject(tooLarge);
  await opening;
  expect(open).not.toHaveBeenCalled();
  expect(toast).not.toHaveBeenCalled();

  pluginRegistry.unregisterPlugin("csv");
  open.mockClear();
  requestFileContentMock.mockRejectedValueOnce(tooLarge);
  await fetchAndOpenFile(SESSION_ID, "data.csv", open, toast, { repo: REPO });
  expect(open).not.toHaveBeenCalled();
  expect(toast).toHaveBeenCalledWith(expect.objectContaining({ description: tooLarge.message }));
});

it("opens a file above the read limit as a read-only state with its size", async () => {
  const { WebSocketRequestError } = await import("@/lib/ws/request-error");
  requestFileContentMock.mockRejectedValueOnce(
    new WebSocketRequestError("any wording", "VALIDATION_ERROR", {
      reason: "file_too_large",
      size: 32212254720,
    }),
  );
  const onOpenFile = vi.fn<(tab: OpenFileTab) => void>();
  const toast = vi.fn();

  await fetchAndOpenFile(SESSION_ID, "backups/prod.dump", onOpenFile, toast, { repo: REPO });

  expect(onOpenFile).toHaveBeenCalledExactlyOnceWith(
    expect.objectContaining({
      path: "backups/prod.dump",
      repo: REPO,
      content: "",
      isDirty: false,
      tooLarge: { size: 32212254720 },
    }),
  );
  expect(toast).not.toHaveBeenCalled();
});
