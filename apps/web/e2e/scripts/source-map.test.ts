import { createHash } from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import {
  SourceMapError,
  buildSourceMapLookup,
  createRepoSourcePathResolver,
  decodeSourceMapAsset,
  encodeLookup,
  isProvenGeneratedChunk,
  loadedSourceUnits,
  mapExecutedSpans,
  parseLookup,
  verifyLookupFiles,
  type SourceMapLookup,
} from "./source-map";

const directories: string[] = [];
afterEach(() => {
  for (const directory of directories.splice(0))
    fs.rmSync(directory, { recursive: true, force: true });
});

const BASE64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
function vlq(value: number): string {
  let remaining = value < 0 ? (-value << 1) | 1 : value << 1;
  let encoded = "";
  do {
    let digit = remaining & 31;
    remaining >>>= 5;
    if (remaining > 0) digit |= 32;
    encoded += BASE64[digit]!;
  } while (remaining > 0);
  return encoded;
}

type MapSegment =
  | [generatedColumn: number]
  | [generatedColumn: number, source: number, line: number, column: number];
function encodeMappings(lines: MapSegment[][]): string {
  let previousSource = 0;
  let previousLine = 0;
  let previousColumn = 0;
  return lines
    .map((segments) => {
      let previousGenerated = 0;
      return segments
        .map((segment) => {
          const fields = [segment[0] - previousGenerated];
          previousGenerated = segment[0];
          if (segment.length === 4) {
            fields.push(
              segment[1] - previousSource,
              segment[2] - previousLine,
              segment[3] - previousColumn,
            );
            previousSource = segment[1];
            previousLine = segment[2];
            previousColumn = segment[3];
          }
          return fields.map(vlq).join("");
        })
        .join(",");
    })
    .join(";");
}

function fixtureRepo() {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-source-map-"));
  directories.push(root);
  for (const relative of [
    "apps/web/src/alpha.ts",
    "apps/web/src/beta.ts",
    "apps/packages/ui/src/gamma.ts",
    "apps/web/src/untracked.ts",
    "apps/web/src/copy.js",
  ]) {
    const filePath = path.join(root, relative);
    fs.mkdirSync(path.dirname(filePath), { recursive: true });
    fs.writeFileSync(filePath, `// ${relative}\n`);
  }
  fs.symlinkSync(path.join(root, "apps/web/src/alpha.ts"), path.join(root, "apps/web/src/link.ts"));
  const tracked = new Set([
    "apps/web/src/alpha.ts",
    "apps/web/src/beta.ts",
    "apps/packages/ui/src/gamma.ts",
    "apps/web/src/copy.js",
  ]);
  return { root, tracked, resolver: createRepoSourcePathResolver(root, tracked) };
}

function chunkFixture() {
  const repo = fixtureRepo();
  const mapDir = path.join(repo.root, "apps/web/dist/assets");
  const line0 = `const smile="😀"; const alpha=()=>1; const beta=()=>2;`;
  const line1 = `const a = alpha(); const b = beta();`;
  const markers = [
    "vendor",
    "virtual",
    "generated",
    "escape",
    "absolute",
    "protocol",
    "control",
    "untracked",
  ];
  const line2 = markers.map((marker) => `/*${marker}*/`).join(" ");
  const code = [line0, line1, line2].join("\n");
  const markerColumn = (marker: string) => line2.indexOf(`/*${marker}*/`);
  const sources = [
    "../../src/alpha.ts",
    "../../src/beta.ts",
    "../../node_modules/pkg/index.js",
    "\0vite/helper.js",
    "../../src/copy.js",
    "../../../../escape.ts",
    "/tmp/abs.ts",
    "https://example.invalid/x.ts",
    "../../src/bad\u0001.ts",
    "../../src/untracked.ts",
  ];
  const line0Segments: MapSegment[] = [
    [line0.indexOf("const alpha"), 0, 0, 0],
    [line0.indexOf("const beta"), 1, 0, 5],
  ];
  const line1Segments: MapSegment[] = [[0, 0, 1, 0]];
  const line2Segments: MapSegment[] = [
    [markerColumn("vendor"), 2, 2, 0],
    [markerColumn("virtual"), 3, 2, 1],
    [markerColumn("generated"), 4, 2, 2],
    [markerColumn("escape"), 5, 2, 3],
    [markerColumn("absolute"), 6, 2, 4],
    [markerColumn("protocol"), 7, 2, 5],
    [markerColumn("control"), 8, 2, 6],
    [markerColumn("untracked"), 9, 2, 7],
  ];
  const map = {
    version: 3,
    sources,
    sourcesContent: sources.map((_, index) => `SOURCE_SENTINEL_${index}`),
    mappings: encodeMappings([line0Segments, line1Segments, line2Segments]),
  };
  const otherCode = "aaaaabbbbbcccc";
  const otherMap = {
    version: 3,
    sources: ["../../src/alpha.ts", "../../src/beta.ts"],
    mappings: encodeMappings([[[0, 0, 0, 0], [5], [10, 1, 0, 1]]]),
  };
  const built = buildSourceMapLookup({
    source: { repository: "kdlbs/kandev", revision: "a".repeat(40) },
    producer: { runId: "1", runAttempt: 1, job: "build" },
    assets: [
      { assetPath: "assets/index.js", code, map, mapDir },
      { assetPath: "assets/other.js", code: otherCode, map: otherMap, mapDir },
    ],
    resolver: repo.resolver,
  });
  return { ...repo, mapDir, code, line0, line2, otherCode, ...built };
}

describe("source map ranges", () => {
  it("maps only executed original paths and keeps sentinels out of the lookup", () => {
    const fixture = chunkFixture();
    expect(fixture.lookup.paths).toEqual(["apps/web/src/alpha.ts", "apps/web/src/beta.ts"]);
    expect(fixture.json).not.toContain("SOURCE_SENTINEL");
    expect(fixture.json).not.toContain("escape.ts");
    expect(fixture.json).not.toContain("copy.js");
    const json = JSON.parse(fixture.json) as { assets: Array<{ segments: unknown[] }> };
    for (const asset of json.assets) expect(asset.segments.length).toBeLessThan(50);

    const asset = fixture.lookup.assets.find((item) => item.path === "assets/index.js")!;
    const lineStart0 = 0;
    const alphaStart = lineStart0 + fixture.line0.indexOf("const alpha");
    const betaStart = lineStart0 + fixture.line0.indexOf("const beta");
    const mapped = mapExecutedSpans(fixture.lookup, asset.path, [
      { start: alphaStart, end: betaStart, phase: "startup", kind: "evaluation" },
      { start: betaStart, end: fixture.line0.length, phase: "postLoad", kind: "activity" },
    ]);
    expect([...mapped.sources.keys()]).toEqual(["apps/web/src/alpha.ts", "apps/web/src/beta.ts"]);
    expect(mapped.sources.get("apps/web/src/alpha.ts")).toMatchObject({
      startup: betaStart - alphaStart,
      postLoad: 0,
      evaluation: betaStart - alphaStart,
      activity: 0,
    });
    expect(mapped.sources.get("apps/web/src/beta.ts")).toMatchObject({
      startup: 0,
      postLoad: fixture.line0.length - betaStart,
      activity: fixture.line0.length - betaStart,
    });
    expect(mapped.counts.mapped).toBe(fixture.line0.length - alphaStart);
    const loaded = loadedSourceUnits(fixture.lookup, [asset]);
    expect(loaded.get("apps/web/src/alpha.ts")).toBeGreaterThan(0);
    expect(loaded.get("apps/web/src/beta.ts")).toBeGreaterThan(0);
    expect(loaded.has("apps/web/src/copy.js")).toBe(false);

    const line2Start = fixture.code.indexOf(fixture.line2);
    const excluded = mapExecutedSpans(fixture.lookup, asset.path, [
      {
        start: line2Start,
        end: line2Start + fixture.line2.length,
        phase: "postLoad",
        kind: "activity",
      },
    ]);
    expect(excluded.counts.mapped).toBe(0);
    expect(excluded.counts.excluded).toBeGreaterThan(0);
    expect([...excluded.sources.keys()]).toEqual([]);

    const unmappedSegment = mapExecutedSpans(fixture.lookup, "assets/other.js", [
      { start: 0, end: fixture.otherCode.length, phase: "postLoad", kind: "activity" },
    ]);
    expect([...unmappedSegment.sources.keys()]).toEqual([
      "apps/web/src/alpha.ts",
      "apps/web/src/beta.ts",
    ]);
    expect(unmappedSegment.counts.mapped).toBe(9);
    expect(unmappedSegment.counts.unmapped).toBe(5);
    expect(unmappedSegment.counts.excluded).toBe(0);
    expect(unmappedSegment.counts.total).toBe(14);
  });

  it("allows legitimate relative parents but rejects symlinks, untracked and unsafe encodings", () => {
    const repo = fixtureRepo();
    const mapDir = path.join(repo.root, "apps/web/dist/assets");
    expect(repo.resolver.classify("../../src/alpha.ts", mapDir, "").kind).toBe("source");
    expect(repo.resolver.classify("../../../packages/ui/src/gamma.ts", mapDir, "").kind).toBe(
      "source",
    );
    expect(repo.resolver.classify("../../src/link.ts", mapDir, "").kind).toBe("rejected");
    expect(repo.resolver.classify("../../src/untracked.ts", mapDir, "").kind).toBe("rejected");
    expect(repo.resolver.classify("../../src/copy.js", mapDir, "").kind).toBe("generated");
    expect(repo.resolver.classify("../../node_modules/x.js", mapDir, "").kind).toBe("vendor");
    expect(repo.resolver.classify("\0virtual.js", mapDir, "").kind).toBe("virtual");
    expect(repo.resolver.classify("../../src/bad%20name.ts", mapDir, "").kind).toBe("rejected");
  });

  it("rejects swapped JS, raw maps, references, malformed maps and oversized lookups", () => {
    const fixture = chunkFixture();
    const dist = path.join(fixture.root, "apps/web/dist");
    for (const asset of fixture.lookup.assets) {
      const file = path.join(dist, asset.path);
      fs.mkdirSync(path.dirname(file), { recursive: true });
      const code = asset.path === "assets/index.js" ? fixture.code : fixture.otherCode;
      fs.writeFileSync(file, code);
    }
    expect(() => verifyLookupFiles(fixture.lookup, dist)).not.toThrow();
    expect(() => verifyLookupFiles(fixture.lookup, dist, fixture.digest)).not.toThrow();

    fs.appendFileSync(path.join(dist, "assets/index.js"), "// changed bytes\n");
    expect(() => verifyLookupFiles(fixture.lookup, dist)).toThrowError(
      expect.objectContaining({ code: "lookup-asset-mismatch" }),
    );
    fs.writeFileSync(path.join(dist, "assets/index.js"), fixture.code);
    fs.writeFileSync(path.join(dist, "assets/index.js.map"), "{}");
    expect(() => verifyLookupFiles(fixture.lookup, dist)).toThrowError(
      expect.objectContaining({ code: "lookup-map-present" }),
    );
    fs.rmSync(path.join(dist, "assets/index.js.map"));
    expect(() => verifyLookupFiles(fixture.lookup, dist, "b".repeat(64))).toThrowError(
      expect.objectContaining({ code: "lookup-digest-mismatch" }),
    );

    const withReference = `${fixture.code}\n//# sourceMappingURL=index.js.map\n`;
    const copied: SourceMapLookup = {
      ...fixture.lookup,
      assets: fixture.lookup.assets.map((asset) => {
        if (asset.path !== "assets/index.js") return asset;
        const bytes = Buffer.from(withReference, "utf8");
        return {
          ...asset,
          bytes: bytes.length,
          length: withReference.length,
          sha256: createHash("sha256").update(bytes).digest("hex"),
        };
      }),
    };
    fs.writeFileSync(path.join(dist, "assets/index.js"), withReference);
    expect(() => verifyLookupFiles(copied, dist)).toThrowError(
      expect.objectContaining({ code: "lookup-reference-present" }),
    );

    expect(() => parseLookup(fixture.json, 10)).toThrowError(
      expect.objectContaining({ code: "lookup-too-large" }),
    );
    expect(() => parseLookup("{")).toThrowError(
      expect.objectContaining({ code: "lookup-invalid" }),
    );
    expect(() =>
      buildSourceMapLookup({
        source: fixture.lookup.source,
        producer: fixture.lookup.producer,
        assets: [{ assetPath: "assets/x.js", code: "x", map: undefined, mapDir: fixture.mapDir }],
        resolver: fixture.resolver,
      }),
    ).toThrowError(expect.objectContaining({ code: "map-missing" }));
    expect(() =>
      buildSourceMapLookup({
        source: fixture.lookup.source,
        producer: fixture.lookup.producer,
        assets: [{ assetPath: "assets/x.js", code: "x", map: null, mapDir: fixture.mapDir }],
        resolver: fixture.resolver,
      }),
    ).toThrowError(expect.objectContaining({ code: "map-missing" }));
    const generated = decodeSourceMapAsset({
      assetPath: "assets/facade.js",
      code: "export {};",
      map: null,
      generated: true,
      mapDir: fixture.mapDir,
      resolver: fixture.resolver,
    });
    expect(generated.paths).toEqual([]);
    expect(generated.asset.segments).toEqual([[0, "export {};".length, -3]]);
    const mappedGenerated = mapExecutedSpans(
      { ...fixture.lookup, assets: [generated.asset], paths: generated.paths },
      generated.asset.path,
      [
        {
          start: 0,
          end: generated.asset.length,
          phase: "postLoad",
          kind: "activity",
        },
      ],
    );
    expect(mappedGenerated.counts).toMatchObject({
      mapped: 0,
      unmapped: 0,
      excluded: generated.asset.length,
    });
    expect([...mappedGenerated.sources.keys()]).toEqual([]);
    expect(() =>
      mapExecutedSpans(fixture.lookup, "assets/other.js", [
        { start: 0, end: 50, phase: "startup", kind: "activity" },
      ]),
    ).toThrowError(expect.objectContaining({ code: "offset-invalid" }));
    const error = new SourceMapError("lookup-invalid");
    expect(JSON.stringify({ message: error.message, code: error.code })).not.toContain("SENTINEL");
    expect(() => encodeLookup(parseLookup(fixture.json))).not.toThrow();
  });
});

describe("generated chunk provenance", () => {
  it("exempts only facade or virtual chunks from missing-map failure", () => {
    expect(isProvenGeneratedChunk({})).toBe(false);
    expect(isProvenGeneratedChunk({ "../../src/app.ts": { renderedLength: 10 } })).toBe(false);
    expect(
      isProvenGeneratedChunk({
        "../../src/a.ts": { renderedLength: 0 },
        "../../src/b.ts": { renderedLength: 0 },
      }),
    ).toBe(true);
    expect(isProvenGeneratedChunk({ "\0vite/preload-helper.js": { renderedLength: 20 } })).toBe(
      true,
    );
    expect(
      isProvenGeneratedChunk({
        "\0commonjsHelpers.js": { renderedLength: 10 },
        "../../src/app.ts": { renderedLength: 5 },
      }),
    ).toBe(false);
  });
});
