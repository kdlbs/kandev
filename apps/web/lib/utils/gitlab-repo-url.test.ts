import { describe, expect, it } from "vitest";
import type { GitLabStatus } from "@/lib/types/gitlab";
import {
  configuredGitLabOrigin,
  matchGitLabProjectURL,
  parseGitLabProjectUrl,
} from "./gitlab-repo-url";

const HOST = "https://gitlab.com";
const PROJECT = "acme/project";
const NESTED_PROJECT = "acme/team/project";
const WORKFLOWS_DIR = ".kandev/workflows";
const SELF_MANAGED = "https://gitlab.example.test:8443";

function gitLabStatus(overrides: Partial<GitLabStatus> = {}): GitLabStatus {
  return {
    authenticated: true,
    username: "kandev",
    auth_method: "pat",
    host: SELF_MANAGED,
    token_configured: true,
    required_scopes: [],
    ...overrides,
  };
}

describe("parseGitLabProjectUrl", () => {
  it("parses a plain project URL", () => {
    expect(parseGitLabProjectUrl(`${HOST}/${PROJECT}`)).toEqual({ projectPath: PROJECT });
  });

  it("parses a nested subgroup project URL", () => {
    expect(parseGitLabProjectUrl(`${HOST}/${NESTED_PROJECT}`)).toEqual({
      projectPath: NESTED_PROJECT,
    });
  });

  it("parses a self-managed host", () => {
    expect(parseGitLabProjectUrl(`https://gitlab.internal.example.com/${PROJECT}`)).toEqual({
      projectPath: PROJECT,
    });
  });

  it("tolerates trailing slash and missing scheme", () => {
    expect(parseGitLabProjectUrl(`${HOST}/${PROJECT}/`)).toEqual({ projectPath: PROJECT });
    expect(parseGitLabProjectUrl(`gitlab.com/${PROJECT}`)).toEqual({ projectPath: PROJECT });
  });

  it("parses an SSH remote, including nested subgroups", () => {
    expect(parseGitLabProjectUrl(`git@gitlab.com:${PROJECT}.git`)).toEqual({
      projectPath: PROJECT,
    });
    expect(parseGitLabProjectUrl(`git@gitlab.internal.example.com:${NESTED_PROJECT}.git`)).toEqual({
      projectPath: NESTED_PROJECT,
    });
  });

  it("extracts branch and directory from a /-/tree/ link", () => {
    expect(parseGitLabProjectUrl(`${HOST}/${NESTED_PROJECT}/-/tree/main/${WORKFLOWS_DIR}`)).toEqual(
      {
        projectPath: NESTED_PROJECT,
        branch: "main",
        path: WORKFLOWS_DIR,
      },
    );
  });

  it("extracts branch without path from a branch-root /-/tree/ link", () => {
    expect(parseGitLabProjectUrl(`${HOST}/${PROJECT}/-/tree/develop`)).toEqual({
      projectPath: PROJECT,
      branch: "develop",
    });
  });

  it("resolves a /-/blob/ file link to the file's directory", () => {
    expect(
      parseGitLabProjectUrl(`${HOST}/${PROJECT}/-/blob/main/${WORKFLOWS_DIR}/dev.yml`),
    ).toEqual({
      projectPath: PROJECT,
      branch: "main",
      path: WORKFLOWS_DIR,
    });
  });

  it("parses a bare project-path ref with no scheme", () => {
    expect(parseGitLabProjectUrl(NESTED_PROJECT)).toEqual({ projectPath: NESTED_PROJECT });
    expect(parseGitLabProjectUrl(`${NESTED_PROJECT}/-/tree/main/${WORKFLOWS_DIR}`)).toEqual({
      projectPath: NESTED_PROJECT,
      branch: "main",
      path: WORKFLOWS_DIR,
    });
  });

  // A pasted HTTPS clone URL carries a .git suffix that must not leak into
  // the stored project path — a project path with .git on the end 404s
  // against GitLab, since no project is actually named that.
  it("strips a .git suffix from an HTTPS clone URL", () => {
    expect(parseGitLabProjectUrl(`${HOST}/${PROJECT}.git`)).toEqual({ projectPath: PROJECT });
    expect(parseGitLabProjectUrl(`${HOST}/${NESTED_PROJECT}.git`)).toEqual({
      projectPath: NESTED_PROJECT,
    });
  });

  it("strips a .git suffix from a bare project-path ref", () => {
    expect(parseGitLabProjectUrl(`${PROJECT}.git`)).toEqual({ projectPath: PROJECT });
  });

  it("strips a bare-pasted host when it looks like a domain", () => {
    expect(parseGitLabProjectUrl(`gitlab.internal.example.com/${NESTED_PROJECT}`)).toEqual({
      projectPath: NESTED_PROJECT,
    });
  });

  it("rejects malformed input", () => {
    expect(parseGitLabProjectUrl(`${HOST}/only-namespace`)).toBeNull();
    expect(parseGitLabProjectUrl("not a url at all :::")).toBeNull();
    expect(parseGitLabProjectUrl("")).toBeNull();
    expect(parseGitLabProjectUrl("   ")).toBeNull();
  });

  it("rejects a bare host with only one following segment", () => {
    // Two segments where the first looks like a domain would otherwise be
    // stored as projectPath "gitlab.com/project" and every sync would 404.
    expect(parseGitLabProjectUrl("gitlab.com/only-project")).toBeNull();
  });

  it("returns null instead of throwing on malformed percent escapes", () => {
    expect(parseGitLabProjectUrl(`${HOST}/${PROJECT}/-/tree/main/%`)).toBeNull();
  });

  it("decodes percent-encoded path segments", () => {
    expect(parseGitLabProjectUrl(`${HOST}/${PROJECT}/-/tree/main/my%20flows`)).toEqual({
      projectPath: PROJECT,
      branch: "main",
      path: "my flows",
    });
  });
});

describe("configuredGitLabOrigin", () => {
  it("returns the host only for a configured authentication method", () => {
    expect(configuredGitLabOrigin(gitLabStatus())).toBe(SELF_MANAGED);
    expect(configuredGitLabOrigin(gitLabStatus({ auth_method: "glab_cli" }))).toBe(SELF_MANAGED);
    expect(configuredGitLabOrigin(gitLabStatus({ auth_method: "none" }))).toBeUndefined();
    expect(configuredGitLabOrigin(gitLabStatus({ host: "" }))).toBeUndefined();
    expect(configuredGitLabOrigin(null)).toBeUndefined();
    expect(configuredGitLabOrigin(undefined)).toBeUndefined();
  });

  it("keeps the public GitLab origin on the existing public paste route", () => {
    expect(configuredGitLabOrigin(gitLabStatus({ host: "https://gitlab.com" }))).toBeUndefined();
  });
});

describe("matchGitLabProjectURL", () => {
  it("matches a nested project on the configured origin", () => {
    expect(matchGitLabProjectURL(`${SELF_MANAGED}/${NESTED_PROJECT}.git`, SELF_MANAGED)).toEqual({
      projectPath: NESTED_PROJECT,
      origin: SELF_MANAGED,
    });
  });

  it("strips a .git suffix before a trailing slash", () => {
    expect(matchGitLabProjectURL(`${SELF_MANAGED}/${NESTED_PROJECT}.git/`, SELF_MANAGED)).toEqual({
      projectPath: NESTED_PROJECT,
      origin: SELF_MANAGED,
    });
  });

  it("treats a scheme-less locator as HTTPS", () => {
    expect(
      matchGitLabProjectURL("gitlab.example.test:8443/acme/team/project", SELF_MANAGED),
    ).toEqual({ projectPath: NESTED_PROJECT, origin: SELF_MANAGED });
  });

  it("parses the absolute locator for a single-label authority", () => {
    const origin = "https://gitlab:8443";
    expect(matchGitLabProjectURL("gitlab:8443/acme/team/project", origin)).toEqual({
      projectPath: NESTED_PROJECT,
      origin,
    });
  });

  it("drops a scheme-less locator's query and fragment from the project path", () => {
    const origin = "https://gitlab.example.test";
    expect(
      matchGitLabProjectURL("gitlab.example.test/acme/team/project?ref=main#readme", origin),
    ).toEqual({ projectPath: NESTED_PROJECT, origin });
  });

  it("keeps a connected public GitLab workspace on the public route", () => {
    expect(matchGitLabProjectURL(`${HOST}/${PROJECT}`, HOST)).toBeNull();
  });

  it("accepts a branch or file link for the project", () => {
    expect(
      matchGitLabProjectURL(
        `${SELF_MANAGED}/${NESTED_PROJECT}/-/tree/main/${WORKFLOWS_DIR}`,
        SELF_MANAGED,
      ),
    ).toEqual({ projectPath: NESTED_PROJECT, origin: SELF_MANAGED });
  });

  it("preserves an explicit default port on both sides", () => {
    const origin = "https://gitlab.example.test:443";
    expect(matchGitLabProjectURL(`${origin}/${PROJECT}`, origin)).toEqual({
      projectPath: PROJECT,
      origin,
    });
    expect(matchGitLabProjectURL(`https://gitlab.example.test/${PROJECT}`, origin)).toBeNull();
    expect(matchGitLabProjectURL(`${origin}/${PROJECT}`, "https://gitlab.example.test")).toBeNull();
  });

  it("rejects a different scheme, port, host, or workspace origin", () => {
    expect(
      matchGitLabProjectURL(`http://gitlab.example.test:8443/${PROJECT}`, SELF_MANAGED),
    ).toBeNull();
    expect(
      matchGitLabProjectURL(`https://gitlab.example.test:9443/${PROJECT}`, SELF_MANAGED),
    ).toBeNull();
    expect(
      matchGitLabProjectURL(`https://gitlab.other.example.test:8443/${PROJECT}`, SELF_MANAGED),
    ).toBeNull();
  });

  it("rejects credentialed, malformed, and incomplete locators", () => {
    expect(
      matchGitLabProjectURL(`https://user:pass@gitlab.example.test:8443/${PROJECT}`, SELF_MANAGED),
    ).toBeNull();
    expect(matchGitLabProjectURL(`${SELF_MANAGED}/only-namespace`, SELF_MANAGED)).toBeNull();
    expect(matchGitLabProjectURL(`${SELF_MANAGED}/`, SELF_MANAGED)).toBeNull();
    expect(
      matchGitLabProjectURL(
        "https://gitlab.example.test:/acme/project",
        "https://gitlab.example.test",
      ),
    ).toBeNull();
    expect(matchGitLabProjectURL("not a url :::", SELF_MANAGED)).toBeNull();
    expect(
      matchGitLabProjectURL(`git@gitlab.example.test:${PROJECT}.git`, SELF_MANAGED),
    ).toBeNull();
  });

  it("rejects every locator without a configured origin", () => {
    expect(matchGitLabProjectURL(`${SELF_MANAGED}/${PROJECT}`, undefined)).toBeNull();
    expect(matchGitLabProjectURL(`${SELF_MANAGED}/${PROJECT}`, "")).toBeNull();
  });
});
