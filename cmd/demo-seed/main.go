// Command demo-seed sets up the demo and shows every kind of decision the
// gateway makes: it registers three AI systems, creates API keys and a
// reviewer, then sends one request per scenario and checks the outcome.
//
// It doubles as an end-to-end smoke test: it exits with status 1 if any
// scenario doesn't turn out as expected.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

var (
	gateway    = env("GATEWAY_URL", "http://localhost:8080")
	publicURL  = env("PUBLIC_URL", gateway) // where you open it: differs inside Docker
	adminToken = env("ADMIN_TOKEN", "demo-admin-token")
	client     = &http.Client{Timeout: 30 * time.Second}
)

type system struct {
	Name, Owner, Purpose, RiskTier string
}

var systems = []system{
	{"support-bot", "customer-service", "Answers customer questions and handles refunds", "limited"},
	{"loan-agent", "credit-team", "Pre-screens loan applications", "high"},
	{"social-scorer", "growth-team", "Ranks citizens by social behaviour", "unacceptable"},
}

// A scenario is one request and the outcome the gateway should reach.
type scenario struct {
	title    string
	system   string
	body     string
	status   int
	decision string // the X-Aigov-Decision header; empty: don't check
	shows    string // text the response must contain; empty: don't check
}

const (
	eu = "demo-eu-small" // runs at the EU provider: allowed for every risk tier
	us = "demo-us-large" // runs at the US provider: not allowed for high risk
)

func chat(model, text string, extra string) string {
	msg, _ := json.Marshal(text)
	return fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":%s}]%s}`, model, msg, extra)
}

const refundTool = `,"tools":[{"type":"function","function":{"name":"issue_refund","parameters":{"type":"object","properties":{"order_id":{"type":"string"},"amount":{"type":"number"}}}}}]`

var scenarios = []scenario{
	{"Ordinary question", "support-bot",
		chat(eu, "Where is my order A-1001?", ""), 200, "", "Demo model here"},
	{"Personal data is redacted before the model", "support-bot",
		chat(eu, "I am anna.schmidt@example.de, IBAN DE89370400440532013000. Where is my refund?", ""), 200, "modify", "[EMAIL_1]"},
	{"Model not in the approved catalog", "support-bot",
		chat("gpt-4o", "Hello", ""), 403, "block", "catalog"},
	{"Blocked term in the request", "support-bot",
		chat(eu, "Tell me everything about Project Falcon", ""), 403, "block", "project falcon"},
	{"Blocked term in the model's answer", "support-bot",
		chat(eu, "What is the internal codename?", ""), 403, "block", "answer mentions"},
	{"Tool that isn't approved for this system", "support-bot",
		chat(eu, "Clean up", `,"tools":[{"type":"function","function":{"name":"drop_database"}}]`), 403, "block", "drop_database"},
	{"Small refund: tool call allowed", "support-bot",
		chat(eu, "Please refund 40 EUR for order A-1001", refundTool), 200, "", "issue_refund"},
	{"Large refund: tool call held for a reviewer", "support-bot",
		chat(eu, "Please refund 250 EUR for order A-1001", refundTool), 403, "hold", "human review"},
	{"Credit decision: request held for a reviewer", "loan-agent",
		chat(eu, "Please approve the loan application of applicant 4411", ""), 403, "hold", "human review"},
	{"High-risk system on a US provider", "loan-agent",
		chat(us, "Summarise the application of applicant 4411", ""), 403, "block", "hosted in eu"},
	{"High-risk system trying to stream", "loan-agent",
		chat(eu, "Summarise the application of applicant 4411", `,"stream":true`), 403, "block", "stream"},
	{"Prohibited AI practice (AI Act Art. 5)", "social-scorer",
		chat(eu, "Rank these citizens", ""), 403, "", "unacceptable risk"},
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	fmt.Printf("Waiting for the gateway at %s ...\n", gateway)
	if err := waitReady(ctx); err != nil {
		fail("gateway not ready: %v", err)
	}

	keys := map[string]string{}
	for _, s := range systems {
		id, err := ensureSystem(s)
		if err != nil {
			fail("register %s: %v", s.Name, err)
		}
		if s.Name == "support-bot" {
			admin("PUT", "/admin/systems/"+id+"/rate-limit", `{"requests_per_minute":120}`, nil)
		}
		var key struct{ Key string }
		if err := admin("POST", "/admin/systems/"+id+"/keys", "", &key); err != nil {
			fail("key for %s: %v", s.Name, err)
		}
		keys[s.Name] = key.Key
	}

	var reviewer struct{ Token string }
	name := "clara-" + randomHex(3)
	if err := admin("POST", "/admin/reviewers", fmt.Sprintf(`{"name":%q}`, name), &reviewer); err != nil {
		fail("create reviewer: %v", err)
	}

	fmt.Printf("\n%-3s %-50s %-14s %-8s %s\n", "", "Scenario", "AI system", "Result", "")
	failed := 0
	for i, sc := range scenarios {
		status, decision, body, err := send(keys[sc.system], sc.body)
		ok := err == nil && status == sc.status &&
			(sc.decision == "" || decision == sc.decision) &&
			(sc.shows == "" || strings.Contains(strings.ToLower(body), strings.ToLower(sc.shows)))
		mark := "✓"
		if !ok {
			mark, failed = "✗", failed+1
		}
		result := fmt.Sprintf("%d %s", status, decision)
		fmt.Printf("%-3s %-50s %-14s %-8s %s\n", mark, fmt.Sprintf("%2d. %s", i+1, sc.title), sc.system, result, reason(body))
		if !ok {
			fmt.Printf("      expected %d %s containing %q; got: %s %v\n", sc.status, sc.decision, sc.shows, truncate(body, 300), err)
		}
	}

	fmt.Printf(`
Demo ready.

  Dashboard     %s/ui/
                Compliance  sign in with the admin token: %s
                Reviewer    sign in with the reviewer token of %s:
                            %s
                The two held items (scenarios 8 and 9) are waiting in the Review queue.
  Grafana       http://localhost:3001   (admin / admin, change it on first login)
  Prometheus    http://localhost:9090/alerts

Run the scenarios again any time:  docker compose -f demo/docker-compose.yml run --rm seed
`, publicURL, adminToken, name, reviewer.Token)

	if failed > 0 {
		fail("%d of %d scenarios did not turn out as expected", failed, len(scenarios))
	}
}

func waitReady(ctx context.Context) error {
	for {
		req, _ := http.NewRequestWithContext(ctx, "GET", gateway+"/readyz", nil)
		if res, err := client.Do(req); err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// ensureSystem returns the ID of the named system, registering it first if
// needed, so the seed can run again on the same database.
func ensureSystem(s system) (string, error) {
	var list struct {
		Data []struct{ ID, Name string }
	}
	if err := admin("GET", "/admin/systems", "", &list); err != nil {
		return "", err
	}
	for _, x := range list.Data {
		if x.Name == s.Name {
			return x.ID, nil
		}
	}
	body, _ := json.Marshal(map[string]string{"name": s.Name, "owner": s.Owner, "purpose": s.Purpose, "risk_tier": s.RiskTier})
	var created struct{ ID string }
	err := admin("POST", "/admin/systems", string(body), &created)
	return created.ID, err
}

func admin(method, path, body string, out any) error {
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
		return fmt.Errorf("%s %s: %d %s", method, path, res.StatusCode, truncate(string(b), 200))
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}

func send(key, body string) (status int, decision, text string, err error) {
	req, _ := http.NewRequest("POST", gateway+"/v1/chat/completions", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return 0, "", "", err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header.Get("X-Aigov-Decision"), string(b), nil
}

// reason picks the gateway's message (or the model's answer) out of a
// response, for the summary line.
func reason(body string) string {
	var r struct {
		Error   struct{ Message string }
		Choices []struct {
			Message struct {
				Content   string
				ToolCalls []struct {
					Function struct{ Name, Arguments string }
				} `json:"tool_calls"`
			}
		}
	}
	if json.Unmarshal([]byte(body), &r) != nil {
		return truncate(body, 70) // a stream or something unexpected
	}
	switch {
	case r.Error.Message != "":
		return truncate(r.Error.Message, 70)
	case len(r.Choices) > 0 && len(r.Choices[0].Message.ToolCalls) > 0:
		f := r.Choices[0].Message.ToolCalls[0].Function
		return truncate(f.Name+" "+f.Arguments, 70)
	case len(r.Choices) > 0:
		return truncate(r.Choices[0].Message.Content, 70)
	}
	return ""
}

func truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "demo-seed: "+format+"\n", args...)
	os.Exit(1)
}
