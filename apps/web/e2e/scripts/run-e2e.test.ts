import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { afterEach, describe, expect, it } from "vitest";

const scriptPath = path.resolve(__dirname, "run-e2e.sh");
const rawScriptPath = path.resolve(__dirname, "run-raw-e2e.sh");
const tempDirs: string[] = [];
const tempFiles: string[] = [];
type BuildTargetCase = [
  mode: "host" | "docker",
  project: string,
  buildTarget: string,
  needsLinuxHelpers: boolean,
  selectedTests: string[],
  fixtureTargets: string[],
];

afterEach(() => {
  for (const dir of tempDirs.splice(0)) fs.rmSync(dir, { recursive: true, force: true });
  for (const file of tempFiles.splice(0)) fs.rmSync(file, { force: true });
});

function runnerEnv(binDir: string, extra: Record<string, string> = {}): NodeJS.ProcessEnv {
  const env = {
    ...process.env,
    npm_lifecycle_event: "e2e:run",
    KANDEV_E2E_ALLOW_UNSAFE_PARALLELISM: "",
    ...extra,
    PATH: `${binDir}:${process.env.PATH ?? ""}`,
  };
  delete env.KANDEV_E2E_CONTAINERS;
  delete env.KANDEV_E2E_DOCKER;
  delete env.CAPTURE_PR_ASSETS;
  delete env.BASH_ENV;
  return env;
}

function fakeExecutable(binDir: string, name: string, contents: string): void {
  const executablePath = path.join(binDir, name);
  fs.writeFileSync(executablePath, contents);
  fs.chmodSync(executablePath, 0o755);
}

function isRunningProcess(pid: number): boolean {
  const result = spawnSync("ps", ["-o", "stat=", "-p", String(pid)], {
    encoding: "utf8",
  });
  if (result.status === 0) {
    const state = result.stdout.trim();
    return state !== "" && !state.startsWith("Z");
  }
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

describe("run-e2e.sh", () => {
  it.each(["tests/auth/oidc-settings.spec.ts", "tests/auth/mobile-oidc-settings.spec.ts"])(
    "keeps %s independent of provider test fixtures",
    (specPath) => {
      const result = spawnSync(
        "node",
        [path.resolve(__dirname, "fixture-selection.cjs"), specPath],
        {
          encoding: "utf8",
        },
      );
      expect(result.status, result.stderr).toBe(0);
      expect(result.stdout.trim()).toBe("");
    },
  );

  it("mounts the published coordinator template for Docker tests", () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-coordinator-runner-"));
    tempDirs.push(root);
    const scriptsDir = path.join(root, "kandev/apps/web/e2e/scripts");
    const pluginDir = path.join(root, "kandev-plugin-coordinator-template");
    const binDir = path.join(root, "bin");
    const resultFile = path.join(root, "docker-args.txt");
    for (const dir of [scriptsDir, pluginDir, binDir]) fs.mkdirSync(dir, { recursive: true });
    for (const name of ["run-e2e.sh", "resource-guard.sh", "fixture-selection.cjs"]) {
      fs.copyFileSync(path.join(__dirname, name), path.join(scriptsDir, name));
    }
    fakeExecutable(
      binDir,
      "docker",
      '#!/usr/bin/env sh\nif [ "$1" = "run" ]; then printf \'%s\\n\' "$@" > "$KANDEV_RUNNER_RESULT_FILE"; exit 0; fi\nexit 1\n',
    );

    const result = spawnSync(
      "bash",
      [
        path.join(scriptsDir, "run-e2e.sh"),
        "--docker",
        "--no-build",
        "--project",
        "containers",
        "--",
        "tests/plugins/reference-coordinator.spec.ts",
      ],
      {
        encoding: "utf8",
        env: runnerEnv(binDir, { KANDEV_RUNNER_RESULT_FILE: resultFile }),
      },
    );

    expect(result.status, result.stderr).toBe(0);
    expect(fs.readFileSync(resultFile, "utf8").split("\n")).toContain(
      `${root}/kandev/../kandev-plugin-coordinator-template:/work/kandev-plugin-coordinator-template:ro`,
    );
  });

  it("marks a managed containers run before invoking Playwright", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nprintf '%s' \"${KANDEV_E2E_CONTAINERS:-}\"\n");
    fs.chmodSync(pnpmPath, 0o755);

    const result = spawnSync(
      "bash",
      [scriptPath, "--host", "--no-build", "--project", "containers", "--", "--help"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir),
      },
    );

    expect(result.status).toBe(0);
    expect(result.stdout).toBe("1");
  });

  it("marks a managed Kubernetes compatibility run before invoking Playwright", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nprintf '%s' \"${KANDEV_E2E_CONTAINERS:-}\"\n");
    fs.chmodSync(pnpmPath, 0o755);

    const result = spawnSync(
      "bash",
      [scriptPath, "--host", "--no-build", "--project", "kubernetes-compat", "--", "--help"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir),
      },
    );

    expect(result.status).toBe(0);
    expect(result.stdout).toBe("1");
  });

  it("passes the marker to every host shard", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    const resultFile = path.join(binDir, "marker.txt");
    tempDirs.push(binDir);
    tempFiles.push("/tmp/e2e-host-shard-1.log", "/tmp/e2e-host-shard-2.log");
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(
      pnpmPath,
      '#!/usr/bin/env sh\nprintf \'%s\\n\' "${KANDEV_E2E_CONTAINERS:-}" >> "$KANDEV_RUNNER_RESULT_FILE"\n',
    );
    fs.chmodSync(pnpmPath, 0o755);

    const result = spawnSync(
      "bash",
      [
        scriptPath,
        "--host",
        "--no-build",
        "--shards",
        "2",
        "--project",
        "containers",
        "--",
        "--help",
      ],
      {
        encoding: "utf8",
        env: runnerEnv(binDir, {
          KANDEV_RUNNER_RESULT_FILE: resultFile,
          KANDEV_E2E_ALLOW_UNSAFE_PARALLELISM: "1",
        }),
      },
    );

    expect(result.status).toBe(0);
    expect(fs.readFileSync(resultFile, "utf8").trim().split("\n")).toEqual(["1", "1"]);
  });

  it("passes the marker to the outer Docker runner", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    const resultFile = path.join(binDir, "docker-args.txt");
    tempDirs.push(binDir);
    tempFiles.push("/tmp/e2e-docker-shard-1.log");
    const dockerPath = path.join(binDir, "docker");
    fs.writeFileSync(
      dockerPath,
      '#!/usr/bin/env sh\nif [ "$1" = "info" ]; then exit 1; fi\nif [ "$1" = "run" ]; then printf \'%s\\n\' "$*" >> "$KANDEV_RUNNER_RESULT_FILE"; exit 0; fi\nexit 1\n',
    );
    fs.chmodSync(dockerPath, 0o755);

    const result = spawnSync(
      "bash",
      [scriptPath, "--docker", "--no-build", "--project", "containers", "--", "--help"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir, { KANDEV_RUNNER_RESULT_FILE: resultFile }),
      },
    );

    expect(result.status).toBe(0);
    const dockerInvocations = fs.readFileSync(resultFile, "utf8").trim().split("\n");
    expect(dockerInvocations.some((args) => args.includes("-e KANDEV_E2E_CONTAINERS=1"))).toBe(
      true,
    );
  });

  it("treats the deprecated docker project name as an alias for containers", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nprintf '%s' \"${KANDEV_E2E_CONTAINERS:-}\"\n");
    fs.chmodSync(pnpmPath, 0o755);

    const result = spawnSync(
      "bash",
      [scriptPath, "--host", "--no-build", "--project", "docker", "--", "--help"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir),
      },
    );

    expect(result.status).toBe(0);
    expect(result.stdout).toBe("1");
  });

  it("accepts the deprecated docker project alias with equals syntax", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nprintf '%s' \"${KANDEV_E2E_CONTAINERS:-}\"\n");
    fs.chmodSync(pnpmPath, 0o755);

    const result = spawnSync(
      "bash",
      [scriptPath, "--host", "--no-build", "--project=docker", "--", "--help"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir),
      },
    );

    expect(result.status).toBe(0);
    expect(result.stdout).toBe("1");
  });

  it("normalizes the deprecated docker project alias for raw Playwright runs", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-raw-"));
    tempDirs.push(binDir);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nprintf '%s' \"$*\"\n");
    fs.chmodSync(pnpmPath, 0o755);

    const result = spawnSync("bash", [rawScriptPath, "--project=docker", "--help"], {
      encoding: "utf8",
      env: runnerEnv(binDir),
    });

    expect(result.status).toBe(0);
    expect(result.stdout).toBe(
      "exec playwright test --config e2e/playwright.config.ts --workers=1 --project=containers --help",
    );
  });

  it("clears inherited container flags before an ordinary managed run", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(
      pnpmPath,
      '#!/usr/bin/env sh\nprintf \'CONTAINERS=%s DOCKER=%s\' "${KANDEV_E2E_CONTAINERS:-unset}" "${KANDEV_E2E_DOCKER:-unset}"\n',
    );
    fs.chmodSync(pnpmPath, 0o755);

    const env = runnerEnv(binDir);
    env.KANDEV_E2E_CONTAINERS = "1";
    env.KANDEV_E2E_DOCKER = "1";
    const result = spawnSync(
      "bash",
      [scriptPath, "--host", "--no-build", "--project", "chromium", "--", "--help"],
      {
        encoding: "utf8",
        env,
      },
    );

    expect(result.status).toBe(0);
    expect(result.stdout).toBe("CONTAINERS=unset DOCKER=unset");
  });

  it.each([
    [
      "host",
      "chromium",
      "build-dev",
      false,
      [],
      ["build-e2e-delivery-fixture", "build-e2e-send-now-fixture", "build-e2e-sso-fixture"],
    ],
    [
      "host",
      "mobile-chrome",
      "build-dev",
      false,
      [],
      ["build-e2e-delivery-fixture", "build-e2e-send-now-fixture", "build-e2e-sso-fixture"],
    ],
    [
      "host",
      "containers",
      "build",
      true,
      [],
      ["build-e2e-delivery-fixture", "build-e2e-send-now-fixture", "build-e2e-sso-fixture"],
    ],
    [
      "host",
      "kubernetes-compat",
      "build",
      true,
      [],
      ["build-e2e-delivery-fixture", "build-e2e-send-now-fixture", "build-e2e-sso-fixture"],
    ],
    [
      "host",
      "docker",
      "build",
      true,
      [],
      ["build-e2e-delivery-fixture", "build-e2e-send-now-fixture", "build-e2e-sso-fixture"],
    ],
    [
      "docker",
      "chromium",
      "build",
      false,
      [],
      ["build-e2e-delivery-fixture", "build-e2e-send-now-fixture", "build-e2e-sso-fixture"],
    ],
    ["host", "chromium", "build-dev", false, ["tests/task/task-create-composition.spec.ts"], []],
    [
      "host",
      "chromium",
      "build-dev",
      false,
      ["tests/chat/send-now-not-delivered.spec.ts"],
      ["build-e2e-send-now-fixture"],
    ],
    [
      "host",
      "chromium",
      "build-dev",
      false,
      ["tests/session/durable-record-recovery.spec.ts"],
      ["build-e2e-delivery-fixture"],
    ],
    [
      "host",
      "chromium",
      "build-dev",
      false,
      ["tests/task/task-create-composition.spec.ts", "tests/chat/send-now-not-delivered.spec.ts"],
      ["build-e2e-send-now-fixture"],
    ],
    [
      "host",
      "chromium",
      "build-dev",
      false,
      [
        "tests/chat/send-now-not-delivered.spec.ts",
        "--output",
        "test",
        "tests/task/task-create-composition.spec.ts",
      ],
      ["build-e2e-send-now-fixture"],
    ],
    [
      "host",
      "chromium",
      "build-dev",
      false,
      ["tests/chat/*.spec.ts"],
      ["build-e2e-delivery-fixture", "build-e2e-send-now-fixture", "build-e2e-sso-fixture"],
    ],
    ["docker", "chromium", "build", false, ["tests/task/task-create-composition.spec.ts"], []],
    [
      "host",
      "auth",
      "build-dev",
      false,
      ["tests/auth/team-sso.spec.ts"],
      ["build-e2e-sso-fixture"],
    ],
    [
      "host",
      "mobile-chrome",
      "build-dev",
      false,
      ["tests/auth/mobile-team-sso.spec.ts"],
      ["build-e2e-sso-fixture"],
    ],
    ["host", "auth", "build-dev", false, ["tests/auth/oidc-settings.spec.ts"], []],
    ["host", "mobile-chrome", "build-dev", false, ["tests/auth/mobile-oidc-settings.spec.ts"], []],
  ])(
    "builds the required backend targets for %s / %s (%s)",
    (
      ...[
        mode,
        project,
        buildTarget,
        needsLinuxHelpers,
        selectedTests,
        fixtureTargets,
      ]: BuildTargetCase
    ) => {
      const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev e2e runner "));
      const makeLogFile = path.join(binDir, "make.log");
      const pnpmLogFile = path.join(binDir, "pnpm.log");
      tempDirs.push(binDir);

      const scriptsDir = path.join(binDir, "repo with spaces/apps/web/e2e/scripts");
      fs.mkdirSync(scriptsDir, { recursive: true });
      for (const name of ["run-e2e.sh", "resource-guard.sh", "fixture-selection.cjs"]) {
        fs.copyFileSync(path.join(__dirname, name), path.join(scriptsDir, name));
      }

      const makePath = path.join(binDir, "make");
      fs.writeFileSync(
        makePath,
        '#!/usr/bin/env node\nrequire("node:fs").appendFileSync(process.env.KANDEV_RUNNER_MAKE_LOG, JSON.stringify(process.argv.slice(2)) + "\\n");\n',
      );
      fs.chmodSync(makePath, 0o755);

      const pnpmPath = path.join(binDir, "pnpm");
      fs.writeFileSync(
        pnpmPath,
        '#!/usr/bin/env sh\nprintf \'%s\\n\' "$*" >> "$KANDEV_RUNNER_PNPM_LOG"\nexit 0\n',
      );
      fs.chmodSync(pnpmPath, 0o755);

      if (mode === "docker") {
        fakeExecutable(binDir, "docker", "#!/usr/bin/env sh\nexit 0\n");
        fakeExecutable(binDir, "rm", "#!/usr/bin/env sh\nexit 0\n");
      }

      const result = spawnSync(
        "bash",
        [
          path.join(scriptsDir, "run-e2e.sh"),
          `--${mode}`,
          "--project",
          project,
          "--",
          ...selectedTests,
        ],
        {
          encoding: "utf8",
          env: runnerEnv(binDir, {
            KANDEV_RUNNER_MAKE_LOG: makeLogFile,
            KANDEV_RUNNER_PNPM_LOG: pnpmLogFile,
          }),
        },
      );

      expect(result.status).toBe(0);
      const makeInvocations = fs
        .readFileSync(makeLogFile, "utf8")
        .trim()
        .split("\n")
        .map((line) => JSON.parse(line) as string[]);
      expect(makeInvocations[0].slice(0, 2)).toEqual([
        "-C",
        path.join(binDir, "repo with spaces/apps/backend"),
      ]);
      const targets = makeInvocations[0].slice(2);
      expect(targets).toEqual([
        buildTarget,
        ...fixtureTargets,
        ...(needsLinuxHelpers ? ["build-agentctl-linux", "build-mock-agent-linux"] : []),
      ]);
      expect(makeInvocations[1].slice(2)).toEqual(["e2e-plugin-ui", "e2e-plugin-package"]);
    },
  );

  it("keeps the Docker build-image fallback on the selected fixture set", () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-docker-fixture-selection-"));
    const repoRoot = path.join(root, "kandev");
    const scriptsDir = path.join(repoRoot, "apps/web/e2e/scripts");
    const binDir = path.join(root, "bin");
    const makeLogFile = path.join(root, "make.log");
    const dockerLogFile = path.join(root, "docker.log");
    fs.mkdirSync(scriptsDir, { recursive: true });
    fs.mkdirSync(binDir, { recursive: true });
    tempDirs.push(root);
    for (const name of ["run-e2e.sh", "resource-guard.sh", "fixture-selection.cjs"]) {
      fs.copyFileSync(path.join(__dirname, name), path.join(scriptsDir, name));
    }
    fakeExecutable(
      binDir,
      "make",
      '#!/usr/bin/env node\nrequire("node:fs").appendFileSync(process.env.KANDEV_RUNNER_MAKE_LOG, JSON.stringify(process.argv.slice(2)) + "\\n");\n',
    );
    fakeExecutable(binDir, "pnpm", "#!/usr/bin/env sh\nexit 0\n");
    fakeExecutable(
      binDir,
      "docker",
      '#!/usr/bin/env sh\nprintf \'%s\\n\' "$*" >> "$KANDEV_RUNNER_DOCKER_LOG"\ncase "$*" in *"/test-bin/kandev --version"*) exit 1 ;; *) exit 0 ;; esac\n',
    );

    const result = spawnSync(
      "bash",
      [
        path.join(scriptsDir, "run-e2e.sh"),
        "--docker",
        "--project",
        "chromium",
        "--",
        "tests/chat/send-now-not-delivered.spec.ts",
      ],
      {
        encoding: "utf8",
        env: runnerEnv(binDir, {
          KANDEV_RUNNER_MAKE_LOG: makeLogFile,
          KANDEV_RUNNER_DOCKER_LOG: dockerLogFile,
          KANDEV_CI_BUILD_IMAGE: "fake-build-image",
          KANDEV_CI_RUNTIME_IMAGE: "fake-runtime-image",
        }),
      },
    );

    expect(result.status, result.stderr).toBe(0);
    const makeInvocations = fs
      .readFileSync(makeLogFile, "utf8")
      .trim()
      .split("\n")
      .map((line) => JSON.parse(line) as string[]);
    expect(makeInvocations[0].slice(2)).toEqual(["build", "build-e2e-send-now-fixture"]);
    const dockerInvocations = fs.readFileSync(dockerLogFile, "utf8");
    expect(dockerInvocations).toContain("make build build-e2e-send-now-fixture VERSION=dev-docker");
    expect(dockerInvocations).not.toContain("make build build-e2e-delivery-fixture");
  });

  it("rejects more than the local shard budget without an explicit opt-in", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nexit 0\n");
    fs.chmodSync(pnpmPath, 0o755);

    const result = spawnSync(
      "bash",
      [
        scriptPath,
        "--host",
        "--no-build",
        "--shards",
        "4",
        "--project",
        "chromium",
        "--",
        "--help",
      ],
      {
        encoding: "utf8",
        env: runnerEnv(binDir),
      },
    );

    expect(result.status).toBe(1);
    expect(`${result.stdout}\n${result.stderr}`).toContain("local shard limit");

    const allowed = spawnSync(
      "bash",
      [
        scriptPath,
        "--host",
        "--no-build",
        "--shards",
        "4",
        "--project",
        "chromium",
        "--",
        "--help",
      ],
      {
        encoding: "utf8",
        env: runnerEnv(binDir, { KANDEV_E2E_ALLOW_UNSAFE_PARALLELISM: "1" }),
      },
    );

    expect(allowed.status).toBe(0);
  });

  it("rejects Playwright worker overrides above one", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nexit 0\n");
    fs.chmodSync(pnpmPath, 0o755);

    const result = spawnSync(
      "bash",
      [scriptPath, "--host", "--no-build", "--project", "chromium", "--", "--workers=2"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir),
      },
    );

    expect(result.status).toBe(1);
    expect(`${result.stdout}\n${result.stderr}`).toContain("Playwright worker limit");
  });

  it("parses script options after a leading -- (the natural pnpm invocation)", () => {
    // pnpm/npm forward `--` verbatim, so `pnpm e2e:run -- --host` reaches the
    // script as `-- --host`. A leading bare `--` must be dropped before parsing.
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nprintf '%s' \"${KANDEV_E2E_CONTAINERS:-}\"\n");
    fs.chmodSync(pnpmPath, 0o755);

    const result = spawnSync(
      "bash",
      [scriptPath, "--", "--host", "--no-build", "--project", "containers", "--", "--help"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir),
      },
    );

    expect(result.status).toBe(0);
    expect(result.stdout).toBe("1");
  });

  it("preserves a leading -- for direct script invocations", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    fakeExecutable(binDir, "docker", "#!/usr/bin/env sh\nexit 1\n");
    fakeExecutable(binDir, "make", "#!/usr/bin/env sh\nexit 0\n");
    fakeExecutable(binDir, "pnpm", "#!/usr/bin/env sh\nprintf '%s' \"$*\"\n");

    const result = spawnSync("bash", [scriptPath, "--", "clean"], {
      encoding: "utf8",
      env: runnerEnv(binDir, { npm_lifecycle_event: "" }),
    });

    expect(result.status).toBe(0);
    expect(result.stderr).not.toContain("clean done");
    expect(result.stdout).toContain("clean");
  });

  it("forwards only the tail after a second -- when the first -- is a leading pnpm artifact", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nprintf '%s' \"$*\"\n");
    fs.chmodSync(pnpmPath, 0o755);

    const result = spawnSync(
      "bash",
      [scriptPath, "--", "--host", "--no-build", "--project", "chromium", "--", "--grep", "foo"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir),
      },
    );

    expect(result.status).toBe(0);
    expect(result.stdout).toBe(
      "exec playwright test --config e2e/playwright.config.ts --project=chromium --workers=1 --grep foo",
    );
  });

  it("runs the clean subcommand when it follows a leading pnpm --", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const dockerPath = path.join(binDir, "docker");
    fs.writeFileSync(
      dockerPath,
      '#!/usr/bin/env sh\nif [ "$1" = "info" ]; then exit 1; fi\nexit 0\n',
    );
    fs.chmodSync(dockerPath, 0o755);

    const result = spawnSync("bash", [scriptPath, "--", "clean"], {
      encoding: "utf8",
      env: runnerEnv(binDir),
    });

    expect(result.status).toBe(0);
    expect(result.stderr).toContain("clean done");
  });

  it("bounds the docker info probe and falls back to host mode on a hung daemon", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const dockerPath = path.join(binDir, "docker");
    fs.writeFileSync(
      dockerPath,
      '#!/usr/bin/env sh\nif [ "$1" = "info" ]; then sleep 30; exit 0; fi\nexit 0\n',
    );
    fs.chmodSync(dockerPath, 0o755);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nexit 0\n");
    fs.chmodSync(pnpmPath, 0o755);

    const start = Date.now();
    const result = spawnSync(
      "bash",
      [scriptPath, "--no-build", "--project", "chromium", "--", "--help"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir, { KANDEV_E2E_DOCKER_PROBE_TIMEOUT: "1" }),
      },
    );
    const elapsedMs = Date.now() - start;

    expect(result.status).toBe(0);
    expect(result.stderr).toContain(
      "docker info did not respond within 1s; treating Docker as unavailable",
    );
    expect(result.stderr).toContain("mode=host");
    expect(elapsedMs).toBeLessThan(15_000);
  });

  it("selects Docker mode after a successful bounded probe", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    fakeExecutable(
      binDir,
      "docker",
      '#!/usr/bin/env sh\nif [ "$1" = "info" ] || [ "$1" = "image" ] || [ "$1" = "run" ]; then exit 0; fi\nexit 1\n',
    );

    const result = spawnSync(
      "bash",
      [scriptPath, "--no-build", "--project", "chromium", "--", "--help"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir, { KANDEV_E2E_DOCKER_PROBE_TIMEOUT: "1" }),
      },
    );

    expect(result.status).toBe(0);
    expect(result.stderr).toContain("mode=docker");
    expect(result.stderr).not.toContain("did not respond within");
  });

  it("bounds the docker info probe even when the hung process ignores SIGTERM", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const childPidFile = path.join(binDir, "child.pid");
    const dockerPath = path.join(binDir, "docker");
    fs.writeFileSync(
      dockerPath,
      '#!/usr/bin/env sh\nif [ "$1" = "info" ]; then trap "" TERM; sleep 10 & child=$!; printf \'%s\' "$child" > "$KANDEV_RUNNER_CHILD_PID_FILE"; wait "$child"; exit 0; fi\nexit 0\n',
    );
    fs.chmodSync(dockerPath, 0o755);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nexit 0\n");
    fs.chmodSync(pnpmPath, 0o755);

    const start = Date.now();
    const result = spawnSync(
      "bash",
      [scriptPath, "--no-build", "--project", "chromium", "--", "--help"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir, {
          KANDEV_E2E_DOCKER_PROBE_TIMEOUT: "1",
          KANDEV_RUNNER_CHILD_PID_FILE: childPidFile,
        }),
      },
    );
    const elapsedMs = Date.now() - start;

    expect(result.status).toBe(0);
    expect(result.stderr).toContain(
      "docker info did not respond within 1s; treating Docker as unavailable",
    );
    expect(result.stderr).toContain("mode=host");
    expect(elapsedMs).toBeLessThan(5_000);
    const childPid = Number(fs.readFileSync(childPidFile, "utf8"));
    expect(isRunningProcess(childPid)).toBe(false);
  }, 20_000);

  it.each([
    ["non-numeric", "abc"],
    ["fractional", "1.5"],
    ["a natural but unsupported time suffix", "10s"],
    ["trailing whitespace, e.g. from a .env file", "10 "],
    ["a leading zero, which bash arithmetic reads as octal", "08"],
  ])("rejects an invalid KANDEV_E2E_DOCKER_PROBE_TIMEOUT (%s)", (_label, value) => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nexit 0\n");
    fs.chmodSync(pnpmPath, 0o755);

    const result = spawnSync(
      "bash",
      [scriptPath, "--host", "--no-build", "--project", "chromium", "--", "--help"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir, { KANDEV_E2E_DOCKER_PROBE_TIMEOUT: value }),
      },
    );

    expect(result.status).toBe(1);
    expect(result.stderr).toContain(
      "KANDEV_E2E_DOCKER_PROBE_TIMEOUT must be a non-negative integer",
    );
    expect(result.stderr).toContain(`got '${value}'`);
  });

  it("accepts 0 as a valid KANDEV_E2E_DOCKER_PROBE_TIMEOUT and skips the probe wait in auto mode", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-runner-"));
    tempDirs.push(binDir);
    const dockerPath = path.join(binDir, "docker");
    fs.writeFileSync(dockerPath, "#!/usr/bin/env sh\nexit 0\n");
    fs.chmodSync(dockerPath, 0o755);
    const pnpmPath = path.join(binDir, "pnpm");
    fs.writeFileSync(pnpmPath, "#!/usr/bin/env sh\nexit 0\n");
    fs.chmodSync(pnpmPath, 0o755);

    const result = spawnSync(
      "bash",
      [scriptPath, "--no-build", "--project", "chromium", "--", "--help"],
      {
        encoding: "utf8",
        env: runnerEnv(binDir, { KANDEV_E2E_DOCKER_PROBE_TIMEOUT: "0" }),
      },
    );

    expect(result.status).toBe(0);
    expect(result.stderr).not.toContain(
      "KANDEV_E2E_DOCKER_PROBE_TIMEOUT must be a non-negative integer",
    );
    expect(result.stderr).toContain(
      "docker info did not respond within 0s; treating Docker as unavailable",
    );
    expect(result.stderr).toContain("mode=host");
  });

  it("applies the worker guard to raw Playwright runs", () => {
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-raw-"));
    tempDirs.push(binDir);
    const playwrightPath = path.join(binDir, "playwright");
    fs.writeFileSync(playwrightPath, "#!/usr/bin/env sh\nexit 0\n");
    fs.chmodSync(playwrightPath, 0o755);

    const result = spawnSync("bash", [rawScriptPath, "--workers=2", "--help"], {
      encoding: "utf8",
      env: {
        ...process.env,
        KANDEV_E2E_ALLOW_UNSAFE_PARALLELISM: "",
        PATH: `${binDir}:${process.env.PATH ?? ""}`,
      },
    });

    expect(result.status).toBe(2);
    expect(`${result.stdout}\n${result.stderr}`).toContain("Playwright worker limit");
  });
});
