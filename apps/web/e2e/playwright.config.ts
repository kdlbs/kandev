import { defineConfig, devices } from "@playwright/test";

const CI = !!process.env.CI;
const upgradeRun = ["upgrade-desktop", "upgrade-mobile"].includes(
  process.env.KANDEV_UPGRADE_PROJECT ?? "",
);

const dynamicRoutingDesktopSpecs = [
  /task\/dynamic-agent-routing\.spec\.ts/,
  /task\/dynamic-agent-routing-rollout\.spec\.ts/,
  /workflow\/dynamic-agent-profile\.spec\.ts/,
  /settings\/dynamic-utility-profile\.spec\.ts/,
  /office\/dynamic-agent-execution-profile\.spec\.ts/,
];
const dynamicRoutingMobileSpecs = [
  /task\/mobile-dynamic-agent-routing\.spec\.ts/,
  /office\/mobile-dynamic-agent-execution-profile\.spec\.ts/,
];
const dynamicRoutingAllSpecs = [...dynamicRoutingDesktopSpecs, ...dynamicRoutingMobileSpecs];

export default defineConfig({
  testDir: "./tests",
  // `fullyParallel: true` keeps direct local `--shard=N/M` runs at test level.
  // CI uses explicit duration-aware file manifests from e2e/scripts instead;
  // this setting preserves the existing local debugging behavior.
  //
  // Concurrency is still capped by `workers: 1` below — only one test runs at a
  // time per shard process, preserving the worker-scoped backend invariant that
  // the testPage fixture relies on (e2eReset before each test on a shared
  // backend). `fullyParallel: true` alone does not introduce intra-shard
  // parallelism unless workers > 1.
  //
  // Isolation strategy: multi-provider dynamic-routing specs run in dedicated
  // projects so the worker-scoped backend env overrides they restart with
  // cannot leak into specs that count agents or read the active-agent label.
  fullyParallel: true,
  forbidOnly: CI,
  failOnFlakyTests: !CI || process.env.E2E_FAIL_ON_FLAKY === "1",
  retries: CI ? 3 : 0,
  workers: 1,
  timeout: 60_000,
  // CI uses blob reporter for cross-shard merge-reports; local uses list.
  reporter: CI ? [["blob", { outputDir: "./blob-report" }]] : "list",
  outputDir: "./test-results",

  use: {
    trace: "on-first-retry",
    screenshot: process.env.KDEV_PILOT_MEDIA === "1" ? "on" : "only-on-failure",
    video: "on-first-retry",
  },

  projects: [
    ...(upgradeRun
      ? [
          {
            name: "upgrade-desktop",
            testMatch: /upgrade\/release-upgrade\.spec\.ts/,
            retries: 0,
            timeout: 600_000,
            use: { ...devices["Desktop Chrome"], trace: "retain-on-failure" as const },
          },
          {
            name: "upgrade-mobile",
            testMatch: /upgrade\/mobile-release-upgrade\.spec\.ts/,
            retries: 0,
            timeout: 600_000,
            use: { ...devices["Pixel 5"], trace: "retain-on-failure" as const },
          },
        ]
      : []),
    {
      name: "dynamic-routing",
      testMatch: dynamicRoutingDesktopSpecs,
      use: { ...devices["Desktop Chrome"] },
    },
    {
      name: "dynamic-routing-mobile",
      testMatch: dynamicRoutingMobileSpecs,
      use: { ...devices["Pixel 5"] },
    },
    {
      // Opt-in authentication specs restart the worker's backend with
      // KANDEV_AUTH_REQUIRED=true, which locks the whole API behind a login.
      // They live in their own project so that env can never leak into the
      // default suite (which assumes an open backend and a tokenless
      // ApiClient). Serial within the file; afterAll restarts to baseline.
      name: "auth",
      testMatch: /auth\/.*\.spec\.ts/,
      // mobile-users-* specs under tests/auth/ run in the mobile-chrome
      // project (Pixel 5) instead of here.
      testIgnore: /mobile-.*\.spec\.ts/,
      use: { ...devices["Desktop Chrome"] },
    },
    {
      // These tests require an Amp-free backend database before they create
      // the first saved profile. Keep them in their own worker so provider
      // state from another E2E file cannot seed that parent row first.
      name: "first-profile-capability",
      testMatch: /settings\/first-profile-capability-discovery\.spec\.ts/,
      use: { ...devices["Desktop Chrome"] },
    },
    {
      // Phone coverage uses a separate backend worker for the same invariant.
      name: "mobile-first-profile-capability",
      testMatch: /settings\/mobile-first-profile-capability-discovery\.spec\.ts/,
      use: { ...devices["Pixel 5"] },
    },
    {
      // These tests register Claude mock providers in the worker database.
      // Isolate them so the added provider cannot affect tests that count agents.
      name: "agent-setup-readiness",
      testMatch: [
        /settings\/agent-setup-readiness\.spec\.ts/,
        /task\/create-task-agent-setup\.spec\.ts/,
      ],
      use: { ...devices["Desktop Chrome"] },
    },
    {
      // Keep the phone variants isolated from other mobile tests for the same
      // mock provider registry invariant as the desktop readiness project.
      name: "mobile-agent-setup-readiness",
      testMatch: [
        /settings\/mobile-agent-setup-readiness\.spec\.ts/,
        /task\/mobile-create-task-agent-setup\.spec\.ts/,
      ],
      use: { ...devices["Pixel 5"] },
    },
    {
      name: "chromium",
      testIgnore: [
        /upgrade\/.*\.spec\.ts/,
        /mobile-.*\.spec\.ts/,
        // Container-backed tests (Docker, SSH, and Kubernetes executors) live in the
        // `containers` project and skip when Docker is not available locally.
        // See apps/web/e2e/README.md for what runs there.
        /docker\/.*\.spec\.ts/,
        /ssh\/.*\.spec\.ts/,
        /kubernetes\/.*\.spec\.ts/,
        /kubernetes-compat\/.*\.spec\.ts/,
        /git\/turn-changed-files-executors\.spec\.ts/,
        ...dynamicRoutingAllSpecs,
        // Auth specs run in the dedicated `auth` project (see above).
        /auth\/.*\.spec\.ts/,
        /settings\/first-profile-capability-discovery\.spec\.ts/,
        /settings\/agent-setup-readiness\.spec\.ts/,
        /task\/create-task-agent-setup\.spec\.ts/,
      ],
      use: { ...devices["Desktop Chrome"] },
    },
    {
      name: "mobile-chrome",
      testMatch: [
        /mobile-.*\.spec\.ts/,
        /layout\/usage-history-toggle\.spec\.ts/,
        /task\/opencode-scheduled-turn\.spec\.ts/,
      ],
      testIgnore: [
        /ssh\/.*\.spec\.ts/,
        /upgrade\/.*\.spec\.ts/,
        /settings\/mobile-first-profile-capability-discovery\.spec\.ts/,
        /settings\/mobile-agent-setup-readiness\.spec\.ts/,
        /task\/mobile-create-task-agent-setup\.spec\.ts/,
        ...dynamicRoutingAllSpecs,
      ],
      use: { ...devices["Pixel 5"] },
    },
    {
      // Real-container E2E. Opt-in: run with `playwright test --project=containers`.
      // Spawns the backend with KANDEV_E2E_CONTAINERS=1 (KANDEV_E2E_DOCKER=1
      // is honored as a deprecated alias for one release). Builds the
      // kandev-agent:e2e and kandev-sshd:e2e images and skips entirely on
      // hosts without a Docker daemon. Docker is used as the runtime for the
      // Docker executor's own containers, the sshd target the SSH executor
      // connects to, and the pinned Kind cluster used by Kubernetes specs.
      // Container-bound tests are slow, so they live in their own project to
      // keep the default CI fast.
      //
      // See apps/web/e2e/README.md for context and how to run locally.
      name: "containers",
      testMatch: [
        /docker\/.*\.spec\.ts/,
        /remote-docker\/.*\.spec\.ts/,
        /ssh\/.*\.spec\.ts/,
        /kubernetes\/.*\.spec\.ts/,
        /git\/turn-changed-files-executors\.spec\.ts/,
      ],
      use: { ...devices["Desktop Chrome"] },
      timeout: 180_000,
      // Local `--shard=N/6` runs can still split this project at test level.
      // CI uses explicit files from the duration-aware containers manifests.
      // Each CI shard is its own process, and workers:1 still serializes tests
      // within a shard, so the worker-scoped backend remains safe.
      fullyParallel: true,
    },
    {
      // Small API-only Kubernetes compatibility smoke. CI runs this once for
      // each supported server version; it intentionally does not multiply the
      // full browser lifecycle matrix in the `containers` project.
      name: "kubernetes-compat",
      testMatch: /kubernetes-compat\/.*\.spec\.ts/,
      use: { ...devices["Desktop Chrome"] },
      timeout: 300_000,
      fullyParallel: true,
    },
  ],

  // No webServer — each Playwright worker spawns its own frontend
  // via the backend fixture (see fixtures/backend.ts)

  globalSetup: upgradeRun ? "./upgrade-global-setup.ts" : "./global-setup.ts",
});
