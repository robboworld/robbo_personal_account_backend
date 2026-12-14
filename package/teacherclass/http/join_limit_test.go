package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/teacherclass"
)

// previewUC knows one class code.
type previewUC struct{ teacherclass.UseCase }

func (previewUC) PreviewJoin(code string) (*teacherclass.JoinPreviewDTO, error) {
	if code == "GOOD-01" {
		return &teacherclass.JoinPreviewDTO{DisplayName: "5А"}, nil
	}
	return nil, teacherclass.ErrNotFound
}

func TestJoinPreviewLimitsWrongCodesPerIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prev := joinMissLimiter
	joinMissLimiter = newKeyedLimiter(3, time.Minute)
	t.Cleanup(func() { joinMissLimiter = prev })

	router := gin.New()
	h := &Handler{uc: previewUC{}}
	router.GET("/api/join/preview", h.PreviewJoin)
	get := func(code, ip string) int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/join/preview?code="+code, nil)
		r.RemoteAddr = ip + ":1234"
		router.ServeHTTP(w, r)
		return w.Code
	}

	// A class joining from one address: right codes never use up the budget.
	for i := 0; i < 10; i++ {
		if code := get("GOOD-01", "10.0.0.1"); code != http.StatusOK {
			t.Fatalf("right code #%d: %d", i, code)
		}
	}
	for i := 0; i < 3; i++ {
		if code := get("BAD-0"+string(rune('0'+i)), "10.0.0.1"); code != http.StatusNotFound {
			t.Fatalf("miss #%d: %d", i, code)
		}
	}
	if code := get("BAD-09", "10.0.0.1"); code != http.StatusTooManyRequests {
		t.Fatalf("after the misses: %d, want 429", code)
	}
	if code := get("GOOD-01", "10.0.0.1"); code != http.StatusTooManyRequests {
		t.Fatalf("a blocked address stays blocked for the window: %d", code)
	}
	if code := get("GOOD-01", "10.0.0.2"); code != http.StatusOK {
		t.Fatalf("another address: %d", code)
	}
}
