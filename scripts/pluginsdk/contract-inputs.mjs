import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  existsSync,
  lstatSync,
  mkdirSync,
  readFileSync,
  writeFileSync,
} from "node:fs";
import { dirname, join, normalize } from "node:path";
import {
  contractInputs,
  isContractInput,
  recordPath,
  npmRecordPath,
} from "../release/plugin-sdk.mjs";

export const entry = "apps/packages/plugin-sdk/src/index.ts";
const config = [
  recordPath,
  npmRecordPath,
  "pluginsdk/Makefile",
  "pluginsdk/proto/buf.yaml",
  "pluginsdk/proto/buf.gen.yaml",
];
const required = [
  ...config,
  entry,
  "apps/packages/plugin-sdk/package.json",
  "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
];
const roots = [
  ...new Set([
    ...config,
    ...contractInputs.include.map((pattern) => {
      const prefix = pattern.split("*")[0];
      return pattern.includes("*")
        ? prefix.slice(0, prefix.lastIndexOf("/"))
        : prefix;
    }),
  ]),
];

function git(args, input) {
  return execFileSync("git", ["--no-replace-objects", ...args], {
    input,
    maxBuffer: 32 * 1024 * 1024,
    stdio: ["pipe", "pipe", "pipe"],
  });
}

function selected(path) {
  return config.includes(path) || isContractInput(path);
}

function baseline(commit) {
  const entries = git(["ls-tree", "-rz", commit, "--", ...roots])
    .toString()
    .split("\0")
    .filter(Boolean);
  const files = new Map();
  for (const row of entries) {
    const path = row.slice(row.indexOf("\t") + 1);
    if (!selected(path)) continue;
    const [mode, kind, oid] = row.split("\t")[0].split(" ");
    if (kind !== "blob" || mode === "120000")
      throw new Error("Invalid baseline link: " + path);
    files.set(path, oid);
  }
  // Request blobs by object ID so filenames cannot change the batch protocol.
  const bytes = git(
    ["cat-file", "--batch"],
    [...files.values()].join("\n") + "\n",
  );
  let offset = 0;
  for (const [path, oid] of files) {
    const end = bytes.indexOf(10, offset);
    const [id, kind, length] = bytes.toString("utf8", offset, end).split(" ");
    if (id !== oid || kind !== "blob" || !/^\d+$/.test(length))
      throw new Error("Missing blob: " + path);
    offset = end + 1 + Number(length);
    if (bytes[offset] !== 10) throw new Error("Truncated blob: " + path);
    files.set(path, bytes.subarray(end + 1, offset));
    offset++;
  }
  return files;
}

function readCandidate(path) {
  for (let parent = path; parent !== "."; parent = dirname(parent)) {
    const stat = lstatSync(parent, { throwIfNoEntry: false });
    if (stat?.isSymbolicLink()) throw new Error("Unexpected link: " + parent);
  }
  if (!existsSync(path)) return;
  if (!lstatSync(path).isFile())
    throw new Error("Expected regular file: " + path);
  return readFileSync(path);
}

export function snapshot(base, commit, temp) {
  if (
    !/^pluginsdk\/v\d+\.\d+\.\d+$/.test(base) ||
    !/^[a-f0-9]{40}$/.test(commit)
  )
    throw new Error("Expected --base pluginsdk/vX.Y.Z and --commit <full SHA>");
  const resolved = git([
    "rev-parse",
    "--verify",
    "refs/tags/" + base + "^{commit}",
  ])
    .toString()
    .trim();
  if (resolved !== commit)
    throw new Error("SDK tag does not match expected commit");
  const previous = baseline(commit);
  const paths = new Set([...previous.keys(), ...required]);
  const listed = git(["ls-files", "-z", "--cached", "--others", "--", ...roots])
    .toString()
    .split("\0");
  for (const path of listed) if (path && selected(path)) paths.add(path);
  const hash = createHash("sha256");
  const changed = [];
  const deleted = [];
  for (const path of [...paths].sort()) {
    if (
      normalize(path) !== path ||
      path.startsWith("/") ||
      path.startsWith("../")
    )
      throw new Error("Invalid SDK path");
    const old = previous.get(path);
    const current = readCandidate(path);
    if (required.includes(path) && (!current || !old))
      throw new Error("Missing required input: " + path);
    if (!old && !current) continue;
    hash.update(JSON.stringify([path, current?.length ?? null]));
    if (current) hash.update(current);
    if (!current) deleted.push(path);
    if (!old || !current || !current.equals(old)) changed.push(path);
    for (const [dir, data] of [
      ["base", old],
      ["candidate", current],
    ]) {
      if (!data) continue;
      const dest = join(temp, dir, path);
      mkdirSync(dirname(dest), { recursive: true });
      writeFileSync(dest, data);
    }
  }
  return {
    changed,
    deleted,
    candidate: {
      head: git(["rev-parse", "HEAD"]).toString().trim(),
      digest: hash.digest("hex"),
    },
  };
}
