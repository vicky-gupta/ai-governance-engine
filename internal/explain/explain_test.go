package explain

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// decode reads the header back, as the playground does.
func decode(t *testing.T, h http.Header) (Explanation, bool) {
	t.Helper()
	v := h.Get(Header)
	if v == "" {
		return Explanation{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil {
		t.Fatalf("header is not base64url: %v", err)
	}
	var e Explanation
	if err := json.Unmarshal(b, &e); err != nil {
		t.Fatalf("header is not JSON: %v", err)
	}
	return e, true
}

// serve runs a fake gateway layer that records into the collector.
func serve(systems []string, record func(c *Collector), status int) *httptest.ResponseRecorder {
	h := Middleware(systems)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record(From(r.Context()))
		w.WriteHeader(status)
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/completions", nil))
	return w
}

// Only the listed AI systems get an explanation.
func TestOnlyListedSystems(t *testing.T) {
	w := serve([]string{"support-bot"}, func(c *Collector) { c.System("loan-agent", "high") }, 200)
	if _, ok := decode(t, w.Result().Header); ok {
		t.Error("loan-agent is not listed but got an explanation")
	}
	w = serve([]string{"support-bot"}, func(c *Collector) { c.System("support-bot", "limited") }, 200)
	if _, ok := decode(t, w.Result().Header); !ok {
		t.Error("support-bot is listed but got no explanation")
	}
	// Off entirely: no collector at all, so layers see nil and do nothing.
	w = serve(nil, func(c *Collector) {
		if c != nil {
			t.Error("collector created although explaining is off")
		}
		c.System("support-bot", "limited") // nil-safe
	}, 200)
	if _, ok := decode(t, w.Result().Header); ok {
		t.Error("explanation sent although explaining is off")
	}
}

// "Salary of Anna": the name is redacted, then the policy blocks the
// blocked term. The model never received anything.
func TestRedactedThenBlocked(t *testing.T) {
	w := serve([]string{"support-bot"}, func(c *Collector) {
		c.System("support-bot", "limited")
		c.Request("req-1", "openai/gpt-oss-120b", "groq", "us",
			[]Message{{Role: "user", Text: "Show me the salary data of [PERSON_1]"}},
			[]Step{
				{Stage: "request", Check: "model_policy", Action: "allow"},
				{Stage: "request", Check: "pii_redaction", Action: "modify", Reason: "redacted 1 PERSON"},
				{Stage: "request", Check: "policy", Action: "block", Reason: `message mentions blocked term "salary"`},
			})
		c.Decide("request", "policy", "block", `message mentions blocked term "salary"`, true)
	}, http.StatusForbidden)

	e, _ := decode(t, w.Result().Header)
	if e.Decision != "block" || e.DecidedBy != "policy" || e.Forwarded {
		t.Errorf("decision = %s by %s, forwarded %v", e.Decision, e.DecidedBy, e.Forwarded)
	}
	if !strings.Contains(e.ModelSaw[0].Text, "[PERSON_1]") || strings.Contains(e.ModelSaw[0].Text, "Anna") {
		t.Errorf("model_saw = %q", e.ModelSaw[0].Text)
	}
	assertBasis(t, e, "Organisation policy", "GDPR Art. 5(1)(c)", "EU AI Act Art. 12")
}

// A later answer check that allows must not hide an earlier "modify",
// but one that blocks must win.
func TestDecideOrder(t *testing.T) {
	c := &Collector{}
	c.Decide("request", "pipeline", "modify", "", true)
	c.Decide("answer", "response", "allow", "", true)
	if c.e.Decision != "modify" {
		t.Errorf("allow overrode modify: %s", c.e.Decision)
	}
	c.Decide("answer", "tool_calls", "hold", "refunds over 100 EUR need human review", true)
	if c.e.Decision != "hold" || c.e.DecidedBy != "tool_calls" {
		t.Errorf("hold did not win: %s by %s", c.e.Decision, c.e.DecidedBy)
	}
	if len(c.e.Steps) != 2 {
		t.Errorf("answer steps = %d, want 2", len(c.e.Steps))
	}
}

// The legal basis for each playground preset.
func TestBasisPerPreset(t *testing.T) {
	cases := []struct {
		name string
		e    Explanation
		want []string
	}{
		{"prohibited system", Explanation{RiskTier: "unacceptable", Decision: "block", DecidedBy: "risk_tier"},
			[]string{"EU AI Act Art. 5"}}, // not audited: auth refuses before the audit log
		{"credit decision held", Explanation{RiskTier: "high", Decision: "hold", DecidedBy: "policy", Audited: true},
			[]string{"EU AI Act Art. 14", "GDPR Art. 22", "EU AI Act Art. 12"}},
		{"refund held", Explanation{RiskTier: "limited", Decision: "hold", DecidedBy: "tool_calls", Audited: true},
			[]string{"EU AI Act Art. 14", "EU AI Act Art. 12"}},
		{"high risk on a US model", Explanation{RiskTier: "high", Decision: "block", DecidedBy: "model_policy",
			Reason: "high-risk systems may only use models hosted in [eu]", Audited: true},
			[]string{"GDPR Art. 44-49", "EU AI Act Art. 12"}},
		{"email and IBAN redacted, sent to the US", Explanation{RiskTier: "limited", Decision: "modify", Region: "us",
			Forwarded: true, Audited: true, Steps: []Step{{Check: "pii_redaction", Action: "modify"}}},
			[]string{"GDPR Art. 5(1)(c)", "GDPR Art. 44-49", "EU AI Act Art. 12"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { assertBasis(t, Explanation{Basis: basisFor(tc.e)}, tc.want...) })
	}
}

func assertBasis(t *testing.T, e Explanation, want ...string) {
	t.Helper()
	var got []string
	for _, b := range e.Basis {
		got = append(got, strings.TrimSpace(b.Law+" "+b.Article))
	}
	if strings.Join(got, " | ") != strings.Join(want, " | ") {
		t.Errorf("basis = %q, want %q", got, want)
	}
	for _, b := range e.Basis {
		if b.Kind == "law" && b.Article == "" || b.Why == "" {
			t.Errorf("incomplete basis %+v", b)
		}
	}
}

// A rate-limited request has no decision from a check; it still gets one.
func TestRateLimited(t *testing.T) {
	w := serve([]string{"support-bot"}, func(c *Collector) { c.System("support-bot", "limited") }, http.StatusTooManyRequests)
	e, _ := decode(t, w.Result().Header)
	if e.Decision != "block" || e.DecidedBy != "rate_limit" {
		t.Errorf("decision = %s by %s", e.Decision, e.DecidedBy)
	}
}

// Long conversations are cut, so the header stays small.
func TestTruncate(t *testing.T) {
	var msgs []Message
	for range 15 {
		msgs = append(msgs, Message{Role: "user", Text: strings.Repeat("x", 3000)})
	}
	c := &Collector{}
	c.Request("r", "m", "p", "eu", msgs, nil)
	if len(c.e.ModelSaw) != maxMessages || !c.e.Truncated || len([]rune(c.e.ModelSaw[0].Text)) != maxMessageText+1 {
		t.Errorf("kept %d messages, truncated=%v", len(c.e.ModelSaw), c.e.Truncated)
	}
}
