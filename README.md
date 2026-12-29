# Claude Code Observability

See which tools failed, what a session cost, and whether Claude ran tests after its last edit. When the same problem keeps happening, review a project rule and track what happens in later sessions.

**Claude Code only** · **Local Go collector** · **No database** · **No extra model requests for monitoring**

[Installation](#installation) · [Pricing](#model-pricing) · [Learning](#learning) · [Benchmarks](#benchmarks) · [Data and privacy](#data-and-privacy)

![Live Claude Code session starts, measured durations and a session report in the local dashboard](docs/claude-code.gif)

*Recorded in Chromium during an actual Claude Code CLI load test. The built-in `/cost` command exercises session hooks locally and uses zero model tokens. The recording shows those hooks as they arrive.*

## Installation

**Choose one installation.** The GitHub marketplace commands below include the collector. If you're using the [directory bundle](directory/agent-observability/README.md), follow the [one-time collector setup](docs/collector.md) instead. Its terminal command is `claude-observe` wherever this guide uses `observe`.

You need [Claude Code](https://code.claude.com/docs/en/setup), Git and Bash. On Windows x64, install [Git for Windows](https://git-scm.com/download/win) for Git Bash. You can run the install commands from PowerShell. Linux and macOS support x64 and ARM64. The [native binaries](docs/checksums.sha256) are included. Go and Python are only needed for development.

### 1. Install the plugin

Install from GitHub with these commands in Bash or PowerShell.

```sh
claude plugin marketplace add sundaram2021/claude-code-observability-system
claude plugin install agent-observability@agent-observability-marketplace
claude plugin list
```

<details>
<summary>Alternative installation from a local checkout</summary>

Use this option if you want to keep a local copy of the plugin.

```sh
git clone --depth 1 https://github.com/sundaram2021/claude-code-observability-system.git
claude plugin marketplace add ./claude-code-observability-system
claude plugin install agent-observability@agent-observability-marketplace
claude plugin list
```

Keep the checkout in place. To use the optional `observe` terminal commands, run this from its root in Bash or Git Bash.

```bash
export PATH="$PWD/bin:$PATH"
```

For a single session without a marketplace install, use `claude --plugin-dir /absolute/path/to/claude-code-observability-system` from your project. Avoid loading a second copy alongside an installed plugin.

</details>

### 2. Start Claude Code

Check that `agent-observability` is enabled in the list. From a project you trust, start `claude`. On first launch, the session hook adds local telemetry settings to `~/.claude/settings.json`. **Exit and restart Claude Code once** to load the exporter. If you use `--plugin-dir`, repeat the same command.

### 3. Verify it

Keep Claude Code open and visit [127.0.0.1:3456](http://127.0.0.1:3456). Open **Sessions** to see the new session. The built-in `/cost` command works without spending model credits. During your next real task, compare its totals with **Analytics** after the logs arrive. A hooks-only session can have zero tokens. Monitoring adds no model calls.

<details>
<summary>Update, troubleshoot or uninstall</summary>

For a GitHub marketplace install, update the catalog and plugin, then restart Claude Code. For a local marketplace, update your checkout first with `git pull --ff-only`.

```sh
claude plugin marketplace update agent-observability-marketplace
claude plugin update agent-observability@agent-observability-marketplace
```

- **No dashboard** — check `claude plugin list`, confirm Bash is available and keep a session open. If port 3456 is occupied, choose a free `PORT` before first launch.
- **Tools appear without tokens** — restart Claude Code. If another exporter is configured, forward its OTLP HTTP/JSON logs to `http://127.0.0.1:3456/v1/logs`. Set `OBS_CONFIGURE=0` before launching Claude Code to manage telemetry yourself.
- **Remove** — close your sessions and run the commands below. If you used only `--plugin-dir`, omit that flag on future launches.

```sh
claude plugin uninstall agent-observability@agent-observability-marketplace
claude plugin marketplace remove agent-observability-marketplace
```

Uninstall leaves history and telemetry settings in place. If you no longer use the local exporter, restore the previous values of `CLAUDE_CODE_ENABLE_TELEMETRY`, `OTEL_LOGS_EXPORTER`, `OTEL_EXPORTER_OTLP_LOGS_PROTOCOL`, `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` and `OTEL_LOGS_EXPORT_INTERVAL` in your Claude settings. Remove only entries added by this plugin.

</details>

## What to look for

| Question | Where to look |
|---|---|
| Did Claude get stuck? | **Sessions** shows failures and repeated reads or commands. After two identical failures, a hook gives Claude a corrective hint. |
| What took so long? | **Traces** lets you filter turns, inspect the timing of individual model and tool calls, score results and export matching traces. |
| Where did the tokens go? | **Analytics** breaks down usage by model, prompt caching and tool. Open a session to check the largest tagged subagent. |
| Did the fix help? | **Learning** compares eligible sessions with and without a project change. |

## Learning

1. Run Claude Code in the same project directory across sessions. Two sessions with the same issue make it eligible for a suggestion.
2. Open **Learning** and review the affected sessions. For missing test evidence, preview the proposed verification hook from the project directory.

   ```bash
   observe learn list
   observe learn preview verify hook
   ```

3. To accept it, run `observe learn apply verify hook` and type `approve verify` in the terminal. The dashboard cannot write project files.
4. In later sessions the hook requests one follow-up if Claude tries to finish after a code edit without a recorded test pass. Compare the counts in **Learning**. Each session counts once.

Rules append a marked instruction to `CLAUDE.md`. Skills live in `.claude/skills/observe-ID/`. Verification also supports a `.claude/observe-verify` marker or a reviewable `.claude/observe-test.sh` script. Remove the generated section or file to undo a change. The plugin never runs the generated script on its own.

## Model pricing

Use your usual Claude Code model. Each request uses Claude’s decimal USD estimate first, then its rounded microdollar value. If both are missing, the plugin estimates token cost from [Anthropic’s published prices](https://platform.claude.com/docs/en/about-claude/pricing). Open a request in **Traces** to see which source was used.

- The [pricing checks](docs/verification.md#model-pricing-and-installation) cover **23 published models** across Haiku, Sonnet, Opus, Fable and Mythos. They include cache reads, both cache write lifetimes, supported fast mode rates and Haiku 5.5’s long prompts.
- An unresolved model without a reported price is marked **Unpriced** and excluded from spend. Provider charges, discounts and subscription limits can differ from these estimates.
- A [live Windows check](docs/verification.md#haiku-55-accuracy) matched one successful Read and 5,231 tokens. A regression test now catches the original $0.000000665 rounding difference.

## Benchmarks

[Version 1.1.2 results](docs/verification.md#directory-release-checks) cover both installation paths. Each recorded all 1,024 Claude Code sessions and 2,048 tool hooks. The shared collector processed 4.2 million generated HTTP requests with zero failures.

The earlier baseline below was measured on Linux x64 with plugin 1.1.1, Claude Code 2.1.358 and Go 1.24.6. The first row runs installed Claude Code processes. The second launches the packaged hook directly with isolated test inputs.

| Workload | Result | Median | p95 |
|---|---|---:|---:|
| 1,024 Claude Code `/cost` sessions, 16 parallel | 1,024 starts and 1,024 ends | 665 ms | 991 ms |
| 2,048 tool hooks, 32 parallel sessions | 2,048 recorded | 43.13 ms | 82.38 ms |

During the CLI run the collector used **14.55 MiB peak RSS** and **2.15 CPU seconds** over 43.37 seconds. These figures exclude Claude Code, shell processes and the browser. No live model inference was involved.

### Collector throughput

The HTTP driver sends generated OTLP and hook requests to an isolated collector. It checks response codes and reconciles final counts. These rates measure ingestion only.

| Clients | Requests | Failures | Requests/s | p95 | Peak RSS¹ |
|---:|---:|---:|---:|---:|---:|
| 64 | 3,000,000 | 0 | 37,843 | 4.98 ms | 24.54 MiB |
| 128 | 1,000,000 | 0 | 39,439 | 9.22 ms | 25.75 MiB |
| 512 | 200,000 | 0 | 11,842 | 101.26 ms | 39.72 MiB |

¹ Collector memory sampled every 10 ms. At 512 clients, throughput dropped and tail latency rose. Session retention was raised to 600 for that run.

[Full report, raw results and reproduction commands](docs/verification.md)

## Data and privacy

The collector listens on loopback. Raw prompts, assistant text and tool inputs and outputs are removed by default. Technical IDs, model and tool names, and any evaluation notes you enter can remain. Review exports before sharing.

| Setting | Default | Purpose |
|---|---|---|
| `OBS_BUDGET_USD` / `OBS_BUDGET_TOKENS` | Off | Advisory warnings at 80% and 100% |
| `OBS_AGENT_TOKENS` | 50,000 | Warn on a large subagent request total |
| `OBS_CONTEXT_TOKENS` | 200,000 | Fallback when logs omit the context limit |
| `MAX_TRACES` / `MAX_SESSIONS` | 1,000 / 200 | Limit retained turns and session reports |
| `OBS_CAPTURE_CONTENT` | 0 | GitHub install only. Set to 1 to retain exported content |
| `PORT` | 3456 | Local dashboard and collector port |

The plugin preserves a different exporter destination. See [directory privacy and retention](directory/agent-observability/PRIVACY.md). Verification can miss external tests and custom commands.

<details>
<summary>Lifecycle, storage and cleanup</summary>

Overlapping sessions share a collector. It waits six seconds after the last session exits. Run `observe start` before opening Claude Code to keep the dashboard available, `observe status` to inspect it, and `observe stop` to exit.

History lives in `CLAUDE_CONFIG_DIR` (normally `~/.claude`). Changes are saved every two seconds and flushed on graceful shutdown. A crash can lose recent events. **Clear stored traces** clears the trace history in `observability_traces_v2.json`. To remove learning history, stop the collector and remove `observability_reports.json`. Older `observability_traces.json` files are left untouched.

</details>
