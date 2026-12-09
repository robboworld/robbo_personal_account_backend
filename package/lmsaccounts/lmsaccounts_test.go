package lmsaccounts

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/auth"
)

// fakeLMS answers /oauth2/access_token and the kids API; reply decides the kids API answer.
type fakeLMS struct {
	tokens   atomic.Int32
	last     map[string]interface{}
	lastAuth string
	reply    func(call int) (int, string)
	calls    int
}

func (f *fakeLMS) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth2/access_token":
			if r.FormValue("grant_type") != "client_credentials" || r.FormValue("client_id") != "lk-service" ||
				r.FormValue("client_secret") != "secret" || r.FormValue("token_type") != "jwt" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			n := f.tokens.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"access_token": "tok" + string(rune('0'+n)), "expires_in": 3600})
		case kidsPath:
			f.calls++
			f.lastAuth = r.Header.Get("Authorization")
			f.last = map[string]interface{}{}
			_ = json.NewDecoder(r.Body).Decode(&f.last)
			code, body := f.reply(f.calls)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			_, _ = w.Write([]byte(body))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

var kid = NewKid{Username: "k-abcdefghij", Email: "k-abcdefghij@kids.robbo.invalid", Name: "Маша"}

func TestCreateKidSendsKidAndReturnsID(t *testing.T) {
	f := &fakeLMS{reply: func(int) (int, string) { return http.StatusCreated, `{"id": 42, "username": "u", "email": "e"}` }}
	c := NewClient(f.server(t).URL+"/", "lk-service", "secret", http.DefaultClient)
	id, err := c.CreateKid(kid)
	if err != nil || id != 42 {
		t.Fatalf("CreateKid = %d, %v; want 42", id, err)
	}
	if f.lastAuth != "JWT tok1" {
		t.Fatalf("Authorization = %q", f.lastAuth)
	}
	want := map[string]interface{}{"username": kid.Username, "email": kid.Email, "name": kid.Name}
	if len(f.last) != len(want) {
		t.Fatalf("body = %v; want only %v", f.last, want)
	}
	for k, v := range want {
		if f.last[k] != v {
			t.Fatalf("body[%s] = %v, want %v", k, f.last[k], v)
		}
	}
	// The token is reused.
	if _, err := c.CreateKid(kid); err != nil {
		t.Fatal(err)
	}
	if f.tokens.Load() != 1 {
		t.Fatalf("tokens fetched = %d, want 1", f.tokens.Load())
	}
}

func TestCreateKidErrors(t *testing.T) {
	for _, tc := range []struct {
		code int
		body string
		want error
	}{
		{http.StatusConflict, `{"error": "username_exists"}`, auth.ErrUsernameAlreadyExist},
		{http.StatusConflict, `{"error": "email_exists"}`, auth.ErrEmailAlreadyExist},
	} {
		f := &fakeLMS{reply: func(int) (int, string) { return tc.code, tc.body }}
		c := NewClient(f.server(t).URL, "lk-service", "secret", http.DefaultClient)
		if _, err := c.CreateKid(kid); !errors.Is(err, tc.want) {
			t.Fatalf("%d %s: err = %v, want %v", tc.code, tc.body, err, tc.want)
		}
	}
	for _, code := range []int{http.StatusBadRequest, http.StatusInternalServerError} {
		f := &fakeLMS{reply: func(int) (int, string) { return code, `{"error": "invalid", "field": "name", "message": "x"}` }}
		c := NewClient(f.server(t).URL, "lk-service", "secret", http.DefaultClient)
		if _, err := c.CreateKid(kid); err == nil {
			t.Fatalf("HTTP %d: want an error", code)
		}
	}
}

func TestCreateKidRenewsTokenOnce(t *testing.T) {
	f := &fakeLMS{reply: func(call int) (int, string) {
		if call == 1 {
			return http.StatusUnauthorized, `{}`
		}
		return http.StatusCreated, `{"id": 9}`
	}}
	c := NewClient(f.server(t).URL, "lk-service", "secret", http.DefaultClient)
	id, err := c.CreateKid(kid)
	if err != nil || id != 9 || f.tokens.Load() != 2 || f.lastAuth != "JWT tok2" {
		t.Fatalf("id=%d err=%v tokens=%d auth=%q; want a new token and success", id, err, f.tokens.Load(), f.lastAuth)
	}
	f.reply = func(int) (int, string) { return http.StatusUnauthorized, `{}` }
	if _, err := c.CreateKid(kid); err == nil {
		t.Fatal("401 twice: want an error")
	}
}

func TestBadCredentialsAreAnError(t *testing.T) {
	f := &fakeLMS{reply: func(int) (int, string) { return http.StatusCreated, `{"id": 1}` }}
	c := NewClient(f.server(t).URL, "lk-service", "wrong", http.DefaultClient)
	if _, err := c.CreateKid(kid); err == nil || f.calls != 0 {
		t.Fatalf("err = %v, kids API calls = %d; want a token error and no call", err, f.calls)
	}
}
