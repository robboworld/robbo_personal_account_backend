package auth

import (
	"testing"
	"time"
)

func TestLoginLockedAfterWrongPasswords(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	prev := loginFails
	loginFails = &loginFailures{fails: map[string][]time.Time{}, now: func() time.Time { return now }}
	t.Cleanup(func() { loginFails = prev })

	for i := 0; i < loginFailLimit; i++ {
		if LoginLocked("Anya@Example.com") {
			t.Fatalf("locked after %d failures", i)
		}
		LoginFailed(" anya@example.com ")
	}
	if !LoginLocked("anya@example.com") {
		t.Fatal("not locked after the limit")
	}
	if LoginLocked("petya@example.com") {
		t.Fatal("another login is locked too")
	}
	now = now.Add(loginFailWindow + time.Second)
	if LoginLocked("anya@example.com") {
		t.Fatal("still locked after the window")
	}

	for i := 0; i < loginFailLimit-1; i++ {
		LoginFailed("anya@example.com")
	}
	LoginSucceeded("anya@example.com")
	LoginFailed("anya@example.com")
	if LoginLocked("anya@example.com") {
		t.Fatal("a successful sign-in must clear the count")
	}
}
