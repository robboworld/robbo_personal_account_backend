package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHealthMux(t *testing.T) {
	appHit := false
	app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { appHit = true })
	down := errors.New("dial tcp: connection refused")
	h := healthMux(app, []readinessCheck{
		{name: "licensing_db", ping: func(context.Context) error { return nil }},
		{name: "lms_mysql", ping: func(context.Context) error { return down }},
	})

	serve := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}

	if w := serve("/healthz"); w.Code != http.StatusOK {
		t.Fatalf("/healthz status=%d", w.Code)
	}
	w := serve("/readyz")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz status=%d want 503", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"lms_mysql":"error"`) || !strings.Contains(body, `"licensing_db":"ok"`) {
		t.Fatalf("unexpected body %s", body)
	}
	if strings.Contains(body, "refused") {
		t.Fatalf("error details leaked: %s", body)
	}
	if serve("/query"); !appHit {
		t.Fatal("other paths must reach the app handler")
	}
}

// One hung dependency must not turn the others into "error": each check has its own
// timeout and they run in parallel, so /readyz answers in about one timeout.
func TestReadyzSlowCheckDoesNotFailOthers(t *testing.T) {
	prev := readinessTimeout
	readinessTimeout = 100 * time.Millisecond
	t.Cleanup(func() { readinessTimeout = prev })

	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	ok := func(context.Context) error { return nil }
	// Respects its context like a real driver would.
	slowCtx := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	// Ignores its context entirely: must still be cut off.
	hung := func(context.Context) error { <-release; return nil }
	// Takes most of the budget but succeeds; would fail with a shared deadline.
	late := func(context.Context) error { time.Sleep(70 * time.Millisecond); return nil }

	h := healthMux(http.NotFoundHandler(), []readinessCheck{
		{name: "lms_mysql", ping: slowCtx},
		{name: "legacy", ping: hung},
		{name: "licensing_db", ping: ok},
		{name: "clamd", ping: late},
	})

	start := time.Now()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	elapsed := time.Since(start)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d want 503", w.Code)
	}
	var got map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("body %q: %v", w.Body.String(), err)
	}
	want := map[string]string{"lms_mysql": "error", "legacy": "error", "licensing_db": "ok", "clamd": "ok"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s=%q want %q (body %v)", k, got[k], v, got)
		}
	}
	// Sequential checks would take ≥ 270ms here; parallel ones ≈ one timeout.
	if elapsed > time.Second/4 {
		t.Errorf("readyz took %v, checks are not parallel or not bounded", elapsed)
	}
}
