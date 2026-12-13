import { execFile, spawn } from "node:child_process";
import { createHash } from "node:crypto";
import { once } from "node:events";
import { mkdtemp, rm } from "node:fs/promises";
import { get } from "node:http";
import { devNull, tmpdir } from "node:os";
import { join } from "node:path";
import { promisify } from "node:util";
import { expect, it } from "vitest";
import {
  authenticatedGitReceipt,
  authenticatedGitFetchScript,
  gitAuthorizationConfig,
  privateGitServer,
} from "./kubernetes-private-git";

const exec = promisify(execFile);

it("requires the profile credential for a real Git commit fetch and reports a successful authenticated fetch", async () => {
  const directory = await mkdtemp(join(tmpdir(), "sandbox-git-fixture-"));
  const authorization = `Basic ${Buffer.from("fixture:disposable").toString("base64")}`;
  const server = spawn(process.execPath, ["-e", privateGitServer], {
    env: {
      PORT: "0",
      HOST: "127.0.0.1",
      PATH: process.env.PATH,
      FIXTURE_REPOSITORY_DIR: join(directory, "private.git"),
      FIXTURE_AUTH_DIGEST: createHash("sha256").update(authorization).digest("hex"),
    },
    stdio: ["ignore", "pipe", "inherit"],
  });
  const exited = once(server, "exit");
  try {
    const port = await Promise.race([
      once(server.stdout, "data").then(([bytes]) => Number(String(bytes).trim())),
      exited.then(() => {
        throw new Error("Private Git fixture exited before it listened");
      }),
    ]);
    const remote = `http://127.0.0.1:${port}/private.git`;
    const check = authenticatedGitFetchScript(remote);
    const profile = gitAuthorizationConfig(remote, "secret-id");
    expect(profile.at(-1)).toEqual({ key: "GIT_CONFIG_VALUE_0", secret_id: "secret-id" });
    const env = {
      PATH: process.env.PATH,
      GIT_CONFIG_GLOBAL: devNull,
      GIT_CONFIG_SYSTEM: devNull,
      ...Object.fromEntries(profile.map(({ key, value }) => [key, value ?? ""])),
    };
    const unauthenticatedStatus = await new Promise<number | undefined>((resolve, reject) => {
      get(`${remote}/info/refs`, (response) => {
        response.resume();
        resolve(response.statusCode);
      }).once("error", reject);
    });
    expect(unauthenticatedStatus).toBe(401);
    await expect(exec("sh", ["-c", check], { env })).rejects.toMatchObject({
      stdout: "SANDBOX_PRIVATE_GIT_FETCH_FAILED:credential-rejected\n",
    });

    const authenticated = { ...env, GIT_CONFIG_VALUE_0: `Authorization: ${authorization}` };
    const result = await exec("sh", ["-c", check], { env: authenticated });
    expect(result.stdout.trim()).toBe(authenticatedGitReceipt);
  } finally {
    server.kill();
    await exited;
    await rm(directory, { recursive: true, force: true });
  }
});
