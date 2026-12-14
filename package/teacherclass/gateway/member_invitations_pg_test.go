//go:build integration

// Runs against a projects database with the full schema (init scripts):
//
//	TEACHERCLASS_TEST_DSN="host=... dbname=..." go test -tags integration ./package/teacherclass/gateway/
package gateway

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
)

func TestMemberInvitationsPG(t *testing.T) {
	g, db := fileTestGateway(t)
	classID := uuid.NewString()
	if err := db.Exec(`INSERT INTO class_invites (id, edx_course_id, edx_cohort_id, owner_teacher_id, display_name, invite_code, invite_slug, is_active, lms_linked)
		VALUES (?, '', ?, '10', 'Кружок', ?, ?, true, false)`, classID, "lk:"+classID, uuid.NewString()[:6], uuid.NewString()).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM class_invites WHERE id = ?`, classID) })

	now := time.Now().UTC()
	ttl := now.Add(-30 * 24 * time.Hour)
	row := &models.ClassMemberInvitationDB{ClassID: classID, Email: "anya@example.com", InvitedBy: "10", CreatedAt: now, Status: models.InvitationPending}
	created, err := g.CreateMemberInvitation(row, ttl)
	if err != nil || !created || row.ID == "" {
		t.Fatalf("create = %v, %v, id %q", created, err, row.ID)
	}
	again := &models.ClassMemberInvitationDB{ClassID: classID, Email: "anya@example.com", InvitedBy: "10", CreatedAt: now, Status: models.InvitationPending}
	if created, err := g.CreateMemberInvitation(again, ttl); err != nil || created {
		t.Fatalf("second pending row: created=%v err=%v", created, err)
	}
	if list, err := g.ListMemberInvitationsByEmail("anya@example.com", ttl); err != nil || len(list) != 1 {
		t.Fatalf("by email = %+v, %v", list, err)
	}
	if n, err := g.CountMemberInvitationsSince("10", now.Add(-time.Hour)); err != nil || n != 1 {
		t.Fatalf("count = %d, %v", n, err)
	}
	// Not normalized: the schema refuses it.
	bad := &models.ClassMemberInvitationDB{ClassID: classID, Email: " Anya@Example.com", InvitedBy: "10", CreatedAt: now, Status: models.InvitationPending}
	if _, err := g.CreateMemberInvitation(bad, ttl); err == nil {
		t.Fatal("an email in mixed case was stored")
	}

	if ok, err := g.CloseMemberInvitation(row.ID, models.InvitationDeclined, "797", now); err != nil || !ok {
		t.Fatalf("decline = %v, %v", ok, err)
	}
	if ok, _ := g.CloseMemberInvitation(row.ID, models.InvitationAccepted, "797", now); ok {
		t.Fatal("a closed invitation was answered again")
	}
	if declined, err := g.DeclinedMemberInvitationSince(classID, "anya@example.com", now.Add(-time.Minute)); err != nil || !declined {
		t.Fatalf("declined = %v, %v", declined, err)
	}

	// A stale pending one is expired by the next invitation of the same email.
	stale := &models.ClassMemberInvitationDB{ClassID: classID, Email: "petya@example.com", InvitedBy: "10", CreatedAt: now.Add(-40 * 24 * time.Hour), Status: models.InvitationPending}
	if _, err := g.CreateMemberInvitation(stale, ttl); err != nil {
		t.Fatal(err)
	}
	fresh := &models.ClassMemberInvitationDB{ClassID: classID, Email: "petya@example.com", InvitedBy: "10", CreatedAt: now, Status: models.InvitationPending}
	if created, err := g.CreateMemberInvitation(fresh, ttl); err != nil || !created {
		t.Fatalf("fresh after stale: created=%v err=%v", created, err)
	}
	got, err := g.GetMemberInvitation(stale.ID)
	if err != nil || got.Status != models.InvitationExpired {
		t.Fatalf("stale = %+v, %v", got, err)
	}
	if list, _ := g.ListClassMemberInvitations(classID, ttl); len(list) != 1 || list[0].ID != fresh.ID {
		t.Fatalf("class pending = %+v", list)
	}
}
