import { describe, expect, it } from "vitest";
import {
  branchPullRequestUrls,
  groupRootPullRequestAssociations,
  groupRootPullRequests,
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
const OWNER = "acme";
const WIDGETS_REPOSITORY = "widgets";
const REPO_ONE = "repo-one";
const REPO_TWO = "repo-two";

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
      head_branch: "feature/shared",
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
      { repositoryId: "repo-three", trackerName: "third" },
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
          repository_id: "repo-three",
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
