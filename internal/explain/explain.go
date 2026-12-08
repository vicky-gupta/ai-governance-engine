// Package explain collects, for one request, what the gateway decided and
// why, and hands it back to the caller in the X-Aigov-Explain header.
//
// It exists for the public playground: a visitor types a prompt and sees
// each check, the text the model received after redaction, and the laws
// each decision relates to. It is switched on per AI system
// (EXPLAIN_SYSTEMS), never for all of them: a real deployment doesn't
// send it.
//
// Every layer that decides something adds to the same Collector, which
// travels in the request context: auth (prohibited systems), the
// pipeline (the request checks), and the answer guards (tool calls and
// answer text). All Collector methods do nothing on a nil Collector, so
// callers never need to check whether explaining is on.
package explain

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sync"
)

// Header carries the explanation: base64url-encoded JSON.
const Header = "X-Aigov-Explain"

// Limits that keep the header small. The playground caps prompts far
// below these anyway.
const (
	maxMessages    = 10
	maxMessageText = 2000
)

// Step is one check and what it decided.
type Step struct {
	Stage      string  `json:"stage"` // access, request or answer
	Check      string  `json:"check"`
	Action     string  `json:"action"`
	Reason     string  `json:"reason,omitempty"`
	DurationMS float64 `json:"duration_ms,omitempty"`
}

// Message is one message as the model received it, after redaction.
type Message struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

// Explanation is what the caller gets back.
type Explanation struct {
	RequestID string `json:"request_id,omitempty"`
	AISystem  string `json:"ai_system"`
	RiskTier  string `json:"risk_tier"`
	Model     string `json:"model,omitempty"`
	Provider  string `json:"provider,omitempty"`
	Region    string `json:"region,omitempty"`

	// The final decision, the check that made it, and why.
	Decision  string `json:"decision"`
	DecidedBy string `json:"decided_by,omitempty"`
	Reason    string `json:"reason,omitempty"`

	Steps []Step `json:"steps"`

	// What the model received (or would have received), after redaction,
	// and whether the request actually left the gateway.
	ModelSaw  []Message `json:"model_saw,omitempty"`
	Truncated bool      `json:"truncated,omitempty"`
	Forwarded bool      `json:"forwarded"`

	// Recorded in the hash-chained audit log.
	Audited bool `json:"audited"`

	Basis []Basis `json:"basis"`
}

// Collector gathers the explanation for one request. Safe for use by
// several goroutines.
type Collector struct {
	mu sync.Mutex
	e  Explanation
}

type ctxKey struct{}

// From returns the request's Collector, or nil if nothing is collected.
func From(ctx context.Context) *Collector {
	c, _ := ctx.Value(ctxKey{}).(*Collector)
	return c
}

// System records who is calling.
func (c *Collector) System(name, riskTier string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.e.AISystem, c.e.RiskTier = name, riskTier
}

// Request records the request after the checks: where it is routed, the
// messages as the model receives them, and each check's result.
func (c *Collector) Request(requestID, model, provider, region string, messages []Message, steps []Step) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.e.RequestID, c.e.Model, c.e.Provider, c.e.Region = requestID, model, provider, region
	c.e.ModelSaw, c.e.Truncated = trim(messages)
	c.e.Steps = append(c.e.Steps, steps...)
}

// Decide records a decision. Later decisions override earlier ones only
// when they stop the request (block or hold): an answer check that allows
// keeps the request checks' decision, such as "modify".
func (c *Collector) Decide(stage, check, action, reason string, audited bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if stage != "request" { // request steps arrive with Request
		c.e.Steps = append(c.e.Steps, Step{Stage: stage, Check: check, Action: action, Reason: reason})
	}
	if c.e.Decision == "" || action == "block" || action == "hold" {
		c.e.Decision, c.e.DecidedBy, c.e.Reason = action, check, reason
	}
	c.e.Audited = c.e.Audited || audited
}

// Forwarded records that the request went on to the model.
func (c *Collector) Forwarded() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.e.Forwarded = true
}

// snapshot returns a copy with the legal basis filled in.
func (c *Collector) snapshot(status int) Explanation {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.e
	e.Steps = append([]Step(nil), c.e.Steps...)
	if e.Decision == "" && status == http.StatusTooManyRequests {
		e.Decision, e.DecidedBy, e.Reason = "block", "rate_limit", "too many requests from this AI system; try again shortly"
		e.Steps = append(e.Steps, Step{Stage: "access", Check: "rate_limit", Action: "block", Reason: e.Reason})
	}
	e.Basis = basisFor(e)
	return e
}

func trim(messages []Message) ([]Message, bool) {
	truncated := false
	if len(messages) > maxMessages {
		messages, truncated = messages[len(messages)-maxMessages:], true
	}
	out := make([]Message, len(messages))
	for i, m := range messages {
		if r := []rune(m.Text); len(r) > maxMessageText {
			m.Text, truncated = string(r[:maxMessageText])+"…", true
		}
		out[i] = m
	}
	return out, truncated
}

// Middleware collects an explanation for every chat request and adds it
// to the response, but only for the AI systems listed. It must be the
// outermost layer, so auth's refusals are explained too.
func Middleware(systems []string) func(http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, s := range systems {
		allowed[s] = true
	}
	return func(next http.Handler) http.Handler {
		if len(allowed) == 0 {
			return next // off: no collector, no header, no cost
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := &Collector{}
			ew := &writer{ResponseWriter: w, c: c, allowed: allowed}
			next.ServeHTTP(ew, r.WithContext(context.WithValue(r.Context(), ctxKey{}, c)))
		})
	}
}

// writer adds the header just before the response starts, when every
// decision so far is known.
type writer struct {
	http.ResponseWriter
	c       *Collector
	allowed map[string]bool
	done    bool
}

func (w *writer) WriteHeader(code int) {
	if !w.done {
		w.done = true
		w.c.mu.Lock()
		name := w.c.e.AISystem
		w.c.mu.Unlock()
		if w.allowed[name] {
			if b, err := json.Marshal(w.c.snapshot(code)); err == nil {
				w.Header().Set(Header, base64.RawURLEncoding.EncodeToString(b))
			}
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *writer) Write(p []byte) (int, error) {
	if !w.done {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

func (w *writer) Flush()                      { http.NewResponseController(w.ResponseWriter).Flush() }
func (w *writer) Unwrap() http.ResponseWriter { return w.ResponseWriter }
