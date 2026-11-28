package server

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"
)

// pinger is implemented by dependencies /readyz checks (licensing Postgres, LMS MySQL).
type pinger interface {
	Ping(ctx context.Context) error
}

type readinessCheck struct {
	name string
	ping func(ctx context.Context) error
}

// readinessTimeout bounds each check separately: one hung dependency must not eat the
// budget of the others and make them report errors too. A var so tests can shorten it.
var readinessTimeout = 2 * time.Second

// healthMux answers /healthz (process is up) and /readyz (dependencies reachable) before
// the gin router: probes skip auth, CSRF and rate limiting and stay out of the request log.
func healthMux(next http.Handler, checks []readinessCheck) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeHealth(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		errs := runReadinessChecks(r.Context(), checks, readinessTimeout)
		status := http.StatusOK
		result := make(map[string]string, len(checks))
		for i, check := range checks {
			if err := errs[i]; err != nil {
				// Details go to the log only: the endpoint is reachable without auth.
				log.Printf("readyz: %s: %v", check.name, err)
				result[check.name] = "error"
				status = http.StatusServiceUnavailable
				continue
			}
			result[check.name] = "ok"
		}
		writeHealth(w, status, result)
	})
	mux.Handle("/", next)
	return mux
}

// runReadinessChecks runs all checks in parallel, each with its own timeout, and returns
// their errors in the order of checks. A ping that ignores its context is abandoned after
// the timeout (its goroutine finishes on its own), so /readyz still answers in time.
func runReadinessChecks(parent context.Context, checks []readinessCheck, timeout time.Duration) []error {
	errs := make([]error, len(checks))
	var wg sync.WaitGroup
	for i, check := range checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(parent, timeout)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- check.ping(ctx) }()
			select {
			case errs[i] = <-done:
			case <-ctx.Done():
				errs[i] = ctx.Err()
			}
		}()
	}
	wg.Wait()
	return errs
}

func writeHealth(w http.ResponseWriter, status int, body map[string]string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
