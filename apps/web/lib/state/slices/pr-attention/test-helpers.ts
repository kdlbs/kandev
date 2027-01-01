import type { PRAttentionPage, PRAttentionTask } from "@/lib/types/pr-attention";
export function attentionTask(id = "t1", association = "a1"): PRAttentionTask {
  return {
    task_id: id,
    task_title: "Fix build",
    fix_session_id: "",
    prs_incomplete: false,
    prs: [
      {
        association_id: association,
        github_host: "github.com",
        owner: "acme",
        repo: "app",
        number: 12,
        url: "https://github.com/acme/app/pull/12",
        head_sha: "head",
        reasons: [
          { kind: "awaiting_manual_merge", stale: false, observed_at: "2026-12-02T10:00:00Z" },
        ],
      },
    ],
  };
}
export function attentionPage(overrides: Partial<PRAttentionPage> = {}): PRAttentionPage {
  return {
    tasks: [attentionTask()],
    count: 1,
    has_more: false,
    complete: true,
    health: { state: "ready" },
    ...overrides,
  };
}
