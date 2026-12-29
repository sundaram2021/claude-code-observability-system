// Run against a disposable instance only. The workload uses synthetic Claude
// log records and the same reduced events as the native hook client.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	n       = flag.Int("n", 100000, "total HTTP requests")
	workers = flag.Int("c", 128, "parallel clients")
	mixed   = flag.Bool("mixed", false, "alternate logs with hooks")
	addr    = flag.String("url", "http://127.0.0.1:38640", "disposable local server")
	pid     = flag.Int("pid", 0, "Linux collector PID")
)

func resource() (int64, int64) {
	stat, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", *pid))
	x := strings.Fields(string(stat))
	if len(x) < 24 {
		return 0, 0
	}
	at := func(i int) int64 { v, _ := strconv.ParseInt(x[i-1], 10, 64); return v }
	return at(14) + at(15), at(24) * int64(os.Getpagesize())
}
func payload(i, session int) (string, []byte) {
	if *mixed && i%2 == 1 {
		return "/api/v1/coach", fmt.Appendf(nil, `{"Session":"s%d","Project":"0123456789abcdef01234567","Kind":"PostToolUse","Tool":"Read","Call":"c%d","Action":"r%d"}`, session, i, i%13)
	}
	return "/v1/logs", fmt.Appendf(nil, `{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"timeUnixNano":"%d","attributes":[{"key":"event.name","value":{"stringValue":"api_request"}},{"key":"session.id","value":{"stringValue":"s%d"}},{"key":"prompt.id","value":{"stringValue":"p%d"}},{"key":"request_id","value":{"stringValue":"req%d"}},{"key":"model","value":{"stringValue":"claude-3-7-sonnet"}},{"key":"input_tokens","value":{"intValue":"1000"}},{"key":"output_tokens","value":{"intValue":"200"}}]}]}]}]}`, time.Now().UnixNano(), session, i, i)
}
func main() {
	flag.Parse()
	if !strings.HasPrefix(*addr, "http://127.0.0.1:") || *n < 1 || *workers < 1 {
		panic("use loopback and positive counts")
	}
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: *workers}, Timeout: 60 * time.Second}
	post := func(path string, data []byte) bool {
		req, _ := http.NewRequest("POST", *addr+path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Claude-Observer", "1")
		res, err := client.Do(req)
		if err != nil {
			return false
		}
		_, err = io.Copy(io.Discard, res.Body)
		res.Body.Close()
		return err == nil && res.StatusCode == 200
	}
	if *mixed {
		for j := 0; j < *workers; j++ {
			if !post("/api/v1/coach", fmt.Appendf(nil, `{"Session":"s%d","Project":"0123456789abcdef01234567","Kind":"SessionStart"}`, j)) {
				panic("start failed")
			}
		}
	}
	times := make([]int64, *n)
	var failed atomic.Int64
	var wg sync.WaitGroup
	before, peak := resource()
	done := make(chan struct{})
	samples := make(chan int64, 1)
	go func() {
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				samples <- peak
				return
			case <-tick.C:
				_, m := resource()
				peak = max(peak, m)
			}
		}
	}()
	start := time.Now()
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := w; i < *n; i += *workers {
				path, b := payload(i, i/2%*workers)
				then := time.Now()
				if !post(path, b) {
					failed.Add(1)
				}
				times[i] = time.Since(then).Microseconds()
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(start).Seconds()
	close(done)
	after, last := resource()
	rss := max(last, <-samples)
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	pct := func(n int) float64 { return float64(times[(len(times)*n-1)/100]) / 1000 }
	fmt.Printf("requests=%d concurrency=%d failed=%d seconds=%.3f req/s=%.0f p50=%.3fms p95=%.3fms p99=%.3fms cpu_ticks=%d sampled_peak_RSS=%.2fMiB\n", *n, *workers, failed.Load(), elapsed, float64(*n)/elapsed, pct(50), pct(95), pct(99), after-before, float64(rss)/(1<<20))
	if failed.Load() != 0 {
		os.Exit(1)
	}
	if *mixed {
		res, err := client.Get(*addr + "/api/v1/coach")
		if err != nil {
			panic(err)
		}
		defer res.Body.Close()
		var result struct{ Reports []struct{ Tools, Tokens int } }
		if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
			panic(err)
		}
		var tools, tokens int
		for _, r := range result.Reports {
			tools += r.Tools
			tokens += r.Tokens
		}
		fmt.Printf("sessions=%d tools=%d tokens=%d\n", len(result.Reports), tools, tokens)
		if tokens != ((*n+1)/2)*1200 || tools != *n/2 {
			panic("unexpected totals: use a fresh server, MAX_SESSIONS >= concurrency")
		}
	}
}
