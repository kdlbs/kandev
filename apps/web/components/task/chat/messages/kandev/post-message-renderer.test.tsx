import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { getKandevRenderer } from "./registry";
import { PostMessageRenderer } from "./post-message-renderer";

const POSTED = "## Two ways to fix the import";

describe("PostMessageRenderer", () => {
  it("is the renderer for the post_message tool", () => {
    expect(getKandevRenderer("post_message")).toBe(PostMessageRenderer);
  });

  it.each(["running", "complete", "error"] as const)(
    "shows compact %s activity without repeating the posted content",
    (status) => {
      const html = renderToStaticMarkup(
        <PostMessageRenderer
          status={status}
          args={{ content: POSTED }}
          result={{ message_id: "post-1" }}
        />,
      );
      expect(html).toContain("Kandev: posted message");
      expect(html).not.toContain("Two ways to fix the import");
      expect(html).not.toContain("post-1");
    },
  );
});
