package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxPromptChars = 400
	maxAnswerChars = 3000
	maxTokens      = 600 // the answer, including the model's reasoning
)

type handler struct {
	cfg      config
	gw       *gateway
	keys     map[string]string // AI system name -> its gateway key
	verifier verifier
	limits   *limiter
	log      *slog.Logger
}

func (h *handler) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/presets", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"presets": presets, "max_prompt_chars": maxPromptChars,
			"systems": systemList()})
	})
	mux.HandleFunc("POST /api/try", h.try)
	mux.HandleFunc("OPTIONS /api/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent) // CORS preflight; headers set below
	})
	return h.cors(mux)
}

// cors lets only the playground page call this API from a browser.
func (h *handler) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Add("Vary", "Origin")
		if origin := r.Header.Get("Origin"); slices.Contains(h.cfg.AllowedOrigins, origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		next.ServeHTTP(w, r)
	})
}

// verifier checks the Turnstile token; tests use a fake.
type verifier interface {
	verify(ctx context.Context, token, ip string) bool
}

type tryRequest struct {
	Preset    string `json:"preset"`
	System    string `json:"system"`
	Prompt    string `json:"prompt"`
	Turnstile string `json:"turnstile"`
}

type answer struct {
	Text      string     `json:"text,omitempty"`
	ToolCalls []toolCall `json:"tool_calls,omitempty"`
}

type toolCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type tryResponse struct {
	Status      int             `json:"status"`
	Decision    string          `json:"decision"`
	Message     string          `json:"message,omitempty"` // the gateway's error, if it refused
	Answer      *answer         `json:"answer,omitempty"`  // the model's answer, if it was let through
	Explanation json.RawMessage `json:"explanation"`
	TriesLeft   int             `json:"tries_left"`
}

func (h *handler) try(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	// Only the playground page. Scripts can fake this header, which is why
	// the Turnstile check below exists; this stops casual misuse.
	if !slices.Contains(h.cfg.AllowedOrigins, r.Header.Get("Origin")) {
		fail(w, http.StatusForbidden, "This API only answers the playground page.")
		return
	}
	var in tryRequest
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "The request was not valid JSON.")
		return
	}

	// What to send: a preset (fixed text) or the visitor's own prompt.
	var sys system
	prompt, label, force := "", "custom", false
	if in.Preset != "" {
		p, ok := findPreset(in.Preset)
		if !ok {
			fail(w, http.StatusBadRequest, "Unknown preset.")
			return
		}
		sys, _ = findSystem(p.System)
		prompt, label, force = p.Prompt, p.ID, p.forceRefund
	} else {
		var ok bool
		if sys, ok = findSystem(in.System); !ok {
			fail(w, http.StatusBadRequest, "Pick one of the three AI systems.")
			return
		}
		prompt = strings.TrimSpace(in.Prompt)
		if prompt == "" || utf8.RuneCountInString(prompt) > maxPromptChars || !utf8.ValidString(prompt) {
			fail(w, http.StatusBadRequest, "Type a prompt of up to 400 characters.")
			return
		}
	}

	ip := clientIP(r, h.cfg.TrustProxy)
	if !h.verifier.verify(r.Context(), in.Turnstile, ip) {
		fail(w, http.StatusForbidden, "The human check didn't pass. Reload the page and try again.")
		return
	}
	ok, why, left := h.limits.allow(ip)
	if !ok {
		w.Header().Set("Retry-After", "600")
		fail(w, http.StatusTooManyRequests, why)
		return
	}

	res, err := h.gw.chat(r.Context(), h.keys[sys.Name], h.chatBody(sys, prompt, force))
	if err != nil || res.Explanation == nil {
		// The gateway always explains for these systems; no explanation
		// means it is down or overloaded.
		h.log.Error("gateway call failed", "system", sys.Name, "status", res.Status, "error", err)
		fail(w, http.StatusBadGateway, "The gateway isn't reachable right now. Please try again in a minute.")
		return
	}

	out := tryResponse{Status: res.Status, Explanation: clean(res.Explanation), TriesLeft: left}
	var ex struct {
		Decision string `json:"decision"`
	}
	json.Unmarshal(res.Explanation, &ex)
	out.Decision = ex.Decision
	if res.Status < 300 {
		out.Answer = parseAnswer(res.Body)
	} else {
		out.Message = string(clean([]byte(gatewayMessage(res.Body))))
	}
	// No prompt, no answer, no IP: only what happened.
	h.log.Info("try", "preset", label, "system", sys.Name, "status", res.Status, "decision", out.Decision,
		"ms", time.Since(start).Milliseconds())
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) chatBody(sys system, prompt string, forceRefund bool) []byte {
	body := map[string]any{
		"model":      h.cfg.Model,
		"max_tokens": maxTokens,
		"messages": []map[string]string{
			{"role": "system", "content": sys.Instructions},
			{"role": "user", "content": prompt},
		},
	}
	if h.cfg.ReasoningEffort != "" {
		body["reasoning_effort"] = h.cfg.ReasoningEffort
	}
	if sys.Tools {
		body["tools"] = json.RawMessage(refundTool)
		if forceRefund {
			body["tool_choice"] = map[string]any{"type": "function", "function": map[string]string{"name": "issue_refund"}}
		}
	}
	b, _ := json.Marshal(body)
	return b
}

func parseAnswer(body []byte) *answer {
	var resp struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(body, &resp) != nil || len(resp.Choices) == 0 {
		return nil
	}
	m := resp.Choices[0].Message
	a := &answer{Text: m.Content}
	if r := []rune(a.Text); len(r) > maxAnswerChars {
		a.Text = string(r[:maxAnswerChars]) + "…"
	}
	for _, c := range m.ToolCalls {
		a.ToolCalls = append(a.ToolCalls, toolCall{Name: c.Function.Name, Arguments: c.Function.Arguments})
	}
	return a
}

func gatewayMessage(body []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	json.Unmarshal(body, &e)
	return e.Error.Message
}

// A held request's reason names its approval and tells the caller how to
// resend it. Reviewers act on approvals; visitors can't, so both go.
var (
	approvalID = regexp.MustCompile(` ?\(approval [0-9a-fA-F-]{36}\)`)
	resendHint = regexp.MustCompile(`\.? *Once a reviewer approves it[^"]*`)
)

func clean(b []byte) []byte {
	b = approvalID.ReplaceAll(b, nil)
	return resendHint.ReplaceAll(b, nil)
}

func systemList() []map[string]string {
	out := make([]map[string]string, len(systems))
	for i, s := range systems {
		out[i] = map[string]string{"name": s.Name, "risk_tier": s.RiskTier, "purpose": s.Purpose}
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
