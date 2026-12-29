"""Local release checks against a Git snapshot. The portal makes the final decision."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import zipfile

from directory_test import BUNDLE, ROOT, dispatchers

PREFIX = BUNDLE.relative_to(ROOT).as_posix() + "/"
MIB = 1 << 20
EXPECTED = {
    ".claude-plugin/plugin.json", ".claude-plugin/icon.png", "README.md", "LICENSE",
    "PRIVACY.md", "commands/observe.md", "skills/observability/SKILL.md",
    "hooks/hooks.json", "hooks/start.sh", "hooks/event.sh",
}


def check_archive(archive, bundle):
    assert archive.stat().st_size < 50 * MIB, "repository zip too large"
    with zipfile.ZipFile(archive) as z:
        items = z.infolist()
        unpacked = sum(i.file_size for i in items)
        assert len(items) < 10000 and unpacked < 256 * MIB
        assert len({i.filename.casefold() for i in items}) == len(items)
        for item in items:
            if item.filename.endswith(".gitattributes"):
                assert item.filename not in {".gitattributes", "directory/.gitattributes"}
                attrs = z.read(item)
                assert b"export-ignore" not in attrs and b"export-subst" not in attrs
        files = {i.filename[len(PREFIX):]: i for i in items
                 if not i.is_dir() and i.filename.startswith(PREFIX)}
        assert files.keys() == EXPECTED, files.keys() ^ EXPECTED
        for name, info in files.items():
            assert info.file_size < 5 * MIB, name
            data = z.read(info)
            if name.endswith(".png"):
                assert data.startswith(b"\x89PNG\r\n\x1a\n") and data.endswith(b"IEND\xaeB`\x82")
            else:
                assert len(data) < 256 * 1024 and "\0" not in data.decode("utf-8"), name
                assert not data.startswith(b"version https://git-lfs.github.com/spec/")
            path = bundle / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)
        assert len((bundle / "README.md").read_text().split()) >= 40
        assert z.read("LICENSE") == (bundle / "LICENSE").read_bytes()
        root = json.loads(z.read(".claude-plugin/plugin.json"))
        plugin = json.loads((bundle / ".claude-plugin/plugin.json").read_bytes())
        for key in ("name", "author", "version", "repository", "license"):
            assert root[key] == plugin[key], key
        native = json.loads(z.read("hooks/hooks.json"))["hooks"]
        hooks = json.loads((bundle / "hooks/hooks.json").read_bytes())["hooks"]
        assert native.keys() == hooks.keys() and len(hooks) == 6
        for event, groups in hooks.items():
            script = "start" if event == "SessionStart" else "event"
            expected = native[event]
            expected[0]["hooks"][0]["command"] = f'bash -p "${{CLAUDE_PLUGIN_ROOT}}/hooks/{script}.sh"'
            assert groups == expected, event
        print(f"Repository {archive.stat().st_size / MIB:.2f} MiB ZIP, {unpacked / MIB:.2f} MiB unpacked, "
              f"{len(items)} entries. Bundle {len(files)} files, {sum(i.file_size for i in files.values())} bytes.")


def check_missing_collector(bundle, home):
    # An empty PATH prevents any installed companion from satisfying this test.
    bash = shutil.which("bash")
    commands = dispatchers(bundle)
    for script in (bundle / "hooks").glob("*.sh"):
        subprocess.run([bash, "-n", script], check=True)
    for ending in (b"\n", b"\r\n"):
        for script in (bundle / "hooks").glob("*.sh"):
            script.write_bytes(ending.join(script.read_bytes().splitlines()) + ending)
        for event, command in commands.items():
            result = subprocess.run([bash, *command[1:]], env={"PATH": str(home), "HOME": str(home)},
                                    input=b"{}", capture_output=True, check=True, timeout=5)
            assert not result.stderr, result.stderr
            output = json.loads(result.stdout)
            if event == "SessionStart":
                assert "claude-observe" in output["systemMessage"]
            else:
                assert output == {}, event
    print("All six hooks passed without the companion, with LF and CRLF endings.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--staged", action="store_true", help="Check the index instead of HEAD")
    args = parser.parse_args()
    if not __debug__:
        raise SystemExit("Run without Python optimization so assertions are enabled.")
    tree = subprocess.check_output(["git", "write-tree"], cwd=ROOT, text=True).strip() if args.staged else "HEAD"
    # Git ZIPs omit Unix modes on ordinary files. Check the actual Git entries.
    entries = subprocess.check_output(["git", "ls-tree", "-r", tree, "--", PREFIX], cwd=ROOT, text=True)
    for line in entries.splitlines():
        assert line.startswith(("100644 blob ", "100755 blob ")), line
    with tempfile.TemporaryDirectory(prefix="directory check ") as temp:
        base = Path(temp)
        archive = base / "repo.zip"
        bundle = base / BUNDLE.name
        subprocess.run(["git", "archive", "--format=zip", "-o", archive, tree], cwd=ROOT, check=True)
        check_archive(archive, bundle)
        env = dict(HOME=temp, PATH=os.environ["PATH"], CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1")
        subprocess.run(["claude", "plugin", "validate", str(bundle), "--profile", "directory", "--strict"],
                       env=env, cwd=base, check=True, timeout=60)
        check_missing_collector(bundle, base)


if __name__ == "__main__":
    main()
