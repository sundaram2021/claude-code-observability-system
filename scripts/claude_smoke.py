"""One opt-in Haiku request flow on a signed-in CLI. May consume credits."""
import argparse
import json
import os
import subprocess
import time
from uuid import uuid4

from claude_load import CLI, ROOT, isolated, reports

if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--live", required=True, action="store_true",
                        help="Allow a real Haiku run with --max-budget-usd 0.05")
    parser.parse_args()
    auth = subprocess.run([CLI, "auth", "status"], capture_output=True, text=True)
    if auth.returncode or not json.loads(auth.stdout).get("loggedIn"):
        raise SystemExit("Claude Code is signed out. No inference requested.")
    with isolated(1) as (base, url, settings, pid):
        key = str(uuid4())
        project = base / "workspace"
        project.mkdir()
        (project / "check.txt").write_text("OBSERVATION_OK\n")
        env = dict(os.environ, PORT=settings["PORT"], OBS_CONFIGURE="0",
                   CLAUDE_CODE_ENABLE_TELEMETRY="1", OTEL_LOGS_EXPORTER="otlp",
                   OTEL_EXPORTER_OTLP_LOGS_PROTOCOL="http/json",
                   OTEL_EXPORTER_OTLP_LOGS_ENDPOINT=url+"/v1/logs", OTEL_LOGS_EXPORT_INTERVAL="250",
                   OTEL_METRICS_EXPORTER="none", OTEL_TRACES_EXPORTER="none")
        result = subprocess.run(
            [CLI, "--plugin-dir", str(ROOT), "--session-id", key, "--model", "haiku",
             "--max-budget-usd", "0.05", "--no-session-persistence", "--output-format", "json",
             "--system-prompt", "Read the requested file once, then return only its contents.",
             "--tools", "Read", "--allowedTools", "Read(./check.txt)", "-p", "Read check.txt."],
            cwd=project, env=env, capture_output=True, text=True, timeout=90)
        if result.returncode:
            raise SystemExit("Haiku request failed. Check Claude Code authentication, budget and network.")
        answer = json.loads(result.stdout)
        assert "OBSERVATION_OK" in answer["result"]
        assert answer["modelUsage"] and all("haiku" in name.lower() for name in answer["modelUsage"])
        for _ in range(40):
            rows = [r for r in reports(url) if r["Session"] == key and r["Ended"] and r["Tokens"]]
            if rows:
                break
            time.sleep(.1)
        assert len(rows) == 1 and rows[0]["Tools"] >= 1 and not rows[0]["Failures"], rows
        print(json.dumps({k: rows[0][k] for k in ("Tools", "Tokens", "Cost", "Unknown")}))
