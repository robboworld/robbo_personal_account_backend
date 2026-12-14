package auth

import (
	"errors"
	"strings"
	"sync"
	"time"
)

// ErrTooManyLoginAttempts: the login had too many wrong passwords lately. The text is the API
// code the ЛК shows as "too many attempts".
var ErrTooManyLoginAttempts = errors.New("too_many_attempts")

// Wrong passwords per login, over every password check (REST, GraphQL SingIn, OIDC password
// fallback). The per-IP budget (server/ratelimit.go) does not stop guessing one account from
// many addresses; this does. Any login string counts, known or not, so a lock says nothing about
// whether the account exists. The price: someone can lock a known login for the window; the LMS
// sign-in (SSO) is not affected.
const (
	loginFailLimit  = 10
	loginFailWindow = 15 * time.Minute
)

type loginFailures struct {
	mu        sync.Mutex
	fails     map[string][]time.Time
	lastSweep time.Time
	now       func() time.Time
}

var loginFails = &loginFailures{fails: map[string][]time.Time{}, now: time.Now}

func loginKey(login string) string {
	return strings.ToLower(strings.TrimSpace(login))
}

// recent drops failures older than the window; caller holds mu.
func (l *loginFailures) recent(key string, now time.Time) []time.Time {
	cutoff := now.Add(-loginFailWindow)
	if now.Sub(l.lastSweep) > loginFailWindow {
		for k, ts := range l.fails {
			if len(ts) == 0 || !ts[len(ts)-1].After(cutoff) {
				delete(l.fails, k)
			}
		}
		l.lastSweep = now
	}
	kept := l.fails[key][:0]
	for _, t := range l.fails[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.fails, key)
		return nil
	}
	l.fails[key] = kept
	return kept
}

// LoginLocked: the login used up its wrong passwords; check it before the password.
func LoginLocked(login string) bool {
	key := loginKey(login)
	if key == "" {
		return false
	}
	loginFails.mu.Lock()
	defer loginFails.mu.Unlock()
	return len(loginFails.recent(key, loginFails.now())) >= loginFailLimit
}

// LoginFailed counts a wrong password (or an unknown login).
func LoginFailed(login string) {
	key := loginKey(login)
	if key == "" {
		return
	}
	loginFails.mu.Lock()
	defer loginFails.mu.Unlock()
	now := loginFails.now()
	loginFails.fails[key] = append(loginFails.recent(key, now), now)
}

// LoginSucceeded clears the login's count: the owner is back in.
func LoginSucceeded(login string) {
	key := loginKey(login)
	loginFails.mu.Lock()
	defer loginFails.mu.Unlock()
	delete(loginFails.fails, key)
}
