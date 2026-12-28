"""Exercise native release binaries with synthetic data, without provider logins.

Run python scripts/smoke.py bin/server-linux-amd64 (use your platform binary).
Requires Node.js and Python 3.10+. All processes use temporary storage.
"""
import shutil
import urllib.error
import json
import os
import socket
import subprocess
import sys
import tempfile
import time
import urllib.request
from contextlib import contextmanager
from pathlib import Path


failed = []
http = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def check(name, actual, expected):
    ok = actual == expected
    print("PASS" if ok else "FAIL", name, repr(actual), "expected", repr(expected))
    if not ok:
        failed.append(name)


class Collector:
    def __init__(self, binary, directory, capture=False, capacity=20, summaries=10):
        self.binary = binary
        self.home = Path(directory)
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            self.port = str(sock.getsockname()[1])
        self.url = f"http://127.0.0.1:{self.port}/api/v1/"
        self.env = dict(os.environ, HOST="127.0.0.1", PORT=self.port,
                        HOME=directory, USERPROFILE=directory,
                        ANTIGRAVITY_VSCODE_HOST="", ANTIGRAVITY_CONVERSATION_ID="",
                        OBS_DB=str(Path(directory) / "check.db"),
                        OBS_CAPTURE_CONTENT=str(int(capture)), OBS_MANAGED="0",
                        OBS_MODEL="", OBS_LOCAL_MODEL="", OBS_RUN_ID="sample",
                        MAX_TRACES=str(capacity), MAX_SESSIONS=str(summaries))

    def request(self, path, body=None):
        payload = None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(self.url + path, data=payload,
                                         headers={"Content-Type": "application/json"})
        with http.open(request, timeout=5) as res:
            result = json.loads(res.read() or b"{}")
            return result.get("data", result)

    def cli(self, args, data, capture=False):
        result = subprocess.run([self.binary, *args], input=data, capture_output=True,
                                env=dict(self.env, OBS_CAPTURE_CONTENT=str(int(capture))),
                                timeout=15, check=True)
        return result.stdout

    def stream(self, source, events, capture=False):
        data = b"".join(json.dumps(e).encode() + b"\n" for e in events)
        check(source + " passthrough", self.cli(["stream", source], data, capture) == data, True)

    @contextmanager
    def running(self):
        server = subprocess.Popen([self.binary], env=self.env, stdout=subprocess.DEVNULL,
                                  stderr=subprocess.DEVNULL,
                                  creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        try:
            for _ in range(100):
                if server.poll() is not None:
                    raise RuntimeError("Test collector exited during startup")
                try:
                    info = self.request("info")
                    if info.get("app") == "agent-observability":
                        break
                except OSError:
                    pass
                time.sleep(0.05)
            else:
                raise RuntimeError("Test collector did not start")
            yield self
        finally:
            if server.poll() is None:
                try:
                    self.request("shutdown", {})
                    server.wait(timeout=6)
                except (OSError, subprocess.TimeoutExpired):
                    if server.poll() is None:
                        server.terminate()
                    server.wait(timeout=5)


def codex(item):
    return {"type": "item.completed", "item": item}


def claude(c):
    root = Path(__file__).resolve().parents[1]
    env = dict(c.env, CLAUDE_PLUGIN_ROOT=str(root))
    for action in ("start", "stop"):
        subprocess.run(["node", root / "hooks/lifecycle.js", action],
                       input=b'{"session_id":"smoke"}', env=env, check=True, timeout=10)
    settings = json.loads((c.home / ".claude/settings.json").read_text())
    check("Claude endpoint", settings["env"]["OTEL_EXPORTER_OTLP_ENDPOINT"],
          c.url.split("/api/")[0])
    check("Manual collector survives SessionEnd", c.request("info")["app"], "agent-observability")


def ide(c):
    workspace = c.home / "sample project"
    workspace.mkdir()
    executable = workspace / Path(c.binary).name
    shutil.copy2(c.binary, executable)
    # Exercise the installer's actual quoting even on a checkout without spaces.
    for action in ("install", "install", "uninstall"):
        subprocess.run([executable, "antigravity", action, workspace], env=c.env, check=True)
        hooks = json.loads((workspace / ".agents/hooks.json").read_text())
        if action == "uninstall":
            check("IDE removal", hooks, {})
            break
        if c.request("sessions"):
            continue
        cmd = hooks["agent-observability-ide"]["SessionStart"][0]["command"]
        for folder, host, conversation, count in (
            ("antigravity-cli", "1", "first", 0),
            ("antigravity", "", "first", 0),
            ("antigravity", "1", "other", 0),
            ("antigravity", "1", "first", 1),
            ("antigravity-ide", "", "second", 2),
        ):
            data = {"hookEventName": "SessionStart", "conversationId": conversation,
                    "transcriptPath": str(workspace / folder / "brain" / "run" / "log.jsonl")}
            env = dict(c.env, ANTIGRAVITY_VSCODE_HOST=host, ANTIGRAVITY_CONVERSATION_ID="first")
            result = subprocess.run(cmd, shell=True, input=json.dumps(data).encode(),
                                    env=env, check=True, capture_output=True, timeout=5)
            check(folder + " neutral response", json.loads(result.stdout), {})
            check(folder + " sessions", len(c.request("sessions")), count)


def capture_matrix(binary):
    for server in (False, True):
        with tempfile.TemporaryDirectory() as tmp:
            c = Collector(binary, tmp, capture=server)
            with c.running():
                for client in (False, True):
                    label = str(int(client))
                    c.env["OBS_RUN_ID"] = label
                    c.stream("codex", [
                        {"type": "turn.started"},
                        codex({"type": "mcp_tool_call", "id": "m", "tool": "read",
                               "arguments": {"file": "input-marker"},
                               "result": {"content": [{"type": "text", "text": "output-marker"}]}}),
                        codex({"type": "agent_message", "id": "a", "text": "reply-marker"}),
                    ], client)
                    c.stream("opencode", [
                        {"type": "tool_use", "sessionID": label, "part": {"tool": "read", "id": "q",
                         "state": {"input": {"path": "input-marker"}, "output": "output-marker",
                                   "status": "completed"}}},
                        {"type": "text", "sessionID": label, "part": {"id": "t", "text": "reply-marker"}},
                    ], client)
                    for name in ("codex", "opencode"):
                        session = name + "-" + label
                        detail = c.request("sessions/" + session)
                        exported = [t for t in c.request("traces/export")["traces"]
                                    if t["sessionId"] == session]
                        check(session + " exported turns", len(exported), 1)
                        for marker in ("input-marker", "output-marker", "reply-marker"):
                            for payload in (detail, exported):
                                check(session + " " + marker, marker in json.dumps(payload),
                                      server and client)


def run(binary):
    capture_matrix(binary)
    with tempfile.TemporaryDirectory() as tmp:
        c = Collector(binary, tmp)
        with c.running():
            claude(c)
            ide(c)

    with tempfile.TemporaryDirectory() as tmp:
        c = Collector(binary, tmp, capture=True)
        with c.running():
            events = [
                {"type": "thread.started", "thread_id": "lab"},
                codex({"type": "error", "id": "w", "message": "deprecated setting"}),
                {"type": "turn.started"},
                codex({"type": "agent_message", "id": "a", "text": "progress-marker"}),
                codex({"type": "command_execution", "id": "b", "status": "completed",
                       "command": "example-marker", "aggregated_output": "result-marker",
                       "exit_code": 0}),
                codex({"type": "agent_message", "id": "c", "text": "answer-marker"}),
                {"type": "turn.completed", "usage": {"input_tokens": 20, "output_tokens": 5}},
            ]
            c.stream("codex", events)
            detail = c.request("sessions/codex-lab")
            check("Codex capture disabled on client", "-marker" in json.dumps(detail), False)
            check("Codex turn count", detail["session"]["totalTurns"], 1)
            check("Codex tool count", sum(t["toolCount"] for t in detail["traces"]), 1)
            check("Codex token count", detail["session"]["tokens"]["totalTokens"], 25)
            first = c.request("traces/codex-sample-1")["durationMs"]
            time.sleep(1.1)
            c.stream("codex", events)
            again = c.request("traces/codex-sample-1")["durationMs"]
            check("Stable replay excludes wait between imports", again == first, True)
            c.stream("opencode", [
                {"type": "tool_use", "sessionID": "oc", "part": {"tool": "read", "id": "q",
                 "state": {"input": {"path": "input-marker"}, "output": "output-marker",
                           "status": "completed"}}},
                {"type": "text", "sessionID": "oc", "part": {"id": "t", "text": "reply-marker"}},
            ])
            check("OpenCode capture disabled on client",
                  "-marker" in json.dumps(c.request("sessions/opencode-oc")), False)
            c.env["OBS_RUN_ID"] = "opted"
            c.stream("codex", events, True)
            check("Captured Codex final answer",
                  c.request("traces/codex-opted-1").get("userOutput"), "answer-marker")

    with tempfile.TemporaryDirectory() as tmp:
        c = Collector(binary, tmp, capacity=4, summaries=2)
        with c.running():
            try:
                c.request("scores", {"traceId": "gone", "name": "quality", "value": 0.5})
            except urllib.error.HTTPError as exc:
                check("Score requires an existing trace", exc.code, 404)
            else:
                raise AssertionError("Orphan score accepted")
            for i, session in enumerate("AABCD"):
                c.request("traces", {"id": str(i), "sessionId": session,
                                      "spans": [{"id": f"s{i}", "kind": "WORKFLOW"}]})
                if i == 0:
                    c.request("scores", {"traceId": "0", "name": "quality", "value": 0.8})
            check("Most recent sessions", [s["id"] for s in c.request("sessions")], ["D", "C"])
            check("Scores remaining after trace eviction", len(c.request("scores")), 0)
        with c.running():
            check("Sessions after restart", [s["id"] for s in c.request("sessions")], ["D", "C"])
            check("Scores after restart", len(c.request("scores")), 0)

    with tempfile.TemporaryDirectory() as tmp:
        c = Collector(binary, tmp)
        with c.running():
            for event in ("SessionStart", "PreToolUse", "PostToolUse", "Stop", "PostToolUse"):
                c.request("antigravity", {"event": event, "root": "lab", "conversation": "lab",
                                           "callId": "original", "tool": "read", "idle": event == "Stop"})
            check("Late duplicate completion keeps one turn",
                  c.request("sessions/antigravity-ide-lab")["session"]["totalTurns"], 1)


if __name__ == "__main__":
    if len(sys.argv) != 2 or not Path(sys.argv[1]).is_file():
        raise SystemExit("Supply the path to the collector binary as the only argument.")
    run(str(Path(sys.argv[1]).resolve()))
    print(len(failed), "regression checks failed")
    sys.exit(1 if failed else 0)
