# Agent Observability

Follow coding agents from your own machine. Replay a failed session, find repeated tool calls, and compare time, tokens and known spend across runs.

**Claude Code · Codex · OpenCode · Gemini CLI**
Go 1.24.3+ for source builds · Embedded dashboard · Local SQLite

![Session replay with a repeated Bash failure and an 80% budget warning](docs/session-replay.png)

*Example session with synthetic data. The screen shows one run and three other CLI streams.*

## Try it

Choose the [bundled server](bin) for your platform. The examples use a Linux x64 checkout.

```bash
git clone https://github.com/sundaram2021/claude-code-observability-system.git
cd claude-code-observability-system
export SERVER=./bin/server-linux-amd64
"$SERVER" start
"$SERVER" open
```

Open [127.0.0.1:3456](http://127.0.0.1:3456) and choose **Try a demo**. Simulated runs are labeled and count toward your local history. Use **Traces → Clear history** to remove *all* retained runs and scores.

| System | Binary |
| --- | --- |
| Windows x64 | `bin/server-windows-amd64.exe` or `bin/server.exe` |
| Apple Silicon | `bin/server-darwin-arm64` |
| Intel Mac | `bin/server-darwin-amd64` |
| Linux x64 / ARM64 | `bin/server-linux-amd64` / `bin/server-linux-arm64` |

On Windows, run `.\bin\server.exe start` and `.\bin\server.exe open` from PowerShell. Use `status` for a summary and `stop` to end a manual server. The default listener is loopback only. Keep it local since the API has no authentication.

## Connect your CLI

### Claude Code

```bash
claude plugin marketplace add sundaram2021/claude-code-observability-system
claude plugin install agent-observability@agent-observability-marketplace
```

The plugin uses Node.js for lifecycle hooks. Launch Claude Code, then restart once after the initial setup. The hook configures local OTLP JSON logs and metrics under `env` in `~/.claude/settings.json`. If you have a different OTLP endpoint, the hook preserves it. Forward the data to this collector yourself in that case. Avoid forwarding both logs and enhanced traces for the same usage.

A server started by the plugin shuts down eight seconds after the last participating session ends. Starting a new session cancels the countdown. An independently started server stays running until you stop it. If a client crashes before releasing its session, use `stop` when you're done.

### Codex, OpenCode and Gemini CLI

Start the server first. Pipe the CLI's structured output into the matching adapter. The adapter forwards the original JSON lines to stdout. Each CLI still runs with its own configuration and account.

```bash
codex exec --json "Review the last commit" | "$SERVER" stream codex
opencode run --format json "Review the last commit" | "$SERVER" stream opencode
gemini -p "Review the last commit" --output-format stream-json | "$SERVER" stream gemini
```

The adapters also accept saved JSONL on stdin. For repeated imports of the same file, use a stable identifier such as `OBS_RUN_ID=review-42 "$SERVER" stream codex < run.jsonl`. Supply `OBS_MODEL` if the CLI omits the model. Each live invocation gets a new run identifier by default. No background scanners or account credentials are required by the collector.

Only emitted events are available. Timings use arrival time if the CLI omits timestamps. Token totals can arrive at the end of a turn. Unsupported event types are skipped. Empty or malformed streams report an error. Use the stream command for non-interactive runs.

## Investigate a run

- **Replay** a recorded timeline at 1×, 2× or 4×. Drag the slider or select a step for its details. Long pauses are compressed. Replay never executes a tool.
- **Agent graph** follows parent IDs from recorded spans, Claude subagent events and Codex collaboration events. Steps with no known parent appear at the top level.
- **Diagnostics** flags three failures of the same tool without an intervening success for that tool. It highlights the largest token consumer and offers a rule you can copy to a project. Treat the alert as a clue. Different commands can fail through the same tool.
- **Session budget** warns at 80% and 100% of known spend. The setting stays in this browser. Alerts are advisory. They do not stop a CLI or enforce a billing cap.
- **Compare runs** shows recorded prompts, models, time, tokens, known cost, tool calls, failures and average manual quality scores. Add a score from **Traces**.
- **Analytics** separates OTLP gauges and counters from trace-derived totals. Raw measurements are held in memory for up to 1,024 series and reset on restart. Sum and gauge JSON points are supported.

The collector uses reported costs where available and estimates missing amounts only for [recognized model families](internal/domain/pricing.go). Unpriced tokens are excluded from known spend. Compare estimates with provider billing when making spending decisions.

### Optional AI diagnosis

With Ollama running locally and a model already installed, start the collector with `OBS_LOCAL_MODEL` set to that model's name. Restart any previous collector first. Click **Ask local AI** to send a bounded sample of numerical evidence, model and tool names to `127.0.0.1:11434`. One request runs at a time. The collector requests model unloading after the response. Model memory is additional to collector memory.

The normal diagnosis panel works with no model. The Claude Code skill can also diagnose a session and propose a preventive check without editing the repository.

## Privacy and storage

| Setting | Default | Purpose |
| --- | --- | --- |
| `OBS_CAPTURE_CONTENT` | off | Set to `1` before starting the collector and Claude Code to include available prompts, replies and tool data. |
| `OBS_DB` | `~/.claude/observability/traces.db` | SQLite file. Use `:memory:` for a temporary database. |
| `MAX_TRACES` | 1000 | Retained turns, most recently updated first. |
| `MAX_SESSIONS` | 200 | Number of recent session summaries. |
| `PORT` | 3456 | Use the same port for the server and all clients. |

Metadata includes technical IDs, projects, tool names, models, timing, exit codes and usage. Manually entered scores and comments are retained. Turning content capture off hides content on the next start but does not erase previously stored data. Check exports before sharing. Removing the plugin does not automatically remove settings or history.

To import an old snapshot into a running server, use `"$SERVER" import < ~/.claude/observability_traces.json`. The original file stays untouched. The current capture policy and retention limit apply. Clear history operates on the active store only.

## How it works

```mermaid
flowchart TD
  A["Claude Code logs and traces"] --> C["Go collector"]
  B["CLI JSONL adapters"] --> C
  D["Hooks and Langfuse batches"] --> C
  C --> E["Privacy filtering and turn merge"]
  E --> F["Bounded index and SQLite"]
  F --> G["Session API and live updates"]
  H["OTLP metrics"] --> I["Separate measurements"]
  I --> G
  G --> J["Embedded dashboard"]
  J --> K["Optional local diagnosis"]
```

| Endpoint | Purpose |
| --- | --- |
| `POST /v1/logs`, `/v1/traces`, `/v1/metrics` | OpenTelemetry HTTP/JSON |
| `POST /api/v1/events`, `/api/public/ingestion` | Claude event and Langfuse batch ingestion |
| `GET /api/v1/sessions`, `/api/v1/sessions/{id}` | Summaries, retained turns and local diagnostics |
| `POST /api/v1/sessions/{id}/diagnose` | Explicit Ollama request |
| `GET /api/v1/traces`, `/api/v1/traces/{id}`, `/api/v1/traces/export` | Search, inspect and export |
| `GET /api/v1/metrics`, `/api/v1/measurements` | Trace aggregates and raw exporter series |
| `GET /api/v1/live?compact=1` | Server-sent session updates |
| `POST /api/v1/scores`, `GET /api/v1/scores` | Record and list evaluations |

## Develop locally

```bash
go test -race ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o ./server ./cmd/server
./server
```

The dashboard is embedded at build time. Run [scripts/build.sh](scripts/build.sh) to refresh all bundled targets after changing Go or web sources. The SQLite driver builds without cgo. There is no separate database service or frontend build.

Maintained by [Sundaram Kumar Jha](https://github.com/sundaram2021).
