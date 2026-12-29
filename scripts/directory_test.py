"""Shared test paths. Only stage a collector under a disposable test home."""
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess

ROOT = Path(__file__).resolve().parents[1]
BUNDLE = ROOT / "directory" / "agent-observability"
INSTALLER = ROOT / "scripts" / "install-collector.sh"


def install_for_test(base, env):
    base = Path(base).resolve()
    assert Path(env["HOME"]).resolve() == base and base != Path.home().resolve()
    home_bin = base / ".local" / "bin"
    subprocess.run(["bash", INSTALLER], env=env, cwd=base, check=True, stdout=subprocess.PIPE, timeout=20)
    env["PATH"] = str(home_bin) + os.pathsep + env["PATH"]
    installed = shutil.which("claude-observe", path=env["PATH"])
    assert installed and Path(installed).parent == home_bin
    return Path(installed)


def dispatchers(bundle=BUNDLE):
    """Run the commands the manifest actually declares, including paths with spaces."""
    hooks = json.loads((bundle / "hooks" / "hooks.json").read_text())["hooks"]
    result = {}
    for event, groups in hooks.items():
        group, = groups
        handler, = group["hooks"]
        args = shlex.split(handler["command"])
        assert args[:2] == ["bash", "-p"] and len(args) == 3
        script = args[2].replace("${CLAUDE_PLUGIN_ROOT}", str(bundle))
        assert Path(script).resolve().parent == bundle.resolve() / "hooks"
        result[event] = [*args[:2], script]
    return result
