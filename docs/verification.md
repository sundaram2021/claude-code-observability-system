# Verification and load tests

Linux x64 · Go 1.24.6 · `GOMAXPROCS=6` · Claude Code 2.1.358

The runs below measure different parts of the plugin. All use temporary configuration directories. [Raw test output](benchmarks.txt) and [binary checksums](checksums.sha256) are included. Results depend on hardware, system load and storage.

## Installed Claude Code

[The CLI driver](../scripts/claude_load.py) started **1,024 Claude Code processes** with up to 16 running concurrently. Each used a unique session ID, a clean home directory, `--plugin-dir` and the built-in `/cost` command. The test checks every ID for a start and end timestamp, checks CLI output and rejects any token, cost or tool activity. The dashboard was closed for this measurement.

| Result | Measured |
|---|---:|
| Session starts / ends | 1,024 / 1,024 |
| Unmatched sessions | 0 |
| Total wall time | 47.452 s |
| Median / p95 process wall time | 708 / 1,136 ms |
| Collector CPU time | 2.25 s |
| Collector peak RSS | 13.79 MiB |

This covers CLI startup, plugin loading and native lifecycle hooks. `/cost` runs locally. The CLI selected Haiku and made **zero model requests**. No live Haiku inference, provider billing or model quality result is claimed. The README recording uses a separate run with Chromium open. Its durations are measured between the hook arrivals inside the collector. Process wall time in this table additionally includes CLI startup and exit.

## Hook throughput and workflow

- [The concurrent hook driver](../scripts/hook_load.py) started 32 sessions and launched 2,048 packaged tool hooks. It counted every invocation in the corresponding report. Total elapsed time including session hooks was 3.39 s. Median tool hook latency was 45.94 ms and p95 was 91.74 ms.
- [The workflow test](../scripts/e2e.py) sent 308 tool events sequentially through the packaged launcher with a median of 6.93 ms and p95 of 13.62 ms. Most included 4 KiB of tool output. Hook measurements include client process startup, input parsing and the local HTTP round trip. Test inputs are generated in a disposable project. No model is involved.
- It checked retry hints, duplicate log delivery, redaction, budget and context alerts, overlapping sessions, restart recovery, and operation with the collector offline. Approval tests used a pseudo-terminal and checked that a piped approval failed, existing instructions survived and a Stop hook asked for verification only once.
- Chromium exercised the overview, chart controls, search, trace filters, export, scoring, comparisons in Learning, and all six navigation destinations at a 390 px viewport. A three-second idle check recorded zero additional HTTP requests with the event stream open.

## Collector comparison

Each run started a fresh server and sent 500 sequential OTLP JSON requests to `/v1/logs`. Each record had 1,000 input and 200 output tokens. Values are medians of three alternating runs per build on the same machine.

| Measurement | Main at `fe90486` | PR #2 |
|---|---:|---:|
| Acknowledge 500 requests | 2.619 s | 0.176 s |
| Requests per second | 191 | 2,838 |
| p95 request latency | 9.900 ms | 0.777 ms |
| Collector CPU time | 3.78 s | 0.12 s |
| Sampled peak RSS | 13.45 MiB | 10.85 MiB |
| Failed requests | 0 | 0 |

The median acknowledgement rate increased **14.9× on this short workload**. Main rewrites history on each ingest. PR #2 acknowledges in memory and batches snapshots every two seconds. This measurement excludes startup and shutdown, including the final flush. The short runs on PR #2 finish before the first scheduled snapshot. A crash can lose recent updates.

## Mixed collector traffic

[The HTTP driver](../scripts/load.go) generates an equal mix of OTLP JSON usage records and reduced tool hooks on loopback. Each pair accounts for one tool event and 1,200 test tokens. Each row is one independent run. All three workloads ran long enough for multiple scheduled snapshots.

| Clients | Requests | Failures | Requests/s | p50 | p95 | p99 | Peak RSS |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 64 | 3,000,000 | 0 | 41,200 | 0.777 ms | 4.620 ms | 8.423 ms | 21.82 MiB |
| 128 | 1,000,000 | 0 | 47,598 | 1.271 ms | 7.645 ms | 12.211 ms | 28.54 MiB |
| 512 | 200,000 | 0 | 15,383 | 14.610 ms | 96.505 ms | 204.695 ms | 42.60 MiB |

| Clients | Wall time | Collector CPU | Tool events | Test tokens |
|---:|---:|---:|---:|---:|
| 64 | 72.816 s | 256.94 s | 1,500,000 | 1,800,000,000 |
| 128 | 21.009 s | 75.00 s | 500,000 | 600,000,000 |
| 512 | 13.001 s | 51.86 s | 100,000 | 120,000,000 |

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

## Optional live Haiku check

This separate check **can consume credits**. It requires a signed-in Claude Code CLI, Python 3 and the plugin checkout. It asks Haiku to read one temporary file, allows only the Read tool, uses `--max-budget-usd 0.05`, and checks the model name, real tool activity, reported token usage and session end. It starts its own local collector and sets the exporter for that child process. The CLI budget is a stopping condition. The provider determines actual charges.

```bash
python3 -B scripts/claude_smoke.py --live
```

On Windows with the Python launcher, run `py -3 -B scripts/claude_smoke.py --live` from the checkout. A signed-out CLI stops the test before inference. This optional check was blocked by the test workspace’s sign-in state and is excluded from the benchmarks.
