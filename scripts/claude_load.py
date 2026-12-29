"""Linux. Measure installed Claude Code session hooks with the native /cost command."""
import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
import json
import os
from pathlib import Path
import shutil
import socket
import statistics
import subprocess
import tempfile
import time
import urllib.request
from uuid import uuid4

from directory_test import BUNDLE, install_for_test

ROOT = Path(__file__).resolve().parents[1]
CLI = shutil.which("claude")
if not CLI:
    raise SystemExit("Install Claude Code first.")


def reports(url):
    with urllib.request.urlopen(url+"/api/v1/coach", timeout=3) as response:
        return json.load(response)["Reports"]


@contextmanager
def isolated(sessions, directory=False):
    with tempfile.TemporaryDirectory() as tmp, socket.socket() as sock:
        base = Path(tmp)
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
        sock.close()
        url = f"http://127.0.0.1:{port}"
        env = dict(PATH=os.environ["PATH"], HOME=tmp, PORT=str(port), HOST="127.0.0.1",
                   MAX_SESSIONS=str(max(200, sessions)), NO_PROXY="127.0.0.1,localhost")
        if os.name == "nt":
            env.update({k: os.environ[k] for k in ("SystemRoot", "TEMP", "TMP") if k in os.environ})
            env["CLAUDE_CONFIG_DIR"] = str(base/".claude")
        executable = install_for_test(base, env) if directory else ROOT/"bin"/("server.exe" if os.name == "nt" else "observe")
        collector = subprocess.Popen([executable], cwd=base, env=env,
                                     stderr=subprocess.DEVNULL)
        try:
            for _ in range(200):
                if collector.poll() is not None:
                    raise RuntimeError("collector failed to start")
                try:
                    if not reports(url):
                        break
                except OSError:
                    time.sleep(.025)
            else:
                raise RuntimeError("collector did not become ready")
            yield base, url, env, collector.pid
        finally:
            collector.terminate()
            collector.wait(timeout=10)


def resources(pid):
    # Linux high-water RSS and CPU time for the collector alone.
    stats = Path(f"/proc/{pid}/stat").read_text().split()
    ticks = int(stats[13]) + int(stats[14])
    peak = next(s for s in Path(f"/proc/{pid}/status").read_text().splitlines()
                if s.startswith("VmHWM:"))
    return round(ticks/os.sysconf("SC_CLK_TCK"), 3), round(int(peak.split()[1])/1024, 2)


def measure(sessions, parallel, base, url, env, pid, plugin=ROOT):
    project = base / "workspace"
    project.mkdir()

    def run_client(key):
        home = base / key
        home.mkdir()
        # No credentials inherited. /cost runs inside Claude Code without inference.
        cli_env = dict(env, HOME=str(home), CLAUDE_CONFIG_DIR=str(home/".claude"),
                       OBS_CONFIGURE="0", CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1")
        start = time.monotonic()
        result = subprocess.run(
            [CLI, "--plugin-dir", str(plugin), "--session-id", key, "--model", "haiku",
             "--no-session-persistence", "--tools", "", "-p", "/cost"],
            cwd=project, env=cli_env, capture_output=True, text=True, timeout=90)
        if result.returncode or "$0.0000" not in result.stdout:
            raise RuntimeError(f"{key} failed: {result.stderr[:240]} {result.stdout[:240]}")
        return time.monotonic()-start

    keys = [str(uuid4()) for _ in range(sessions)]
    start = time.monotonic()
    with ThreadPoolExecutor(parallel) as pool:
        durations = sorted(pool.map(run_client, keys))
    elapsed = time.monotonic()-start
    for _ in range(30):
        rows = reports(url)
        if len(rows) == sessions and all(r["Ended"] for r in rows):
            break
        time.sleep(.1)
    cpu, peak = resources(pid)
    result = dict(clients=sessions, parallel=parallel, elapsed_s=round(elapsed, 3),
                  median_s=round(statistics.median(durations), 3),
                  p95_s=round(durations[(sessions*95-1)//100], 3),
                  starts=sum(r["Started"] > 0 for r in rows),
                  ends=sum(r["Ended"] > 0 for r in rows),
                  collector_cpu_s=cpu, collector_peak_mib=peak)
    print(json.dumps(result, indent=2))
    assert set(keys) == {r["Session"] for r in rows}
    assert all(r["Finished"] and 0 < r["Started"] <= r["Ended"] for r in rows)
    assert not any(r["Tokens"] or r["Cost"] or r["Tools"] for r in rows)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--sessions", type=int, default=64)
    parser.add_argument("--parallel", type=int, default=8)
    parser.add_argument("--directory", action="store_true")
    args = parser.parse_args()
    if min(args.sessions, args.parallel) < 1:
        parser.error("sessions and parallel must be positive")
    with isolated(args.sessions, args.directory) as resources_for_run:
        measure(args.sessions, args.parallel, *resources_for_run, plugin=BUNDLE if args.directory else ROOT)
