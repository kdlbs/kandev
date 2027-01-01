import { describe, expect, it } from "vitest";
import {
  branchPullRequestUrls,
  groupRootPullRequestAssociations,
  groupRootPullRequests,
  unassignedRootPullRequestLabel,
} from "./changes-root-pull-requests";

const URL_18 = "https://github.com/acme/widgets/pull/18";
const URL_19 = "https://github.com/acme/widgets/pull/19";
const URL_20_GITHUB = "https://github.com/acme/widgets/pull/20";
const URL_20_ENTERPRISE = "https://github.enterprise.test/acme/widgets/pull/20";
const URL_20_OTHER_REPOSITORY = "https://github.com/acme/other/pull/20";
const URL_21 = "https://github.com/acme/widgets/pull/21";
const URL_22 = "https://github.com/acme/widgets/pull/22";
const GITHUB_HOST = "github.com";
const ENTERPRISE_HOST = "github.enterprise.test";
const URL_42 = `https://${GITHUB_HOST}/Demo/Workbench/pull/42`;
const URL_42_PENDING = `https://${GITHUB_HOST}/demo/workbench/pull/42?from=task#discussion`;
const GITLAB_NESTED_MR_24 =
  "https://gitlab.example/platform/tooling/pull/2026/handbook/-/merge_requests/24";
const GITLAB_NESTED_MR_24_OTHER_PROJECT =
  "https://gitlab.example/platform/tooling/pull/2026/release-notes/-/merge_requests/24";
const GITLAB_NESTED_MR_25 =
  "https://gitlab.example/platform/tooling/pull/2026/handbook/-/merge_requests/25";
const AZURE_PULL_REQUEST_ROUTES = [
  {
    form: "modern short",
    url: "https://dev.azure.com/fixtureorg/_git/Portal/pullrequest/41",
  },
  {
    form: "legacy short",
    url: "https://fixtureorg.visualstudio.com/Tools/_git/Portal/pullrequest/41",
  },
  {
    form: "modern project",
    url: "https://dev.azure.com/fixtureorg/Tools/_git/Portal/pullrequest/41",
  },
  {
    form: "legacy collection",
    url: "https://fixtureorg.visualstudio.com/DefaultCollection/Tools/_git/Portal/pullrequest/41",
  },
] as const;
const OPAQUE_URL_ONE = `https://${GITHUB_HOST}/acme/widgets/review/21?from=task#one`;
const OPAQUE_URL_TWO = `https://${GITHUB_HOST}/acme/widgets/review/21?from=task#two`;
const OWNER = "acme";
const WIDGETS_REPOSITORY = "widgets";
const REPO_ONE = "repo-one";
const REPO_TWO = "repo-two";
const REPO_THREE = "repo-three";
const SHARED_BRANCH = "feature/shared";

describe("provider PR display grouping", () => {
  // @covers AC-UI-CHANGES-ROOTS-001.2
  it("places one provider PR once while preserving its checkout associations", () => {
    const primary = {
      github_host: GITHUB_HOST,
      owner: OWNER,
      repo: WIDGETS_REPOSITORY,
      repository_id: REPO_ONE,
      pr_url: URL_18,
      pr_number: 18,
      pr_title: "Add workspace support",
      head_branch: "feature/workspace",
      state: "open" as const,
    };
    const duplicate = { ...primary, repository_id: REPO_TWO };
    const roots = [
      { repositoryId: REPO_ONE, trackerName: "first", branch: "main" },
      { repositoryId: REPO_TWO, trackerName: "second", branch: "feature/workspace" },
    ];

    const display = groupRootPullRequests([primary, duplicate], roots);
    const associations = groupRootPullRequestAssociations([primary, duplicate], roots);

    expect(display.get("first")).toBeUndefined();
    expect(display.get("second")).toEqual([primary]);
    expect([...display.values()].flat()).toHaveLength(1);
    expect(branchPullRequestUrls(associations, [primary])).toEqual({
      first: URL_18,
      second: URL_18,
    });
  });

  // @covers AC-UI-CHANGES-ROOTS-001.2
  it("merges legacy links and leaves ambiguous checkout ownership in the task list", () => {
    const confirmed = {
      github_host: "github.com",
      owner: "acme",
      repo: "widgets",
      repository_id: REPO_ONE,
      pr_url: URL_19,
      pr_number: 19,
      head_branch: SHARED_BRANCH,
      state: "merged" as const,
    };
    const legacy = { repository_id: REPO_TWO, pr_url: URL_19, pr_number: 19 };
    const roots = [
      { repositoryId: REPO_ONE, trackerName: "first", branch: "main" },
      { repositoryId: REPO_TWO, trackerName: "second", branch: "release" },
    ];
    const display = groupRootPullRequests([confirmed, legacy], roots);

    expect(display.get(null)).toEqual([confirmed]);
    expect([...display.values()].flat()).toHaveLength(1);
  });
});

describe("provider PR identity and pending links", () => {
  // @covers AC-UI-CHANGES-ROOTS-001.2
  it("keeps same-number PRs distinct across hosts and repositories", () => {
    const roots = [
      { repositoryId: REPO_ONE, trackerName: "first" },
      { repositoryId: REPO_TWO, trackerName: "second" },
      { repositoryId: REPO_THREE, trackerName: "third" },
    ];
    const links = groupRootPullRequests(
      [
        {
          github_host: GITHUB_HOST,
          owner: OWNER,
          repo: WIDGETS_REPOSITORY,
          repository_id: REPO_ONE,
          pr_url: URL_20_GITHUB,
          pr_number: 20,
        },
        {
          github_host: ENTERPRISE_HOST,
          owner: OWNER,
          repo: WIDGETS_REPOSITORY,
          repository_id: REPO_TWO,
          pr_url: URL_20_ENTERPRISE,
          pr_number: 20,
        },
        {
          github_host: GITHUB_HOST,
          owner: OWNER,
          repo: "other",
          repository_id: REPO_THREE,
          pr_url: URL_20_OTHER_REPOSITORY,
          pr_number: 20,
        },
      ],
      roots,
    );

    expect([...links.entries()].map(([root, prs]) => [root, prs.map((pr) => pr.pr_url)])).toEqual([
      ["first", [URL_20_GITHUB]],
      ["second", [URL_20_ENTERPRISE]],
      ["third", [URL_20_OTHER_REPOSITORY]],
    ]);
  });

  // @covers AC-UI-CHANGES-ROOTS-001.2
  it("shows a duplicate pending URL once and leaves ambiguous pending ownership unassigned", () => {
    const roots = [
      { repositoryId: REPO_ONE, trackerName: "first" },
      { repositoryId: REPO_TWO, trackerName: "second" },
    ];
    const confirmed = {
      repository_id: REPO_ONE,
      pr_url: URL_21,
      pr_number: 21,
      state: "open" as const,
    };
    const confirmedAndPending = groupRootPullRequests([confirmed], roots, true, {
      first: URL_21,
      second: URL_21,
    });
    const pendingOnly = groupRootPullRequests([], roots, true, {
      first: URL_22,
      second: URL_22,
    });

    expect([...confirmedAndPending.values()].flat()).toEqual([confirmed]);
    expect(pendingOnly.get(null)).toEqual([{ pr_url: URL_22, pr_number: 22 }]);
    expect([...pendingOnly.values()].flat()).toHaveLength(1);
  });
});

describe("normalized provider PR identity", () => {
  // @covers AC-UI-CHANGES-ROOTS-001.2
  it("keeps recognized PR identity stable as a checkout link moves from pending to confirmed", () => {
    const roots = [
      { repositoryId: REPO_ONE, trackerName: "first", branch: "main" },
      { repositoryId: REPO_TWO, trackerName: "second", branch: SHARED_BRANCH },
    ];
    const confirmed = {
      github_host: GITHUB_HOST,
      owner: "Demo",
      repo: "Workbench",
      repository_id: REPO_ONE,
      pr_url: URL_42,
      pr_number: 42,
      head_branch: SHARED_BRANCH,
      state: "open" as const,
    };

    const pending = groupRootPullRequests([confirmed], roots, true, {
      second: URL_42_PENDING,
    });
    expect([...pending.values()].flat()).toEqual([confirmed]);

    const synced = {
      repository_id: REPO_TWO,
      pr_url: URL_42_PENDING,
      pr_number: 42,
      head_branch: SHARED_BRANCH,
    };
    const confirmedAfterSync = groupRootPullRequests([confirmed, synced], roots, true, {
      second: URL_42_PENDING,
    });
    const associations = groupRootPullRequestAssociations([confirmed, synced], roots, true);

    expect([...confirmedAfterSync.values()].flat()).toEqual([confirmed]);
    expect(associations.get("first")).toEqual([confirmed]);
    expect(associations.get("second")).toEqual([synced]);
  });
});

describe("normalized provider URL identity", () => {
  it("normalizes recognized Azure and GitLab PR routes without joining different repositories", () => {
    const roots = [
      { repositoryId: REPO_ONE, trackerName: "first" },
      { repositoryId: REPO_TWO, trackerName: "second" },
    ];
    const azurePending = groupRootPullRequests([], roots, true, {
      first: "https://dev.azure.com/Org/Project/_git/Workbench/pullrequest/43",
      second:
        "https://dev.azure.com/org/project/_git/workbench/pullrequest/43?from=task#discussion",
    });
    const gitlabPending = groupRootPullRequests([], roots, true, {
      first: "https://gitlab.example/Group/SubGroup/Workbench/-/merge_requests/44",
      second:
        "https://gitlab.example/group/subgroup/other/-/merge_requests/44?from=task#discussion",
    });

    expect([...azurePending.values()].flat()).toHaveLength(1);
    expect([...gitlabPending.values()].flat()).toHaveLength(2);
  });

  // @covers AC-UI-CHANGES-ROOTS-001.2
  it.each(AZURE_PULL_REQUEST_ROUTES)(
    "keeps the $form Azure PR identity through query-string sync",
    ({ url }) => {
      const roots = [
        { repositoryId: REPO_ONE, trackerName: "first" },
        { repositoryId: REPO_TWO, trackerName: "second" },
      ];
      const queryVariant = `${url}?discussion=41#task-41`;
      const confirmed = {
        repository_id: REPO_ONE,
        pr_url: url,
        pr_number: 41,
        state: "open" as const,
        last_synced_at: "2026-12-28T14:00:00Z",
      };
      const synced = {
        ...confirmed,
        repository_id: REPO_TWO,
        pr_url: queryVariant,
        state: "merged" as const,
        last_synced_at: "2026-12-28T14:01:00Z",
      };

      const pending = groupRootPullRequests([confirmed], roots, true, {
        second: queryVariant,
      });
      const afterSync = groupRootPullRequests([confirmed, synced], roots, true, {
        second: queryVariant,
      });
      const pendingOnly = groupRootPullRequests([], roots, true, {
        first: url,
        second: queryVariant,
      });

      expect([...pending.values()].flat()).toEqual([confirmed]);
      expect([...afterSync.values()].flat()).toEqual([synced]);
      expect([...pendingOnly.values()].flat()).toEqual([{ pr_url: url, pr_number: 41 }]);
    },
  );
});

describe("nested GitLab project identity", () => {
  // @covers AC-UI-CHANGES-ROOTS-001.2
  it("preserves nested GitLab project paths and merge request ids", () => {
    const roots = [
      { repositoryId: REPO_ONE, trackerName: "first" },
      { repositoryId: REPO_TWO, trackerName: "second" },
      { repositoryId: REPO_THREE, trackerName: "third" },
      { repositoryId: "repo-four", trackerName: "fourth" },
    ];
    const first = {
      repository_id: REPO_ONE,
      pr_url: GITLAB_NESTED_MR_24,
      pr_number: 24,
    };
    const second = {
      repository_id: REPO_TWO,
      pr_url: GITLAB_NESTED_MR_25,
      pr_number: 25,
    };
    const otherProject = {
      repository_id: REPO_THREE,
      pr_url: GITLAB_NESTED_MR_24_OTHER_PROJECT,
      pr_number: 24,
    };
    const pendingVariant =
      "https://gitlab.example/PLATFORM/TOOLING/PULL/2026/Handbook/-/MERGE_REQUESTS/24?from=task#discussion";
    const display = groupRootPullRequests([first, second, otherProject], roots, true, {
      fourth: pendingVariant,
    });

    expect(display.get("first")).toEqual([first]);
    expect(display.get("second")).toEqual([second]);
    expect(display.get("third")).toEqual([otherProject]);
    expect(display.get("fourth")).toBeUndefined();
    expect([...display.values()].flat()).toHaveLength(3);
  });

  // @covers AC-UI-CHANGES-ROOTS-001.2
  it("uses the nested GitLab route id for pending badges", () => {
    const pending = groupRootPullRequests(
      [],
      [{ repositoryId: REPO_TWO, trackerName: "second" }],
      true,
      { second: GITLAB_NESTED_MR_25 },
    );

    expect(pending.get("second")).toEqual([{ pr_url: GITLAB_NESTED_MR_25, pr_number: 25 }]);
  });
});

describe("fresh PR presentation and task labels", () => {
  // @covers AC-UI-CHANGES-ROOTS-001.2
  it("uses the freshest status-bearing association as one intact PR presentation", () => {
    const first = {
      github_host: GITHUB_HOST,
      owner: OWNER,
      repo: WIDGETS_REPOSITORY,
      repository_id: REPO_ONE,
      pr_url: URL_21,
      pr_number: 21,
      pr_title: "Earlier title",
      head_branch: "feature/shared",
      state: "open" as const,
      is_draft: false,
      mergeable_state: "clean" as const,
      last_synced_at: "2026-12-28T12:00:00Z",
    };
    const refreshed = {
      ...first,
      repository_id: REPO_TWO,
      pr_title: "Refreshed title",
      state: "merged" as const,
      mergeable_state: "unknown" as const,
      last_synced_at: "2026-12-28T12:01:00Z",
    };
    const links = groupRootPullRequests(
      [first, refreshed],
      [
        { repositoryId: REPO_ONE, trackerName: "first" },
        { repositoryId: REPO_TWO, trackerName: "second" },
      ],
    );

    expect([...links.values()].flat()).toEqual([refreshed]);
  });

  it("uses persisted row recency when status records have no sync timestamp", () => {
    const first = {
      github_host: GITHUB_HOST,
      owner: OWNER,
      repo: WIDGETS_REPOSITORY,
      repository_id: REPO_ONE,
      pr_url: URL_21,
      pr_number: 21,
      state: "open" as const,
      updated_at: "2026-12-28T12:00:00Z",
    };
    const refreshed = {
      ...first,
      repository_id: REPO_TWO,
      state: "merged" as const,
      updated_at: "2026-12-28T12:01:00Z",
    };
    const links = groupRootPullRequests(
      [first, refreshed],
      [
        { repositoryId: REPO_ONE, trackerName: "first" },
        { repositoryId: REPO_TWO, trackerName: "second" },
      ],
    );

    expect([...links.values()].flat()).toEqual([refreshed]);
  });

  it("keeps opaque PR URL shapes distinct even when provider metadata matches", () => {
    const first = {
      github_host: GITHUB_HOST,
      owner: OWNER,
      repo: WIDGETS_REPOSITORY,
      repository_id: REPO_ONE,
      pr_url: OPAQUE_URL_ONE,
      pr_number: 21,
      state: "open" as const,
    };
    const second = {
      ...first,
      repository_id: REPO_TWO,
      pr_url: OPAQUE_URL_TWO,
    };
    const links = groupRootPullRequests(
      [first, second],
      [
        { repositoryId: REPO_ONE, trackerName: "first" },
        { repositoryId: REPO_TWO, trackerName: "second" },
      ],
    );

    expect([...links.values()].flat()).toEqual([first, second]);
  });

  it("falls back to the full PR URL when an unassigned link has no repository metadata", () => {
    expect(
      unassignedRootPullRequestLabel({
        pr_url: URL_42_PENDING,
      }),
    ).toBe(URL_42_PENDING);
    expect(
      unassignedRootPullRequestLabel({
        owner: "demo",
        repo: "workbench",
        pr_url: URL_42,
      }),
    ).toBe("demo/workbench");
  });
});
