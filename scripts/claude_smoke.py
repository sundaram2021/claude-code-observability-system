"""One opt-in, two-turn Haiku 5.5 check. Requires a signed-in CLI and can consume credits."""
import argparse
import json
import math
import os
import secrets
import subprocess
import time
import urllib.request
from uuid import uuid4

from claude_load import CLI, ROOT, isolated, reports

MODEL = "claude-haiku-5-5"
# Compare each category independently. A swapped cache read/write can leave
# the total unchanged while changing the cost substantially.
FIELDS = {
    "input_tokens": "inputTokens",
    "output_tokens": "outputTokens",
    "cache_read_input_tokens": "cacheReadInputTokens",
    "cache_creation_input_tokens": "cacheCreationInputTokens",
}


def compare(events, marker, row, traces, metrics):
    result = next(e for e in reversed(events) if e.get("type") == "result")
    calls, successes = {}, set()
    for event in events:
        if event.get("type") not in ("assistant", "user"):
            continue
        for b in event.get("message", {}).get("content", []):
            if not isinstance(b, dict):
                continue
            if b.get("type") == "tool_use":
                calls[b["id"]] = b["name"]
            if b.get("type") == "tool_result" and not b.get("is_error"):
                successes.add(b["tool_use_id"])

    generations = [s for t in traces for s in t["spans"] if s["kind"] == "GENERATION"]
    expected = {key: result["usage"].get(key) for key in FIELDS}
    actual = {key: sum(s["tokens"][field] for s in generations) for key, field in FIELDS.items()}
    cli_cost = result["total_cost_usd"]
    models = result.get("modelUsage") or {}
    checks = {
        "haiku_5_5": bool(models) and all(k.split("[")[0] == MODEL for k in models),
        "file_read": marker in result.get("result", ""),
        "tool_calls": (list(calls.values()) == ["Read"] and set(calls) == successes
                       and row["Tools"] == 1 and row["Failures"] == 0
                       and row.get("ToolCounts", {}).get("Read") == 1),
        "session": 0 < row["Started"] <= row["Ended"] and row["Finished"],
        "token_categories": expected == actual,
        "token_total": (expected == actual and sum(actual.values()) == row["Tokens"]
                        == metrics["tokens"]["totalTokens"] > 0),
        "known_price": bool(generations) and metrics["unpriced"] == row["Unknown"] == 0,
        "cost": cli_cost > 0 and all(math.isclose(usd, cli_cost, rel_tol=0, abs_tol=1e-12)
                                     for usd in (row["Cost"], metrics["totalCostUsd"],
                                                 sum(s["costUsd"] for s in generations))),
        "redaction": bool(traces) and marker not in json.dumps(traces),
    }
    return dict(status="PASS" if all(checks.values()) else "REVIEW", checks=checks,
                cli_tools=len(calls), plugin_tools=row["Tools"], failed_tools=row["Failures"],
                cli_tokens=expected, plugin_tokens=actual, plugin_total=row["Tokens"],
                cli_usd=cli_cost, plugin_usd=row["Cost"],
                difference_usd=round(abs(cli_cost-row["Cost"]), 12),
                cost_sources=[s.get("costSource", "unknown") for s in generations])


def live(base, url, settings):
    key = str(uuid4())
    project = base / "workspace"
    project.mkdir()
    marker = "CHECK_" + secrets.token_hex(8)
    (project / "check.txt").write_text(marker + "\n", encoding="utf-8")
    env = dict(os.environ, PORT=settings["PORT"], OBS_CONFIGURE="0",
               CLAUDE_CODE_ENABLE_TELEMETRY="1", OTEL_LOGS_EXPORTER="otlp",
               OTEL_EXPORTER_OTLP_LOGS_PROTOCOL="http/json",
               OTEL_EXPORTER_OTLP_LOGS_ENDPOINT=url+"/v1/logs", OTEL_LOGS_EXPORT_INTERVAL="250",
               OTEL_METRICS_EXPORTER="none", OTEL_TRACES_EXPORTER="none")
    task = subprocess.run(
        [CLI, "--plugin-dir", str(ROOT), "--session-id", key, "--model", MODEL,
         "--effort", "low", "--max-turns", "2", "--max-budget-usd", "0.01",
         "--strict-mcp-config", "--no-session-persistence", "--output-format", "stream-json", "--verbose",
         "--system-prompt", "Read the requested file once, then return only its contents.",
         "--tools", "Read", "--allowedTools", "Read(./check.txt)", "-p", "Read check.txt."],
        cwd=project, env=env, capture_output=True, encoding="utf-8", timeout=90)
    events = [json.loads(line) for line in task.stdout.splitlines() if line.strip().startswith("{")]
    result = next((e for e in reversed(events) if e.get("type") == "result"), None)
    if task.returncode or not result or result.get("is_error"):
        raise SystemExit("Haiku request failed. Check authentication, budget and network.")

    # An end hook can arrive before the last batch of logs.
    for _ in range(60):
        row = next((r for r in reports(url) if r["Session"] == key), None)
        if row and row["Ended"] and row["Tokens"] == sum(result["usage"].get(k, 0) for k in FIELDS):
            break
        time.sleep(.1)
    if not row:
        raise SystemExit("No plugin session report. Check Claude Code hooks.")
    with urllib.request.urlopen(url+"/api/v1/traces/export?sessionId="+key, timeout=3) as r:
        traces = json.load(r)["traces"] or []
    with urllib.request.urlopen(url+"/api/v1/metrics?window=all", timeout=3) as r:
        metrics = json.load(r)["data"]
    summary = compare(events, marker, row, traces, metrics)
    print(json.dumps(summary, indent=2))
    if summary["status"] != "PASS":
        raise SystemExit(1)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--live", required=True, action="store_true",
                        help="Allow one Haiku 5.5 run with --max-budget-usd 0.01")
    parser.parse_args()
    auth = subprocess.run([CLI, "auth", "status"], capture_output=True, text=True)
    if auth.returncode or not json.loads(auth.stdout).get("loggedIn"):
        raise SystemExit("Claude Code is signed out. No inference requested.")
    with isolated(1) as (base, url, settings, _):
        live(base, url, settings)
