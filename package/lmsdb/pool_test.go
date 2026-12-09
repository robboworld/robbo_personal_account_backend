package lmsdb

import (
	"context"
	"net"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/spf13/viper"
)

// silentMySQL accepts TCP connections and never sends the MySQL handshake: a hung server.
func silentMySQL(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			c.Close()
		}
	})
	return ln.Addr().String()
}

// A hung LMS MySQL must not keep /readyz probe goroutines alive past their deadline: Ping
// returns at ctx's deadline (the DSN timeouts are far longer), parallel probes do not queue
// behind each other on the pool mutex, and nothing is left running once they return.
func TestPingReturnsAtContextDeadlineWhenMySQLHangs(t *testing.T) {
	addr := silentMySQL(t)
	viper.Set("lmsMysql.dsn", "u:p@tcp("+addr+")/openedx?timeout=30s&readTimeout=30s&writeTimeout=30s")
	t.Cleanup(func() { viper.Set("lmsMysql.dsn", "") })

	before := runtime.NumGoroutine()
	const probes = 3
	start := time.Now()
	var wg sync.WaitGroup
	errs := make([]error, probes)
	for i := range probes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			errs[i] = Ping(ctx)
		}()
	}
	wg.Wait()
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("%d parallel pings took %v, want each to stop at its 200ms deadline", probes, took)
	}
	for i, err := range errs {
		if err == nil {
			t.Fatalf("ping %d: nil error against a hung server", i)
		}
	}
	poolsMu.Lock()
	cached := len(pools)
	poolsMu.Unlock()
	if cached != 0 {
		t.Fatalf("%d pools cached after failed pings, want none", cached)
	}

	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before {
		buf := make([]byte, 1<<16)
		t.Fatalf("goroutines: %d before, %d after the pings returned\n%s", before, n, buf[:runtime.Stack(buf, true)])
	}
}
