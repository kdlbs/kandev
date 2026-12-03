import { createHash, randomBytes } from "node:crypto";
import type { KubernetesCluster } from "../fixtures/kubernetes-tools";
import type { ApiClient } from "./api-client";

export const authenticatedGitReceipt = "SANDBOX_PRIVATE_GIT_FETCH_OK";
const gitFailureReceipt = /SANDBOX_PRIVATE_GIT_FETCH_FAILED:([a-z-]+)\r?\n/;

const gitPath = "/private.git";
const branchRef = "refs/heads/main";
const fixtureFile = "sandbox-private.txt";
const fixtureContent = "private Sandbox Git fixture";

// Serve a tiny bare repository with Git's dumb HTTP protocol. Keep the
// credential in the Kandev secret store and expose only its digest here.
export const privateGitServer = String.raw`
const { execFileSync } = require("node:child_process");
const { createHash } = require("node:crypto");
const { readFileSync } = require("node:fs");
const { createServer } = require("node:http");
const { devNull } = require("node:os");
const { join } = require("node:path");
const repository = process.env.FIXTURE_REPOSITORY_DIR ?? "/tmp/private.git";
const authorEnv = {
  PATH: process.env.PATH,
  GIT_CONFIG_GLOBAL: devNull,
  GIT_CONFIG_SYSTEM: devNull,
  GIT_AUTHOR_NAME: "Fixture",
  GIT_AUTHOR_EMAIL: "fixture@example.invalid",
  GIT_AUTHOR_DATE: "2000-01-01T00:00:00Z",
  GIT_COMMITTER_NAME: "Fixture",
  GIT_COMMITTER_EMAIL: "fixture@example.invalid",
  GIT_COMMITTER_DATE: "2000-01-01T00:00:00Z",
};
const runGit = (args, input) =>
  execFileSync("git", ["--git-dir", repository, ...args], {
    input,
    env: authorEnv,
    encoding: "utf8",
  }).trim();
runGit(["init", "--bare", "--quiet", "--object-format=sha1", "--initial-branch=main"]);
const blob = runGit(["hash-object", "-w", "--stdin"], "${fixtureContent}\n");
const tree = runGit(["mktree"], "100644 blob " + blob + "\t${fixtureFile}\n");
const commit = runGit(["commit-tree", tree, "-m", "Seed private Git fixture"]);
runGit(["update-ref", "${branchRef}", commit]);
runGit(["update-server-info"]);

createServer((request, response) => {
  const { pathname } = new URL(request.url, "http://fixture");
  if (pathname === "/ready") return response.writeHead(200).end("ready");
  const prefix = "${gitPath}/";
  const file = pathname.startsWith(prefix) ? pathname.slice(prefix.length) : "";
  if (request.method !== "GET" ||
      !/^(?:HEAD|info\/refs|objects\/(?:info\/packs|[0-9a-f]{2}\/[0-9a-f]{38}))$/.test(file)) {
    return response.writeHead(404).end();
  }
  const digest = createHash("sha256").update(request.headers.authorization ?? "").digest("hex");
  if (digest !== process.env.FIXTURE_AUTH_DIGEST) {
    return response.writeHead(401, { "WWW-Authenticate": 'Basic realm="private git fixture"' }).end();
  }
  try {
    const contents = readFileSync(join(repository, file));
    response.writeHead(200, { "Content-Type": "application/octet-stream" }).end(contents);
  } catch (error) {
    response.writeHead(error.code === "ENOENT" ? 404 : 500).end();
  }
}).listen(Number(process.env.PORT ?? 8080), process.env.HOST ?? "0.0.0.0", function () {
  console.log(this.address().port);
});
`;

type ProfileEnvVar = { key: string; value?: string; secret_id?: string };

export type KubernetesPrivateGit = {
  envVars: ProfileEnvVar[];
  fetchScript: string;
  podLabels: Record<string, string>;
  close: () => Promise<void>;
};

export function gitAuthorizationConfig(remote: string, secretID: string): ProfileEnvVar[] {
  return [
    { key: "GIT_CONFIG_COUNT", value: "1" },
    { key: "GIT_CONFIG_KEY_0", value: `http.${remote}.extraHeader` },
    { key: "GIT_CONFIG_VALUE_0", secret_id: secretID },
  ];
}

export function authenticatedGitFetchScript(remote: string): string {
  const fetch = `GIT_TERMINAL_PROMPT=0 timeout 10s git --git-dir "$check_repo" fetch --quiet --no-tags "${remote}" "${branchRef}"`;
  return `set -eu
check_repo=$(mktemp -d)
stage=repository-setup
trap 'status=$?; rm -r "$check_repo"; if [ "$status" -ne 0 ]; then printf "SANDBOX_PRIVATE_GIT_FETCH_FAILED:%s\\n" "$stage"; fi' EXIT
git init --bare --quiet --object-format=sha1 "$check_repo"
stage=anonymous-fetch-accepted
if GIT_CONFIG_COUNT=0 ${fetch} >/dev/null 2>&1; then
  exit 1
fi
stage=authenticated-fetch
if ${fetch} >"$check_repo/fetch.log" 2>&1; then
  stage=commit-content
else
  status=$?
  if [ "$status" -eq 124 ]; then
    stage=network-timeout
  elif grep -Eiq 'could not resolve host' "$check_repo/fetch.log"; then
    stage=dns-resolution
  elif grep -Eiq 'failed to connect|connection refused' "$check_repo/fetch.log"; then
    stage=connection-failed
  elif grep -Eiq 'authentication failed|could not read Username|returned error: (401|403)' "$check_repo/fetch.log"; then
    stage=credential-rejected
  fi
  exit "$status"
fi
test "$(git --git-dir "$check_repo" show "FETCH_HEAD:${fixtureFile}")" = '${fixtureContent}'
printf '%s\\n' "${authenticatedGitReceipt}"`;
}

export async function fetchPrivateGitInSessionTerminal(
  api: ApiClient,
  backendURL: string,
  taskID: string,
  fetchScript: string,
): Promise<void> {
  const env = await api.getTaskEnvironment(taskID);
  if (!env?.id) throw new Error("Sandbox task environment is unavailable for the Git fetch");
  const script = Buffer.from(fetchScript).toString("base64");
  const { terminal_id: terminalID } = await api.wsRequest<{ terminal_id: string }>(
    "user_shell.create",
    {
      task_id: taskID,
      task_environment_id: env.id,
      command: `sh -c "$(printf %s '${script}' | base64 -d)"`,
    },
  );
  try {
    const url = new URL(`/terminal/environment/${encodeURIComponent(env.id)}`, backendURL);
    url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
    url.searchParams.set("terminalId", terminalID);
    await waitForTerminalGitReceipt(url);
  } finally {
    await api.wsRequest("user_shell.destroy", {
      task_id: taskID,
      task_environment_id: env.id,
      terminal_id: terminalID,
    });
  }
}

function waitForTerminalGitReceipt(url: URL): Promise<void> {
  const socket = new WebSocket(url);
  socket.binaryType = "arraybuffer";
  let timer: ReturnType<typeof setTimeout> | undefined;
  return new Promise<void>((resolve, reject) => {
    let tail = "";
    const decoder = new TextDecoder();
    socket.addEventListener("message", (event) => {
      const line =
        typeof event.data === "string" ? event.data : decoder.decode(event.data, { stream: true });
      const output = tail + line;
      if (output.includes(authenticatedGitReceipt)) resolve();
      const failure = gitFailureReceipt.exec(output);
      if (failure) reject(new Error(`Sandbox Git terminal failed at ${failure[1]}`));
      tail = output.slice(-128);
    });
    socket.addEventListener(
      "error",
      () => reject(new Error("Sandbox Git terminal connection failed")),
      {
        once: true,
      },
    );
    socket.addEventListener(
      "close",
      () => reject(new Error("Sandbox Git terminal closed before the fetch succeeded")),
      {
        once: true,
      },
    );
    timer = setTimeout(
      () => reject(new Error("Sandbox Git terminal did not confirm an authenticated fetch")),
      30_000,
    );
  }).finally(() => {
    clearTimeout(timer);
    socket.close();
  });
}

function gitRemoteResources(
  cluster: KubernetesCluster,
  name: string,
  labels: Record<string, string>,
  digest: string,
) {
  const metadata = { name, namespace: cluster.namespace };
  return {
    apiVersion: "v1",
    kind: "List",
    items: [
      {
        apiVersion: "v1",
        kind: "Service",
        metadata,
        spec: { selector: labels, ports: [{ port: 8080 }] },
      },
      {
        apiVersion: "v1",
        kind: "Pod",
        metadata: { ...metadata, labels },
        spec: {
          automountServiceAccountToken: false,
          containers: [
            {
              name: "git",
              image: cluster.image,
              imagePullPolicy: "Never",
              command: ["node", "-e", privateGitServer],
              env: [{ name: "FIXTURE_AUTH_DIGEST", value: digest }],
              readinessProbe: { httpGet: { path: "/ready", port: 8080 } },
            },
          ],
        },
      },
    ],
  };
}

export async function startKubernetesPrivateGit(
  cluster: KubernetesCluster,
  api: ApiClient,
): Promise<KubernetesPrivateGit> {
  const name = `sandbox-private-git-${randomBytes(5).toString("hex")}`;
  const podLabels = { app: name };
  const auth = `Basic ${Buffer.from(`fixture:${randomBytes(32).toString("hex")}`).toString("base64")}`;
  const digest = createHash("sha256").update(auth).digest("hex");
  const remote = `http://${name}.${cluster.namespace}.svc:8080${gitPath}`;
  const secret = await api.createSecret(name, `Authorization: ${auth}`);
  const close = async () => {
    try {
      cluster.kubectl([
        "-n",
        cluster.namespace,
        "delete",
        `pod/${name}`,
        `service/${name}`,
        "--ignore-not-found",
        "--timeout=45s",
      ]);
    } finally {
      await api.deleteSecret(secret.id, undefined, { force: true });
    }
  };
  try {
    cluster.kubectl(["apply", "-f", "-"], {
      input: JSON.stringify(gitRemoteResources(cluster, name, podLabels, digest)),
    });
    cluster.kubectl([
      "-n",
      cluster.namespace,
      "wait",
      "--for=condition=Ready",
      `pod/${name}`,
      "--timeout=60s",
    ]);
    return {
      envVars: gitAuthorizationConfig(remote, secret.id),
      fetchScript: authenticatedGitFetchScript(remote),
      podLabels,
      close,
    };
  } catch (error) {
    try {
      await close();
    } catch (cleanupError) {
      throw new AggregateError(
        [error, cleanupError],
        "Failed to set up and clean up private Git fixture",
      );
    }
    throw error;
  }
}
