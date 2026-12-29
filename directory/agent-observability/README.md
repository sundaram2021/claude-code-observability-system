# Agent Observability

See why a Claude Code session slowed down, which tools failed, and what the recorded model requests cost. A local dashboard shows timing, input and output tokens, prompt caching and test evidence. You can compare recurring issues across sessions in a project without sending telemetry to the developer.

## Before enabling the plugin

**Claude Code on your computer, Bash and the separate claude-observe collector are required for live monitoring.** Install the [local collector](https://github.com/sundaram2021/claude-code-observability-system/blob/main/docs/collector.md) first. It supports Windows x64 with Git Bash, macOS and Linux on x64 or ARM64. It has no account, cloud service or paid dependency of its own. Use only one installation of the plugin. The GitHub marketplace edition already includes a collector.

1. Verify that your trusted installation is first on PATH with `type -P claude-observe` in Bash. If you manage your own telemetry, set `OBS_CONFIGURE=0` before starting Claude Code.
2. Enable the plugin in a trusted project and start Claude Code. By default the first session sets up a local OpenTelemetry log exporter in your Claude user settings. Restart Claude Code once to load it.
3. Keep a session open and visit [the dashboard](http://127.0.0.1:3456). Look for your session under **Sessions**. The built-in `/cost` command can check session startup without a model call. Tokens and estimates appear after a real request.

## Three ways to use it

| In Claude Code | What to check |
|---|---|
| `/agent-observability:observe report` | Review the latest project session, failed tools and whether tests ran after the final edit. |
| `/agent-observability:observe status` | Check the running collector and estimates across retained traces. |
| `/agent-observability:observe open` | Open the address shown. In Traces, select a model request to check the price source and cached tokens. |

For a recurring issue, ask for a preview such as `/agent-observability:observe preview verify hook` after the report identifies it. Applying a project change requires a separate interactive terminal and typed approval. The dashboard has no project write action. Monitoring adds no model requests. Asking Claude to interpret a report uses your normal Claude plan.

## How it works

- Six Claude Code hooks run the included Bash scripts, which invoke the installed `claude-observe hook` command. They cover session start, successful and failed tools, compaction, stop and session end. They do not download packages, compile code or install software.
- The companion starts a shared local Go process on demand. It sends reduced hook events to loopback and accepts Claude Code usage logs there. It serves the dashboard on the same port. Managed mode stops about six seconds after the last session ends.
- A hook can give Claude a retry hint, a budget warning or a test reminder. A verification rule you explicitly enabled can ask Claude to continue once after untested edits. The plugin does not approve tools or run project tests for you.
- The report command can request a project summary or a preview, display status, or help export local traces on request. The skill can also explain a redacted summary you supply. Other Claude surfaces may lack local hooks and terminal access.

## Troubleshooting and removal

**No session?** Check that Bash and the collector are available to the process that launches Claude Code. Restart after changing PATH. A missing collector produces a startup notice and leaves Claude Code running.

**Tools but no costs?** Restart after setup. If an existing exporter is configured, the collector preserves its destination. Forward Claude Code OTLP HTTP/JSON logs to the local /v1/logs endpoint. An unknown price is excluded from spending. Estimates may differ from your bill.

**Removing the plugin?** Disable it and end your sessions. Follow the [cleanup guide](https://github.com/sundaram2021/claude-code-observability-system/blob/main/docs/collector.md#remove) to remove the companion, restore telemetry settings or delete local history.

## Alternative GitHub install

If you prefer a single install that includes the native collector, skip the directory version and use this command in a terminal with Claude Code 2.1.275 or newer. Disable any existing copy first.

```sh
claude plugin install agent-observability --marketplace sundaram2021/claude-code-observability-system
```

Follow the [GitHub guide](https://github.com/sundaram2021/claude-code-observability-system#installation) for that edition. It uses the `observe` terminal command.

[Privacy and retention](https://github.com/sundaram2021/claude-code-observability-system/blob/main/directory/agent-observability/PRIVACY.md) · [Source](https://github.com/sundaram2021/claude-code-observability-system) · [Report an issue](https://github.com/sundaram2021/claude-code-observability-system/issues) · [Contact the maintainer](mailto:jhasundarm@gmail.com)
