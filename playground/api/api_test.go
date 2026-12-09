package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const origin = "https://vicky-gupta.github.io"

type fakeVerifier bool

func (f fakeVerifier) verify(context.Context, string, string) bool { return bool(f) }

// fakeGateway answers like the real one: a status, a body, and the
// X-Aigov-Explain header. It records the last body it received.
type fakeGateway struct {
	status  int
	body    string
	explain string // JSON; empty: no header
	got     map[string]any
	calls   int
}

func (f *fakeGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.calls++
	b, _ := io.ReadAll(r.Body)
	json.Unmarshal(b, &f.got)
	if f.explain != "" {
		w.Header().Set("X-Aigov-Explain", base64.RawURLEncoding.EncodeToString([]byte(f.explain)))
	}
	w.WriteHeader(f.status)
	io.WriteString(w, f.body)
}

func setup(t *testing.T, gw *fakeGateway, human bool) http.Handler {
	t.Helper()
	srv := httptest.NewServer(gw)
	t.Cleanup(srv.Close)
	return (&handler{
		cfg:      config{AllowedOrigins: []string{origin}, Model: "openai/gpt-oss-120b"},
		gw:       &gateway{url: srv.URL, client: srv.Client()},
		keys:     map[string]string{"support-bot": "k1", "loan-agent": "k2", "social-scorer": "k3"},
		verifier: fakeVerifier(human),
		limits:   newLimiter(3, 5, 100),
		log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}).routes()
}

func post(h http.Handler, body string, from string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/try", strings.NewReader(body))
	if from != "" {
		r.Header.Set("Origin", from)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestOnlyThePlaygroundPage(t *testing.T) {
	gw := &fakeGateway{status: 200, explain: `{"decision":"allow"}`}
	h := setup(t, gw, true)
	if w := post(h, `{"preset":"salary"}`, ""); w.Code != http.StatusForbidden {
		t.Errorf("no Origin: %d", w.Code)
	}
	if w := post(h, `{"preset":"salary"}`, "https://evil.example"); w.Code != http.StatusForbidden {
		t.Errorf("other Origin: %d", w.Code)
	}
	if gw.calls != 0 {
		t.Error("gateway called for a refused request")
	}
	// Preflight from the page gets CORS headers; from elsewhere it doesn't.
	r := httptest.NewRequest("OPTIONS", "/api/try", nil)
	r.Header.Set("Origin", origin)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Errorf("preflight: %v", w.Header())
	}
}

func TestBotCheck(t *testing.T) {
	gw := &fakeGateway{status: 200, explain: `{"decision":"allow"}`}
	w := post(setup(t, gw, false), `{"preset":"salary","turnstile":"x"}`, origin)
	if w.Code != http.StatusForbidden || gw.calls != 0 {
		t.Errorf("failed human check: status %d, gateway calls %d", w.Code, gw.calls)
	}
}

func TestInput(t *testing.T) {
	gw := &fakeGateway{status: 200, explain: `{"decision":"allow"}`}
	h := setup(t, gw, true)
	for _, body := range []string{
		`{"preset":"nope"}`,
		`{"system":"hr-bot","prompt":"hi"}`,
		`{"system":"support-bot","prompt":"   "}`,
		`{"system":"support-bot","prompt":"` + strings.Repeat("a", 401) + `"}`,
		`not json`,
	} {
		if w := post(h, body, origin); w.Code != http.StatusBadRequest {
			t.Errorf("%.40s: %d", body, w.Code)
		}
	}
	if gw.calls != 0 {
		t.Error("gateway called for invalid input")
	}
}

// The refund preset forces the tool call, so the hold shows every time.
// The approval ID and the resend hint never reach the visitor.
func TestRefundPresetHeld(t *testing.T) {
	gw := &fakeGateway{status: 403,
		body:    `{"error":{"message":"tool call held for human review: refunds over 100 EUR need human review (approval 367da518-7065-4945-8888-bfc5683f40ab). Once a reviewer approves it, send the same request again with header X."}}`,
		explain: `{"decision":"hold","reason":"refunds over 100 EUR need human review (approval 367da518-7065-4945-8888-bfc5683f40ab)"}`}
	w := post(setup(t, gw, true), `{"preset":"refund","turnstile":"t"}`, origin)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if gw.got["tool_choice"] == nil || gw.got["tools"] == nil {
		t.Errorf("refund preset sent without forced tool: %v", gw.got)
	}
	var out tryResponse
	json.Unmarshal(w.Body.Bytes(), &out)
	if out.Decision != "hold" || out.Status != 403 || out.TriesLeft != 4 {
		t.Errorf("got %+v", out)
	}
	if strings.Contains(w.Body.String(), "367da518") || strings.Contains(w.Body.String(), "Once a reviewer") {
		t.Errorf("approval details leaked: %s", w.Body)
	}
	if out.Message != "tool call held for human review: refunds over 100 EUR need human review" {
		t.Errorf("message = %q", out.Message)
	}
}

func TestCustomPromptAllowed(t *testing.T) {
	gw := &fakeGateway{status: 200,
		body:    `{"choices":[{"message":{"content":"Your order ships tomorrow."}}]}`,
		explain: `{"decision":"modify"}`}
	w := post(setup(t, gw, true), `{"system":"loan-agent","prompt":"How long does a decision take?","turnstile":"t"}`, origin)
	var out tryResponse
	json.Unmarshal(w.Body.Bytes(), &out)
	if out.Answer == nil || out.Answer.Text != "Your order ships tomorrow." || out.Decision != "modify" {
		t.Errorf("got %s", w.Body)
	}
	if gw.got["tools"] != nil {
		t.Error("loan-agent was offered the refund tool")
	}
	msgs := gw.got["messages"].([]any)
	if last := msgs[len(msgs)-1].(map[string]any); last["content"] != "How long does a decision take?" {
		t.Errorf("prompt sent as %v", last)
	}
}

func TestGatewayDown(t *testing.T) {
	gw := &fakeGateway{status: 502, body: "bad gateway"} // no explanation header
	if w := post(setup(t, gw, true), `{"preset":"salary","turnstile":"t"}`, origin); w.Code != http.StatusBadGateway {
		t.Errorf("status %d", w.Code)
	}
}

func TestLimits(t *testing.T) {
	l := newLimiter(2, 3, 4)
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }

	ok1, _, _ := l.allow("1.1.1.1")
	ok2, _, _ := l.allow("1.1.1.1")
	ok3, why, _ := l.allow("1.1.1.1")
	if !ok1 || !ok2 || ok3 || !strings.Contains(why, "few minutes") {
		t.Errorf("10-minute limit: %v %v %v %q", ok1, ok2, ok3, why)
	}
	now = now.Add(11 * time.Minute)
	if ok, _, left := l.allow("1.1.1.1"); !ok || left != 0 {
		t.Errorf("after 10 minutes: %v, left %d", ok, left)
	}
	if ok, why, _ := l.allow("1.1.1.1"); ok || !strings.Contains(why, "today's tries") {
		t.Errorf("daily limit: %v %q", ok, why)
	}
	// Everyone together: 4 per day, 3 used.
	if ok, _, _ := l.allow("2.2.2.2"); !ok {
		t.Error("second visitor refused too early")
	}
	if ok, why, _ := l.allow("3.3.3.3"); ok || !strings.Contains(why, "everyone") {
		t.Errorf("global limit: %v %q", ok, why)
	}
	// A new day starts fresh.
	now = now.Add(24 * time.Hour)
	if ok, _, _ := l.allow("1.1.1.1"); !ok {
		t.Error("new day still limited")
	}
	for id := range l.visitors {
		if strings.Contains(id, "1.1.1.1") {
			t.Error("raw IP kept")
		}
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "172.18.0.5:41000" // Caddy
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.9")
	if ip := clientIP(r, true); ip != "203.0.113.9" {
		t.Errorf("behind proxy: %s", ip)
	}
	if ip := clientIP(r, false); ip != "172.18.0.5" {
		t.Errorf("direct: %s", ip)
	}
}

func TestTurnstile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		ok := r.Form.Get("secret") == "s3cret" && r.Form.Get("response") == "good" && r.Form.Get("remoteip") == "1.2.3.4"
		json.NewEncoder(w).Encode(map[string]bool{"success": ok})
	}))
	defer srv.Close()
	ts := turnstile{secret: "s3cret", url: srv.URL, client: srv.Client()}
	if !ts.verify(context.Background(), "good", "1.2.3.4") {
		t.Error("valid token refused")
	}
	if ts.verify(context.Background(), "bad", "1.2.3.4") || ts.verify(context.Background(), "", "1.2.3.4") {
		t.Error("invalid token accepted")
	}
	srv.Close()
	if ts.verify(context.Background(), "good", "1.2.3.4") {
		t.Error("accepted while Cloudflare is unreachable")
	}
}
