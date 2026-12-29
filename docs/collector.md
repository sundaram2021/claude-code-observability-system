# Local collector for the directory plugin

Use this guide for the [directory bundle](../directory/agent-observability/README.md). The [GitHub marketplace install](../README.md#installation) already includes the collector. Enable only one copy of Agent Observability or you can record the same tool twice.

## Install once

You need Claude Code, Git and Bash on Linux or macOS (x64 or ARM64), or Git for Windows on Windows x64. Run the following in Bash or Git Bash from a trusted location. Keep the checkout for updates and removal.

```bash
git clone --config core.autocrlf=input --depth 1 https://github.com/sundaram2021/claude-code-observability-system.git
cd claude-code-observability-system
bash scripts/install-collector.sh
export PATH="$HOME/.local/bin:$PATH"
type -P claude-observe
```

The [installer](../scripts/install-collector.sh) copies the matching Go executable from this checkout to `~/.local/bin/claude-observe` (`.exe` on Windows). It checks the [SHA-256 digest](checksums.sha256) for that release, refuses to overwrite a different file and requires no administrator access. It makes no network requests and does not edit shell profiles. Only install from a source you trust. The digests check file integrity within the checkout.

Keep this trusted folder first on PATH in the shell that starts Claude Code. Save the export in your shell profile for new terminals. For PowerShell or Command Prompt, add the equivalent folder (normally `%USERPROFILE%\.local\bin`) to your **user** Path, reopen the terminal and check `where.exe claude-observe`. Confirm the first result is your installed file. Avoid putting a project directory on PATH.

## Start and verify

1. Close older collector processes before switching editions. Save a copy of your Claude user settings if you need to restore them later. To manage telemetry yourself, set `OBS_CONFIGURE=0` before launch.
2. Enable the directory plugin in Claude Code. To try the files directly from this checkout without installing a listing, run the command below. For another project, use the absolute plugin path from your checkout.

   ```bash
   claude --plugin-dir "$PWD/directory/agent-observability"
   ```

3. The first session normally adds a local OTLP log exporter in `~/.claude/settings.json` or your `CLAUDE_CONFIG_DIR`. Restart Claude Code once with the same plugin enabled. If you already have a different exporter, its destination is preserved. Forward Claude Code logs as OTLP HTTP/JSON to `http://127.0.0.1:3456/v1/logs` to get usage data.
4. Keep the session open. Check [Sessions](http://127.0.0.1:3456) and run `claude-observe status` in another terminal. Claude Code's built-in `/cost` checks startup without inference. To verify tool counts, use a normal task and inspect its report with `claude-observe learn list` from the same project. A model request uses your usual plan.

Use `claude-observe` wherever the main guide says `observe`. The companion binds to loopback and keeps raw content capture off. Local processes can reach the dashboard. Review the [data and retention policy](../directory/agent-observability/PRIVACY.md) before use.

## Update

Close all sessions. If you started the server manually, run `claude-observe stop`. In the original unchanged checkout, run these commands in order. Stop if any step fails.

```bash
bash scripts/install-collector.sh remove
git pull --ff-only
bash scripts/install-collector.sh
```

Update the plugin in Claude Code too. Check that the plugin and collector come from the same release. If the installer reports a different file, verify its origin before moving it aside.

## Remove

1. Disable or uninstall the directory plugin in Claude Code, or stop passing `--plugin-dir`. Close the sessions. The managed collector stops after about six seconds. If you started it manually, run `claude-observe stop`.
2. From the matching checkout, run `bash scripts/install-collector.sh remove`. It removes only the matching companion file. Undo any PATH edit you made solely for this tool.
3. In your Claude user settings, restore only the values changed by the plugin. Check `CLAUDE_CODE_ENABLE_TELEMETRY`, `OTEL_LOGS_EXPORTER`, `OTEL_EXPORTER_OTLP_LOGS_PROTOCOL`, `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` and `OTEL_LOGS_EXPORT_INTERVAL` under `env`. For upgrades from the old localhost trace exporter, compare with your backup too. [Migration](../cmd/server/hooks.go) also retires the old trace settings and turns off content logging.
4. History is shared between editions. To erase it, remove `observability_traces_v2.json`, `observability_reports.json` and any legacy `observability_traces.json` from your Claude config folder while the collector is stopped. Check your exports and the temporary directory's `claude-observability.log` separately.
5. Undo any [project changes you approved](../README.md#learning) by removing only the marked instruction or generated project file. Restart Claude Code.
