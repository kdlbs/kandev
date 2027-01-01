import { describe, expect, it } from "vitest";
import { resolveDiffContent } from "./diff-viewer-helpers";

describe("resolveDiffContent", () => {
  it("keeps changed lines that look like file headers on their side", () => {
    const diff = `diff --git a/seed.sql b/seed.sql
index 1111111..2222222 100644
--- a/seed.sql
+++ b/seed.sql
@@ -1,2 +1,2 @@
--- seed data
+++ marker
 select 1;
\\ No newline at end of file`;
    expect(resolveDiffContent({ diff })).toEqual({
      original: "-- seed data\nselect 1;",
      modified: "++ marker\nselect 1;",
    });
  });
});
