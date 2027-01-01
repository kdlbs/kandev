"""Replay saved Antigravity MCP definitions against a loopback-only mock."""

import argparse
from functools import partial
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import os
from pathlib import Path
import re
import sqlite3
import subprocess
import sys
from threading import Lock, Thread


CORE = "kandevprobe"
CALLS = {
    "create_task_kandev": {"title": "ACP fixture", "start_agent": False},
    "ask_user_question_kandev": {"questions": [{
        "prompt": "Choose a fixture value",
        "options": [
            {"label": "A", "description": "First fixture option"},
            {"label": "B", "description": "Second fixture option"},
        ],
    }]},
}


class MockMCP(BaseHTTPRequestHandler):
    def __init__(self, catalogs, trace, *args):
        self.catalogs = catalogs
        self.trace = trace
        super().__init__(*args)

    def log_message(self, *_):
        pass

    def record(self, server, **frame):
        print(json.dumps({"server": server, **frame}), file=self.trace, flush=True)

    def do_GET(self):
        self.send_error(405)

    do_DELETE = do_GET

    def do_POST(self):
        server = self.path.removeprefix("/mcp/")
        if server not in self.catalogs:
            self.send_error(404)
            return
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        self.record(server, request=request)
        if "id" not in request:
            self.send_response(202)
            self.end_headers()
            return
        method = request["method"]
        params = request.get("params", {})
        reply = {"jsonrpc": "2.0", "id": request["id"]}
        if method == "initialize":
            reply["result"] = {
                "protocolVersion": params["protocolVersion"],
                "capabilities": {"tools": {}},
                "serverInfo": {"name": server, "version": "1.0.0"},
            }
        elif method == "tools/list":
            reply["result"] = {"tools": self.catalogs[server]}
        elif method == "tools/call" and server == CORE and params.get("name") in CALLS:
            reply["result"] = {"content": [{"type": "text", "text": "FIXTURE_OK " + params["name"]}]}
        else:
            reply["error"] = {"code": -32601, "message": "Outside this replay"}
        data = json.dumps(reply).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)
        self.record(server, reply=reply)


def proxy_acp():
    servers = json.loads(os.environ["KANDEV_REPLAY_MCP_SERVERS"])
    with subprocess.Popen(["agy", "acp", "--process-per-session"], stdin=subprocess.PIPE,
                          stdout=subprocess.PIPE, text=True, bufsize=1) as agy:
        lock = Lock()

        def send(frame):
            with lock:
                print(json.dumps(frame), file=agy.stdin, flush=True)

        def forward_requests():
            for line in sys.stdin:
                frame = json.loads(line)
                if frame.get("method") == "session/new":
                    frame["params"]["mcpServers"] = servers
                send(frame)
            with lock:
                agy.stdin.close()

        Thread(target=forward_requests, daemon=True).start()
        allowed = {f"mcp_{CORE}_{name}" for name in CALLS}
        for line in agy.stdout:
            frame = json.loads(line)
            if frame.get("method") != "session/request_permission":
                print(line, end="", flush=True)
                continue
            params = frame["params"]
            outcome = {"outcome": "cancelled"}
            if params["toolCall"].get("name") in allowed:
                for option in params["options"]:
                    if option["kind"] == "allow_once":
                        outcome = {"outcome": "selected", "optionId": option["optionId"]}
                        break
            send({"jsonrpc": "2.0", "id": frame["id"], "result": {"outcome": outcome}})
        return agy.wait()


def load_catalogs(root):
    catalogs = {}
    for package in ("kandev", "kandev-diagnostics", "kandev-rich-output", "kandev-walkthroughs"):
        tools = []
        for path in sorted((root / package).glob("*.json")):
            entry = json.loads(path.read_text())
            schema = entry["parameters"]
            if isinstance(schema, str):
                schema = json.loads(schema)
            tools.append({"name": entry["name"], "description": entry["description"], "inputSchema": schema})
        if not tools:
            raise SystemExit(f"No tool definitions in {root / package}")
        catalogs[package.replace("kandev", CORE, 1)] = tools
    return catalogs


def report_inventory(out, catalogs):
    frames = (json.loads(row).get("frame", {}) for row in (out / "acp.jsonl").read_text().splitlines())
    session = next(frame["params"]["sessionId"] for frame in frames if frame.get("method") == "session/prompt")
    database = Path.home() / ".gemini" / "antigravity-cli" / "conversations" / f"{session}.db"
    with sqlite3.connect(database.as_uri() + "?mode=ro", uri=True) as db:
        data, = db.execute("SELECT data FROM gen_metadata ORDER BY length(data) DESC LIMIT 1").fetchone()
    blocks = re.findall(rb"<mcp_servers>\r?\n.*?</mcp_servers>", data, re.DOTALL)
    inventory = next((block.decode().splitlines() for block in blocks if f"# {CORE}".encode() in block), None)
    if inventory is None:
        raise SystemExit("No loopback MCP inventory in Antigravity generation metadata")
    for server, tools in catalogs.items():
        offered = {tool["name"] for tool in tools}
        missing = offered.difference(inventory)
        print(f"{server}: {len(offered) - len(missing)}/{len(offered)} visible")
        if missing:
            print("  Missing: " + ", ".join(sorted(missing)))


def replay(args):
    catalogs = load_catalogs(args.catalog)
    source = Path(__file__).resolve()
    repo = source.parents[3]
    out = args.out.resolve()
    workdir = out / "workspace"
    workdir.mkdir(parents=True, exist_ok=True)
    for skill in (repo / ".agents" / "skills").glob("*/SKILL.md"):
        target = workdir / skill.relative_to(repo)
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(skill.read_text().split("\n---", 1)[0] + "\n---\n")
    prompt = "Reply with OK. Do not call tools."
    if not args.inventory_only:
        calls = "\n".join(f"mcp_{CORE}_{name} with {json.dumps(value)}" for name, value in CALLS.items())
        prompt = "Call each of these loopback mock tools using native tool calls. Use only these tools.\n" + calls
    with (out / "mcp.jsonl").open("w") as trace, \
            HTTPServer(("127.0.0.1", 0), partial(MockMCP, catalogs, trace)) as mock:
        thread = Thread(target=mock.serve_forever)
        thread.start()
        try:
            servers = [{"type": "http", "name": name, "headers": [],
                        "url": f"http://127.0.0.1:{mock.server_port}/mcp/{name}"} for name in catalogs]
            env = dict(os.environ, KANDEV_REPLAY_MCP_SERVERS=json.dumps(servers), PYTHONPATH=str(source.parent))
            command = [str(repo / "apps/backend/bin/acpdbg"), "prompt", "--workdir", str(workdir),
                       "--file", str(out / "acp.jsonl"), "--stderr", "--timeout", "55s",
                       "--model", args.model, "--exec", "python3 -m replay_tool_discovery --proxy", "--prompt", prompt]
            result = subprocess.run(command, env=env, check=False)
        finally:
            mock.shutdown()
            thread.join()
    if result.returncode == 0:
        report_inventory(out, catalogs)
    return result.returncode


if __name__ == "__main__":
    if sys.argv[1:] == ["--proxy"]:
        raise SystemExit(proxy_acp())
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("catalog", type=Path, help="saved built-in MCP cache directories")
    parser.add_argument("out", type=Path, help="directory for ACP and MCP wire traces")
    parser.add_argument("--model", default="gemini-4-neon-low")
    parser.add_argument("--inventory-only", action="store_true")
    raise SystemExit(replay(parser.parse_args()))
