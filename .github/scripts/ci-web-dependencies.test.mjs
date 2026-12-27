import test from "node:test";
import assert from "node:assert/strict";
import { consumers } from "./ci-web-dependencies.mjs";

test("test_web_closure", () => {
  const edges = new Map([
    ["index.ts", ["leaf.ts"]],
    ["view.tsx", ["index.ts"]],
    ["view.test.tsx", ["view.tsx"]],
    ["mobile.test.ts", ["index.ts"]],
  ]);
  assert.deepEqual(consumers([edges, new Map()], ["leaf.ts"]),
    ["index.ts", "leaf.ts", "mobile.test.ts", "view.test.tsx", "view.tsx"]);
  edges.set("shared.ts", null);
  assert.equal(consumers([edges], ["leaf.ts"]), null);
});
