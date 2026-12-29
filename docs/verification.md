# Verification and load tests

Linux x64 · Go 1.24.6 · `GOMAXPROCS=6` · Claude Code 2.1.358

## Directory release checks

Version 1.1.2 was tested on Linux x64 on December 29, 2026. Download the [raw load results](directory-tests.txt), check the [binary digests](checksums.sha256) or follow the [submission guide](directory.md). These checks run offline with respect to inference. The reviewer portal and a new paid model run were outside this test.

| Workload per package | Directory | GitHub marketplace |
|---|---:|---:|
| Claude Code `/cost` sessions started and ended | 1,024 / 1,024 | 1,024 / 1,024 |
| Process wall time, median / p95 | 725 / 1,272 ms | 793 / 1,400 ms |
| Collector CPU / peak RSS during CLI load | 1.93 s / 14.00 MiB | 1.84 s / 13.48 MiB |
| Tool hooks recorded with 32 concurrent sessions | 2,048 | 2,048 |
| Pricing cases replayed twice | 225 passed | 225 passed |

The two packages use the same Go collector. With 64, 128 and 512 clients it handled **4.2 million generated requests with zero failures**. The driver reconciled 2.1 million tools and 2.52 billion test tokens. Collector throughput was 23,131, 38,499 and 7,952 requests/s respectively. Peak sampled RSS reached 35.48 MiB at 512 clients. These are individual runs on shared hardware. Some workloads overlapped, so avoid comparing their speeds directly. An earlier benchmark attempt stopped before sending traffic. The harness now prints the server log on startup failure.

Both installations passed the marketplace install, restart, telemetry, approval, export, removal and shutdown checks in temporary profiles. Chromium covered desktop and mobile layouts. The Go suite passed 131 tests including subtests, both normally and with race detection. The directory test uses a temporary marketplace containing only the submitted folder. It also checks a damaged binary, a conflicting file and a symlink. The other operating systems and architectures were cross-compiled. Windows-style line endings were tested in Bash on Linux.

### Check a release locally

Use the prerequisites in [Reproduce](#reproduce), plus Python Playwright with Chromium for the dashboard. The archive check reads the committed Git tree. Pass `--staged` to check the index before committing. Other scripts use the working tree.

```bash
python3 -B scripts/check_directory.py
claude plugin validate . --strict
sha256sum -c docs/checksums.sha256
python3 -B scripts/verify_install.py --directory
python3 -B scripts/claude_load.py --directory --sessions 1024 --parallel 16
python3 -B scripts/hook_load.py --directory
python3 -B scripts/e2e.py --directory --browser
```

## Earlier benchmark baseline

The performance measurements below use the packaged 1.1.1 build at [1f72c05](https://github.com/sundaram2021/claude-code-observability-system/tree/1f72c058623ebf06ddcd3ddff6fa26c9b90aa61b). They use temporary configuration directories. See the [original output](benchmarks.txt). Results depend on hardware, system load and storage.

## Installed Claude Code

[The CLI driver](../scripts/claude_load.py) started **1,024 Claude Code processes** with up to 16 running concurrently. Each used a unique session ID, a clean home directory, `--plugin-dir` and the built-in `/cost` command. The test checks every ID for a start and end timestamp, checks CLI output and rejects any token, cost or tool activity. The dashboard was closed for this measurement.

| Result | Measured |
|---|---:|
| Session starts / ends | 1,024 / 1,024 |
| Unmatched sessions | 0 |
| Total wall time | 43.367 s |
| Median / p95 process wall time | 665 / 991 ms |
| Collector CPU time | 2.15 s |
| Collector peak RSS | 14.55 MiB |

This covers CLI startup, plugin loading and native lifecycle hooks. `/cost` runs locally. The CLI selected Haiku and made **zero model requests**. No live Haiku inference, provider billing or model quality result is claimed. The README recording uses a separate run with Chromium open. Its durations are measured between the hook arrivals inside the collector. Process wall time in this table additionally includes CLI startup and exit.

## Hook throughput and workflow

- [The concurrent hook driver](../scripts/hook_load.py) started 32 sessions and launched 2,048 packaged tool hooks. It counted every invocation in the corresponding report. Total elapsed time including session hooks was 3.21 s. Median tool hook latency was 43.13 ms and p95 was 82.38 ms.
- [The workflow test](../scripts/e2e.py) sent 308 tool events sequentially through the packaged launcher with a median of 13.87 ms and p95 of 32.06 ms. Most included 4 KiB of tool output. Hook measurements include client process startup, input parsing and the local HTTP round trip. Test inputs are generated in a disposable project. No model is involved.
- It checked retry hints, duplicate log delivery, redaction, budget and context alerts, overlapping sessions, restart recovery, and operation with the collector offline. Approval tests used a pseudo-terminal and checked that a piped approval failed, existing instructions survived and a Stop hook asked for verification only once.
- Chromium exercised the overview, chart controls, search, trace filters, export, scoring, comparisons in Learning, and all six navigation destinations at a 390 px viewport. A three-second idle check recorded zero additional HTTP requests with the event stream open.

## Collector comparison

Each run started a fresh server and sent 500 sequential OTLP JSON requests to `/v1/logs`. Each record had 1,000 input and 200 output tokens. Values are medians of three alternating runs per build on the same machine.

| Measurement | Main at `fe90486` | Version 1.1.1 |
|---|---:|---:|
| Acknowledge 500 requests | 3.925 s | 0.178 s |
| Requests per second | 127 | 2,807 |
| p95 request latency | 16.563 ms | 0.996 ms |
| Collector CPU time | 5.18 s | 0.10 s |
| Sampled peak RSS | 13.52 MiB | 11.14 MiB |
| Failed requests | 0 | 0 |

The median acknowledgement rate increased **22.1× on this short workload**. The older build rewrites history on each ingest. Version 1.1.1 acknowledges in memory and batches snapshots every two seconds. This measurement excludes startup and shutdown, including the final flush. The short runs on version 1.1.1 finish before the first scheduled snapshot. A crash can lose recent updates.

## Mixed collector traffic

[The HTTP driver](../scripts/load.go) generates an equal mix of OTLP JSON usage records and reduced tool hooks on loopback. Each pair accounts for one tool event and 1,200 test tokens. Each row is one independent run. All three workloads ran long enough for multiple scheduled snapshots.

| Clients | Requests | Failures | Requests/s | p50 | p95 | p99 | Peak RSS |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 64 | 3,000,000 | 0 | 37,843 | 0.798 ms | 4.978 ms | 9.864 ms | 24.54 MiB |
| 128 | 1,000,000 | 0 | 39,439 | 1.453 ms | 9.217 ms | 16.428 ms | 25.75 MiB |
| 512 | 200,000 | 0 | 11,842 | 23.419 ms | 101.261 ms | 225.334 ms | 39.72 MiB |

| Clients | Wall time | Collector CPU | Tool events | Test tokens |
|---:|---:|---:|---:|---:|
| 64 | 79.274 s | 266.46 s | 1,500,000 | 1,800,000,000 |
| 128 | 25.356 s | 83.92 s | 500,000 | 600,000,000 |
| 512 | 16.889 s | 60.77 s | 100,000 | 120,000,000 |

The driver checked **2,100,000 tool events and 2,520,000,000 test tokens** in total. The 512-client run used `MAX_SESSIONS=600` to retain every client. The 32 MiB Go memory target is soft. Higher concurrency increased tail latency and memory use.

CPU measurements use Linux process ticks. One second of work on each of four cores counts as four CPU seconds. CLI-test RSS uses the kernel’s high-water mark. HTTP tests sample the collector’s RSS at 10 ms intervals and can miss peaks. Resource totals exclude the browser, load driver, Claude Code and short-lived hook clients.

## Reproduce

Use Bash on Linux with Go 1.24.3 or newer, Python 3 and Claude Code. The HTTP benchmark expects loopback port 38640 to be free.

```bash
export GOMAXPROCS=6
go mod verify
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
bash scripts/build.sh
claude plugin validate .
python3 -B scripts/verify_install.py
python3 -B scripts/claude_load.py --sessions 1024 --parallel 16
python3 -B scripts/hook_load.py
python3 -B scripts/e2e.py

go build -o /tmp/observer-load ./scripts
bash scripts/bench.sh bin/server-linux-amd64 /tmp/observer-load -n 500 -c 1
bash scripts/bench.sh bin/server-linux-amd64 /tmp/observer-load -mixed -n 3000000 -c 64
bash scripts/bench.sh bin/server-linux-amd64 /tmp/observer-load -mixed -n 1000000 -c 128
MAX_SESSIONS=600 bash scripts/bench.sh bin/server-linux-amd64 /tmp/observer-load -mixed -n 200000 -c 512
```

To compare with main, build `./cmd/server` at `fe90486` with `go build -trimpath -ldflags="-s -w" -o /tmp/observer-main ./cmd/server`. Substitute that binary in the 500-request command and alternate builds three times. The mixed workload requires the new hook endpoint.

For browser checks, install Python Playwright with Chromium and run `python3 -B scripts/e2e.py --browser`. Set `CHROMIUM` to an existing browser executable if needed. Runtime testing was on Linux x64. The other bundles were cross-compiled.

## Model pricing and installation

[`scripts/verify_install.py`](../scripts/verify_install.py) installs the checkout through the Claude Code marketplace in a temporary Linux profile. It checks the installed version, runs two local `/cost` sessions, verifies hook delivery and exporter setup, then checks prices on the installed collector. It also tests uninstall, marketplace removal and automatic shutdown. There are no paid model calls.

The test uses a separate decimal calculation from the [published USD rates](https://platform.claude.com/docs/en/about-claude/pricing) checked on December 29, 2026. **225 cases passed**, each delivered twice. It compares individual requests, per-model aggregates, session reports, exported traces and dashboard metrics. The records stay in disposable storage.

| Family | Versions checked |
|---|---|
| Haiku | 4.5, 5.5 |
| Sonnet | 4, 4.5, 4.6, 5, 5.5, 5.6 |
| Opus | 4, 4.1, 4.5, 4.6, 4.7, 4.8, 5, 5.5, 5.6 |
| Fable and Mythos | 5, 5.1, 5.2 for each |

The 23 entries include deprecated and access-restricted models. The test verifies pricing arithmetic and telemetry handling without requiring access to each model. The live Windows check below covers Haiku 5.5 only.

- Each test checks input, output, cache reads, five-minute writes and one-hour writes separately and together. Combined cache writes are counted once. The cache hit rate divides reads by all input including writes. Read savings show the discount on hits before cache write premiums.
- The fallback uses the resolved version, including dated API, Bedrock and Google Cloud identifiers. Configurable aliases alone do not fix a version. A reported amount, including zero, works even for an unknown model. Unpriced requests still contribute tokens.
- Fast mode uses the published premium for Opus 5, 5.5 and 5.6, Fable 5.2 and Mythos 5.2. US-only inference applies a 10% premium on eligible models when `inference_geo=us` is explicitly present. A provider’s regional prefix alone does not select this premium.
- The fallback assumes five minutes for writes without a lifetime. It uses public API token rates, excluding provider-specific rates, separate tool fees and account discounts. A local estimate cannot reconcile a provider invoice. Update the price table and its independent checks together when rates change.

## Haiku 5.5 accuracy

A signed-in Windows session used Haiku 5.5 for two turns on commit `1b792d4`. The plugin recorded both session hooks, exported two generations, and excluded the file marker from the trace export. All ten checks passed with the original test’s tolerance of one microdollar per generation.

| Measurement | Claude Code | Plugin before fix |
|---|---:|---:|
| Successful Read calls | 1 | 1 |
| Input tokens | 4 | 4 |
| Output tokens | 101 | 101 |
| Cache reads | 2,481 | 2,481 |
| Cache writes | 2,645 | 2,645 |
| Total tokens | 5,231 | 5,231 |
| Estimated cost | $0.000406335 | $0.000407 |

**Why the estimates differed.** The old parser replaced decimal dollars with whole microdollars whenever both appeared in a [Claude Code API request event](https://code.claude.com/docs/en/monitoring-usage#api-request-event). Per-request rounding can accumulate. The live report contains totals only, so the exact values sent for each request are unavailable.

The parser now keeps a valid decimal `cost_usd`, including zero. It accepts `cost_usd_micros` when a decimal is missing or invalid. If both are unavailable, it uses known model rates. Traces expose the source as `costSource`. An exporter that sends only whole microdollars can still lose precision. Existing history is unchanged.

For this short prompt, [standard Haiku 5.5 rates](https://platform.claude.com/docs/en/models/haiku-5-5/overview) with five-minute writes give $0.000406335. Fallback pricing counts cache reads and writes toward each request’s 100,000-input-token threshold. It handles one-hour writes separately.

**Verification after the fix.** The automated regression in `scripts/e2e.py` uses two constructed requests that reproduce the aggregate counts and rounding difference. The rebuilt collector, terminal report, export and Chromium dashboard showed $0.000406335, including after duplicate delivery. This was an offline regression. A second paid Windows run is still unverified.

## Optional live Haiku check

This check **can consume credits**. It uses a signed-in Claude Code CLI, a separate temporary collector and a single file containing a random marker. The CLI is pinned to `claude-haiku-5-5` with only Read enabled, low effort, two turns and a $0.01 estimated budget. Actual charges can exceed that stopping threshold. Run from the updated checkout.

```bash
python3 -B scripts/claude_smoke.py --live
```

On Windows with the Python launcher, use `py -3 -B scripts/claude_smoke.py --live`. A signed-out CLI stops before sending the prompt. The script compares the CLI’s tool events, usage categories and cost against the session report, dashboard totals and exported generations. A cost difference over $0.000000000001 now triggers `REVIEW`. Check `cost_sources` for rounded inputs before spending credits on another run.
