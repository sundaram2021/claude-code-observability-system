"""Linux plugin E2E. Use --browser with Playwright and Chromium for dashboard checks."""
import json
import os
import pty
import shutil
import socket
import statistics
import subprocess
import sys
import tempfile
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
OBS = ROOT / "bin" / "observe"
TIMES = []


def get(path="/api/v1/coach"):
    with urllib.request.urlopen(url + path, timeout=2) as r:
        return json.load(r)


def hook(kind, session, **fields):
    data = dict(session_id=session, cwd=str(project), hook_event_name=kind, **fields)
    start = time.perf_counter()
    p = subprocess.run([OBS, "hook"], input=json.dumps(data), cwd=project, env=env,
                       capture_output=True, check=True, text=True, timeout=4)
    if kind.startswith("PostTool"):
        TIMES.append((time.perf_counter()-start)*1000)
    return json.loads(p.stdout)


def learn(*args):
    return subprocess.run([OBS, "learn", *args], cwd=project, env=env, text=True,
                          capture_output=True, timeout=4)


def apply(issue, mode):
    master, slave = pty.openpty()
    try:
        p = subprocess.Popen([OBS, "learn", "apply", issue, mode], cwd=project,
                             env=env, stdin=slave, stdout=subprocess.PIPE)
        os.write(master, f"approve {issue}\n".encode())
        stdout = p.communicate(timeout=5)[0]
        assert p.returncode == 0 and b"Type approve" in stdout
    finally:
        os.close(slave)
        os.close(master)


def logs(session):
    def record(i, tokens, cost, agent):
        attrs = {"event.name": "api_request", "prompt.id": session+"-prompt",
                 "request_id": session+str(i), "session.id": session, "model": "claude-sonnet-4-6",
                 "input_tokens": str(tokens), "cost_usd": str(cost), "agent_id": agent,
                 "prompt": "private content", "context_window_size": "200000"}
        return {"timeUnixNano": str(time.time_ns()), "attributes": [
            {"key": k, "value": {"stringValue": v}} for k, v in attrs.items()]}
    records = [record(0, 174000, .75, ""), record(1, 60000, .10, "worker")]
    body = {"resourceLogs": [{"scopeLogs": [{"logRecords": records}]}]}
    request = urllib.request.Request(url+"/v1/logs", json.dumps(body).encode(),
                                     {"Content-Type": "application/json"})
    for _ in range(2):
        with urllib.request.urlopen(request) as response:
            assert response.status == 200


def browser():
    from playwright.sync_api import sync_playwright
    with sync_playwright() as pw:
        chromium = pw.chromium.launch(executable_path=os.getenv("CHROMIUM"),
                                     args=["--no-sandbox"])
        page = chromium.new_page(viewport={"width": 1440, "height": 980})
        errors, requests = [], []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.on("request", lambda r: requests.append(r.url))
        page.goto(url)
        page.get_by_text("Project improvements", exact=True).wait_for(timeout=4000)
        assert "Active · hook" in page.locator("#coach-view").inner_text() or "ACTIVE · HOOK" in page.locator("#coach-view").inner_text()
        page.locator("details[data-id=verify] summary").click()
        assert "0 of 1" in page.locator("details[data-id=verify]").inner_text()
        if os.getenv("SCREENSHOT"):
            page.screenshot(path=os.environ["SCREENSHOT"], full_page=True)
        page.locator("#coach-view select").select_option(index=1)
        page.get_by_role("button", name="View session traces").click()
        page.locator(".trace-card").first.wait_for(timeout=4000)
        page.get_by_role("button", name="Learning", exact=True).click()
        page.set_viewport_size({"width": 390, "height": 850})
        page.wait_for_timeout(900)
        assert page.evaluate("document.documentElement.scrollWidth <= 390")
        idle = len(requests)
        page.wait_for_timeout(3000)
        assert len(requests) == idle, requests[idle:]
        assert not errors, errors
        chromium.close()
        print("Dashboard passed. Zero requests in 3 seconds idle.")


with tempfile.TemporaryDirectory() as temp:
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    url = f"http://127.0.0.1:{port}"
    project = Path(temp)/"demo project"
    project.mkdir()
    (project/"CLAUDE.md").write_text("Keep original.\n")
    config = Path(temp)/"data"
    env = dict(PATH=os.environ["PATH"], HOME=temp, PORT=str(port), CLAUDE_CONFIG_DIR=str(config),
               OBS_BUDGET_USD="1", OBS_AGENT_TOKENS="50000")
    edit = dict(tool_name="Edit", tool_input={"file_path": "cmd/main.go", "new_string": "private content"})
    for session in ["session-a", "session-b"]:
        hook("SessionStart", session)
        logs(session)
        notice = hook("PostToolUse", session, **edit)
        assert all(x in notice["systemMessage"] for x in ["80%", "subagent", "/compact"]), notice
        for _ in range(2):
            notice = hook("PostToolUseFailure", session, tool_name="Bash",
                          tool_input={"command": "private content"}, error="command not found")
        assert "command -v" in notice["hookSpecificOutput"]["additionalContext"]
        assert "unverified" in hook("Stop", session)["systemMessage"]
    hook("SessionEnd", "session-a")
    preview = learn("preview", "verify", "hook")
    assert preview.returncode == 0 and not (project/".claude").exists(), preview
    assert learn("apply", "verify", "hook").returncode != 0
    apply("verify", "hook")
    apply("missing", "rule")
    assert (project/"CLAUDE.md").read_text().startswith("Keep original.")
    hook("SessionStart", "session-c")
    hook("SessionEnd", "session-b")
    hook("PostToolUse", "session-c", **edit)
    assert hook("Stop", "session-c")["decision"] == "block"
    assert "decision" not in hook("Stop", "session-c", stop_hook_active=True)
    hook("PostToolUse", "session-c", tool_name="Bash", tool_input={"command": "go test ./..."})
    assert "passed" in hook("Stop", "session-c")["systemMessage"]
    for i in range(300):
        hook("PostToolUse", "session-c", tool_name="Read", tool_use_id=str(i),
             tool_input={"file_path": "main.go", "offset": i}, tool_response={"text": "x"*4096})
    hook("Stop", "session-c")
    state = get()
    assert len(state["Reports"]) == 3
    assert sum(r["Tokens"] for r in state["Reports"]) == 468000
    assert sum(r["Tools"] for r in state["Reports"]) == 308
    assert "private content" not in json.dumps(state) + json.dumps(get("/api/v1/traces"))
    print(f"{len(TIMES)} real tool hooks, p50={statistics.median(TIMES):.2f}ms p95={sorted(TIMES)[int(.95*len(TIMES))]:.2f}ms")
    if "--browser" in sys.argv:
        browser()
    hook("SessionEnd", "session-c")
    time.sleep(7)
    try:
        get()
        raise AssertionError("managed server still running")
    except OSError:
        pass
    assert "missing" in learn("list").stdout
    assert "private content" not in "".join(x.read_text() for x in config.glob("observability*"))
    hook("SessionStart", "session-d")
    assert len(get()["Reports"]) == 4 and get("/api/v1/metrics")["data"]["totalTraces"] == 2
    hook("SessionEnd", "session-d")
    time.sleep(7)
    assert hook("PostToolUse", "offline", **edit) == {}
    print("Approval, replay protection, auto-stop, restart and offline checks passed.")
