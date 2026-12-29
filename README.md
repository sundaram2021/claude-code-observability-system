# Claude Code Observability

Catch repeated failures while Claude Code is working. Review missing test evidence, token usage and subagent costs in a local dashboard. Turn recurring problems into project rules you approve.

**Claude Code only** · Go collector · Local files · No database, Node.js runtime or extra model calls required

![Learning dashboard with synthetic session data, a verification hook and before and after counts](docs/learning.png)

## Try it

From a checkout, run these commands in Bash. On Windows use Git Bash and the Windows x64 bundle.

```bash
export PATH="$PWD/bin:$PATH"
export OBS_BUDGET_USD=5
export OBS_BUDGET_TOKENS=250000
claude --plugin-dir "$PWD"
```

To use another project, pass the absolute path to this checkout with `--plugin-dir` from the target directory. After the first launch, restart Claude Code once to load the new telemetry settings. Open [the dashboard](http://127.0.0.1:3456) or use `/agent-observability:observe report`. The Learning tab uses session hooks. The trace and cost views also need Claude Code’s OTLP logs.

Once this version is on the marketplace branch, you can use these installation commands.

```bash
claude plugin marketplace add sundaram2021/claude-code-observability-system
claude plugin install agent-observability@agent-observability-marketplace
```

Claude Code loads the packaged commands from the plugin. To run `observe` in your own terminal, put the checkout’s `bin` directory on PATH, or call `/absolute/path/to/bin/observe` directly. The native executable also accepts the same commands.

## What you’ll see

| Signal | Response |
|---|---|
| Same action and error twice in succession | A local hook gives Claude a corrective hint. A different input, a different error or a success breaks the streak. Separate subagents have separate streaks. |
| Three consecutive identical reads or successful non-test shell commands | Check whether the last result can be reused. These are possible savings, not a measured number of wasted tokens. |
| A code edit without a later successful test command | The stop report flags missing evidence. Approve the verification hook to request one extra check before Claude finishes. |
| An English claim such as “all tests passed” without a recorded pass | A report flags the unsupported claim. The observer discards the assistant text. |
| Session reaches 80% or 100% of a configured limit | A warning appears in Claude Code at the next eligible hook, even when the browser is closed. Budgets are advisory. |
| Main request reaches 80% or 95% context | The observer suggests `/compact` or a fresh session with a handoff. Compaction resets the warning. |
| A tagged subagent reaches 50,000 tokens | Review its token total and estimated cost. A warning suggests reducing its scope. |

## Approve an improvement

1. Work in the same project directory for at least two sessions. The plugin groups issues by category and a local fingerprint of the starting directory.
2. Open **Learning** and expand a proposed change. Check the number of affected sessions and the suggested action.
3. Preview a change from that project directory. Here is an example for missing test evidence.

```bash
observe learn list
observe learn preview verify hook
observe learn apply verify hook
```

4. Read the proposed file and type `approve verify` in your terminal to accept. Cancel with any other response. The dashboard and Claude command have no project write action.
5. Start a new session. Compare the **Without** and **With** counts for the same issue. Each eligible session contributes once. A successful test after the last edit clears missing evidence. Counts show observed outcomes and do not establish causation.

| Format | Project change | Undo |
|---|---|---|
| `rule` | Append a marked instruction to `CLAUDE.md` | Remove the marker and its instruction |
| `skill` | Create `.claude/skills/observe-ID/SKILL.md` | Remove the generated skill |
| `hook` for `verify` | Create `.claude/observe-verify` to enable the bundled Stop hook’s single follow-up | Remove the marker file |
| `script` for `verify` | Create `.claude/observe-test.sh` for a detected Go, Rust, npm or Python project | Remove the generated script |

The plugin suggests one format per issue at a time. It uses fixed templates. It never executes recorded commands or runs the generated script itself. Review the script before running `sh .claude/observe-test.sh`. Normal Claude Code tool permissions still apply. Only commit project changes you want to share.

## Configuration and privacy

The first session starts a loopback collector and configures the local OTLP JSON log exporter in `~/.claude/settings.json`. It preserves a different existing exporter destination. Set `OBS_CONFIGURE=0` to leave settings untouched and forward Claude logs to `http://127.0.0.1:3456/v1/logs` yourself. The default uses the logs stream for usage. Avoid sending a second representation of the same requests through traces.

Hook input is reduced locally to technical IDs, fingerprints, categories and flags. Raw prompts, assistant messages and tool input/output are removed from stored traces by default. User-entered scores, model names, tool names and IDs remain. Keep the collector on a trusted local machine.

| Environment variable | Default | Purpose |
|---|---|---|
| `OBS_BUDGET_USD`, `OBS_BUDGET_TOKENS` | Off | Set either or both session limits before starting the collector |
| `OBS_AGENT_TOKENS` | 50000 | Per-subagent warning threshold, zero disables it |
| `OBS_CONTEXT_TOKENS` | 200000 | Fallback when a log lacks a context limit. Set this to match your model and plan. |
| `OBS_CAPTURE_CONTENT` | 0 | Set to 1 to retain supplied trace content. Claude’s exporter controls which fields are sent. |
| `MAX_TRACES`, `MAX_SESSIONS` | 1000, 200 | Retained turns and session reports |
| `PORT` | 3456 | Collector port |
| `CLAUDE_CONFIG_DIR` | `~/.claude` | Settings and local history directory |

The collector shares one process across overlapping Claude Code sessions and waits six seconds after the last session exits. Use `observe start` for a persistent dashboard, `observe status` to inspect it and `observe stop` to exit.

The collector batches atomic snapshots every two seconds while data changes and flushes on graceful shutdown. A crash can lose recent events. The previous `observability_traces.json` remains untouched. New data goes to `observability_traces_v2.json` and `observability_reports.json`. The dashboard’s Clear action clears traces. To remove learning history, stop the collector and remove the reports file. Generated project files remain under your control.

## Limits and verification

- Test checks use successful foreground commands and observed Edit, Write, MultiEdit and NotebookEdit events. Custom runners, shell edits and tests outside Claude may be missed. A recognized pass cannot prove that the right tests ran.
- Usage can arrive after a hook. The report uses Claude’s request estimate first, then [published model rates](https://platform.claude.com/docs/en/about-claude/pricing). Unknown prices are excluded and counted. The estimates are independent of subscription billing.
- Session totals are bounded by retention. The collector deduplicates retained request IDs and keeps a short window of recent hook fingerprints. It tracks up to 64 subagents per session.
- See [benchmarks and reproducible checks](docs/verification.md) for the CLI fixture, browser test, race checks and stress results. The [Claude Code hooks reference](https://code.claude.com/docs/en/hooks) describes the events used.

## Build

Use Go 1.24.3 or newer and Bash. The repository includes Linux x64 and ARM64, macOS Intel and Apple Silicon, and Windows x64 builds.

```bash
go test -race ./...
go vet ./...
bash scripts/build.sh
```
