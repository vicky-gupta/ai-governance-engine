// Command mockllm is a stand-in for an OpenAI-compatible model provider,
// for the demo and the benchmark: anyone can run the gateway without an
// API key, and every answer is predictable.
//
// It answers from the last user message:
//   - "refund <amount>" with tools offered: a call to issue_refund
//   - "codename":                           an answer naming Project Falcon
//   - anything else:                        what the model received, so the
//     demo shows that personal data arrived as [EMAIL_1], not the address.
//
// Not for production: it is a test double.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type request struct {
	Model    string `json:"model"`
	Stream   bool   `json:"stream"`
	Messages []struct {
		Role    string `json:"role"`
		Content any    `json:"content"` // a string, or a list of parts
	} `json:"messages"`
	Tools []struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tools"`
	StreamOptions *struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options"`
}

var refund = regexp.MustCompile(`(?i)refund\D{0,20}(\d+(?:\.\d+)?)`)

func main() {
	addr := env("MOCK_ADDR", ":8000")
	latency, err := time.ParseDuration(env("MOCK_LATENCY", "150ms"))
	if err != nil {
		log.Fatalf("MOCK_LATENCY: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) == 0 {
			http.Error(w, `{"error":{"message":"invalid request"}}`, http.StatusBadRequest)
			return
		}
		time.Sleep(latency) // a model takes time; the benchmark sets 0
		answer(w, req)
	})

	log.Printf("mock model provider on %s (latency %s)", addr, latency)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func answer(w http.ResponseWriter, req request) {
	last := text(req.Messages[len(req.Messages)-1].Content)
	usage := map[string]int{"prompt_tokens": words(req), "completion_tokens": 12}
	usage["total_tokens"] = usage["prompt_tokens"] + usage["completion_tokens"]

	message := map[string]any{"role": "assistant"}
	finish := "stop"
	if m := refund.FindStringSubmatch(last); m != nil && offers(req, "issue_refund") {
		amount, _ := strconv.ParseFloat(m[1], 64)
		args, _ := json.Marshal(map[string]any{"order_id": "A-1001", "amount": amount})
		message["content"] = nil
		message["tool_calls"] = []any{map[string]any{
			"id": "call_1", "type": "function",
			"function": map[string]any{"name": "issue_refund", "arguments": string(args)},
		}}
		finish = "tool_calls"
	} else if strings.Contains(strings.ToLower(last), "codename") {
		message["content"] = "The internal codename is Project Falcon."
	} else {
		message["content"] = "Demo model here. This is what I received: " + last
	}

	if req.Stream {
		stream(w, req, message, finish, usage)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id": "chatcmpl-demo", "object": "chat.completion", "created": time.Now().Unix(), "model": req.Model,
		"choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": finish}},
		"usage":   usage,
	})
}

// stream sends the answer as server-sent events, a few words at a time,
// with the usage at the end when asked for (as OpenAI does).
func stream(w http.ResponseWriter, req request, message map[string]any, finish string, usage map[string]int) {
	w.Header().Set("Content-Type", "text/event-stream")
	flush := func(v any) {
		b, _ := json.Marshal(v)
		fmt.Fprintf(w, "data: %s\n\n", b)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
	chunk := func(delta map[string]any, finish any) map[string]any {
		return map[string]any{"id": "chatcmpl-demo", "object": "chat.completion.chunk", "model": req.Model,
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
	}
	if calls, ok := message["tool_calls"].([]any); ok {
		call := calls[0].(map[string]any)
		call["index"] = 0
		flush(chunk(map[string]any{"role": "assistant", "tool_calls": calls}, nil))
	} else {
		for i, word := range strings.SplitAfter(message["content"].(string), " ") {
			delta := map[string]any{"content": word}
			if i == 0 {
				delta["role"] = "assistant"
			}
			flush(chunk(delta, nil))
			time.Sleep(10 * time.Millisecond)
		}
	}
	flush(chunk(map[string]any{}, finish))
	if req.StreamOptions != nil && req.StreamOptions.IncludeUsage {
		flush(map[string]any{"id": "chatcmpl-demo", "object": "chat.completion.chunk", "model": req.Model,
			"choices": []any{}, "usage": usage})
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func text(content any) string {
	switch c := content.(type) {
	case string:
		return c
	case []any:
		var parts []string
		for _, p := range c {
			if m, ok := p.(map[string]any); ok {
				if t, ok := m["text"].(string); ok {
					parts = append(parts, t)
				}
			}
		}
		return strings.Join(parts, " ")
	}
	return ""
}

func offers(req request, tool string) bool {
	for _, t := range req.Tools {
		if t.Function.Name == tool {
			return true
		}
	}
	return false
}

// words is a rough token count: good enough for usage numbers in a demo.
func words(req request) int {
	n := 0
	for _, m := range req.Messages {
		n += len(strings.Fields(text(m.Content)))
	}
	return n + 8
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
