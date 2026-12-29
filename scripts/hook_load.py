"""Exercise the packaged hook processes with isolated projects and a real collector."""
from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import socket
import statistics
import subprocess
import sys
import tempfile
import time
import urllib.request

from directory_test import dispatchers, install_for_test

OBS = Path(__file__).resolve().parents[1] / "bin" / "observe"
WORKERS, CALLS = 32, 64
HOOKS = dispatchers() if "--directory" in sys.argv else {}


def session(worker):
    def hook(kind, **kw):
        payload = dict(session_id=f"worker-{worker}", cwd=home, hook_event_name=kind, **kw)
        command = HOOKS[kind] if HOOKS else [OBS, "hook"]
        r = subprocess.run(command, check=True, timeout=5, env=env,
                           input=json.dumps(payload), text=True, capture_output=True)
        return json.loads(r.stdout)

    hook("SessionStart")
    latencies = []
    for i in range(CALLS):
        start = time.perf_counter()
        reply = hook("PostToolUse", tool_name="Read", tool_use_id=f"{worker}-{i}",
                     tool_input={"file_path": "source.go", "offset": i},
                     tool_response={"text": "x"*4096})
        assert not reply, reply
        latencies.append((time.perf_counter()-start)*1000)
    assert f"{CALLS} tools" in hook("Stop")["systemMessage"]
    hook("SessionEnd")
    return latencies


with tempfile.TemporaryDirectory() as home:
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    url = f"http://127.0.0.1:{port}/api/v1/coach"
    env = dict(PATH=os.environ["PATH"], HOME=home, PORT=str(port), HOST="127.0.0.1",
               OBS_CONFIGURE="0", CLAUDE_CONFIG_DIR=home)
    if HOOKS:
        OBS = install_for_test(home, env)
    proc = subprocess.Popen([OBS], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        for _ in range(100):
            try:
                with urllib.request.urlopen(url, timeout=1):
                    break
            except OSError:
                time.sleep(.02)
        assert proc.poll() is None
        start = time.monotonic()
        with ThreadPoolExecutor(WORKERS) as pool:
            times = sorted(v for group in pool.map(session, range(WORKERS)) for v in group)
        elapsed = time.monotonic()-start
        with urllib.request.urlopen(url, timeout=1) as response:
            rows = json.load(response)["Reports"]
        assert len(rows) == WORKERS
        assert all(r["Finished"] and r["Tools"] == CALLS and not r["Failures"] for r in rows)
        print(f"{WORKERS} sessions, {len(times)} hooks, {elapsed:.2f}s incl. lifecycle, "
              f"p50={statistics.median(times):.2f}ms p95={times[int(len(times)*.95)]:.2f}ms")
    finally:
        proc.terminate()
        proc.wait(timeout=10)
