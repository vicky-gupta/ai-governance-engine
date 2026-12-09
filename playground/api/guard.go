package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// turnstile checks with Cloudflare that a person, not a script, sent the
// request. The page gets a one-time token from the Turnstile widget.
type turnstile struct {
	secret, url string
	client      *http.Client
}

func (t turnstile) verify(ctx context.Context, token, ip string) bool {
	if token == "" || len(token) > 2048 {
		return false
	}
	form := url.Values{"secret": {t.secret}, "response": {token}}
	if ip != "" {
		form.Set("remoteip", ip)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", t.url, strings.NewReader(form.Encode()))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.client.Do(req)
	if err != nil {
		return false // Cloudflare unreachable: refuse rather than let bots through
	}
	defer resp.Body.Close()
	var out struct {
		Success bool `json:"success"`
	}
	return json.NewDecoder(resp.Body).Decode(&out) == nil && out.Success
}

// limiter counts requests per visitor (10-minute and daily windows) and for
// everyone together (daily). Only in memory: a restart starts fresh.
//
// Visitors are counted under a keyed hash of their IP address. The key is
// random and never stored, so the hash can't be turned back into an IP.
type limiter struct {
	mu                    sync.Mutex
	per10Min, perDay, all int
	secret                []byte
	visitors              map[string]*visitor
	day                   string
	today                 int
	now                   func() time.Time
}

type visitor struct {
	recent []time.Time // within the last 10 minutes
	day    string
	count  int
}

func newLimiter(per10Min, perDay, all int) *limiter {
	secret := make([]byte, 32)
	rand.Read(secret)
	return &limiter{per10Min: per10Min, perDay: perDay, all: all, secret: secret,
		visitors: map[string]*visitor{}, now: time.Now}
}

// allow records one request if it is within every limit. It returns why
// not otherwise, and how many the visitor has left today.
func (l *limiter) allow(ip string) (ok bool, why string, left int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now().UTC()
	day := now.Format("2006-01-02")
	if day != l.day { // new day: forget everyone
		l.day, l.today, l.visitors = day, 0, map[string]*visitor{}
	}

	mac := hmac.New(sha256.New, l.secret)
	mac.Write([]byte(ip))
	id := hex.EncodeToString(mac.Sum(nil))
	v := l.visitors[id]
	if v == nil {
		v = &visitor{day: day}
		l.visitors[id] = v
	}
	kept := v.recent[:0]
	for _, t := range v.recent {
		if now.Sub(t) < 10*time.Minute {
			kept = append(kept, t)
		}
	}
	v.recent = kept

	switch {
	case l.today >= l.all:
		return false, "The playground has reached today's limit for everyone. Please come back tomorrow.", 0
	case v.count >= l.perDay:
		return false, "You've used today's tries. Please come back tomorrow.", 0
	case len(v.recent) >= l.per10Min:
		return false, "That's a lot of tries in a short time. Please wait a few minutes.", l.perDay - v.count
	}
	v.recent = append(v.recent, now)
	v.count++
	l.today++
	return true, "", l.perDay - v.count
}

// clientIP is the visitor's address. Behind Caddy, the TCP peer is Caddy
// itself, so the address comes from X-Forwarded-For. Caddy replaces any
// value the visitor sent, and its own entry is the last one.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
