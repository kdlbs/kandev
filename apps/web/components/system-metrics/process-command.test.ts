import { describe, expect, it } from "vitest";
import { displayProcessCommand } from "./process-command";

const show = (command: string, name = "ignored") => {
  const { program, args } = displayProcessCommand({ name, command });
  return [program, args];
};

describe("displayProcessCommand", () => {
  it("names the program by its executable file, not the process name", () => {
    expect(show("~/.local/share/mise/installs/node/24/bin/node server.js", "MainThread")).toEqual([
      "node",
      "server.js",
    ]);
    expect(show("npm exec @agentclientprotocol/claude-agent-acp@1", "npm exec @agent")).toEqual([
      "npm",
      "exec @agentclientprotocol/claude-agent-acp@1",
    ]);
    expect(show(String.raw`C:\tools\go\bin\go.exe test`)).toEqual(["go.exe", "test"]);
    expect(show("'claude-agent-acp'", "sh")).toEqual(["claude-agent-acp", ""]);
  });

  it("shortens long path arguments and leaves other arguments alone", () => {
    expect(show("node ~/.npm/_npx/a5/node_modules/.bin/acp --config=/etc/a/b/c.json")).toEqual([
      "node",
      "…/.bin/acp --config=…/b/c.json",
    ]);
    expect(show(`tool '/a/very/long/path' "C:\\a\\b\\c.txt"`)).toEqual([
      "tool",
      String.raw`'…/long/path' "…\b\c.txt"`,
    ]);
    const kept = "https://example.com/a/b/c s/a/b/g ./internal/system/... /usr/bin";
    expect(show(`run ${kept}`)).toEqual(["run", kept]);
  });

  it("treats only flags and variable names as assignment prefixes", () => {
    const url = "https://example.org/a=/one/two/three";
    expect(show(`curl ${url} OUT=/a/b/c -o=/a/b/c`)).toEqual(["curl", `${url} OUT=…/b/c -o=…/b/c`]);
    expect(show("/opt/build=debug/bin/tool /srv/k=v/x/y")).toEqual(["tool", "…/x/y"]);
  });

  it("does not count home or drive roots as directories", () => {
    const short = String.raw`~/src/main.ts C:\src\main.ts /src/main.ts`;
    expect(show(`edit ${short}`)).toEqual(["edit", short]);
    expect(show(String.raw`edit ~/a/src/main.ts C:\a\src\main.ts`)).toEqual([
      "edit",
      String.raw`…/src/main.ts …\src\main.ts`,
    ]);
  });

  it("keeps a directory literally named ~ inside a path", () => {
    expect(show("edit /opt/project/~/file")).toEqual(["edit", "…/~/file"]);
  });

  it("shortens backslash path arguments only when the path is Windows-style", () => {
    expect(show("edit /a/b/c/build\\name")).toEqual(["edit", "…/c/build\\name"]);
  });

  it("uses the backend program and arguments when they are present", () => {
    const command = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome --type=renderer";
    expect(
      displayProcessCommand({
        name: "MainThread",
        command,
        program: "Google Chrome",
        arguments: "--type=renderer",
      }),
    ).toEqual({ program: "Google Chrome", args: "--type=renderer", full: command });
  });

  it("keeps the command in full for the title and falls back to the process name", () => {
    const command = "/opt/x/bin/tool /a/b/c";
    expect(displayProcessCommand({ name: "tool", command }).full).toBe(command);
    expect(displayProcessCommand({ name: "go" })).toEqual({ program: "go", args: "", full: "go" });
  });
});
