package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Whether or not the app was built, every answer carries the security
// headers that protect the admin token.
func TestSecurityHeaders(t *testing.T) {
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w, httptest.NewRequest("GET", "/ui/", nil))

	csp := w.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "script-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q is missing %q", csp, want)
		}
	}
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Errorf("CSP allows inline or eval code: %q", csp)
	}
	if w.Header().Get("X-Frame-Options") != "DENY" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers = %v", w.Header())
	}
}

// A built app serves index.html; an unbuilt one says how to build it
// instead of a blank page.
func TestIndex(t *testing.T) {
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w, httptest.NewRequest("GET", "/ui/", nil))

	switch w.Code {
	case http.StatusOK:
		if !strings.Contains(w.Body.String(), `<div id="root">`) {
			t.Errorf("index.html not served: %s", w.Body)
		}
		if w.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("index.html Cache-Control = %q, want no-cache", w.Header().Get("Cache-Control"))
		}
	case http.StatusServiceUnavailable:
		if !strings.Contains(w.Body.String(), "npm run build") {
			t.Errorf("unbuilt message = %q", w.Body)
		}
	default:
		t.Fatalf("status = %d", w.Code)
	}
}
