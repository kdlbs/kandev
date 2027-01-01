import { describe, expect, it } from "vitest";
import { buildFixRequestMessage, canAskAgentToFix } from "./fix-request-message";
import type { PRAttentionPR } from "@/lib/types/pr-attention";

function pr(
  number: number,
  reasons: Array<{ kind: PRAttentionPR["reasons"][number]["kind"]; stale?: boolean }>,
): PRAttentionPR {
  return {
    association_id: `pr-${number}`,
    github_host: "github.com",
    owner: "acme",
    repo: number === 12 ? "app" : "web",
    number,
    url: `https://github.com/acme/${number === 12 ? "app" : "web"}/pull/${number}`,
    head_sha: `head-${number}`,
    reasons: reasons.map((reason) => ({
      kind: reason.kind,
      stale: reason.stale ?? false,
      observed_at: "2026-12-01T00:00:00Z",
    })),
  };
}

describe("PR fix request message", () => {
  it("includes each current fixable PR reason and omits stale or non-fixable reasons", () => {
    const prs = [
      pr(12, [
        { kind: "merge_conflict" },
        { kind: "checks_failed" },
        { kind: "review_requested" },
        { kind: "unresolved_threads", stale: true },
      ]),
      pr(34, [{ kind: "unresolved_threads" }, { kind: "changes_requested" }]),
    ];

    expect(buildFixRequestMessage(prs)).toBe(
      "Please fix the following pull request issues:\n" +
        "- acme/app #12: Merge conflict, Checks failed\n" +
        "- acme/web #34: Unresolved threads, Changes requested",
    );
    expect(canAskAgentToFix("session-1", prs)).toBe(true);
  });

  it("requires a session and at least one current fixable reason", () => {
    const prs = [pr(12, [{ kind: "review_requested" }, { kind: "merge_conflict", stale: true }])];

    expect(canAskAgentToFix("", prs)).toBe(false);
    expect(canAskAgentToFix("session-1", prs)).toBe(false);
    expect(buildFixRequestMessage(prs)).toBeNull();
  });
});
