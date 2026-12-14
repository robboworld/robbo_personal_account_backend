package usecase

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/teacherclass"
	"gorm.io/gorm"
)

// invitationGateway adds class_member_invitations in memory to the ЛК-class gateway.
type invitationGateway struct {
	*localGateway
	rows []*models.ClassMemberInvitationDB
	seq  int
}

func newInvitationGateway() *invitationGateway {
	return &invitationGateway{localGateway: newLocalGateway()}
}

func (g *invitationGateway) CreateMemberInvitation(row *models.ClassMemberInvitationDB, notBefore time.Time) (bool, error) {
	for _, r := range g.rows {
		if r.ClassID == row.ClassID && r.Email == row.Email && r.Status == models.InvitationPending {
			if r.CreatedAt.Before(notBefore) {
				r.Status = models.InvitationExpired
				continue
			}
			return false, nil
		}
	}
	g.seq++
	row.ID = fmt.Sprintf("00000000-0000-4000-8000-%012d", g.seq)
	cp := *row
	g.rows = append(g.rows, &cp)
	return true, nil
}

func (g *invitationGateway) ListClassMemberInvitations(classID string, notBefore time.Time) ([]models.ClassMemberInvitationDB, error) {
	var out []models.ClassMemberInvitationDB
	for _, r := range g.rows {
		if r.ClassID == classID && r.Status == models.InvitationPending && !r.CreatedAt.Before(notBefore) {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (g *invitationGateway) ListMemberInvitationsByEmail(email string, notBefore time.Time) ([]models.ClassMemberInvitationDB, error) {
	var out []models.ClassMemberInvitationDB
	for _, r := range g.rows {
		if r.Email == email && r.Status == models.InvitationPending && !r.CreatedAt.Before(notBefore) {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (g *invitationGateway) GetMemberInvitation(id string) (*models.ClassMemberInvitationDB, error) {
	for _, r := range g.rows {
		if r.ID == id {
			cp := *r
			return &cp, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (g *invitationGateway) CloseMemberInvitation(id, status, by string, at time.Time) (bool, error) {
	for _, r := range g.rows {
		if r.ID == id && r.Status == models.InvitationPending {
			r.Status, r.RespondedAt, r.RespondedBy = status, &at, &by
			return true, nil
		}
	}
	return false, nil
}

func (g *invitationGateway) DeclinedMemberInvitationSince(classID, email string, since time.Time) (bool, error) {
	for _, r := range g.rows {
		if r.ClassID == classID && r.Email == email && r.Status == models.InvitationDeclined &&
			r.RespondedAt != nil && !r.RespondedAt.Before(since) {
			return true, nil
		}
	}
	return false, nil
}

func (g *invitationGateway) CountMemberInvitationsSince(teacherID string, since time.Time) (int64, error) {
	var n int64
	for _, r := range g.rows {
		if r.InvitedBy == teacherID && !r.CreatedAt.Before(since) {
			n++
		}
	}
	return n, nil
}

// withLMSUsers stands in for LMS MySQL: email → user id and back.
func withLMSUsers(t *testing.T, users map[string]string) {
	t.Helper()
	prevID, prevEmail := lmsUserIDByEmail, lmsUserEmail
	lmsUserIDByEmail = func(email string) (string, error) { return users[email], nil }
	lmsUserEmail = func(userID string) (string, error) {
		for email, id := range users {
			if id == userID {
				return email, nil
			}
		}
		return "", nil
	}
	t.Cleanup(func() { lmsUserIDByEmail, lmsUserEmail = prevID, prevEmail })
}

func newInvitationClass(t *testing.T) (*UseCaseImpl, *invitationGateway, *leaveNotifier, string) {
	t.Helper()
	withoutLMSNames(t)
	gw := newInvitationGateway()
	notify := &leaveNotifier{}
	uc := &UseCaseImpl{gw: gw, notify: notify}
	dto, err := uc.CreateClass("10", models.Teacher, teacherclass.CreateClassInput{DisplayName: "Кружок"})
	if err != nil {
		t.Fatal(err)
	}
	return uc, gw, notify, dto.ID
}

func TestInviteAddsNobodyAndAnswersAlike(t *testing.T) {
	withLMSUsers(t, map[string]string{"anya@example.com": "797"})
	uc, gw, notify, classID := newInvitationClass(t)

	invited, invalid, err := uc.InviteMembersByEmail("10", models.Teacher, classID,
		[]string{" Anya@Example.com ", "nobody@example.com", "not-an-email", "anya@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	// An account and no account count the same: the teacher learns nothing about either.
	if invited != 2 || len(invalid) != 1 || invalid[0] != "not-an-email" {
		t.Fatalf("invited=%d invalid=%v", invited, invalid)
	}
	if len(gw.members[classID]) != 0 {
		t.Fatalf("roster = %v, an invitation must add nobody", gw.members[classID])
	}
	list, err := uc.ListMemberInvitations("10", models.Teacher, classID)
	if err != nil || len(list) != 2 {
		t.Fatalf("pending = %+v, %v", list, err)
	}
	if len(notify.sent) != 1 || notify.sent[0].RecipientUserID != "797" || notify.sent[0].Kind != "class_invitation" {
		t.Fatalf("notifications = %+v", notify.sent)
	}
	// Inviting again neither duplicates the row nor the notification.
	if _, _, err := uc.InviteMembersByEmail("10", models.Teacher, classID, []string{"anya@example.com"}); err != nil {
		t.Fatal(err)
	}
	if len(gw.rows) != 2 || len(notify.sent) != 1 {
		t.Fatalf("rows=%d notifications=%d after a repeat", len(gw.rows), len(notify.sent))
	}
}

func TestOnlyTeachersOfTheClassInvite(t *testing.T) {
	withLMSUsers(t, nil)
	uc, _, _, classID := newInvitationClass(t)
	if _, _, err := uc.InviteMembersByEmail("11", models.Teacher, classID, []string{"a@example.com"}); !errors.Is(err, teacherclass.ErrForbidden) {
		t.Fatalf("other teacher err = %v, want ErrForbidden", err)
	}
	if _, err := uc.ListMemberInvitations("11", models.Teacher, classID); !errors.Is(err, teacherclass.ErrForbidden) {
		t.Fatalf("other teacher list err = %v, want ErrForbidden", err)
	}
}

func TestAcceptJoinsTheClass(t *testing.T) {
	withLMSUsers(t, map[string]string{"anya@example.com": "797", "petya@example.com": "798"})
	uc, gw, _, classID := newInvitationClass(t)
	if _, _, err := uc.InviteMembersByEmail("10", models.Teacher, classID, []string{"anya@example.com"}); err != nil {
		t.Fatal(err)
	}
	mine, err := uc.ListStudentInvitations("797")
	if err != nil || len(mine) != 1 || mine[0].ClassID != classID || mine[0].ClassName != "Кружок" {
		t.Fatalf("student invitations = %+v, %v", mine, err)
	}
	if others, _ := uc.ListStudentInvitations("798"); len(others) != 0 {
		t.Fatalf("someone else sees %+v", others)
	}
	// Someone else's invitation is not theirs to accept, nor to decline.
	if _, err := uc.AcceptInvitation("798", mine[0].ID); !errors.Is(err, teacherclass.ErrNotFound) {
		t.Fatalf("stranger accept err = %v, want ErrNotFound", err)
	}
	if err := uc.DeclineInvitation("798", mine[0].ID); !errors.Is(err, teacherclass.ErrNotFound) {
		t.Fatalf("stranger decline err = %v, want ErrNotFound", err)
	}
	if gw.members[classID]["798"] {
		t.Fatal("stranger joined")
	}

	if _, err := uc.AcceptInvitation("797", mine[0].ID); err != nil {
		t.Fatal(err)
	}
	if !gw.members[classID]["797"] {
		t.Fatal("accepted student is not on the roster")
	}
	if gw.rows[0].Status != models.InvitationAccepted {
		t.Fatalf("status = %s", gw.rows[0].Status)
	}
	if _, err := uc.AcceptInvitation("797", mine[0].ID); !errors.Is(err, teacherclass.ErrNotFound) {
		t.Fatalf("second accept err = %v, want ErrNotFound", err)
	}
	if left, _ := uc.ListMemberInvitations("10", models.Teacher, classID); len(left) != 0 {
		t.Fatalf("teacher still sees %+v", left)
	}
}

func TestDeclinePausesInvitations(t *testing.T) {
	withLMSUsers(t, map[string]string{"anya@example.com": "797"})
	uc, gw, notify, classID := newInvitationClass(t)
	if _, _, err := uc.InviteMembersByEmail("10", models.Teacher, classID, []string{"anya@example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := uc.DeclineInvitation("797", gw.rows[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(gw.members[classID]) != 0 {
		t.Fatal("declined student joined")
	}
	invited, _, err := uc.InviteMembersByEmail("10", models.Teacher, classID, []string{"anya@example.com"})
	if err != nil || invited != 1 {
		t.Fatalf("invited=%d err=%v: the answer stays the same", invited, err)
	}
	if len(gw.rows) != 1 || len(notify.sent) != 1 {
		t.Fatalf("rows=%d notifications=%d: a decline must not be followed by a new invitation", len(gw.rows), len(notify.sent))
	}
}

func TestTeacherCancelsInvitation(t *testing.T) {
	withLMSUsers(t, map[string]string{"anya@example.com": "797"})
	uc, gw, _, classID := newInvitationClass(t)
	if _, _, err := uc.InviteMembersByEmail("10", models.Teacher, classID, []string{"anya@example.com"}); err != nil {
		t.Fatal(err)
	}
	id := gw.rows[0].ID
	if err := uc.CancelMemberInvitation("11", models.Teacher, classID, id); !errors.Is(err, teacherclass.ErrForbidden) {
		t.Fatalf("other teacher cancel err = %v", err)
	}
	if err := uc.CancelMemberInvitation("10", models.Teacher, classID, id); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.AcceptInvitation("797", id); !errors.Is(err, teacherclass.ErrNotFound) {
		t.Fatalf("accept after cancel err = %v, want ErrNotFound", err)
	}
	if err := uc.CancelMemberInvitation("10", models.Teacher, classID, "not-a-uuid"); !errors.Is(err, teacherclass.ErrNotFound) {
		t.Fatalf("bad id err = %v, want ErrNotFound", err)
	}
}

func TestExpiredInvitationCannotBeAccepted(t *testing.T) {
	withLMSUsers(t, map[string]string{"anya@example.com": "797"})
	uc, gw, _, classID := newInvitationClass(t)
	if _, _, err := uc.InviteMembersByEmail("10", models.Teacher, classID, []string{"anya@example.com"}); err != nil {
		t.Fatal(err)
	}
	gw.rows[0].CreatedAt = time.Now().UTC().Add(-memberInvitationTTL() - time.Hour)
	if mine, _ := uc.ListStudentInvitations("797"); len(mine) != 0 {
		t.Fatalf("expired invitation listed: %+v", mine)
	}
	if _, err := uc.AcceptInvitation("797", gw.rows[0].ID); !errors.Is(err, teacherclass.ErrNotFound) {
		t.Fatalf("expired accept err = %v, want ErrNotFound", err)
	}
	// Inviting again replaces the stale one.
	if _, _, err := uc.InviteMembersByEmail("10", models.Teacher, classID, []string{"anya@example.com"}); err != nil {
		t.Fatal(err)
	}
	if len(gw.rows) != 2 || gw.rows[0].Status != models.InvitationExpired {
		t.Fatalf("rows = %d, first status %s", len(gw.rows), gw.rows[0].Status)
	}
}

func TestInvitationDailyLimit(t *testing.T) {
	withLMSUsers(t, nil)
	uc, gw, _, classID := newInvitationClass(t)
	for i := 0; i < int(memberInvitationsPerDay()); i++ {
		gw.rows = append(gw.rows, &models.ClassMemberInvitationDB{InvitedBy: "10", CreatedAt: time.Now().UTC(), Status: models.InvitationCancelled})
	}
	if _, _, err := uc.InviteMembersByEmail("10", models.Teacher, classID, []string{"a@example.com"}); !errors.Is(err, teacherclass.ErrTooManyInvitations) {
		t.Fatalf("err = %v, want ErrTooManyInvitations", err)
	}
	many := make([]string, maxInvitationEmails+1)
	for i := range many {
		many[i] = fmt.Sprintf("s%d@example.com", i)
	}
	if _, _, err := uc.InviteMembersByEmail("10", models.Teacher, classID, many); !errors.Is(err, teacherclass.ErrBadRequest) {
		t.Fatalf("oversized request err = %v, want ErrBadRequest", err)
	}
}

func TestNormalizeInvitationEmail(t *testing.T) {
	cases := map[string]string{
		" Anya@Example.COM ":       "anya@example.com",
		"Anya <anya@example.com>":  "",
		"anya@example.com, b@c.de": "",
		"no-at-sign":               "",
		"":                         "",
	}
	for in, want := range cases {
		if got := normalizeInvitationEmail(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}
