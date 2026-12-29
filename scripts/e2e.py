"""Linux plugin E2E. Use --browser with Playwright and Chromium for dashboard checks."""
import json
import math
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

from directory_test import dispatchers, install_for_test

ROOT = Path(__file__).resolve().parents[1]
OBS = ROOT / "bin" / "observe"
TIMES = []
HOOKS = dispatchers() if "--directory" in sys.argv else {}


def get(path="/api/v1/coach"):
    with urllib.request.urlopen(url + path, timeout=2) as r:
        return json.load(r)


def hook(kind, session, **fields):
    data = dict(session_id=session, cwd=str(project), hook_event_name=kind, **fields)
    start = time.perf_counter()
    command = HOOKS[kind] if HOOKS else [OBS, "hook"]
    p = subprocess.run(command, input=json.dumps(data), cwd=project, env=env,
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
    post_twice(records)


def post_twice(records):
    body = {"resourceLogs": [{"scopeLogs": [{"logRecords": records}]}]}
    request = urllib.request.Request(url+"/v1/logs", json.dumps(body).encode(),
                                     {"Content-Type": "application/json"})
    for _ in range(2):
        with urllib.request.urlopen(request) as response:
            assert response.status == 200


def check_precision():
    # Engineered per-request split of a two-turn aggregate. Individually
    # rounded estimates add to 407 microdollars instead of 406.335.
    def generation(i, out, reads, writes, cost, micros):
        values = {"event.name": "api_request", "prompt.id": "precision",
                  "session.id": "session-d", "request_id": f"precision-{i}",
                  "model": "claude-haiku-5-5", "input_tokens": "2", "output_tokens": str(out),
                  "cache_read_tokens": str(reads), "cache_creation_tokens": str(writes)}
        attrs = [{"key": k, "value": {"stringValue": v}} for k, v in values.items()]
        attrs.append({"key": "cost_usd", "value": {"doubleValue": cost}})
        attrs.append({"key": "cost_usd_micros", "value": {"intValue": str(micros)}})
        return {"timeUnixNano": str(time.time_ns()), "attributes": attrs}

    for record in [generation(1, 44, 0, 2645, .000352825, 353),
                   generation(2, 57, 2481, 0, .000053510, 54)]:
        post_twice([record])
    report = next(r for r in get()["Reports"] if r["Session"] == "session-d")
    trace, = get("/api/v1/traces/export?sessionId=session-d")["traces"]
    assert len(trace["spans"]) == 2 and all(s["costSource"] == "cost_usd" for s in trace["spans"])
    assert trace["totalTokens"]["totalTokens"] == report["Tokens"] == 5231
    assert report["Unknown"] == 0 and report["Cost"] == trace["totalCost"]
    assert math.isclose(report["Cost"], .000406335, abs_tol=1e-14, rel_tol=0)
    assert "$0.000406335" in learn("list").stdout
    if "--browser" in sys.argv:
        from playwright.sync_api import sync_playwright
        with sync_playwright() as pw:
            chromium = pw.chromium.launch(executable_path=os.getenv("CHROMIUM"), args=["--no-sandbox"])
            page = chromium.new_page()
            page.set_default_timeout(5000)
            for width in [1440, 390]:
                page.set_viewport_size({"width": width, "height": 900})
                page.goto(url + "/#session/session-d")
                page.locator(".stats").get_by_text("$0.000406335", exact=True).wait_for()
                assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
                page.goto(url + "/#trace/precision")
                page.locator(".timeline details summary").first.click()
                page.get_by_text("Claude Code (USD)", exact=True).first.wait_for()
                assert "$0.000406335" in page.locator(".stats").inner_text()
            chromium.close()
    print("Two-request pricing, replay, export and session checks passed.")


def browser():
    from playwright.sync_api import sync_playwright
    with sync_playwright() as pw:
        chromium = pw.chromium.launch(executable_path=os.getenv("CHROMIUM"),
                                     args=["--no-sandbox"])
        page = chromium.new_page(viewport={"width": 1440, "height": 980})
        errors, requests = [], []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.on("request", lambda r: requests.append(r.url))
        page.set_default_timeout(5000)
        page.goto(url)
        page.get_by_text("Recent sessions", exact=True).wait_for()
        assert "308" in page.locator(".stats").inner_text()
        assert "Read" in page.locator(".legend").inner_text()
        page.locator("#range").select_option("24h")
        page.locator("button[data-metric=spend]").click()
        page.locator(".bucket").last.hover()
        page.locator(".tip").last.wait_for()
        if os.getenv("SCREENSHOT"):
            page.screenshot(path=os.environ["SCREENSHOT"], full_page=True)
        page.locator("nav a[href='#learning']").click()
        change = page.locator("details[data-id=verify]")
        change.locator("summary").click()
        assert "Active · hook" in change.inner_text()
        assert "0 of 1" in change.inner_text()
        assert "2 of 2" in change.inner_text()
        cli = "claude-observe" if HOOKS else "observe"
        budget = page.locator("details[data-id=budget]")
        budget.locator("summary").click()
        assert budget.locator(".command code").inner_text() == cli + " learn preview budget rule"
        page.locator("nav a[href='#sessions']").click()
        page.get_by_role("searchbox").fill("session-b")
        page.wait_for_function("document.querySelectorAll('tbody tr').length === 1")
        page.locator("tbody a").click()
        page.get_by_text("View session traces").click()
        page.locator("tbody a").click()
        page.locator(".timeline details summary").first.click()
        page.locator("[name=name]").fill("quality")
        page.locator("[name=value]").fill("0.9")
        page.get_by_text("Save score", exact=True).click()
        page.get_by_text("quality · 0.9").wait_for()
        page.get_by_text("All session traces").click()
        page.locator("#status").select_option("ERROR")
        page.get_by_text("No matching turns").wait_for()
        page.locator("#status").select_option("SUCCESS")
        page.locator("tbody a").first.wait_for()
        with page.expect_download() as download:
            page.get_by_text("Export matches").click()
        exported = download.value.path().read_text()
        assert "session-b" in exported and "session-a" not in exported
        page.set_viewport_size({"width": 390, "height": 850})
        for tab, selector in [("overview",".plot"), ("sessions","tbody a"), ("traces","tbody a"),
                              ("analytics","table"), ("setup",".guide"), ("learning",".lessons")]:
            page.locator(f"nav a[href='#{tab}']").click()
            page.locator(selector).first.wait_for()
            if tab == "setup":
                commands = page.locator(".guide .command code").all_inner_texts()
                assert cli + " status" in commands and cli + " start" in commands, commands
                assert ("type -P claude-observe" in commands) == bool(HOOKS)
            assert page.evaluate("document.documentElement.scrollWidth <= 390"), tab
        page.wait_for_timeout(1000)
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
    project = Path(temp)/"workflow test"
    project.mkdir()
    (project/"CLAUDE.md").write_text("Keep original.\n")
    config = Path(temp)/"data"
    env = dict(PATH=os.environ["PATH"], HOME=temp, PORT=str(port), CLAUDE_CONFIG_DIR=str(config),
               OBS_BUDGET_USD="1", OBS_AGENT_TOKENS="50000")
    if HOOKS:
        OBS = install_for_test(temp, env)
        # The directory hooks always opt out of storing raw content.
        env["OBS_CAPTURE_CONTENT"] = "1"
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
    assert bool(state.get("companion")) == bool(HOOKS)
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
    check_precision()
    hook("PostCompact", "session-d")
    assert next(r for r in get()["Reports"] if r["Session"] == "session-d")["Context"] == 0
    hook("SessionEnd", "session-d")
    time.sleep(7)
    assert hook("PostToolUse", "offline", **edit) == {}
    print("Approval, replay protection, auto-stop, restart and offline checks passed.")
