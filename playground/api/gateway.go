package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// gateway talks to the AI Governance Gateway: its admin API at start-up,
// its chat API for every visitor request.
type gateway struct {
	url, admin string
	client     *http.Client
}

// provision makes sure the demo systems exist with their limits, and
// creates a fresh key for each. It waits for the gateway to be ready.
func (g *gateway) provision(ctx context.Context, log *slog.Logger) (map[string]string, error) {
	if err := g.waitReady(ctx); err != nil {
		return nil, err
	}
	var list struct {
		Data []struct{ ID, Name string }
	}
	if err := g.adminCall(ctx, "GET", "/admin/systems", nil, &list); err != nil {
		return nil, err
	}
	ids := map[string]string{}
	for _, s := range list.Data {
		ids[s.Name] = s.ID
	}

	keys := map[string]string{}
	for _, s := range systems {
		id, ok := ids[s.Name]
		if !ok {
			var created struct{ ID string }
			body := map[string]string{"name": s.Name, "owner": s.Owner, "purpose": s.Purpose, "risk_tier": s.RiskTier}
			if err := g.adminCall(ctx, "POST", "/admin/systems", body, &created); err != nil {
				return nil, fmt.Errorf("register %s: %w", s.Name, err)
			}
			id = created.ID
			log.Info("registered AI system", "name", s.Name, "risk_tier", s.RiskTier)
		}
		if err := g.adminCall(ctx, "PUT", "/admin/systems/"+id+"/rate-limit",
			map[string]int{"requests_per_minute": s.RateLimitRPM}, nil); err != nil {
			return nil, fmt.Errorf("rate limit for %s: %w", s.Name, err)
		}
		if err := g.adminCall(ctx, "PUT", "/admin/systems/"+id+"/token-budget",
			map[string]int64{"monthly_tokens": s.MonthlyTokens}, nil); err != nil {
			return nil, fmt.Errorf("token budget for %s: %w", s.Name, err)
		}
		var key struct{ Key string }
		if err := g.adminCall(ctx, "POST", "/admin/systems/"+id+"/keys", nil, &key); err != nil {
			return nil, fmt.Errorf("key for %s: %w", s.Name, err)
		}
		keys[s.Name] = key.Key
	}
	log.Info("demo AI systems ready", "count", len(keys))
	return keys, nil
}

func (g *gateway) waitReady(ctx context.Context) error {
	for {
		req, _ := http.NewRequestWithContext(ctx, "GET", g.url+"/readyz", nil)
		if resp, err := g.client.Do(req); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("gateway at %s not ready: %w", g.url, ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}

func (g *gateway) adminCall(ctx context.Context, method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.url+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.admin)
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, data)
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// result is what the gateway answered to one chat request.
type result struct {
	Status      int
	Explanation json.RawMessage // decoded X-Aigov-Explain; nil if missing
	Body        []byte
}

func (g *gateway) chat(ctx context.Context, key string, body []byte) (result, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", g.url+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return result{}, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.client.Do(req)
	if err != nil {
		return result{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return result{}, err
	}
	res := result{Status: resp.StatusCode, Body: data}
	if h := resp.Header.Get("X-Aigov-Explain"); h != "" {
		if raw, err := base64.RawURLEncoding.DecodeString(h); err == nil && json.Valid(raw) {
			res.Explanation = raw
		}
	}
	return res, nil
}
