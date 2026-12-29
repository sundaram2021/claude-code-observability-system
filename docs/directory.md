# Claude directory submission

Use the [developer portal](https://claude.ai/directory/manage) and choose **Submit new → Plugin bundle**. Paste the [directory folder URL](https://github.com/sundaram2021/claude-code-observability-system/tree/main/directory/agent-observability) and confirm these values.

| Field | Value |
|---|---|
| Repository | `sundaram2021/claude-code-observability-system` |
| Plugin path | `directory/agent-observability` |
| Branch | `main` |
| Privacy policy | [Privacy and retention](https://github.com/sundaram2021/claude-code-observability-system/blob/main/directory/agent-observability/PRIVACY.md) |
| Setup | [Local collector](https://github.com/sundaram2021/claude-code-observability-system/blob/main/docs/collector.md) |
| Support | [Issues](https://github.com/sundaram2021/claude-code-observability-system/issues) or the maintainer email in the manifest for private reports |

The repository root is the separate GitHub marketplace installation. Its native binaries exceed the directory's per-file limit. Only the folder above is intended for submission. It contains the sources of the hooks, command and skill. The user installs the local Go collector once. The hooks never fetch software.

## Before submitting

- Use an eligible paid Claude account with the appropriate role. Connect a GitHub account with push access. Make the repository public before publication.
- **All six hooks require a Verified organization.** To request verification, go to **Submissions → Help and appeals → Request verified**. Anthropic requires proof of a domain and reviews the request. Keep the hooks for live monitoring.
- Run the [release checks](verification.md#directory-release-checks) and validate the latest commit in the portal. Review the name, contact email, data handling, intended audience and terms. Confirm the details yourself. Local checks cannot establish listing name availability, account eligibility or approval.
- Explain that the plugin has no service account or hosted dataset. Give the reviewer the local setup and instructions below. If Anthropic requests a test account, clarify the local-only workflow with them. Never share credentials or private telemetry.

## Reviewer walkthrough

1. Install the [collector](collector.md) and load only the submitted plugin in a trusted scratch project. Restart after the first launch and run `/cost`. Open the dashboard while the session is active and confirm the session exists. No model request is needed for startup.
2. For a real tool and usage check, ask Claude to read the public plugin README and list its prerequisites. Approve the read as usual. Check **Sessions** for the tool and **Traces** for cache tokens, the resolved model and the source of the USD estimate. This step uses the reviewer's normal Claude plan.
3. Try the [three commands](../directory/agent-observability/README.md#three-ways-to-use-it). Session and tool evidence are local. Project edits require a separate command and interactive approval. End the last session and verify the managed collector stops. Follow the [removal guide](collector.md#remove) to clean up.

[Publishing requirements](https://code.claude.com/docs/en/plugins/publish) · [Eligibility](https://claude.com/docs/directory/publish) · [Checklist](https://claude.com/docs/plugins/pre-submission-checklist) · [Submission and review](https://claude.com/docs/plugins/submit)
