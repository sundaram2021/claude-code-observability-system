"""Exercise the installed Claude Code CLI with an isolated home and a local Messages fixture."""
import json
import os
import shutil
import socket
import subprocess
import tempfile
import threading
import time
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
CLI = shutil.which("claude")
assert CLI, "Install Claude Code first"
calls = []


class Messages(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        data = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if "/v1/messages" not in self.path:
            self.send_error(404)
            return
        i = len(calls)
        calls.append(data)
        tools = i < 2
        block = ({"type": "tool_use", "id": f"toolu_{i}", "name": "Bash",
                  "input": {"command": "exit 7"}} if tools
                 else {"type": "text", "text": "Fixture complete"})
        msg = {"id": f"msg_{i}", "type": "message", "role": "assistant",
               "model": "claude-sonnet-4-6", "content": [], "stop_reason": None,
               "stop_sequence": None, "usage": {"input_tokens": 100, "output_tokens": 1,
               "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0}}
        reason = "tool_use" if tools else "end_turn"
        if data.get("stream"):
            delta = ({"type": "input_json_delta", "partial_json": json.dumps(block["input"])}
                     if tools else {"type": "text_delta", "text": block["text"]})
            start = dict(block, input={}) if tools else {"type": "text", "text": ""}
            events = [
                dict(type="message_start", message=msg),
                dict(type="content_block_start", index=0, content_block=start),
                dict(type="content_block_delta", index=0, delta=delta),
                dict(type="content_block_stop", index=0),
                dict(type="message_delta", delta=dict(stop_reason=reason, stop_sequence=None),
                     usage=dict(output_tokens=10)),
                dict(type="message_stop")]
            body = "".join(f"event: {e['type']}\ndata: {json.dumps(e)}\n\n" for e in events)
        else:
            body = json.dumps(dict(msg, content=[block], stop_reason=reason))
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream" if data.get("stream") else "application/json")
        self.send_header("request-id", f"req_{i}")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body.encode())


with tempfile.TemporaryDirectory() as tmp, ThreadingHTTPServer(("127.0.0.1", 0), Messages) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    home = Path(tmp)
    project = home / "sample"
    project.mkdir()
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    url = f"http://127.0.0.1:{port}"
    env = dict(PATH=os.environ["PATH"], HOME=tmp, CLAUDE_CONFIG_DIR=tmp + "/.claude",
               PORT=str(port), ANTHROPIC_API_KEY="fixture-only",
               ANTHROPIC_BASE_URL="http://127.0.0.1:%d" % server.server_port,
               DISABLE_AUTOUPDATER="1", DISABLE_ERROR_REPORTING="1", DISABLE_TELEMETRY="1",
               NO_PROXY="127.0.0.1,localhost")
    for kind in ("SessionStart","SessionEnd"):
        seed = {"hook_event_name": kind, "session_id": "setup", "cwd": str(project)}
        subprocess.run([ROOT/"bin"/"observe","hook"], input=json.dumps(seed), cwd=project,
                       capture_output=True, env=env, check=True, text=True, timeout=5)
    # Only the plugin's own settings file should enable the log exporter.
    p = subprocess.run([CLI, "--plugin-dir", str(ROOT), "--model", "claude-sonnet-4-6",
                        "--debug-file", tmp + "/debug", "--tools", "Bash", "--allowedTools", "Bash(exit 7)",
                        "-p", "Run the local hook test."], cwd=project, env=env, timeout=50,
                       text=True, capture_output=True)
    print(p.returncode, p.stdout[:350], p.stderr[:350], "requests", len(calls))
    time.sleep(.4)
    try:
        reports = json.load(urllib.request.urlopen(url+"/api/v1/coach"))["Reports"]
        reports = [r for r in reports if r["Session"] != "setup"]
        print(reports)
        assert p.returncode == 0 and len(reports) == 1 and reports[0]["Failures"] == 2
        assert reports[0]["Issues"]["retry"] == 1
        assert "two identical failures" in json.dumps(calls[-1]["messages"])
        assert reports[0]["Tokens"] == 330 and reports[0]["Finished"]
    except Exception:
        print("\n".join(x[:300] for x in Path(tmp+"/debug").read_text().splitlines()
                        if any(k in x.lower() for k in ["hook", "otel", "observer", "plugin"]))[-4500:])
        raise
    finally:
        server.shutdown()
        time.sleep(7)
