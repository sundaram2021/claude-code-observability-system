# Verification and load tests

All measurements used a local Linux x64 machine, Go 1.24.6 and `GOMAXPROCS=6`. Results depend on the machine, filesystem, concurrency and payloads. The workload uses synthetic requests. It does not measure inference speed.

## Collector comparison

Each run started a fresh server and sent 500 sequential HTTP POSTs to `/v1/logs`. Each request contained one Claude API generation, 1,000 input tokens and 200 output tokens. The dashboard was closed. The table uses the median of three alternating runs per build.

| Measure | Main at `fe90486` | This branch |
|---|---:|---:|
| Time to acknowledge 500 requests | 2.348 s | 0.165 s |
| Requests per second | 213 | 3,032 |
| p95 request latency | 10.052 ms | 0.630 ms |
| Collector CPU time | 3.47 s | 0.13 s |
| Sampled peak RSS | 13.36 MiB | 11.20 MiB |
| Failed requests | 0 | 0 |

This workload had **14.2× higher throughput**. Main rewrites the trace history on each ingest. This branch acknowledges in memory, coalesces writes and flushes on graceful shutdown. The timing window excludes startup and shutdown, including the final flush. The short run finishes before the first scheduled snapshot on this branch. Longer runs below include repeated snapshots.

## Mixed collector traffic

Each client alternated between OTLP JSON generation records and the reduced hook endpoint. Each pair has one tool call and 1,200 synthetic tokens. The driver checks response codes and the final totals across all sessions. Each row is one run with a fresh collector.

| Clients | Requests | Failed | Requests/s | p50 | p95 | p99 | Sampled peak RSS |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 64 | 3,000,000 | 0 | 44,542 | 0.720 ms | 4.211 ms | 7.325 ms | 22.41 MiB |
| 128 | 1,000,000 | 0 | 43,770 | 1.329 ms | 8.383 ms | 14.349 ms | 25.01 MiB |
| 512 | 200,000 | 0 | 14,575 | 17.637 ms | 86.530 ms | 197.653 ms | 36.61 MiB |

The 64-client run took 67.352 seconds and used 240.78 CPU seconds. It recorded 1.5 million tool calls and 1.8 billion synthetic tokens. The 128-client run took 22.847 seconds and used 77.50 CPU seconds. It accounted for 500,000 tool calls and 600 million synthetic tokens. The 512-client run took 13.722 seconds and used 54.88 CPU seconds. It accounted for 100,000 tool calls and 120 million synthetic tokens. The 512-client run raised session retention to 600. Server CPU and RSS come from Linux `/proc`, sampled every 10 ms. They exclude the load driver, Claude, the dashboard and hook processes. The 32 MiB Go memory target is soft. High concurrency increases memory and tail latency.

## Hook and product checks

- The packaged Bash launcher and native Go binary handled 308 tool invocations in the workflow test. Median wall time was 6.51 ms and p95 was 16.39 ms, including process startup and local HTTP. Most inputs included 4 KiB of synthetic tool output.
- A separate 32-session test launched 2,048 tool processes plus lifecycle hooks. It recorded all 2,048 calls. Median wall time was 43.41 ms and p95 was 87.95 ms under parallel process creation.
- Claude Code 2.1.358 loaded the plugin and ran two failing Bash tools through a local Messages API fixture. The next model request contained the corrective hint. Three synthetic model responses produced 330 tokens. No live Anthropic account or paid inference was used.
- The approval check used an interactive pseudo-terminal. It verified preview, refusal of piped approval, marked rule installation, preservation of existing instructions, the one-shot Stop check, a passing follow-up, duplicate log delivery, overlapping sessions, restart recovery, redaction and an unavailable collector.
- Chromium loaded the report, compared outcomes, filtered traces by session and fit a 390 px viewport. A three-second idle observation recorded zero new HTTP requests.
- Go unit, integration, concurrent ingestion and race tests, `go vet` and Claude Code plugin validation passed. Runtime checks used Linux x64. The other platform bundles were cross-compiled.

## Reproduce

Use Bash from the checkout root on Linux. Run the collector benchmarks only against a disposable instance. `bench.sh` sets up an isolated home and expects port 38640 to be free.

```bash
export GOMAXPROCS=6
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
bash scripts/build.sh
go build -o /tmp/observer-load ./scripts
scripts/bench.sh bin/server-linux-amd64 /tmp/observer-load -n 500 -c 1
scripts/bench.sh bin/server-linux-amd64 /tmp/observer-load -mixed -n 3000000 -c 64
scripts/bench.sh bin/server-linux-amd64 /tmp/observer-load -mixed -n 1000000 -c 128
MAX_SESSIONS=600 scripts/bench.sh bin/server-linux-amd64 /tmp/observer-load -mixed -n 200000 -c 512
python3 scripts/hook_load.py
python3 scripts/e2e.py
```

For the baseline, build `./cmd/server` at `fe90486` using `go build -trimpath -ldflags="-s -w" -o /tmp/observer-main ./cmd/server`. Use that binary in the 500-request command. The mixed workload requires this branch’s new hook endpoint.

For the optional integration checks, install the Claude Code CLI and Python Playwright with Chromium. Set `CHROMIUM` to an existing browser executable if required.

```bash
claude plugin validate .
python3 scripts/claude_smoke.py
python3 scripts/e2e.py --browser
```
