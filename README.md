# Claude Code Observability

See which tools failed, what a session cost, and whether Claude ran tests after its last edit. When the same problem keeps happening, review a project rule and track what happens in later sessions.

**Claude Code only** · **Local Go collector** · **No database** · **No extra model requests for monitoring**

[Get started](#get-started) · [Learning](#learning) · [Benchmarks](#benchmarks) · [Data and privacy](#data-and-privacy)

![Live Claude Code session starts, measured durations and a session report in the local dashboard](docs/claude-code.gif)

*Recorded in Chromium during an actual Claude Code CLI load test. The built-in `/cost` command exercises session hooks locally and uses zero model tokens. The recording shows those hooks as they arrive.*

## Get started

Use Bash or Git Bash on Windows. The repository includes native binaries for Linux and macOS on x64 and ARM64, plus Windows x64. [Check the binaries](docs/checksums.sha256) or [build from source](docs/verification.md#reproduce).

```bash
git clone https://github.com/sundaram2021/claude-code-observability-system.git
cd claude-code-observability-system
export OBSERVER="$PWD" PATH="$PWD/bin:$PATH"
```

While [PR #2](https://github.com/sundaram2021/claude-code-observability-system/pull/2) is open, run `git switch feature/claude-learning-loop` in the checkout. Then switch to the project you want to observe in the same shell.

```bash
claude --plugin-dir "$OBSERVER"
```

Open [127.0.0.1:3456](http://127.0.0.1:3456). Hooks start immediately. On first launch the plugin configures the local log exporter in `~/.claude/settings.json`. **Restart Claude Code once with the same command** for usage and traces. Set `OBS_CONFIGURE=0` before launch to leave settings untouched.

<details>
<summary>Install through the Claude Code marketplace</summary>

The marketplace follows the default branch. For the changes in PR #2, use the checkout above until merge.

```bash
claude plugin marketplace add sundaram2021/claude-code-observability-system
claude plugin install agent-observability@agent-observability-marketplace
```

Use `/agent-observability:observe report` inside Claude Code. For terminal commands, add the checkout’s `bin` directory to your PATH.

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

## Haiku 5.5 verification

A live Windows run on `1b792d4` matched one successful Read and all 5,231 tokens across four categories. It exposed a $0.000000665 cost difference. The [precision fix and repeatable test](docs/verification.md#haiku-55-accuracy) cover that difference and report the source of each cost estimate.

## Benchmarks

Measured on Linux x64 at `1b792d4` with Claude Code 2.1.358 and Go 1.24.6. The first row runs installed Claude Code processes. The second launches the packaged hook directly with isolated test inputs.

| Workload | Result | Median | p95 |
|---|---|---:|---:|
| 1,024 Claude Code `/cost` sessions, 16 parallel | 1,024 starts and 1,024 ends | 708 ms | 1.136 s |
| 2,048 tool hooks, 32 parallel sessions | 2,048 recorded | 45.94 ms | 91.74 ms |

During the CLI run the collector used **13.79 MiB peak RSS** and **2.25 CPU seconds** over 47.45 seconds. These figures exclude Claude Code, shell processes and the browser. No live model inference was involved.

### Collector throughput

The HTTP driver sends generated OTLP and hook requests to an isolated collector. It checks response codes and reconciles final counts. These rates measure ingestion only.

| Clients | Requests | Failures | Requests/s | p95 | Peak RSS¹ |
|---:|---:|---:|---:|---:|---:|
| 64 | 3,000,000 | 0 | 41,200 | 4.62 ms | 21.82 MiB |
| 128 | 1,000,000 | 0 | 47,598 | 7.65 ms | 28.54 MiB |
| 512 | 200,000 | 0 | 15,383 | 96.51 ms | 42.60 MiB |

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
| `OBS_CAPTURE_CONTENT` | 0 | Set to 1 to retain content supplied by the exporter |
| `PORT` | 3456 | Local dashboard and collector port |

The plugin preserves a different exporter destination. To supply usage manually, forward Claude Code OTLP HTTP/JSON logs to `http://127.0.0.1:3456/v1/logs`. For costs, the collector prefers Claude’s decimal estimate, then whole microdollars, then known model rates. Unknown prices are excluded. Billing may differ. Verification can miss external tests and custom commands.

<details>
<summary>Lifecycle, storage and cleanup</summary>

Overlapping sessions share a collector. It waits six seconds after the last session exits. Run `observe start` before opening Claude Code to keep the dashboard available, `observe status` to inspect it, and `observe stop` to exit.

History lives in `CLAUDE_CONFIG_DIR` (normally `~/.claude`). Changes are saved every two seconds and flushed on graceful shutdown. A crash can lose recent events. **Clear stored traces** clears the trace history in `observability_traces_v2.json`. To remove learning history, stop the collector and remove `observability_reports.json`. Older `observability_traces.json` files are left untouched.

</details>
