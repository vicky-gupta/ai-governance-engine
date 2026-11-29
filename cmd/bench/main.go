// Command bench measures how much time the gateway adds to a request.
//
// It sends the same requests twice: straight to the model provider, and
// through the gateway. Run it against the mock provider with
// MOCK_LATENCY=0, so the provider answers instantly and the difference is
// the gateway's own work: authentication, rate limit, checks, audit log,
// usage metering, proxying.
//
// With -metrics it also reads the gateway's metrics before and after, and
// shows the average time of each check.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type scenario struct{ name, body string }

func chat(model, text, extra string) string {
	msg, _ := json.Marshal(text)
	return fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":%s}]%s}`, model, msg, extra)
}

func main() {
	gateway := flag.String("gateway", "http://localhost:8080", "gateway URL")
	direct := flag.String("direct", "http://localhost:8000", "model provider URL, for the baseline")
	adminToken := flag.String("admin-token", os.Getenv("ADMIN_TOKEN"), "admin token, to register the benchmark's AI system")
	system := flag.String("system", "bench-bot", "AI system to send as; its rate limit is raised, so use a test database")
	model := flag.String("model", "demo-eu-small", "model to request")
	n := flag.Int("n", 500, "requests per scenario")
	c := flag.Int("c", 10, "requests in flight at once")
	metricsURL := flag.String("metrics", "", "gateway /metrics URL, for the time per check (optional)")
	metricsToken := flag.String("metrics-token", os.Getenv("METRICS_TOKEN"), "token for /metrics")
	out := flag.String("out", "", "also write the results as Markdown to this file")
	flag.Parse()

	key, err := setup(*gateway, *adminToken, *system)
	if err != nil {
		fail("setup: %v", err)
	}
	scenarios := []scenario{
		{"plain text", chat(*model, "Where is my order A-1001? It was supposed to arrive on Monday.", "")},
		{"personal data", chat(*model, "I am anna.schmidt@example.de, IBAN DE89370400440532013000, phone +49 30 1234567. Where is my refund?", "")},
		{"tool call", chat(*model, "Please refund 40 EUR for order A-1001",
			`,"tools":[{"type":"function","function":{"name":"issue_refund","parameters":{"type":"object"}}}]`)},
	}

	before, _ := checkTimes(*metricsURL, *metricsToken)
	var report strings.Builder
	fmt.Fprintf(&report, "AI system: %s. Requests per scenario: %d, in flight at once: %d. Times in milliseconds.\n\n", *system, *n, *c)
	fmt.Fprintf(&report, "| Scenario | Path | p50 | p95 | p99 | Requests/s | Errors |\n|---|---|--:|--:|--:|--:|--:|\n")

	for _, sc := range scenarios {
		// Warm up both paths (connections, caches, the NER model), unmeasured.
		// A scenario the gateway refuses (say, a tool this system may not
		// use) is skipped: its timings would mean nothing.
		run(*direct+"/v1/chat/completions", "", sc.body, 20, *c)
		if warm := run(*gateway+"/v1/chat/completions", key, sc.body, 20, *c); len(warm.latencies) == 0 {
			fmt.Fprintf(&report, "| %s | skipped: %s | | | | | |\n", sc.name, warm.firstError)
			continue
		}

		base := run(*direct+"/v1/chat/completions", "", sc.body, *n, *c)
		gw := run(*gateway+"/v1/chat/completions", key, sc.body, *n, *c)
		row(&report, sc.name, "direct", base)
		row(&report, "", "through the gateway", gw)
		fmt.Fprintf(&report, "| | **added by the gateway** | **%.1f** | **%.1f** | **%.1f** | | |\n",
			ms(gw.p(50)-base.p(50)), ms(gw.p(95)-base.p(95)), ms(gw.p(99)-base.p(99)))
	}

	if after, err := checkTimes(*metricsURL, *metricsToken); err == nil && *metricsURL != "" {
		fmt.Fprintf(&report, "\nAverage time per check (from the gateway's metrics, all scenarios):\n\n| Check | Average | Runs |\n|---|--:|--:|\n")
		names := make([]string, 0, len(after))
		for k := range after {
			names = append(names, k)
		}
		slices.Sort(names)
		for _, name := range names {
			runs := after[name].count - before[name].count
			if runs > 0 {
				fmt.Fprintf(&report, "| %s | %.2f ms | %.0f |\n", name, 1000*(after[name].sum-before[name].sum)/runs, runs)
			}
		}
	}

	fmt.Print("\n" + report.String())
	if *out != "" {
		if err := os.WriteFile(*out, []byte(report.String()), 0o644); err != nil {
			fail("write %s: %v", *out, err)
		}
		fmt.Printf("\nWritten to %s\n", *out)
	}
}

type result struct {
	latencies  []time.Duration // sorted
	errors     int
	firstError string
	elapsed    time.Duration
}

func (r result) p(q int) time.Duration {
	if len(r.latencies) == 0 {
		return 0
	}
	i := (len(r.latencies)*q + 99) / 100
	return r.latencies[min(max(i-1, 0), len(r.latencies)-1)]
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func row(w io.Writer, name, path string, r result) {
	rps := float64(len(r.latencies)) / r.elapsed.Seconds()
	fmt.Fprintf(w, "| %s | %s | %.1f | %.1f | %.1f | %.0f | %d |\n", name, path, ms(r.p(50)), ms(r.p(95)), ms(r.p(99)), rps, r.errors)
}

var client = &http.Client{
	Timeout:   30 * time.Second,
	Transport: &http.Transport{MaxIdleConnsPerHost: 256},
}

// run sends n requests, c at a time, and records the time of each one
// that succeeded (200). Anything else counts as an error.
func run(url, key, body string, n, c int) result {
	jobs := make(chan struct{}, n)
	for range n {
		jobs <- struct{}{}
	}
	close(jobs)

	var mu sync.Mutex
	var res result
	var wg sync.WaitGroup
	start := time.Now()
	for range c {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				req, _ := http.NewRequest("POST", url, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				if key != "" {
					req.Header.Set("Authorization", "Bearer "+key)
				}
				t := time.Now()
				resp, err := client.Do(req)
				ok := err == nil && resp.StatusCode == http.StatusOK
				var answer []byte
				if err == nil {
					answer, _ = io.ReadAll(resp.Body) // read it all: the time includes the whole answer
					resp.Body.Close()
				}
				d := time.Since(t)
				mu.Lock()
				if ok {
					res.latencies = append(res.latencies, d)
				} else {
					res.errors++
					if res.firstError == "" {
						res.firstError = describe(resp, answer, err)
					}
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	res.elapsed = time.Since(start)
	slices.Sort(res.latencies)
	return res
}

// describe says why a request failed, using the gateway's own message.
func describe(resp *http.Response, body []byte, err error) string {
	if err != nil {
		return err.Error()
	}
	var e struct{ Error struct{ Message string } }
	if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
		return fmt.Sprintf("%d %s", resp.StatusCode, e.Error.Message)
	}
	return resp.Status
}

// setup registers (or reuses) the AI system to send as, raises its rate
// limit so it doesn't get in the way, and returns a new API key for it.
// A new system is registered as minimal risk.
func setup(gateway, adminToken, name string) (string, error) {
	call := func(method, path, body string, out any) error {
		req, _ := http.NewRequest(method, gateway+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode >= 300 {
			return fmt.Errorf("%s %s: %d %s", method, path, res.StatusCode, bytes.TrimSpace(b))
		}
		if out != nil {
			return json.Unmarshal(b, out)
		}
		return nil
	}

	var list struct{ Data []struct{ ID, Name string } }
	if err := call("GET", "/admin/systems", "", &list); err != nil {
		return "", err
	}
	id := ""
	for _, s := range list.Data {
		if s.Name == name {
			id = s.ID
		}
	}
	if id == "" {
		var created struct{ ID string }
		body := fmt.Sprintf(`{"name":%q,"owner":"benchmark","purpose":"Measures the gateway's own latency","risk_tier":"minimal"}`, name)
		if err := call("POST", "/admin/systems", body, &created); err != nil {
			return "", err
		}
		id = created.ID
	}
	if err := call("PUT", "/admin/systems/"+id+"/rate-limit", `{"requests_per_minute":1000000}`, nil); err != nil {
		return "", err
	}
	var key struct{ Key string }
	err := call("POST", "/admin/systems/"+id+"/keys", "", &key)
	return key.Key, err
}

type histogram struct{ sum, count float64 }

// checkTimes reads aigov_check_duration_seconds_sum and _count per check
// from the gateway's metrics.
func checkTimes(url, token string) (map[string]histogram, error) {
	out := map[string]histogram{}
	if url == "" {
		return out, nil
	}
	req, _ := http.NewRequest("GET", url, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		return out, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return out, fmt.Errorf("metrics: %s", res.Status)
	}
	sc := bufio.NewScanner(res.Body)
	for sc.Scan() {
		line := sc.Text()
		for suffix, isSum := range map[string]bool{"_sum{": true, "_count{": false} {
			prefix := "aigov_check_duration_seconds" + suffix + `check="`
			if !strings.HasPrefix(line, prefix) {
				continue
			}
			rest := line[len(prefix):]
			name := rest[:strings.Index(rest, `"`)]
			v, _ := strconv.ParseFloat(line[strings.LastIndex(line, " ")+1:], 64)
			h := out[name]
			if isSum {
				h.sum = v
			} else {
				h.count = v
			}
			out[name] = h
		}
	}
	return out, sc.Err()
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "bench: "+format+"\n", args...)
	os.Exit(1)
}
