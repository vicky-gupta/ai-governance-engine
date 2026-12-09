package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type config struct {
	Addr            string
	GatewayURL      string
	AdminToken      string   // to register the demo systems and create their keys
	Model           string   // the Groq model every request uses
	ReasoningEffort string   // sent to the model as reasoning_effort; empty: not sent
	AllowedOrigins  []string // pages allowed to call this API (CORS)
	TurnstileSecret string
	TurnstileURL    string
	TrustProxy      bool // behind Caddy: take the visitor's IP from X-Forwarded-For

	VisitorPer10Min int // per visitor
	VisitorPerDay   int // per visitor
	GlobalPerDay    int // all visitors together: protects the Groq free quota
}

func loadConfig() (config, error) {
	c := config{
		Addr:            env("PLAYGROUND_ADDR", ":8090"),
		GatewayURL:      strings.TrimRight(env("GATEWAY_URL", "http://localhost:8080"), "/"),
		AdminToken:      os.Getenv("ADMIN_TOKEN"),
		Model:           env("PLAYGROUND_MODEL", "openai/gpt-oss-120b"),
		ReasoningEffort: os.Getenv("PLAYGROUND_REASONING_EFFORT"),
		TurnstileSecret: os.Getenv("TURNSTILE_SECRET"),
		TurnstileURL:    env("TURNSTILE_URL", "https://challenges.cloudflare.com/turnstile/v0/siteverify"),
		TrustProxy:      os.Getenv("TRUST_PROXY") == "true",
	}
	for _, o := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}
	var err error
	if c.VisitorPer10Min, err = envInt("VISITOR_LIMIT_10MIN", 8); err != nil {
		return c, err
	}
	if c.VisitorPerDay, err = envInt("VISITOR_LIMIT_DAY", 40); err != nil {
		return c, err
	}
	if c.GlobalPerDay, err = envInt("GLOBAL_LIMIT_DAY", 500); err != nil {
		return c, err
	}

	if len(c.AdminToken) < 16 {
		return c, fmt.Errorf("ADMIN_TOKEN is required (the gateway's admin token)")
	}
	// No "turn the bot check off" switch: locally, use Cloudflare's test
	// secret, which accepts the test widget's token.
	if c.TurnstileSecret == "" {
		return c, fmt.Errorf("TURNSTILE_SECRET is required (locally: 1x0000000000000000000000000000000AA, Cloudflare's always-pass test secret)")
	}
	if len(c.AllowedOrigins) == 0 {
		return c, fmt.Errorf("ALLOWED_ORIGINS is required, e.g. https://vicky-gupta.github.io")
	}
	return c, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a positive number, got %q", key, v)
	}
	return n, nil
}
