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
// reaches the worker's backend. A feeder types the secret and the confirmation
// on the PTY that `script` provides, each only after its prompt appears, as a
// person would at a terminal.
const RUN_BOOTSTRAP = [
  "mkfifo /tmp/input",
  'awaitPrompt() { until grep -q "$1" /tmp/session 2>/dev/null; do sleep 0.2; done; }',
  '(awaitPrompt "Enrollment secret:"; printf "%s\\n" "$KANDEV_SECRET";',
  ' awaitPrompt "y/N"; printf "y\\n"; sleep 600) > /tmp/input &',
  'script -qfec "curl -fsS $KANDEV_LINK | sh" /tmp/session < /tmp/input',
  'echo "BOOTSTRAP_EXIT=$?"',
  'rm -f /tmp/input /tmp/session; echo "LEFTOVER=$(ls -A /tmp)"',
].join("\n");

test.describe("remote machine bootstrap", () => {
  test.beforeAll(() => {
    test.skip(!hasDocker(), "Docker daemon not reachable");
    buildE2EImage();
  });

  test("curl | sh verifies the helper, enrolls, and cleans up", async ({ testPage: page }) => {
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
      await expect.poll(() => output, { timeout: 90_000 }).toMatch(FINGERPRINT_LINE);
      expect(output).toMatch(/kandev: downloading the helper for linux\/(amd64|arm64) from http/);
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
    } finally {
      container.kill("SIGKILL");
    }
  });
});
