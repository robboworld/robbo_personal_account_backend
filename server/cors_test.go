package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCorsOriginAllowed_defaults(t *testing.T) {
	t.Setenv("CORS_ALLOW_PRIVATE_NETWORK", "false")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	if !corsOriginAllowed("http://localhost:3030") {
		t.Fatal("expected localhost:3030 to be allowed")
	}
	if corsOriginAllowed("http://192.168.1.10:3030") {
		t.Fatal("private IP should be blocked without CORS_ALLOW_PRIVATE_NETWORK")
	}
}

func TestCorsOriginAllowed_privateNetwork(t *testing.T) {
	t.Setenv("CORS_ALLOW_PRIVATE_NETWORK", "true")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	if !corsOriginAllowed("http://192.168.88.67:3030") {
		t.Fatal("expected LAN frontend origin to be allowed")
	}
	if !corsOriginAllowed("http://192.168.88.67:5001") {
		t.Fatal("expected LAN scratch player origin to be allowed")
	}
	if corsOriginAllowed("http://192.168.88.67:8080") {
		t.Fatal("backend port should not be allowed as frontend origin")
	}
	if corsOriginAllowed("http://evil.example.com:3030") {
		t.Fatal("public host should not be allowed")
	}
}

func TestCorsOriginAllowed_extraOrigins(t *testing.T) {
	t.Setenv("CORS_ALLOW_PRIVATE_NETWORK", "false")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://lk.example.com, https://staging.example.com")

	if !corsOriginAllowed("https://lk.example.com") {
		t.Fatal("expected explicit origin from CORS_ALLOWED_ORIGINS")
	}
}

func TestCorsOriginAllowed_scratchGuiOrigins(t *testing.T) {
	t.Setenv("CORS_ALLOW_PRIVATE_NETWORK", "false")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	for _, origin := range []string{
		"https://scratch.example.com",
		"http://scratch.example.com",
		"https://scratch-gui.robbo.world",
	} {
		if !corsOriginAllowed(origin) {
			t.Fatalf("expected scratch iframe origin %q to be allowed", origin)
		}
	}
}

func TestCORSPreflightAllowsPatch(t *testing.T) {
	t.Setenv("CORS_ALLOW_PRIVATE_NETWORK", "false")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	h := newCORS().Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	req := httptest.NewRequest(http.MethodOptions, "/api/teacher/classes/1", nil)
	req.Header.Set("Origin", "http://localhost:3030")
	req.Header.Set("Access-Control-Request-Method", http.MethodPatch)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3030" {
		t.Fatalf("Access-Control-Allow-Origin=%q want http://localhost:3030", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, http.MethodPatch) {
		t.Fatalf("Access-Control-Allow-Methods=%q want PATCH", got)
	}
}

func TestCORSPreflightIsCacheable(t *testing.T) {
	t.Setenv("CORS_ALLOW_PRIVATE_NETWORK", "false")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	h := newCORS().Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	req := httptest.NewRequest(http.MethodOptions, "/api/notifications/unread-count", nil)
	req.Header.Set("Origin", "http://localhost:3030")
	req.Header.Set("Access-Control-Request-Method", http.MethodGet)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if got := w.Header().Get("Access-Control-Max-Age"); got != "600" {
		t.Fatalf("Access-Control-Max-Age=%q want 600", got)
	}
}

// Production turns the built-in dev list off: only CORS_ALLOWED_ORIGINS is trusted.
func TestCorsOriginAllowed_devOriginsOff(t *testing.T) {
	t.Setenv("CORS_ALLOW_PRIVATE_NETWORK", "false")
	t.Setenv("CORS_DEV_ORIGINS", "false")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://lk.example.com")

	for _, origin := range []string{"http://localhost:3030", "http://127.0.0.1:5001", "https://scratch-gui.robbo.world"} {
		if corsOriginAllowed(origin) {
			t.Errorf("%q allowed with CORS_DEV_ORIGINS=false", origin)
		}
	}
	if !corsOriginAllowed("https://lk.example.com") {
		t.Fatal("the configured origin must stay allowed")
	}
}

// A plain-http host is open to anyone on the network path: never trusted with credentials.
func TestCorsOriginAllowed_noPlainHTTPScratchGui(t *testing.T) {
	t.Setenv("CORS_ALLOW_PRIVATE_NETWORK", "false")
	t.Setenv("CORS_DEV_ORIGINS", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	if corsOriginAllowed("http://scratch-gui.robbo.world") {
		t.Fatal("http://scratch-gui.robbo.world is allowed")
	}
}
