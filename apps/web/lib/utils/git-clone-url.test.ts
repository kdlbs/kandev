import { describe, expect, it } from "vitest";
import { isValidGitCloneUrl } from "./git-clone-url";

describe("isValidGitCloneUrl", () => {
  it("accepts credential-free HTTPS clone URLs", () => {
    expect(isValidGitCloneUrl("https://github.com/kdlbs/kandev")).toBe(true);
    expect(isValidGitCloneUrl("https://dev.azure.com/org/project/_git/repo")).toBe(true);
    expect(isValidGitCloneUrl("https://git.example.com:8443/team/repo.git")).toBe(true);
  });

  it("accepts ssh:// and scp-style SSH forms", () => {
    expect(isValidGitCloneUrl("ssh://git@github.com/kdlbs/kandev.git")).toBe(true);
    expect(isValidGitCloneUrl("ssh://git@host.example:2222/srv/repo.git")).toBe(true);
    expect(isValidGitCloneUrl("git@github.com:kdlbs/kandev.git")).toBe(true);
    expect(isValidGitCloneUrl("host.example:srv/repo.git")).toBe(true);
  });

  it("rejects plain HTTP, git://, and every other scheme", () => {
    expect(isValidGitCloneUrl("http://github.com/a/b")).toBe(false);
    expect(isValidGitCloneUrl("git://github.com/a/b")).toBe(false);
    expect(isValidGitCloneUrl("file:///etc/passwd")).toBe(false);
    expect(isValidGitCloneUrl("ftp://host.example/repo")).toBe(false);
  });

  it("rejects userinfo in HTTPS URLs and passwords in SSH URLs", () => {
    expect(isValidGitCloneUrl("https://user@github.com/a/b")).toBe(false);
    expect(isValidGitCloneUrl("https://user:token@github.com/a/b")).toBe(false);
    expect(isValidGitCloneUrl("ssh://git:secret@github.com/a/b")).toBe(false);
  });

  it("rejects empty, whitespace-bearing, and incomplete URLs", () => {
    expect(isValidGitCloneUrl("")).toBe(false);
    expect(isValidGitCloneUrl("   ")).toBe(false);
    expect(isValidGitCloneUrl("https://github.com/a b")).toBe(false);
    expect(isValidGitCloneUrl("ssh://github.com")).toBe(false);
    expect(isValidGitCloneUrl("git@github.com")).toBe(false);
    expect(isValidGitCloneUrl("git@github.com:")).toBe(false);
    expect(isValidGitCloneUrl("not-a-url")).toBe(false);
  });

  it("trims surrounding whitespace before validating", () => {
    expect(isValidGitCloneUrl("  https://github.com/a/b  ")).toBe(true);
  });
});
