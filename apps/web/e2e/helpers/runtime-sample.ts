import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import type { BackendContext } from "../fixtures/backend";
import { expect } from "../fixtures/test-base";
import { GitHelper, makeGitEnv } from "./git-helper";
import { dwell } from "./causal-waits";

export async function seedRuntime(backend: BackendContext) {
  const repo = path.join(backend.tmpDir, "repos", "e2e-repo");
  const git = new GitHelper(repo, makeGitEnv(backend.tmpDir));
  for (let i = 0; i < 10000; i++) git.createFile("load/" + i + ".txt", "seed\n");
  git.stageAll();
  git.commit("runtime seed");
  await backend.restart({ GIT_TRACE2_EVENT: path.join(backend.tmpDir, "git.jsonl") });
}

// Include reaped children via cutime/cstime and all still-live descendants.
function tree(pid: number) {
  let ticks = 0,
    rss = 0;
  const visit = (id: string) => {
    try {
      const root = "/proc/" + id;
      const stat = fs.readFileSync(root + "/stat", "utf8");
      const fields = stat
        .slice(stat.lastIndexOf(") ") + 2)
        .split(" ")
        .map(Number);
      ticks += fields.slice(11, 15).reduce((a, b) => a + b, 0);
      rss += fields[21];
      for (const tid of fs.readdirSync(root + "/task")) {
        const children = fs.readFileSync(root + "/task/" + tid + "/children", "utf8").trim();
        if (children) children.split(" ").forEach(visit);
      }
    } catch (error) {
      // A child can exit between enumeration and opening or reading its stat file.
      const code = (error as NodeJS.ErrnoException).code;
      if (id === String(pid) || (code !== "ENOENT" && code !== "ESRCH")) throw error;
    }
  };
  visit(String(pid));
  return { ticks, rss };
}

function gitCounts(file: string, offset: number) {
  const counts: Record<string, number> = {};
  for (const line of fs.readFileSync(file).subarray(offset).toString().split("\n")) {
    if (!line.endsWith("}")) continue;
    const row = JSON.parse(line);
    if (row.event === "cmd_name") counts[row.name] = (counts[row.name] ?? 0) + 1;
  }
  return counts;
}

// Loss counters of the backend's own log sinks, as published in a diagnostic bundle.
async function sinkLosses(backend: BackendContext) {
  const api = backend.baseUrl + "/api/v1/system/logs/bundles";
  const created = await fetch(api, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ sources: ["backend"] }),
  });
  if (!created.ok) throw Error("Diagnostic bundle rejected: " + created.status);
  const { id } = (await created.json()) as { id: string };
  await expect
    .poll(async () => (await (await fetch(api + "/" + id)).json()).status, { timeout: 60000 })
    .toMatch(/^(ready|partial)$/);
  const archive = path.join(backend.tmpDir, "diagnostics.zip");
  const download = await fetch(api + "/" + id + "/download");
  fs.writeFileSync(archive, Buffer.from(await download.arrayBuffer()));
  const manifest = JSON.parse(
    execFileSync("python3", [
      "-I",
      "-c",
      "import sys,zipfile; sys.stdout.buffer.write(zipfile.ZipFile(sys.argv[1]).read('manifest.json'))",
      archive,
    ]).toString(),
  ) as { backend_sink_statistics?: { lost: Record<string, Record<string, number>> }[] };
  const sinks = manifest.backend_sink_statistics;
  if (!sinks?.length) throw Error("Missing log sink telemetry");
  return sinks
    .flatMap((sink) => Object.values(sink.lost).flatMap((reasons) => Object.values(reasons)))
    .reduce((a, b) => a + b, 0);
}

// Occurrences of one debug record written to the backend log after `offset`.
function records(backend: BackendContext, offset: number, message: string) {
  const text = fs.readFileSync(backend.logPath).subarray(offset).toString();
  return text.split("\n").filter((line) => line.includes("DEBUG") && line.includes(message)).length;
}

export async function sampleRuntime(backend: BackendContext) {
  await dwell(
    process.env.RUNTIME_SMOKE ? 1000 : 90000,
    "poll-interval",
    "allow Git startup grace and one slow interval",
  );
  const pid = backend.pid();
  if (!pid) throw Error("Missing backend process");
  const trace = path.join(backend.tmpDir, "git.jsonl");
  const offset = fs.statSync(trace).size;
  const logOffset = fs.statSync(backend.logPath).size;
  const before = tree(pid);
  let peak = before.rss;
  const sample = setInterval(() => {
    peak = Math.max(peak, tree(pid).rss);
  }, 1000);
  try {
    await dwell(
      process.env.RUNTIME_SMOKE ? 6000 : 120000,
      "poll-interval",
      "measure four idle background polling intervals",
    );
    const steady = tree(pid);
    const verbs = gitCounts(trace, offset);
    const steadyGit = ["status", "diff-files", "ls-files"].reduce(
      (n, key) => n + (verbs[key] ?? 0),
      0,
    );
    if (!steadyGit) throw Error("Missing foreground Git observations");
    const idleRecords = records(backend, logOffset, "usage history projection idle");
    const burstLogOffset = fs.statSync(backend.logPath).size;
    const burstOffset = fs.statSync(trace).size;
    return {
      stop: () => clearInterval(sample),
      finish: async (checkpoints: number) => {
        clearInterval(sample);
        const end = tree(pid);
        const getconf = (key: string) => Number(execFileSync("getconf", [key]));
        const db = path.join(backend.tmpDir, "kandev.db");
        const log = fs.readFileSync(backend.logPath, "utf8");
        const checkpointRecords = records(
          backend,
          burstLogOffset,
          "turn checkpoint capture timings",
        );
        const losses = await sinkLosses(backend);
        const deletion = log
          .split("\n")
          .filter((line) => line.includes("task deletion timings"))
          .map((line) =>
            line.match(/(?:writer_entry|prepare|cascade|cleanup|commit)[" :=]+[\d.µa-z]+/g),
          );
        return {
          steadyGit,
          verbs,
          burst: gitCounts(trace, burstOffset),
          peakRssBytes: peak * getconf("PAGESIZE"),
          steadyCpuSeconds: (steady.ticks - before.ticks) / getconf("CLK_TCK"),
          cpuSeconds: (end.ticks - before.ticks) / getconf("CLK_TCK"),
          dbBytes: fs.statSync(db).size,
          walBytes: fs.statSync(db + "-wal", { throwIfNoEntry: false })?.size ?? 0,
          idleRecords,
          checkpointRecords,
          losses,
          checkpoints,
          deletion,
        };
      },
    };
  } catch (error) {
    clearInterval(sample);
    throw error;
  }
}

export function completedCheckpoints(backend: BackendContext, id: string) {
  const db = path.join(backend.tmpDir, "kandev.db");
  return Number(
    execFileSync("python3", [
      "-c",
      `import sqlite3,sys
db=sqlite3.connect("file:"+sys.argv[1]+"?mode=ro",uri=True)
print(db.execute("SELECT COUNT(DISTINCT turn_id) FROM turn_change_sets WHERE session_id=? AND start_accepted AND complete AND availability='ready'",(sys.argv[2],)).fetchone()[0])`,
      db,
      id,
    ]),
  );
}
