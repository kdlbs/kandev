import { spawn } from "node:child_process";
import { test, expect } from "../../../fixtures/test-base";
import { buildE2EImage, E2E_IMAGE_TAG, hasDocker } from "../../../fixtures/docker-probe";
import {
  createLinkThroughUI,
  FINGERPRINT_LINE,
  machineRow,
  revokeMachine,
} from "../../../helpers/remote-machine-helper";

// The container shares the host network so the private loopback link address
// reaches the worker's backend. A feeder types a wrong secret, the confirmation,
// and the right secret on the PTY that `script` provides, each only after its
// prompt appears, as a person would at a terminal.
const WRONG_SECRET = "wrong-wrong-wrong-wrong";
const RUN_BOOTSTRAP = [
  "mkfifo /tmp/input",
  'awaitPrompt() { until [ "$(grep -c "$1" /tmp/session 2>/dev/null)" -ge "$2" ] 2>/dev/null; do sleep 0.2; done; }',
  `(awaitPrompt "Enrollment secret:" 1; printf "%s\\n" "${WRONG_SECRET}";`,
  ' awaitPrompt "y/N" 1; printf "y\\n";',
  ' awaitPrompt "Enrollment secret:" 2; printf "%s\\n" "$KANDEV_SECRET"; sleep 600) > /tmp/input &',
  'script -qfec "curl -fsS $KANDEV_LINK | sh" /tmp/session < /tmp/input',
  'echo "BOOTSTRAP_EXIT=$?"',
  'rm -f /tmp/input /tmp/session; echo "LEFTOVER=$(ls -A /tmp)"',
].join("\n");

test.describe("remote machine bootstrap", () => {
  test.beforeAll(() => {
    test.skip(!hasDocker(), "Docker daemon not reachable");
    buildE2EImage();
  });

  test("curl | sh verifies the helper, retries a wrong secret, enrolls, and cleans up", async ({
    testPage: page,
  }) => {
    test.setTimeout(150_000);
    const link = await createLinkThroughUI(page, "Container");
    const container = spawn(
      "docker",
      [
        "run",
        "--rm",
        "-i",
        "--network",
        "host",
        "-e",
        "KANDEV_SECRET",
        "-e",
        "KANDEV_LINK",
        E2E_IMAGE_TAG,
        "sh",
        "-c",
        RUN_BOOTSTRAP,
      ],
      {
        env: { ...process.env, KANDEV_SECRET: link.secret, KANDEV_LINK: link.linkUrl },
        stdio: ["ignore", "pipe", "pipe"],
      },
    );
    let output = "";
    container.stdout.on("data", (chunk: Buffer) => (output += chunk.toString()));
    container.stderr.on("data", (chunk: Buffer) => (output += chunk.toString()));
    const exited = new Promise<number | null>((resolve) => container.on("close", resolve));
    try {
      await expect
        .poll(() => output, { timeout: 90_000 })
        .toContain("Waiting for approval in Kandev");
      expect(output).toContain("enrollment was rejected");
      expect(
        output.match(/kandev: downloading the helper for linux\/(amd64|arm64) from http/g),
      ).toHaveLength(1);
      expect(output.match(/\[y\/N\]/g)).toHaveLength(1);
      await expect(page.getByTestId("remote-machine-fingerprint")).toHaveCount(1);
      const fingerprint = FINGERPRINT_LINE.exec(output)![1];
      const row = machineRow(page, fingerprint);
      await row.getByTestId("remote-machine-approve").click();
      await expect(row).toHaveAttribute("data-state", "online");
      await expect.poll(() => output).toContain("Connected");

      await revokeMachine(page, row);
      expect(await exited).toBe(0);
      expect(output).toContain("BOOTSTRAP_EXIT=2");
      expect(output).toMatch(/LEFTOVER=\s*$/m);
      expect(output).not.toContain(link.secret);
      expect(output).not.toContain(WRONG_SECRET);
    } finally {
      container.kill("SIGKILL");
    }
  });
});
