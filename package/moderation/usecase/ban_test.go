package usecase

import (
	"errors"
	"testing"
	"time"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
	"gorm.io/gorm"
)

// fakeBans is an in-memory moderation.Gateway for UnbanUser tests.
type fakeBans struct {
	openBan    *models.UserBanCore
	openErr    error
	closeCalls int
}

func (f *fakeBans) CreateBan(ban *models.UserBanCore) (*models.UserBanCore, error) {
	return ban, nil
}

func (f *fakeBans) GetActiveBan(string) (*models.UserBanCore, error) {
	if f.openBan == nil {
		return nil, gorm.ErrRecordNotFound
	}
	return f.openBan, nil
}

func (f *fakeBans) GetOpenBan(string) (*models.UserBanCore, error) {
	if f.openErr != nil {
		return nil, f.openErr
	}
	if f.openBan == nil {
		return nil, gorm.ErrRecordNotFound
	}
	return f.openBan, nil
}

func (f *fakeBans) ListBanHistory(string, int) ([]*models.UserBanCore, error) { return nil, nil }

func (f *fakeBans) CloseBan(banID, unbannedBy, unbanReason string) (*models.UserBanCore, error) {
	f.closeCalls++
	closed := *f.openBan
	closed.UnbannedByLmsUserID = &unbannedBy
	closed.UnbanReason = &unbanReason
	return &closed, nil
}

func (f *fakeBans) ListExpiredActiveBans(time.Time, int) ([]*models.UserBanCore, error) {
	return nil, nil
}

func (f *fakeBans) ActiveBannedUserIDs([]string) (map[string]bool, error) { return nil, nil }

// fakeWriter records LMS is_active writes.
type fakeWriter struct {
	opens   int
	actives []bool
}

func (w *fakeWriter) SetUserActive(_ int64, active bool) error {
	w.actives = append(w.actives, active)
	return nil
}

func (w *fakeWriter) Close() error { return nil }

func newTestUseCase(bans *fakeBans, w *fakeWriter) *BanUseCaseImpl {
	return &BanUseCaseImpl{
		bans: bans,
		openWriter: func() (lmsActiveWriter, error) {
			w.opens++
			return w, nil
		},
	}
}

// Unconfirmed-email accounts have is_active=0 in Open edX without any LK ban;
// unban must not flip them to active.
func TestUnbanUser_NoOpenBan_DoesNotTouchLMS(t *testing.T) {
	bans := &fakeBans{}
	w := &fakeWriter{}
	uc := newTestUseCase(bans, w)

	ban, err := uc.UnbanUser("1", "42", "oops")
	if !errors.Is(err, ErrNotBanned) {
		t.Fatalf("err = %v, want ErrNotBanned", err)
	}
	if ban != nil {
		t.Fatalf("ban = %+v, want nil", ban)
	}
	if w.opens != 0 || len(w.actives) != 0 {
		t.Fatalf("LMS writer used: opens=%d writes=%v, want none", w.opens, w.actives)
	}
	if bans.closeCalls != 0 {
		t.Fatalf("CloseBan called %d times, want 0", bans.closeCalls)
	}
}

func TestUnbanUser_GatewayError_IsReturnedAndDoesNotTouchLMS(t *testing.T) {
	dbErr := errors.New("pg down")
	bans := &fakeBans{openErr: dbErr}
	w := &fakeWriter{}
	uc := newTestUseCase(bans, w)

	_, err := uc.UnbanUser("1", "42", "")
	if !errors.Is(err, dbErr) {
		t.Fatalf("err = %v, want %v", err, dbErr)
	}
	if w.opens != 0 || len(w.actives) != 0 {
		t.Fatalf("LMS writer used: opens=%d writes=%v, want none", w.opens, w.actives)
	}
}

func TestUnbanUser_OpenBan_ActivatesAndCloses(t *testing.T) {
	bans := &fakeBans{openBan: &models.UserBanCore{ID: "b1", LmsUserID: "42"}}
	w := &fakeWriter{}
	uc := newTestUseCase(bans, w)

	ban, err := uc.UnbanUser("1", "42", "appeal")
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if ban == nil {
		t.Fatal("ban = nil, want closed ban")
	}
	if len(w.actives) != 1 || !w.actives[0] {
		t.Fatalf("LMS writes = %v, want [true]", w.actives)
	}
	if bans.closeCalls != 1 {
		t.Fatalf("CloseBan called %d times, want 1", bans.closeCalls)
	}
}
