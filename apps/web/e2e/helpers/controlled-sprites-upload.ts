import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { expect } from "../fixtures/test-base";

export type ControlledSpritesUploadOutcome = "success" | "failure";

export type ControlledSpritesUploadRequest = {
  task_id: string;
  session_id: string;
  task_title: string;
  executor_type: string;
  path: string;
  mode: string;
  content_bytes: number;
  content_sha256: string;
};

export type ControlledSpritesUploadResult = {
  http_status: number;
};

export type ControlledSpritesExec = {
  command: string[];
  exit_code?: number;
};

const AGENTCTL_FIXTURE = Buffer.from("kandev e2e harmless agentctl fixture v1\n");

export class ControlledSpritesUpload {
  private readonly root: string;
  private closed = false;

  private constructor(root: string) {
    this.root = root;
  }

  static start(): ControlledSpritesUpload {
    const configuredRoot = process.env.KANDEV_E2E_SPRITES_UPLOAD_GATE_DIR;
    if (!configuredRoot) {
      throw new Error(
        "KANDEV_E2E_SPRITES_UPLOAD_GATE_DIR must be set for this isolated E2E fixture",
      );
    }
    const root = path.resolve(configuredRoot);
    const temporaryRoot = path.resolve(os.tmpdir());
    if (
      !root.startsWith(`${temporaryRoot}${path.sep}`) ||
      !path.basename(root).startsWith("kandev-e2e-sprites-upload-")
    ) {
      throw new Error(
        "the controlled Sprites upload gate must use a dedicated temporary directory",
      );
    }
    fs.rmSync(root, { recursive: true, force: true });
    const binaryDir = path.join(root, "bin");
    fs.mkdirSync(binaryDir, { recursive: true });
    const agentctlPath = path.join(binaryDir, "agentctl-linux-amd64");
    fs.writeFileSync(agentctlPath, AGENTCTL_FIXTURE, { mode: 0o600 });
    return new ControlledSpritesUpload(root);
  }

  requestPath(sessionId: string): string {
    return this.sessionPath(sessionId, "upload.json");
  }

  resultPath(sessionId: string): string {
    return this.sessionPath(sessionId, "result.json");
  }

  execPath(sessionId: string): string {
    return this.sessionPath(sessionId, "exec.json");
  }

  async waitForRequest(sessionId: string): Promise<ControlledSpritesUploadRequest> {
    const requestPath = this.requestPath(sessionId);
    await expect
      .poll(() => fs.existsSync(requestPath), {
        timeout: 30_000,
        message: "the local preparer should issue the real Sprites filesystem PUT",
      })
      .toBe(true);
    return JSON.parse(fs.readFileSync(requestPath, "utf8")) as ControlledSpritesUploadRequest;
  }

  async waitForResult(sessionId: string): Promise<ControlledSpritesUploadResult> {
    const resultPath = this.resultPath(sessionId);
    await expect
      .poll(() => fs.existsSync(resultPath), {
        timeout: 30_000,
        message: "the controlled Sprites filesystem PUT should finish",
      })
      .toBe(true);
    return JSON.parse(fs.readFileSync(resultPath, "utf8")) as ControlledSpritesUploadResult;
  }

  async waitForExec(sessionId: string): Promise<ControlledSpritesExec> {
    const execPath = this.execPath(sessionId);
    await expect
      .poll(() => fs.existsSync(execPath), {
        timeout: 10_000,
        message: "the uploaded agent controller should pass its executable check",
      })
      .toBe(true);
    return JSON.parse(fs.readFileSync(execPath, "utf8")) as ControlledSpritesExec;
  }

  release(sessionId: string, outcome: ControlledSpritesUploadOutcome): void {
    const sessionDir = this.sessionPath(sessionId, "");
    fs.mkdirSync(sessionDir, { recursive: true });
    const releasePath = path.join(sessionDir, "release");
    const pendingPath = path.join(sessionDir, `release-${process.pid}.tmp`);
    fs.writeFileSync(pendingPath, outcome);
    fs.renameSync(pendingPath, releasePath);
  }

  async settle(sessionId: string): Promise<void> {
    if (
      sessionId &&
      fs.existsSync(this.requestPath(sessionId)) &&
      !fs.existsSync(this.resultPath(sessionId))
    ) {
      this.release(sessionId, "failure");
      await expect
        .poll(() => fs.existsSync(this.resultPath(sessionId)), {
          timeout: 10_000,
          message: "the controlled upload should settle before its backend is restarted",
        })
        .toBe(true)
        .catch(() => undefined);
    }
  }

  async close(): Promise<void> {
    if (this.closed) return;
    this.closed = true;
    fs.rmSync(this.root, { recursive: true, force: true });
  }

  private sessionPath(sessionId: string, filename: string): string {
    if (!sessionId || path.basename(sessionId) !== sessionId) {
      throw new Error("invalid controlled Sprites upload session ID");
    }
    const directory = path.join(this.root, sessionId);
    return filename ? path.join(directory, filename) : directory;
  }
}
