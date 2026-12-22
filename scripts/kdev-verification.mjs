import { DatabaseSync } from "node:sqlite";
import { execFileSync } from "node:child_process";
import {
  existsSync,
  readFileSync,
  writeFileSync,
  mkdirSync,
  renameSync,
  readdirSync,
  rmSync,
} from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
const root = fileURLToPath(new URL("../", import.meta.url));
const map = ".agents/skills/control-kandev/references/features/";
const read = (file) => readFileSync(join(root, file), "utf8");
const git = (...args) =>
  execFileSync("git", args, {
    cwd: root,
    encoding: "utf8",
    maxBuffer: 16 * 1024 * 1024,
  });
const list = (...args) =>
  git(...args)
    .split("\0")
    .filter(Boolean);
const unique = (items) => [...new Set(items)].sort();

export function inventory() {
  const rows = [];
  const add = (kind, id) => rows.push(kind + ":" + id);
  const files = list(
    "ls-files",
    "-z",
    "--cached",
    "--others",
    "--exclude-standard",
    "apps/web/src",
    "apps/web/app",
    "apps/web/components",
    "apps/web/hooks",
  );
  for (const file of files) {
    if (!existsSync(join(root, file)) || /\.test\.|\.stories\./.test(file))
      continue;
    if (file.endsWith("/page.tsx")) add("page", file.slice(13, -9));
    if (/^apps\/web\/src\/.*routes.*\.tsx?$/.test(file))
      for (const [, route] of read(file).matchAll(/"(\/[\w/-]*)"/g))
        add("route", route);
    if (file.endsWith("/spa-routes.tsx")) {
      for (const [, pattern] of read(file).matchAll(
        /\.match\(\/\^(.+?)\$\/\)/g,
      ))
        add(
          "route",
          pattern.replaceAll("\\/", "/").replaceAll("([^/]+)", ":id"),
        );
    }
    if (
      !/\.(tsx|ts)$/.test(file) ||
      !/^apps\/web\/(components|hooks)/.test(file)
    )
      continue;
    const text = read(file);
    if (!text.includes("useRegisterCommands(")) continue;
    add("provider", file);
    for (const [, id] of text.matchAll(/\bid:\s*"([\w.-]+)"/g))
      add("command", id + "@" + file);
  }
  for (const [, id] of read(
    "apps/web/lib/state/layout-manager/renderable-components.ts",
  ).matchAll(/^  "([^"]+)",/gm))
    add("panel", id);
  for (const [, id] of read("apps/web/e2e/playwright.config.ts").matchAll(
    /name: "([^"]+)"/g,
  ))
    add("project", id);
  return [
    ...unique(rows.filter((row) => row.startsWith("route:"))),
    ...rows.filter((row) => !row.startsWith("route:")),
  ].sort();
}

export function reconcile(actual, expected) {
  const duplicates = unique(
    [...actual, ...expected].filter(
      (id) =>
        actual.indexOf(id) !== actual.lastIndexOf(id) ||
        expected.indexOf(id) !== expected.lastIndexOf(id),
    ),
  );
  return {
    duplicates,
    missing: unique(actual.filter((id) => !expected.includes(id))),
    stale: unique(expected.filter((id) => !actual.includes(id))),
  };
}
export function audit() {
  const expected = read(map + "inventory.txt")
    .trim()
    .split(/\r?\n/);
  const diff = reconcile(inventory(), expected);
  const domains = read(map + "domains.md");
  const broken = [...domains.matchAll(/\]\(([^)]+)\)/g)]
    .map((m) => m[1])
    .filter((file) => !existsSync(join(root, map, file)));
  return {
    ...diff,
    broken,
    ok: !broken.length && Object.values(diff).every((group) => !group.length),
    coverage: "static inventory only",
    manual: domains
      .split("\n")
      .filter((line) => line.startsWith("### "))
      .map((line) => line.slice(4)),
  };
}

const risks = [
  [
    /task|kanban|workflow|repository|workspace/i,
    ["creation", "conversation"],
    "write, reload and verify workspace isolation",
  ],
  [
    /chat|composer|message|input|stream/i,
    ["conversation", "recovery"],
    "focus, delivery order and reconnect",
  ],
  [
    /session|lifecycle|(?:^|[\/._-])agent(?:ctl|s)?(?:$|[\/._-])|socket|gateway|queue|runtime/i,
    ["recovery", "conversation"],
    "pause, restart and stale delivery",
  ],
  [
    /layout|\.tsx$|\.css$/i,
    ["creation", "conversation", "recovery"],
    "review simplicity and visual quality on desktop and phone",
  ],
  [
    /provider|auth|integration|executor/i,
    ["creation", "recovery"],
    "permission denial and timeout",
  ],
  [
    /kdev-|e2e\/fixtures|shared|packages\/|lib\/state/i,
    ["creation", "conversation", "recovery"],
    "shared harness or state",
  ],
];
export function select(files) {
  const selected = new Set(),
    review = [],
    reasons = [];
  for (const file of files) {
    const matches = file.startsWith(".agents/")
      ? []
      : risks.filter(([pattern]) => pattern.test(file));
    if (!matches.length) review.push(file);
    for (const [, ids, reason] of matches) {
      ids.forEach((id) => selected.add(id));
      reasons.push({ file, ids, reason });
    }
  }
  const excluded = ["creation", "conversation", "recovery"]
    .filter((id) => !selected.has(id))
    .map((id) => ({
      id,
      reason: "No mapped dependency. Review manually before exclusion.",
    }));
  return { selected: [...selected], reasons, review, excluded };
}
export function changed(base) {
  const ref = git(
    "rev-parse",
    "--verify",
    "--end-of-options",
    base + "^{commit}",
  ).trim();
  return select(
    unique([
      ...list("diff", "--no-renames", "--name-only", "-z", ref, "--"),
      ...list(
        "diff",
        "--cached",
        "--no-renames",
        "--name-only",
        "-z",
        ref,
        "--",
      ),
      ...list("ls-files", "--others", "--exclude-standard", "-z"),
    ]),
  );
}
const MAX_CONTENTION_RETRIES = 2;

export function classifyFailure(error) {
  const message = String(error?.message ?? error ?? "");
  if (/credential|unauthorized|authentication|\b401\b|\b403\b|token/i.test(message))
    return { retryable: false, reason: "authentication_failure" };
  if (/AssertionError|assertion failed|product assertion|Playwright assertion/i.test(message))
    return { retryable: false, reason: "product_failure" };
  if (/\bEADDRINUSE\b|(?:port|address).{0,60}(?:already in use|in use)/i.test(message))
    return { retryable: true, reason: "EADDRINUSE" };
  if (
    /\b(?:EBUSY|ELOCKED)\b|\bresource (?:temporarily )?busy\b|(?:build|runner|workspace|cache|artifact).{0,80}\b(?:lock|busy|contention|in use)\b|\b(?:lock|busy|contention).{0,80}\b(?:build|runner|workspace|cache|artifact)\b/i.test(
      message,
    )
  )
    return { retryable: true, reason: "lock_contention" };
  return { retryable: false, reason: "unclassified_failure" };
}

export async function withContentionRecovery(
  operation,
  { idempotent = false, maxRetries = MAX_CONTENTION_RETRIES, wait = async () => {} } = {},
) {
  if (typeof operation !== "function") throw new TypeError("operation must be a function");
  if (!Number.isInteger(maxRetries) || maxRetries < 0 || maxRetries > MAX_CONTENTION_RETRIES)
    throw new RangeError("maxRetries must be between 0 and 2");
  let firstFailure = null;
  for (let attempt = 1; ; attempt++) {
    try {
      return {
        value: await operation(attempt),
        attempts: attempt,
        retries: attempt - 1,
        firstFailure,
      };
    } catch (error) {
      const failure = classifyFailure(error);
      firstFailure ??= failure;
      if (!idempotent || !failure.retryable || attempt > maxRetries) {
        const wrapped = new Error(error?.message ?? String(error), { cause: error });
        wrapped.recovery = {
          attempts: attempt,
          retries: attempt - 1,
          firstFailure,
          exhausted: idempotent && failure.retryable && attempt > maxRetries,
        };
        throw wrapped;
      }
      await wait(attempt, failure);
    }
  }
}

export function decision(causes, authorized) {
  if (!causes.length) return "verify";
  return !authorized || new Set(causes).size < causes.length
    ? "pause"
    : "repair";
}
export function compare({ before, after, baseline, current, limit }) {
  if (
    !baseline ||
    baseline !== current ||
    !Number.isFinite(limit) ||
    ![before, after].every(
      (a) =>
        Array.isArray(a) &&
        a.length >= 3 &&
        a.every((v) => Number.isFinite(v) && v >= 0),
    )
  )
    return { status: "unverified" };
  const stats = (a) => ({
    samples: a.length,
    median: a.toSorted((x, y) => x - y)[Math.floor(a.length / 2)],
    max: Math.max(...a),
  });
  const previous = stats(before),
    next = stats(after);
  const deltaMs = next.median - previous.median;
  return {
    previous,
    next,
    deltaMs,
    status: deltaMs <= limit ? "pass" : "fail",
  };
}
const cleanCheckout = () => !git("status", "--porcelain");
export async function maintain(folder, full, smoke, isClean = cleanCheckout) {
  mkdirSync(folder, { recursive: true, mode: 0o700 });
  const cursor = join(folder, "cursor");
  // SQLite releases the exclusive lock even when a sweep exits abruptly.
  const lease = new DatabaseSync(join(folder, "lease.sqlite"));
  try {
    try {
      lease.exec("BEGIN EXCLUSIVE");
    } catch (error) {
      if (error.errcode === 5)
        return { ok: false, blocked: "maintenance already running" };
      throw error;
    }
    let revision,
      result,
      stage = "checkout check";
    try {
      revision = git("rev-parse", "HEAD").trim();
      if (!isClean()) return { ok: false, revision, gaps: ["dirty checkout"] };
      stage = "inventory audit";
      const check = audit();
      stage = "impact selection";
      const selection =
        !full && existsSync(cursor)
          ? changed(readFileSync(cursor, "utf8"))
          : null;
      stage = "journey sweep";
      const run =
        check.ok && (!selection || selection.selected.length) ? await smoke() : null;
      stage = "final checks";
      const gaps = [];
      if (!check.ok) gaps.push("inventory drift");
      if (selection?.review.length) gaps.push("unmapped impact");
      if (run && !run.ok)
        gaps.push(
          run.projects.some((p) => p.blocked)
            ? "fixture unavailable"
            : "journey failed, classify before repair",
        );
      if (!isClean()) gaps.push("dirty checkout");
      if (revision !== git("rev-parse", "HEAD").trim())
        gaps.push("revision changed during sweep");
      result = {
        revision,
        check,
        selection,
        report: run?.output,
        gaps,
        ok: !gaps.length,
      };
    } catch {
      result = { revision, ok: false, gaps: [stage + " threw"] };
    }
    writeFileSync(join(folder, Date.now() + ".json"), JSON.stringify(result), {
      mode: 0o600,
    });
    const history = readdirSync(folder)
      .filter((name) => /^\d+\.json$/.test(name))
      .sort();
    for (const entry of history.slice(0, -30)) rmSync(join(folder, entry));
    if (result.ok) {
      writeFileSync(cursor + ".tmp", result.revision);
      renameSync(cursor + ".tmp", cursor);
    }
    return result;
  } finally {
    lease.close();
  }
}

// Compare an explicitly matched region. Callers mask dynamic content at capture.
export async function visual({ baseline, current, images, region }) {
  if (
    !baseline ||
    baseline !== current ||
    images?.length !== 2 ||
    !Array.isArray(region) ||
    region.length !== 4 ||
    !region.every(Number.isSafeInteger)
  )
    return { status: "unverified" };
  const { createRequire } = await import("node:module");
  const { chromium } = createRequire(join(root, "apps/web/package.json"))(
    "@playwright/test",
  );
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    return await page.evaluate(
      async ({ images, region }) => {
        const [x, y, w, h] = region;
        const pixels = [];
        for (const src of images) {
          const img = new Image();
          img.src = "data:image/png;base64," + src;
          await img.decode();
          if (
            x < 0 ||
            y < 0 ||
            w <= 0 ||
            h <= 0 ||
            x + w > img.width ||
            y + h > img.height ||
            w * h > 16000000
          )
            return { status: "unverified" };
          const canvas = document.createElement("canvas");
          canvas.width = w;
          canvas.height = h;
          const ctx = canvas.getContext("2d");
          ctx.drawImage(img, -x, -y);
          pixels.push(
            new Uint32Array(ctx.getImageData(0, 0, w, h).data.buffer),
          );
        }
        let changed = 0;
        for (let i = 0; i < pixels[0].length; i++)
          if (pixels[0][i] !== pixels[1][i]) changed++;
        return {
          status: changed ? "review" : "identical",
          changedPixels: changed,
          totalPixels: w * h,
        };
      },
      { images: images.map((file) => readFileSync(file, "base64")), region },
    );
  } finally {
    await browser.close();
  }
}
