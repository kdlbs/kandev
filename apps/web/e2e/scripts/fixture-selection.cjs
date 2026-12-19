const DELIVERY_FIXTURE = "build-e2e-delivery-fixture";
const SEND_NOW_FIXTURE = "build-e2e-send-now-fixture";
const ALL_FIXTURES = [DELIVERY_FIXTURE, SEND_NOW_FIXTURE];

const AUDITED_SPEC_FIXTURES = new Map([
  ["tests/task/task-create-composition.spec.ts", []],
  ["tests/chat/send-now-not-delivered.spec.ts", [SEND_NOW_FIXTURE]],
  ["tests/chat/mobile-send-now-not-delivered.spec.ts", [SEND_NOW_FIXTURE]],
  ["tests/session/durable-record-recovery.spec.ts", [DELIVERY_FIXTURE]],
  ["tests/session/mobile-durable-record-recovery.spec.ts", [DELIVERY_FIXTURE]],
  ["tests/session/repeated-native-resume.spec.ts", [DELIVERY_FIXTURE]],
  ["tests/session/mobile-repeated-native-resume.spec.ts", [DELIVERY_FIXTURE]],
]);

const VALUE_OPTIONS = new Set([
  "--config",
  "--project",
  "--workers",
  "--shard",
  "--grep",
  "--grep-invert",
  "--reporter",
  "--output",
  "--timeout",
  "--retries",
  "--repeat-each",
  "--global-timeout",
  "--max-failures",
]);

const FLAG_OPTIONS = new Set([
  "--forbid-only",
  "--fully-parallel",
  "--list",
  "--quiet",
  "--update-snapshots",
  "--pass-with-no-tests",
  "--ignore-snapshots",
  "--fail-on-flaky-tests",
  "--debug",
]);

function normalizedSpecPath(value) {
  let normalized = value.replaceAll("\\", "/");
  const e2eMarker = normalized.lastIndexOf("/e2e/");
  if (e2eMarker >= 0) normalized = normalized.slice(e2eMarker + "/e2e/".length);
  if (normalized.startsWith("./e2e/")) normalized = normalized.slice("./e2e/".length);
  if (normalized.startsWith("e2e/")) normalized = normalized.slice("e2e/".length);
  return normalized.startsWith("tests/") ? normalized : undefined;
}

function consumeKnownOption(args, index, arg) {
  const equalsIndex = arg.indexOf("=");
  const option = equalsIndex < 0 ? arg : arg.slice(0, equalsIndex);
  if (VALUE_OPTIONS.has(option)) {
    if (equalsIndex < 0 && index + 1 >= args.length) return undefined;
    if (equalsIndex >= 0 && arg.slice(equalsIndex + 1) === "") return undefined;
    return index + (equalsIndex < 0 ? 1 : 0);
  }
  if (FLAG_OPTIONS.has(option) && equalsIndex < 0) return index;
  return undefined;
}

/**
 * Exact specs are the only evidence that permits an artifact to be omitted.
 * Unknown paths, globs, filters without an exact path, and unknown CLI options
 * keep the full fixture set.
 */
function resolveFixtureBuildTargets(argv) {
  const testCommand = argv.indexOf("test");
  const args = testCommand >= 0 ? argv.slice(testCommand + 1) : argv;
  const selectedFixtures = new Set();
  let selectedSpecCount = 0;

  for (let index = 0; index < args.length; index += 1) {
    const arg = args[index];
    if (arg === "--") continue;

    if (arg.startsWith("-")) {
      const nextIndex = consumeKnownOption(args, index, arg);
      if (nextIndex === undefined) return [...ALL_FIXTURES];
      index = nextIndex;
      continue;
    }

    const spec = normalizedSpecPath(arg);
    const dependencies = spec && AUDITED_SPEC_FIXTURES.get(spec);
    if (!dependencies) return [...ALL_FIXTURES];
    selectedSpecCount += 1;
    for (const dependency of dependencies) selectedFixtures.add(dependency);
  }

  if (selectedSpecCount === 0) return [...ALL_FIXTURES];
  return ALL_FIXTURES.filter((fixture) => selectedFixtures.has(fixture));
}

module.exports = { resolveFixtureBuildTargets };

if (require.main === module) {
  process.stdout.write(`${resolveFixtureBuildTargets(process.argv.slice(2)).join("\n")}\n`);
}
