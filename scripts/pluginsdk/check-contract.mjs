import { appendFileSync, mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { parseArgs } from "node:util";
import {
  planSDKRelease,
  recordPath,
  validateRecord,
} from "../release/plugin-sdk.mjs";
import { syncRecord } from "./sync-record.mjs";
import { entry, snapshot } from "./contract-inputs.mjs";
import { compareProto } from "./contract-proto.mjs";

function policy(previous, current, changed, report) {
  if (report.breaks.length && current.change_kind !== "breaking")
    report.policyErrors.push("Declare change_kind breaking");
  else if (report.additions.length && current.change_kind === "patch")
    report.policyErrors.push("Additions require at least change_kind additive");
  try {
    planSDKRelease(current, previous, changed, null);
  } catch (error) {
    report.policyErrors.push(error.message);
  }
}

async function compare(temp, report) {
  const {
    values: { base, commit },
  } = parseArgs({
    options: {
      base: { type: "string" },
      commit: { type: "string" },
      "required-gate": { type: "boolean" },
    },
  });
  report.baseline = { tag: base, commit };
  const { candidate, changed, deleted } = snapshot(base, commit, temp);
  report.candidate = candidate;
  report.deleted = deleted;
  const old = join(temp, "base");
  const next = join(temp, "candidate");
  const read = (root, path) => readFileSync(join(root, path), "utf8");
  const previous = JSON.parse(read(old, recordPath));
  const current = JSON.parse(read(next, recordPath));
  validateRecord(previous);
  validateRecord(current, true);
  if (base !== "pluginsdk/v" + previous.sdk_version)
    throw new Error("Baseline SDK version differs from tag");
  await syncRecord(old, true);
  await syncRecord(next, true);
  report.candidate.version = current.sdk_version;
  report.review = changed.filter(
    (path) =>
      path !== entry &&
      !path.endsWith(".proto") &&
      !(path.startsWith("pluginsdk/proto/") && path.endsWith(".pb.go")) &&
      !path.endsWith("/sdk-release.json"),
  );
  const { compareTypes } = await import("./contract-types.mjs");
  await compareProto(old, next, report);
  compareTypes(read(old, entry), read(next, entry), report);
  for (const api of previous.api_versions)
    if (!current.api_versions.includes(api))
      report.breaks.push("Removed api_version " + api);
  for (const api of current.api_versions)
    if (!previous.api_versions.includes(api))
      report.additions.push("Added api_version " + api);
  policy(previous, current, changed, report);
  report.classification = report.breaks.length
    ? "breaking"
    : report.additions.length
      ? "additive"
      : "unchanged";
  return report.policyErrors.length || (report.breaks.length && !requiredGate) ? 1 : 0;
}

const report = { additions: [], breaks: [], policyErrors: [], review: [] };
const requiredGate = process.argv.includes("--required-gate");
let temp;
try {
  temp = mkdtempSync(join(tmpdir(), "sdk-comparison-"));
  process.exitCode = await compare(temp, report);
} catch (error) {
  report.classification = "inconclusive";
  report.error = error.message.replaceAll(temp ?? "\0", "<comparison>");
  process.exitCode = 2;
} finally {
  if (temp) rmSync(temp, { recursive: true, force: true });
}
report.additions.sort();
report.breaks.sort();
if (requiredGate && process.env.GITHUB_STEP_SUMMARY) {
  const lines = [
    "## Plugin SDK compatibility",
    `Result: ${report.classification ?? "inconclusive"}.`,
    `Policy errors: ${report.policyErrors.length}.`,
    `### Breaking changes (${report.breaks.length})`,
    ...(report.breaks.length ? report.breaks.map((finding) => `- ${finding}`) : ["- None."]),
    "### Policy errors",
    ...(report.policyErrors.length
      ? report.policyErrors.map((error) => `- ${error}`)
      : ["- None."]),
    ...(report.error ? [`### Comparison error`, `- ${report.error}`] : []),
    "",
  ];
  appendFileSync(process.env.GITHUB_STEP_SUMMARY, lines.join("\n"), "utf8");
}
console.log(JSON.stringify(report, null, 2));
