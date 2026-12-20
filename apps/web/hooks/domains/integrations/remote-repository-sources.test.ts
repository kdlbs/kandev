import { describe, expect, it } from "vitest";
import {
  toGitHubRemoteRepository,
  toGitLabRemoteRepository,
  toPluginRemoteRepositories,
} from "./remote-repository-sources";

describe("remote repository activity mapping", () => {
  // @covers AC-TASKS-REPO-PICKER-RANKING-001.2
  it("preserves GitHub pushed_at and GitLab last_activity_at", () => {
    expect(
      toGitHubRemoteRepository({
        provider: "github",
        owner: "acme",
        name: "web",
        full_name: "acme/web",
        default_branch: "main",
        pushed_at: "2026-12-17T09:00:00Z",
        private: false,
      }).activityAt,
    ).toBe("2026-12-17T09:00:00Z");

    expect(
      toGitLabRemoteRepository({
        id: 42,
        path_with_namespace: "acme/web",
        namespace: "acme",
        path: "web",
        name: "Web",
        visibility: "private",
        last_activity_at: "2026-12-17T08:00:00Z",
      }).activityAt,
    ).toBe("2026-12-17T08:00:00Z");
  });

  // @covers AC-TASKS-REPO-PICKER-RANKING-001.2
  it.each([
    ["activityAt", "2026-12-17T07:00:00Z"],
    ["activity_at", "2026-12-17T06:00:00Z"],
    ["pushedAt", "2026-12-17T05:00:00Z"],
    ["pushed_at", "2026-12-17T04:00:00Z"],
    ["lastActivityAt", "2026-12-17T03:00:00Z"],
    ["last_activity_at", "2026-12-17T02:00:00Z"],
  ])("maps plugin %s timestamps to activityAt", (field, timestamp) => {
    const [repository] = toPluginRemoteRepositories("plugin-host", {
      id: "repository-1",
      owner: "acme",
      name: "web",
      url: "https://example.test/acme/web.git",
      [field]: timestamp,
    });
    expect(repository?.activityAt).toBe(timestamp);
  });
});
