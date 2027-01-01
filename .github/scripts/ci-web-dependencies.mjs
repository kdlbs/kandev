// Discover reverse consumers with the same resolver used by the web project.
import { createRequire } from "node:module";
import path from "node:path";
import fs from "node:fs";
import { fileURLToPath } from "node:url";

export function consumers(graphs, paths) {
  const selected = new Set(paths);
  const reverse = new Map();
  for (const graph of graphs) {
    for (const [file, deps] of graph) {
      if (!deps) return null;
      for (const dep of deps) {
        if (!reverse.has(dep)) reverse.set(dep, new Set());
        reverse.get(dep).add(file);
      }
    }
  }
  for (const file of selected) {
    for (const caller of reverse.get(file) ?? []) selected.add(caller);
  }
  return [...selected].sort();
}

function graph(root, previous) {
  const config = path.resolve(root, "tsconfig.json");
  const ts = createRequire(config)("typescript");
  const parsed = ts.getParsedCommandLineOfConfigFile(config, {}, {
    ...ts.sys, onUnRecoverableConfigFileDiagnostic() { throw new Error("Invalid tsconfig"); },
  });
  if (!parsed || parsed.errors.length) throw new Error("Incomplete web configuration");
  const edges = new Map();
  const cache = ts.createModuleResolutionCache(root, (p) => p, parsed.options);
  for (const file of parsed.fileNames) {
    const id = path.relative(root, file);
    const source = previous[id] ?? fs.readFileSync(file, "utf8");
    const imports = ts.preProcessFile(source, true, true).importedFiles;
    const deps = [];
    for (const {fileName} of imports) {
      if (!fileName.startsWith(".") && !fileName.startsWith("@/")) continue;
      const result = ts.resolveModuleName(fileName, file, parsed.options, ts.sys, cache);
      if (result.resolvedModule) deps.push(path.relative(root, result.resolvedModule.resolvedFileName));
      else if (/storage/.test(fileName)) return null;
    }
    if (/\bimport\s*\(\s*[^"'\s]/.test(source) && source.includes("system/storage")) return null;
    edges.set(id, deps);
  }
  return edges;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const { paths, previous } = JSON.parse(fs.readFileSync(0, "utf8"));
  const root = path.resolve("apps/web");
  const current = graph(root, {});
  const prior = graph(root, previous);
  const complete = paths.every((p) => current?.has(p) && prior?.has(p));
  console.log(JSON.stringify(complete ? consumers([current, prior], paths) : null));
}
