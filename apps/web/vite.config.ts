import { bootstrapTheme } from "./lib/theme/theme-bootstrap";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import react from "@vitejs/plugin-react";
import { defineConfig, type Plugin } from "vite";

import {
  SourceMapError,
  buildSourceMapLookup,
  createRepoSourcePathResolver,
  isProvenGeneratedChunk,
  verifyLookupFiles,
  type SourceMapLookup,
} from "./e2e/scripts/source-map";
import { shouldBundlePseudoLocale } from "./lib/i18n/bundling";
import { serviceWorkerPlugin } from "./vite-plugins/service-worker";

const LOCALES_DIR = path.resolve(__dirname, "src/locales");
const SOURCE_MAPS_ENABLED = process.env.KANDEV_E2E_SOURCE_MAPS === "1";
const SOURCE_LOOKUP_PATH = path.resolve(
  __dirname,
  process.env.KANDEV_E2E_SOURCE_MAP_LOOKUP || "source-map-lookup.json",
);
const SOURCE_FAILURE_MARKER = path.resolve(__dirname, ".source-map-instrumentation-failed.json");

/**
 * One chunk per non-`en` locale, instead of one per locale-namespace file.
 *
 * `lib/i18n/index.ts` glob-imports the catalogs lazily, which by default emits a
 * chunk per JSON file — 29 namespaces × 3 locales. i18next is seeded with every
 * namespace and any surface may use any of them, so a locale is always loaded
 * whole; per-namespace chunks buy no smaller download and cost a non-English
 * boot 29 round trips before it can paint. Grouping makes that one request.
 *
 * Read from disk rather than mirroring `SUPPORTED_LOCALES`, so adding a locale
 * directory needs no edit here. `en` is deliberately absent: it is statically
 * imported into the entry chunk as the synchronous fallback.
 */
function localeChunkGroups() {
  return fs
    .readdirSync(LOCALES_DIR, { withFileTypes: true })
    .filter((entry) => entry.isDirectory() && entry.name !== "en")
    .map((entry) => ({
      name: `i18n-${entry.name}`,
      test: new RegExp(`/src/locales/${escapeRegExp(entry.name)}/[^/]+\\.json$`),
    }));
}

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

export default defineConfig({
  base: process.env.VITE_KANDEV_BASE_PATH || "/",
  server: {
    port: readPort(process.env.PORT),
    strictPort: Boolean(process.env.PORT),
    // Remote dev hosts (cloud VMs, LAN hostnames) are otherwise blocked by
    // Vite's DNS-rebinding host check. Opt in per environment with an
    // explicit comma-separated host list, e.g.
    // KANDEV_VITE_ALLOWED_HOSTS="a.example.com,b.example.com".
    allowedHosts: readAllowedHosts(process.env.KANDEV_VITE_ALLOWED_HOSTS),
  },
  preview: {
    port: readPort(process.env.PORT),
    strictPort: Boolean(process.env.PORT),
  },
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "."),
      "@kandev/ui": path.resolve(__dirname, "../packages/ui/src"),
      "@kandev/theme": path.resolve(__dirname, "../packages/theme/src"),
      "@kandev/types": path.resolve(__dirname, "../packages/types/src"),
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    ...(SOURCE_MAPS_ENABLED ? { sourcemap: "hidden" as const } : {}),
    rolldownOptions: {
      output: {
        ...(SOURCE_MAPS_ENABLED ? { sourcemapExcludeSources: true } : {}),
        advancedChunks: { groups: localeChunkGroups() },
      },
    },
  },
  plugins: [
    react(),
    pseudoLocaleBundling(),
    serviceWorkerPlugin(),
    sourceMapInstrumentation(SOURCE_MAPS_ENABLED),
    {
      name: "theme-bootstrap",
      transformIndexHtml() {
        return [
          { tag: "script", children: `(${bootstrapTheme.toString()})()`, injectTo: "head-prepend" },
        ];
      },
    },
  ],
});

function stripSourceMapReferences(value: string): string {
  return value
    .replace(/[ \t]*\/\/[#@]\s*sourceMappingURL=[^\r\n]*/g, "")
    .replace(/[ \t]*\/\*[#@]\s*sourceMappingURL=[\s\S]*?\*\//g, "");
}

function readMapSource(value: unknown): unknown {
  if (typeof value === "string") return value;
  if (value instanceof Uint8Array) return Buffer.from(value).toString("utf8");
  return value;
}

function writePrivateLookup(json: string): void {
  fs.mkdirSync(path.dirname(SOURCE_LOOKUP_PATH), { recursive: true });
  const temporary = `${SOURCE_LOOKUP_PATH}.${process.pid}.tmp`;
  fs.writeFileSync(temporary, json, { encoding: "utf8", mode: 0o600 });
  fs.renameSync(temporary, SOURCE_LOOKUP_PATH);
}

function writeInstrumentationFailure(error: unknown): Error {
  const code = error instanceof SourceMapError ? error.code : "instrumentation-failed";
  try {
    fs.writeFileSync(SOURCE_FAILURE_MARKER, JSON.stringify({ reason: code }), { mode: 0o600 });
  } catch {
    // The build hook still fails closed if the marker cannot be recorded.
  }
  return new Error(`KANDEV_E2E_SOURCE_MAPS_FAILED: ${code}`);
}

function comparePaths(left: string, right: string): number {
  if (left < right) return -1;
  return left > right ? 1 : 0;
}

type MutableBundleItem = {
  type: string;
  code?: string;
  source?: unknown;
  map?: unknown;
  modules?: Record<string, { renderedLength?: unknown } | undefined>;
  sourcemapFileName?: string | null;
};

function bundleItemKeys(
  bundle: Record<string, MutableBundleItem>,
  fileName: string,
): string | undefined {
  const output = bundle[fileName]!;
  return [output.sourcemapFileName, `${fileName}.map`].find(
    (candidate): candidate is string => Boolean(candidate) && Object.hasOwn(bundle, candidate!),
  );
}

function stripAssetReferences(bundle: Record<string, MutableBundleItem>): void {
  for (const [fileName, output] of Object.entries(bundle)) {
    if (output.type !== "asset" || typeof output.source !== "string") continue;
    if (fileName.endsWith(".css")) output.source = stripSourceMapReferences(output.source);
  }
}

function chunkLookupAsset(
  fileName: string,
  output: MutableBundleItem,
  rawMap: unknown,
  code: string,
  distDir: string,
): { assetPath: string; code: string; map?: unknown; generated?: boolean; mapDir: string } {
  const generated =
    !rawMap &&
    isProvenGeneratedChunk(
      (output.modules ?? {}) as Record<string, { renderedLength?: unknown } | undefined>,
    );
  if (!rawMap && !generated) throw new SourceMapError("map-missing");
  const assetPath = fileName.split(path.sep).join("/");
  return {
    assetPath,
    code,
    // Only proven generated/facade chunks may omit maps; application code
    // without a map fails instrumentation instead of becoming excluded.
    ...(rawMap ? { map: rawMap } : { generated: true }),
    mapDir: path.dirname(path.join(distDir, assetPath)),
  };
}

function collectLookupAssets(
  bundle: Record<string, MutableBundleItem>,
  distDir: string,
): {
  assets: Array<{
    assetPath: string;
    code: string;
    map?: unknown;
    generated?: boolean;
    mapDir: string;
  }>;
  mapAssets: string[];
  mappedChunks: number;
} {
  const assets: Array<{
    assetPath: string;
    code: string;
    map?: unknown;
    generated?: boolean;
    mapDir: string;
  }> = [];
  const mapAssets: string[] = [];
  let mappedChunks = 0;
  for (const [fileName, output] of Object.entries(bundle)) {
    if (fileName.endsWith(".map")) mapAssets.push(fileName);
    if (output.type !== "chunk") continue;
    const mapKey = bundleItemKeys(bundle, fileName);
    const mapOutput = mapKey ? bundle[mapKey] : undefined;
    const rawMap =
      output.map ??
      (mapOutput && mapOutput.type === "asset" ? readMapSource(mapOutput.source) : undefined);
    const code = stripSourceMapReferences(output.code ?? "");
    output.code = code;
    output.map = null;
    const asset = chunkLookupAsset(fileName, output, rawMap, code, distDir);
    if (rawMap) mappedChunks += 1;
    if (mapKey) mapAssets.push(mapKey);
    assets.push(asset);
  }
  assets.sort((left, right) => comparePaths(left.assetPath, right.assetPath));
  return { assets, mapAssets, mappedChunks };
}

function buildInstrumentedLookup(
  bundle: Record<string, MutableBundleItem>,
  distDir: string,
  repoRoot: string,
): SourceMapLookup {
  stripAssetReferences(bundle);
  const { assets, mapAssets, mappedChunks } = collectLookupAssets(bundle, distDir);
  if (mappedChunks === 0) throw new SourceMapError("map-missing");
  for (const key of new Set(mapAssets)) delete bundle[key];
  for (const output of Object.values(bundle)) {
    if (
      output.type === "chunk" &&
      output.code &&
      /\/\/[#@]\s*sourceMappingURL=|\/\*[#@]\s*sourceMappingURL=/.test(output.code)
    ) {
      output.code = stripSourceMapReferences(output.code);
    }
  }
  const revision =
    process.env.KANDEV_E2E_SOURCE_REVISION || process.env.GITHUB_SHA || readGitRevision(repoRoot);
  const runAttempt = Number(process.env.GITHUB_RUN_ATTEMPT ?? "1");
  return buildSourceMapLookup({
    source: {
      repository: process.env.GITHUB_REPOSITORY || "kdlbs/kandev",
      revision,
    },
    producer: {
      runId: process.env.GITHUB_RUN_ID || "local",
      runAttempt: Number.isInteger(runAttempt) && runAttempt >= 1 ? runAttempt : 1,
      job: process.env.GITHUB_JOB || "build",
    },
    assets,
    resolver: createRepoSourcePathResolver(repoRoot),
  }).lookup;
}

function sourceMapInstrumentation(enabled: boolean): Plugin {
  if (!enabled) return { name: "kandev:source-map-instrumentation" };
  let lookup: SourceMapLookup | null = null;
  let failed = false;
  const repoRoot = path.resolve(__dirname, "../..");
  const distDir = path.resolve(__dirname, "dist");
  return {
    name: "kandev:source-map-instrumentation",
    apply: "build",
    generateBundle: {
      order: "post",
      handler(_options, bundle) {
        try {
          fs.rmSync(SOURCE_FAILURE_MARKER, { force: true });
          fs.rmSync(SOURCE_LOOKUP_PATH, { force: true });
          const mutable = bundle as unknown as Record<string, MutableBundleItem>;
          lookup = buildInstrumentedLookup(mutable, distDir, repoRoot);
          writePrivateLookup(JSON.stringify(lookup));
        } catch (error) {
          failed = true;
          throw writeInstrumentationFailure(error);
        }
      },
    },
    closeBundle() {
      if (failed) return;
      try {
        if (!lookup) throw new SourceMapError("map-missing");
        verifyLookupFiles(lookup, distDir);
        fs.rmSync(SOURCE_FAILURE_MARKER, { force: true });
      } catch (error) {
        failed = true;
        throw writeInstrumentationFailure(error);
      }
    },
  };
}
function readGitRevision(repoRoot: string): string {
  try {
    return execFileSync("git", ["rev-parse", "HEAD"], {
      cwd: repoRoot,
      encoding: "utf8",
      stdio: ["ignore", "pipe", "ignore"],
    }).trim();
  } catch {
    return "local";
  }
}

/**
 * Defines `__KANDEV_PSEUDO_LOCALE_BUNDLED__`, which gates the `pseudo` catalog's
 * `import.meta.glob` in `lib/i18n/index.ts`. See `lib/i18n/bundling.ts` for why
 * the build invocation — not `import.meta.env.PROD` — decides this.
 *
 * A plugin rather than a top-level `define` because only the `config` hook is
 * handed `ConfigEnv.command`, and keeping the default export an object literal
 * leaves `vitest.config.ts`'s `mergeConfig(viteConfig, …)` working unchanged.
 */
function pseudoLocaleBundling(): Plugin {
  return {
    name: "kandev:i18n-pseudo-locale-bundling",
    config(_userConfig, env) {
      return {
        define: {
          __KANDEV_PSEUDO_LOCALE_BUNDLED__: JSON.stringify(
            shouldBundlePseudoLocale({ command: env.command, env: process.env }),
          ),
        },
      };
    },
  };
}

function readPort(value: string | undefined): number | undefined {
  if (!value) return undefined;
  const port = Number(value);
  return Number.isInteger(port) && port > 0 ? port : undefined;
}

/**
 * Reads the comma-separated KANDEV_VITE_ALLOWED_HOSTS override. Returns
 * undefined (Vite's default host policy) when unset, or the explicit host
 * list. Wildcards are deliberately unsupported: allowing every host would
 * expose the dev server to DNS-rebinding attacks, so only named hosts can
 * be opted in.
 */
function readAllowedHosts(value: string | undefined): string[] | undefined {
  if (!value) return undefined;
  return value
    .split(",")
    .map((host) => host.trim())
    .filter(Boolean);
}
