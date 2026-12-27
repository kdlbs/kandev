import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import type { BackendContext } from "../fixtures/backend";
import { readContinuityWorkspaceBinding } from "./remote-continuity-restart-database";

export const CONTINUITY_WORKSPACE_FILE = "luna-original.txt";
export const CONTINUITY_WORKSPACE_CONTENT = "preserved workspace bytes\n";

export type RetainedWorkspaceFixtureIdentity = {
  taskId: string;
  environmentId: string;
  executorId: string;
  profileId: string;
  spriteName: string;
  workspacePath: string;
  originalFile: string;
  luna: { id: string };
};

export type SeededContinuityWorkspace = {
  workspacePath: string;
  originalFile: string;
  fileHashBefore: string;
};

export function sha256File(filePath: string): string {
  return crypto.createHash("sha256").update(fs.readFileSync(filePath)).digest("hex");
}

export function seedContinuityWorkspace(options: {
  backend: BackendContext;
  spriteName: string;
}): SeededContinuityWorkspace {
  const { backend, spriteName } = options;
  if (!spriteName || path.basename(spriteName) !== spriteName) {
    throw new Error("continuity Sprite name must be a single path component");
  }
  const workspacePath = path.resolve(backend.tmpDir, "continuity-workspace", spriteName);
  const originalFile = path.join(workspacePath, CONTINUITY_WORKSPACE_FILE);
  fs.mkdirSync(workspacePath, { recursive: true });
  fs.writeFileSync(originalFile, CONTINUITY_WORKSPACE_CONTENT, "utf8");
  return { workspacePath, originalFile, fileHashBefore: sha256File(originalFile) };
}

export function readRetainedWorkspaceHash(
  backend: BackendContext,
  fixture: RetainedWorkspaceFixtureIdentity,
): string {
  const binding = readContinuityWorkspaceBinding(backend, {
    taskId: fixture.taskId,
    environmentId: fixture.environmentId,
    executorId: fixture.executorId,
    profileId: fixture.profileId,
    spriteName: fixture.spriteName,
    sessionId: fixture.luna.id,
  });
  if (
    binding.spriteBackend !== "sprites_1" ||
    binding.workspacePath !== path.resolve(fixture.workspacePath)
  ) {
    throw new Error("retained Sprite workspace path or provider identity changed after restart");
  }
  const filePath = path.join(binding.workspacePath, path.basename(fixture.originalFile));
  return sha256File(filePath);
}
