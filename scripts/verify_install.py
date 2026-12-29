"""Exercise an isolated Claude Code marketplace installation without paid model calls.

Only /cost runs in the CLI. The HTTP records below test the installed collector
against the published price sheet and never enter the user's configuration.
"""
import argparse
import json
import math
import os
from decimal import Decimal
from pathlib import Path
import shutil
import socket
import subprocess
import tempfile
import time
import urllib.request
from uuid import uuid4

from directory_test import BUNDLE, INSTALLER, install_for_test

ROOT = Path(__file__).resolve().parents[1]
MARKET = "agent-observability-marketplace"
PLUGIN = "agent-observability@" + MARKET
# https://platform.claude.com/docs/en/about-claude/pricing (2026-12-29)
# USD / 1M tokens. Input, output, 5m write, 1h write, read.
RATES = """
claude-fable-5-2           8     40     10     16   0.20
claude-opus-5-6            4     20      5      8   0.20
claude-sonnet-5-6          2     10   2.50      4   0.10
claude-haiku-5-5        0.10   0.50  0.125   0.20   0.01
claude-mythos-5-2          8     40     10     16   0.20
claude-fable-5-1          10     50  12.50     20   0.25
claude-mythos-5-1         10     50  12.50     20   0.25
claude-fable-5            10     50  12.50     20      1
claude-mythos-5           10     50  12.50     20      1
claude-opus-5-5            4     20      5      8   0.20
claude-opus-5              5     25   6.25     10   0.50
claude-opus-4-8            5     25   6.25     10   0.50
claude-opus-4-7            5     25   6.25     10   0.50
claude-opus-4-6            5     25   6.25     10   0.50
claude-opus-4-5            5     25   6.25     10   0.50
claude-opus-4-1           15     75  18.75     30   1.50
claude-opus-4             15     75  18.75     30   1.50
claude-sonnet-5-5          2     10   2.50      4   0.10
claude-sonnet-5            2     10   2.50      4   0.20
claude-sonnet-4-6          3     15   3.75      6   0.30
claude-sonnet-4-5          3     15   3.75      6   0.30
claude-sonnet-4            3     15   3.75      6   0.30
claude-haiku-4-5           1      5   1.25      2   0.10
"""
FAST = {"claude-opus-5", "claude-opus-5-5", "claude-opus-5-6",
        "claude-mythos-5-2", "claude-fable-5-2"}


def check_costs(url, session):
    def get(path):
        with urllib.request.urlopen(url + "/api/v1/" + path, timeout=5) as r:
            return json.load(r)

    records, expected = [], {}
    token_count = 0

    def add(model, usage, cost, source="model_rates", **extra):
        nonlocal token_count
        request = str(uuid4())
        attrs = {"event.name": "api_request", "session.id": session, "prompt.id": "pricing",
                 "request_id": request, "model": model, **usage, **extra}
        records.append({"timeUnixNano": str(time.time_ns()), "attributes": [
            {"key": k, "value": {"stringValue": str(v)}} for k, v in attrs.items()]})
        tokens = sum(v for k, v in usage.items() if k not in ("cache_creation_5m_tokens", "cache_creation_1h_tokens"))
        expected["api_" + request] = model, tokens, cost, source
        token_count += tokens

    fields = ["input_tokens", "output_tokens", "cache_creation_5m_tokens",
              "cache_creation_1h_tokens", "cache_read_tokens"]
    for line in RATES.strip().splitlines():
        model, *raw = line.split()
        rates = list(map(Decimal, raw))
        assert len(rates) == 5
        # Isolate each rate and check aggregate + split billing together.
        for key, rate in zip(fields, rates):
            usage = {key: 1000}
            if key.startswith("cache_creation"):
                usage["cache_creation_tokens"] = 1000
            add(model, usage, rate / 1000)
        counts = [23, 13, 140, 50, 2701]
        mixed = dict(zip(fields, counts), cache_creation_tokens=190)
        cost = sum(n * rate for n, rate in zip(counts, rates)) / 1_000_000
        add(model, mixed, cost)
        if model in FAST:
            add(model, mixed, cost * 2, speed="fast")
            add(model, mixed, cost * Decimal("2.2"), speed="fast", inference_geo="us")
        # Both supplied fields must win over list prices on every model.
        add(model, mixed, Decimal("0.000000237"), "cost_usd", cost_usd="0.000000237", cost_usd_micros=0)
        add(model, mixed, Decimal("0.000019"), "cost_usd_micros", cost_usd_micros=19)
        add(model, mixed, Decimal(0), "cost_usd", cost_usd=0, cost_usd_micros=19)

    add("claude-haiku-5-5", {"input_tokens": 99999, "cache_read_tokens": 1}, Decimal("0.00999991"))
    add("claude-haiku-5-5", {"input_tokens": 99999, "cache_read_tokens": 2}, Decimal("0.0499996"))
    add("claude-opus-5-6[1m]", {"input_tokens": 500000}, Decimal(2))
    add("global.anthropic.claude-fable-5-2", {"input_tokens": 1000000}, Decimal(8))
    add("claude-sonnet-4-5@20250929", {"output_tokens": 1000}, Decimal(".015"))
    add("us.anthropic.claude-haiku-4-5-20251001-v1:0", {"input_tokens": 1000}, Decimal(".001"))
    add("unresolved", {"input_tokens": 1000}, Decimal(0), None)
    add("unresolved", {"input_tokens": 1000}, Decimal(".000021"), "cost_usd", cost_usd=".000021")
    data = json.dumps({"resourceLogs": [{"scopeLogs": [{"logRecords": records}]}]}).encode()
    for _ in range(2):
        req = urllib.request.Request(url + "/v1/logs", data, {"Content-Type": "application/json"})
        with urllib.request.urlopen(req, timeout=5) as r:
            assert r.status == 200
    traces = get("traces/export?sessionId=" + session)["traces"]
    trace, = [t for t in traces if t["id"] == "pricing"]
    assert len(trace["spans"]) == len(expected)
    assert trace["unpriced"] == 1
    for span in trace["spans"]:
        model, tokens, cost, source = expected[span["id"]]
        assert span["model"] == model and span["tokens"]["totalTokens"] == tokens, span
        assert span.get("costSource") == source, span
        assert math.isclose(span["costUsd"], float(cost), abs_tol=1e-14, rel_tol=0), (span, cost)
    cost = float(sum(v[2] for v in expected.values()))
    report, = [r for r in get("coach")["Reports"] if r["Session"] == session]
    metrics = get("metrics?window=all")["data"]
    assert report["Unknown"] == metrics["unpriced"] == 1
    assert report["Tokens"] == metrics["tokens"]["totalTokens"] == token_count
    for total in [trace["totalCost"], report["Cost"], metrics["totalCostUsd"]]:
        assert math.isclose(total, cost, abs_tol=1e-12, rel_tol=0), (total, cost)
    by_model = {m["model"]: m for m in metrics["models"]}
    assert by_model["unresolved"]["unpriced"] == 1
    for model, row in by_model.items():
        entries = [v for v in expected.values() if v[0] == model]
        assert len(entries) == row["calls"] and sum(v[1] for v in entries) == row["totalTokens"]
        assert math.isclose(row["costUsd"], float(sum(v[2] for v in entries)), abs_tol=1e-12, rel_tol=0)
    print(f'{len(RATES.strip().splitlines())} models, {len(expected)} cases delivered twice. '
          'Per-request prices, totals, sources, cache counts and replay checks passed.')


def check_installer(home, env):
    # Stage a broken checkout and a conflicting destination in a disposable HOME.
    repo = home / "damaged checkout"
    for folder in ("bin", "docs", "scripts"):
        (repo / folder).mkdir(parents=True)
    shutil.copyfile(ROOT / "docs/checksums.sha256", repo / "docs/checksums.sha256")
    installer = repo / "scripts" / INSTALLER.name
    shutil.copyfile(INSTALLER, installer)
    for binary in (ROOT / "bin").glob("server-*"):
        (repo / "bin" / binary.name).write_bytes(b"incomplete")

    def reject(script, action, message):
        r = subprocess.run(["bash", script, action], cwd=home, env=env, timeout=10,
                           capture_output=True, text=True)
        assert r.returncode != 0 and message in r.stderr, r

    reject(installer, "install", "Checksum mismatch")
    assert not list((home / ".local/bin").iterdir())
    collector = install_for_test(home, env)
    subprocess.run(["bash", INSTALLER], cwd=home, env=env, check=True, stdout=subprocess.PIPE)
    original = collector.with_name("saved")
    collector.rename(original)
    collector.symlink_to(original)
    reject(INSTALLER, "remove", "link or special file")
    assert collector.is_symlink() and original.is_file()
    collector.unlink()
    collector.write_bytes(b"unrelated")
    for action in ("install", "remove"):
        reject(INSTALLER, action, "Different file")
        assert collector.read_bytes() == b"unrelated"
    original.replace(collector)
    print("Checksum rejection, repeat install, symlink and existing-file checks passed.")


def verify(home, directory=False):
    project = home / "project with spaces"
    project.mkdir()
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    url = f"http://127.0.0.1:{port}"
    config = home / ".claude"
    env = dict(PATH=os.environ["PATH"], HOME=str(home), CLAUDE_CONFIG_DIR=str(config),
               PORT=str(port), CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1")
    cli = shutil.which("claude")
    if not cli:
        raise SystemExit("Install Claude Code to verify the marketplace.")

    def run(*args):
        result = subprocess.run([cli, *args], cwd=project, env=env, text=True,
                                capture_output=True, timeout=60)
        if result.returncode:
            raise RuntimeError(result.stderr + result.stdout)
        return result.stdout

    market = plugin = ROOT
    if directory:
        # A new catalog with ONLY the directory files, outside the source tree.
        # Neither the root plugin nor the bundled bin/ can satisfy these hooks.
        check_installer(home, env)
        market = home / "detached test marketplace"
        plugin = market / "agent-observability"
        shutil.copytree(BUNDLE, plugin)
        manifest = json.loads((ROOT / ".claude-plugin" / "marketplace.json").read_text())
        manifest["plugins"][0]["source"] = "./agent-observability"
        (market / ".claude-plugin").mkdir()
        (market / ".claude-plugin" / "marketplace.json").write_text(json.dumps(manifest))
        run("plugin", "validate", str(plugin), "--profile", "directory", "--strict")
    run("plugin", "marketplace", "add", str(market))
    run("plugin", "install", PLUGIN)
    installed, = [p for p in json.loads(run("plugin", "list", "--json")) if p["id"] == PLUGIN]
    assert installed["enabled"] and installed["version"] == json.loads(
        (plugin / ".claude-plugin" / "plugin.json").read_text())["version"]
    for _ in range(2):
        session = str(uuid4())
        result = run("--session-id", session, "--model", "haiku", "--no-session-persistence",
                     "--tools", "", "-p", "/cost")
        assert "$0.0000" in result
        settings = json.loads((config / "settings.json").read_text())
        assert settings["env"]["OTEL_EXPORTER_OTLP_LOGS_ENDPOINT"] == url + "/v1/logs"
        with urllib.request.urlopen(url + "/api/v1/coach", timeout=5) as r:
            state = json.load(r)
            assert bool(state.get("companion")) == directory
            row, = [v for v in state["Reports"] if v["Session"] == session]
        assert row["Finished"] and 0 < row["Started"] <= row["Ended"]
        assert row["Tools"] == row["Tokens"] == row["Cost"] == 0
    print("Marketplace install, two Claude Code launches, telemetry setup and session hooks passed.")
    check_costs(url, session)
    run("plugin", "uninstall", PLUGIN)
    run("plugin", "marketplace", "remove", MARKET)
    assert not any(p["id"] == PLUGIN for p in json.loads(run("plugin", "list", "--json")))
    for _ in range(100):
        try:
            with socket.create_connection(("127.0.0.1", port), timeout=1):
                time.sleep(.1)
        except ConnectionRefusedError:
            break
    else:
        raise AssertionError("collector failed to stop")
    if directory:
        subprocess.run(["bash", INSTALLER, "remove"], cwd=home, env=env, check=True, stdout=subprocess.PIPE)
        assert not list((home / ".local/bin").glob("claude-observe*"))
    print("Plugin removal and automatic shutdown passed.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--directory", action="store_true", help="Test the submission bundle in isolation")
    with tempfile.TemporaryDirectory() as tmp:
        verify(Path(tmp), parser.parse_args().directory)
