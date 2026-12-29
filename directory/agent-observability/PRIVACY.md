# Privacy and retention

Effective December 29, 2026. Maintained by Sundaram Kumar Jha.

## What runs locally

The directory plugin calls the separately installed Claude Code observability collector. Its six hooks process Claude Code events on your computer. They classify failures, identify repeated actions and check for test evidence. This can involve reading the current tool input, tool result or error, and checking the final assistant message for a claim about tests. The hook sends a reduced event to the local collector. It does not send the text of those fields, source files or transcripts to the developer.

The collector checks for previously approved project instructions and verification markers at session start. It does not change project instructions automatically. The companion's optional approval command writes only a previewed change after you confirm it interactively.

## Information and destinations

The collector stores technical IDs, hashed project and action identifiers, timestamps, tool and model names, status and failure categories, counts, usage, cost estimates and notes or ratings you enter. Some identifiers and free-text notes can identify people or projects. Avoid entering secrets or personal information in notes.

The default destination is the local loopback address 127.0.0.1 on port 3456. The dashboard uses that same address. Local processes with access to that port can read the dashboard. Use a trusted computer. No analytics, tracking pixels or developer-operated service receive these events. The directory hooks start the managed collector with raw content capture disabled. They do not change a collector already running, so close any instance using content capture first.

On first launch, the collector normally updates the local Claude settings to enable OTLP log export. It preserves a different exporter destination. Set OBS_CONFIGURE=0 before starting Claude Code to manage the exporter yourself. Your Claude provider and any exporter you configure operate under their own policies.

Claude Code can include hook feedback, requested command output and summaries you supply in model context. This is separate from local storage. Exporting or sharing data is your choice. Inspect exports before sharing and keep private details out of support requests.

## Retention and deletion

History stays under CLAUDE_CONFIG_DIR, normally ~/.claude. The default limits are 1,000 retained traces and 200 session reports. The limits are count based. There is no scheduled expiration. The dashboard can clear traces. For full local cleanup, stop the collector and remove observability_traces_v2.json and observability_reports.json. If upgrading from an older release, check observability_traces.json too. Otherwise the collector can import it again. Remove your own exports separately.

Uninstalling the plugin does not erase these files, revert user settings or undo approved project changes. The [cleanup guide](https://github.com/sundaram2021/claude-code-observability-system/blob/main/docs/collector.md#remove) covers those steps. The maintainer cannot access or delete files on your machine.

For privacy, security or support questions, contact [Sundaram Kumar Jha](mailto:jhasundarm@gmail.com). Do not post sensitive details in public issues.
