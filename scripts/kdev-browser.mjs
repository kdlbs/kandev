import { DatabaseSync } from "node:sqlite";
import { spawn } from "node:child_process";
import { randomUUID } from "node:crypto";
import {
  existsSync,
  readFileSync,
  renameSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { createRequire } from "node:module";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

export const commands = [
  "open",
  "new-task",
  "send",
  "click",
  "press",
  "type",
  "upload",
  "snapshot",
  "screenshot",
  "record",
  "trace",
  "console",
  "network",
  "ws-events",
  "backend-logs",
  "perf-metrics",
  "wait-settle",
  "wait-reply",
  "close",
];
function publish(path, value) {
  const temp = path + "." + randomUUID();
  writeFileSync(temp, JSON.stringify(value), { mode: 0o600 });
  renameSync(temp, path);
}
async function wait(path, ms) {
  const deadline = Date.now() + ms;
  while (!existsSync(path)) {
    if (Date.now() > deadline)
      throw Error(
        "Browser timeout. The action may still complete. Check the app for its result before retrying.",
      );
    await sleep(75);
  }
  return JSON.parse(readFileSync(path, "utf8"));
}

function alive(pid) {
  if (!Number.isSafeInteger(pid) || pid <= 1)
    throw Error("Invalid browser process metadata");
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    if (error.code === "ESRCH") return false;
    throw error;
  }
}

// A private mailbox keeps browser state across CLI calls without a debug port.
export async function request(dir, args, name) {
  const ready = join(dir, "browser.ready");
  const input = join(dir, "request");
  const lock = new DatabaseSync(join(dir, "browser.sqlite"));
  try {
    try {
      lock.exec("BEGIN EXCLUSIVE");
    } catch (error) {
      if (error.errcode === 5) throw Error("Browser operation in progress");
      throw error;
    }
    if (
      existsSync(ready) &&
      !alive(JSON.parse(readFileSync(ready, "utf8")).pid)
    )
      rmSync(ready);
    if (existsSync(input)) {
      if (existsSync(ready))
        throw Error(
          "Browser operation in progress. Inspect its outcome before retrying.",
        );
      rmSync(input);
    }
    if (!existsSync(ready)) {
      if (args[0] === "close") return { closed: true };
      if (args[0] !== "open") throw Error("Run open first");
      const child = spawn(
        process.execPath,
        [process.argv[1], "serve", "--instance", name],
        { detached: true, stdio: "ignore" },
      );
      child.unref();
    }
    const { session } = await wait(ready, 30000);
    const id = randomUUID();
    const reply = join(dir, id);
    publish(input, { args, id, session });
    const response = await wait(reply, 65000);
    rmSync(reply);
    if (response.error) throw Error(response.error);
    return response;
  } finally {
    lock.close();
  }
}

function observe(page, record) {
  page.on("console", (msg) => record("console", { level: msg.type() }));
  page.on("pageerror", () => record("console", { level: "error" }));
  page.on("response", (response) =>
    record("network", {
      method: response.request().method(),
      status: response.status(),
      kind: response.request().resourceType(),
    }),
  );
  page.on("websocket", (socket) => {
    for (const event of ["framesent", "framereceived", "close"])
      socket.on(event, (frame) => {
        let action;
        try {
          const value = JSON.parse(frame.payload).action;
          if (/^[a-z_.]{1,70}$/.test(value)) action = value;
        } catch {}
        record("ws-events", { event, action });
      });
  });
}

async function action(
  { page, web, home, logs, output, events },
  [cmd, a, b],
  id,
) {
  const target = () => {
    if (!a || !b) throw Error("Role and name required");
    return page.getByRole(a, { name: b, exact: true });
  };
  const path = join(output, id + ".png");
  switch (cmd) {
    case "open": {
      const url = new URL(a || "/", web);
      if (url.origin !== web || url.username || url.password) throw Error();
      await page.goto(url.href);
      await page.locator("body").waitFor();
      break;
    }
    case "new-task":
      await page
        .getByTestId("create-task-button")
        .filter({ visible: true })
        .click();
      await page.getByTestId("task-title-input").fill(a);
      await page
        .getByTestId("task-description-input")
        .fill(b || "/e2e:simple-message");
      await page
        .getByTestId("agent-profile-selector")
        .filter({ hasText: /mock/i })
        .waitFor();
      await page.getByTestId("submit-start-agent").click();
      await page.waitForURL(/\/t\/[^/]+/);
      await page
        .getByTestId("submit-message-button")
        .filter({ visible: true })
        .waitFor();
      break;
    case "send": {
      const editor = page.locator(".tiptap.ProseMirror:visible");
      await editor.fill(a);
      await page
        .getByTestId("submit-message-button")
        .filter({ visible: true })
        .click();
      await page
        .getByTestId("user-message-bubble")
        .getByText(a, { exact: true })
        .waitFor();
      break;
    }
    case "wait-reply":
      await page
        .getByText('"' + a + '". Everything looks good!', { exact: false })
        .waitFor();
      break;
    case "press":
      await page.keyboard.press(a);
      break;
    case "click":
      await target().click();
      break;
    case "type":
      await page.getByLabel(a, { exact: true }).fill(b);
      break;
    case "upload":
      await page.getByLabel(a, { exact: true }).setInputFiles({
        name: "fixture.txt",
        mimeType: "text/plain",
        buffer: Buffer.from("Verification fixture"),
      });
      break;
    case "wait-settle":
      await target().waitFor();
      await page.evaluate(() => document.fonts.ready.then(() => undefined));
      break;
    case "snapshot":
      return { tree: await page.locator("body").ariaSnapshot() };
    case "screenshot":
      await page.screenshot({
        path,
        animations: "disabled",
        mask: [page.locator('input[type="password"]')],
      });
      return { path };
    case "network":
    case "console":
    case "ws-events":
      return { events: events.filter((e) => e.type === cmd) };
    case "trace":
      publish(join(output, id + ".json"), events);
      return { path: join(output, id + ".json") };
    case "backend-logs": {
      const lines = readFileSync(
        logs ? join(logs, "backend.out.log") : join(home, "backend.log"),
        "utf8",
      ).split("\n");
      return {
        lines: lines.length,
        errors: lines.filter((line) => /error|failed|fatal/i.test(line)).length,
      };
    }
    case "perf-metrics":
      return page.evaluate(() => ({
        navigationMs: performance.getEntriesByType("navigation")[0]?.duration,
        paints: performance
          .getEntriesByType("paint")
          .map(({ name, startTime }) => ({ name, ms: startTime })),
      }));
    default:
      throw Error();
  }
  return { ok: true, route: new URL(page.url()).pathname };
}

export async function serve({ dir, root, instance, verifyOwner, output }) {
  const session = randomUUID();
  const ready = join(dir, "browser.ready"),
    input = join(dir, "request");
  const { chromium } = createRequire(join(root, "apps/web/package.json"))(
    "@playwright/test",
  );
  const browser = await chromium.launch();
  const context = await browser.newContext({ recordVideo: { dir: output } });
  const page = await context.newPage();
  page.setDefaultTimeout(20000);
  page.setDefaultNavigationTimeout(45000);
  await page.addInitScript(() =>
    localStorage.setItem("kandev.onboarding.completed", "true"),
  );
  await context.route("**/*", (route) => {
    const url = new URL(route.request().url());
    return [instance.web, instance.backend].includes(url.origin)
      ? route.continue()
      : route.abort();
  });
  let operation;
  const events = [];
  observe(page, (type, data) => {
    events.push({ type, ...data, operation, at: Date.now() });
    if (events.length > 500) events.shift();
  });
  let deadline = Date.now() + 600000;
  publish(ready, { session, pid: process.pid });
  try {
    while (Date.now() < deadline && browser.isConnected()) {
      if (!existsSync(input)) {
        await sleep(75);
        continue;
      }
      const {
        args,
        id,
        session: owner,
      } = JSON.parse(readFileSync(input, "utf8"));
      if (session !== owner || !/^[a-f0-9-]{36}$/.test(id)) {
        rmSync(input);
        continue;
      }
      // Keep the request visible until the action settles, even if its client exits.
      function finish(response) {
        rmSync(input);
        publish(reply, response);
      }
      operation = id;
      deadline = Date.now() + 600000;
      const reply = join(dir, id);
      try {
        if (args[0] === "close" || args[0] === "record") {
          await context.close();
          const video = await page.video().path();
          rmSync(ready, { force: true });
          finish({ closed: true, video });
          break;
        }
        verifyOwner();
        const result = await action(
          { page, output, events, ...instance },
          args,
          id,
        );
        finish({ operation, session, ...result });
      } catch (error) {
        finish({
          error:
            args[0] +
            " " +
            (error.name === "TimeoutError" ? "timeout" : "failed") +
            ". Inspect snapshot and doctor before retrying.",
        });
      }
    }
  } finally {
    if (
      existsSync(ready) &&
      JSON.parse(readFileSync(ready, "utf8")).session === session
    )
      rmSync(ready, { force: true });
    await browser.close();
  }
}
