package usecase

import (
	"errors"
	"fmt"
	"log"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/lmsdb"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/teacherclass"
	"github.com/spf13/viper"
	"gorm.io/gorm"
)

// Adding a student by email is an invitation. Before, the class took anyone with an LMS account
// on the teacher's word, enrolled them on the course and showed the teacher their profile; and
// the answer told the teacher which emails had an account. Now the student decides, and the
// teacher sees only the emails they typed until a student accepts.

const (
	defaultMemberInvitationDays        = 30
	defaultMemberInvitationDeclineDays = 30
	defaultMemberInvitationsPerDay     = 200
	// maxInvitationEmails caps one request: a class list, not an address book.
	maxInvitationEmails = 100
	maxEmailLength      = 254
)

// memberInvitationTTL: how long a pending invitation counts.
func memberInvitationTTL() time.Duration {
	days := viper.GetInt("classes.memberInvitationDays")
	if days <= 0 {
		days = defaultMemberInvitationDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// memberInvitationDeclinePause: after a decline the same class does not invite that email again
// for this long, so a student is not asked over and over.
func memberInvitationDeclinePause() time.Duration {
	days := viper.GetInt("classes.memberInvitationDeclineDays")
	if days <= 0 {
		days = defaultMemberInvitationDeclineDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// memberInvitationsPerDay: invitations one teacher may send in 24 hours over all their classes.
func memberInvitationsPerDay() int64 {
	if n := viper.GetInt64("classes.memberInvitationsPerDay"); n > 0 {
		return n
	}
	return defaultMemberInvitationsPerDay
}

// normalizeInvitationEmail returns the address in lower case, "" when it is not a plain address.
func normalizeInvitationEmail(raw string) string {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > maxEmailLength {
		return ""
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || addr.Name != "" {
		return ""
	}
	return email
}

// lmsUserIDByEmail is the id of the active LMS user with the email, "" when there is none.
// A variable so tests can stand in for LMS MySQL.
var lmsUserIDByEmail = func(email string) (string, error) {
	reader, err := lmsdb.NewReaderFromConfig()
	if err != nil {
		return "", err
	}
	defer reader.Close()
	row, err := reader.LookupAuthUserByEmail(email)
	if err != nil || row == nil {
		return "", nil
	}
	return strconv.FormatInt(row.ID, 10), nil
}

// lmsUserEmail is the current LMS email of the user, lower case. A variable for tests.
var lmsUserEmail = func(userID string) (string, error) {
	id, err := lmsdb.ParseLMSUserID(userID)
	if err != nil {
		return "", teacherclass.ErrBadRequest
	}
	reader, err := lmsdb.NewReaderFromConfig()
	if err != nil {
		return "", err
	}
	defer reader.Close()
	row, err := reader.LookupAuthUserByID(id)
	if err != nil || row == nil {
		return "", teacherclass.ErrNotFound
	}
	return strings.ToLower(strings.TrimSpace(row.Email)), nil
}

func (u *UseCaseImpl) InviteMembersByEmail(teacherID string, role models.Role, classID string, emails []string) (int, []string, error) {
	inv, err := u.requireTeaching(teacherID, role, classID)
	if err != nil {
		return 0, nil, err
	}
	if !inv.IsActive {
		return 0, nil, teacherclass.ErrNotFound
	}
	if len(emails) > maxInvitationEmails {
		return 0, nil, teacherclass.ErrBadRequest
	}
	seen := map[string]bool{}
	var valid []string
	invalid := []string{}
	for _, raw := range emails {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		email := normalizeInvitationEmail(raw)
		if email == "" {
			invalid = append(invalid, strings.TrimSpace(raw))
			continue
		}
		if !seen[email] {
			seen[email] = true
			valid = append(valid, email)
		}
	}
	if len(valid) == 0 {
		return 0, invalid, nil
	}
	now := time.Now().UTC()
	sent, err := u.gw.CountMemberInvitationsSince(teacherID, now.Add(-24*time.Hour))
	if err != nil {
		return 0, nil, err
	}
	if sent+int64(len(valid)) > memberInvitationsPerDay() {
		return 0, nil, teacherclass.ErrTooManyInvitations
	}
	for _, email := range valid {
		if err := u.inviteMember(inv, teacherID, email, now); err != nil {
			return 0, nil, err
		}
	}
	return len(valid), invalid, nil
}

// inviteMember writes the invitation and tells the student, if the email is someone's. What it
// finds out about the email never reaches the teacher: every well-formed email counts as invited.
func (u *UseCaseImpl) inviteMember(inv *models.ClassInviteDB, teacherID, email string, now time.Time) error {
	declined, err := u.gw.DeclinedMemberInvitationSince(inv.ID, email, now.Add(-memberInvitationDeclinePause()))
	if err != nil {
		return err
	}
	if declined {
		return nil
	}
	studentID, lookupErr := lmsUserIDByEmail(email)
	if lookupErr != nil {
		log.Printf("teacherclass: class %s invitation lookup: %v", inv.ID, lookupErr)
	}
	if studentID != "" {
		// Already here (or this class's own teacher): an invitation would only clutter the list.
		if studentID == inv.OwnerTeacherID {
			return nil
		}
		if member, err := u.isClassMember(studentID, inv); err == nil && member {
			return nil
		}
	}
	row := &models.ClassMemberInvitationDB{
		ClassID:   inv.ID,
		Email:     email,
		InvitedBy: teacherID,
		CreatedAt: now,
		Status:    models.InvitationPending,
	}
	created, err := u.gw.CreateMemberInvitation(row, now.Add(-memberInvitationTTL()))
	if err != nil {
		return err
	}
	if created && studentID != "" {
		u.notifyInvited(studentID, teacherID, inv, row)
	}
	return nil
}

func (u *UseCaseImpl) notifyInvited(studentID, teacherID string, inv *models.ClassInviteDB, row *models.ClassMemberInvitationDB) {
	if u.notify == nil {
		return
	}
	actionURL := "/myclasses"
	dedupe := "class_invitation:" + row.ID
	teacher := ownerDisplayName(teacherID)
	if teacher == "" {
		teacher = "Учитель"
	}
	n := &models.UserNotificationDB{
		RecipientUserID: studentID,
		Kind:            "class_invitation",
		Severity:        "INFO",
		Source:          "system",
		Title:           "Приглашение в класс",
		Body:            fmt.Sprintf("%s приглашает вас в класс «%s». Принять или отклонить можно в разделе «Мои классы».", teacher, inv.DisplayName),
		ActionURL:       &actionURL,
		DedupeKey:       &dedupe,
	}
	if err := u.notify.CreateOrUpdateByDedupe(n); err != nil {
		log.Printf("teacherclass: notify invitation %s: %v", row.ID, err)
	}
}

func (u *UseCaseImpl) ListMemberInvitations(teacherID string, role models.Role, classID string) ([]teacherclass.MemberInvitationDTO, error) {
	inv, err := u.requireTeaching(teacherID, role, classID)
	if err != nil {
		return nil, err
	}
	rows, err := u.gw.ListClassMemberInvitations(inv.ID, time.Now().UTC().Add(-memberInvitationTTL()))
	if err != nil {
		return nil, err
	}
	out := make([]teacherclass.MemberInvitationDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, teacherclass.MemberInvitationDTO{ID: r.ID, Email: r.Email, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

func (u *UseCaseImpl) CancelMemberInvitation(teacherID string, role models.Role, classID, invitationID string) error {
	inv, err := u.requireTeaching(teacherID, role, classID)
	if err != nil {
		return err
	}
	if _, err := uuid.Parse(invitationID); err != nil {
		return teacherclass.ErrNotFound
	}
	row, err := u.gw.GetMemberInvitation(invitationID)
	if err != nil || row.ClassID != inv.ID {
		return teacherclass.ErrNotFound
	}
	ok, err := u.gw.CloseMemberInvitation(row.ID, models.InvitationCancelled, teacherID, time.Now().UTC())
	if err != nil {
		return err
	}
	if !ok {
		return teacherclass.ErrNotFound
	}
	return nil
}

func (u *UseCaseImpl) ListStudentInvitations(studentID string) ([]teacherclass.StudentInvitationDTO, error) {
	email, err := lmsUserEmail(studentID)
	if err != nil {
		return nil, err
	}
	out := []teacherclass.StudentInvitationDTO{}
	if email == "" {
		return out, nil
	}
	rows, err := u.gw.ListMemberInvitationsByEmail(email, time.Now().UTC().Add(-memberInvitationTTL()))
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		inv, err := u.gw.GetInviteByID(r.ClassID)
		if err != nil || !inv.IsActive {
			continue
		}
		out = append(out, teacherclass.StudentInvitationDTO{
			ID:        r.ID,
			ClassID:   inv.ID,
			ClassName: inv.DisplayName,
			InvitedBy: ownerDisplayName(r.InvitedBy),
			CreatedAt: r.CreatedAt,
		})
	}
	return out, nil
}

// studentInvitation is the student's own pending, unexpired invitation and its class. Anything
// else, someone else's invitation included, is ErrNotFound.
func (u *UseCaseImpl) studentInvitation(studentID, invitationID string) (*models.ClassMemberInvitationDB, *models.ClassInviteDB, error) {
	if _, err := uuid.Parse(invitationID); err != nil {
		return nil, nil, teacherclass.ErrNotFound
	}
	email, err := lmsUserEmail(studentID)
	if err != nil {
		return nil, nil, err
	}
	row, err := u.gw.GetMemberInvitation(invitationID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, teacherclass.ErrNotFound
		}
		return nil, nil, err
	}
	if email == "" || row.Email != email || row.Status != models.InvitationPending ||
		row.CreatedAt.Before(time.Now().UTC().Add(-memberInvitationTTL())) {
		return nil, nil, teacherclass.ErrNotFound
	}
	inv, err := u.gw.GetInviteByID(row.ClassID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, teacherclass.ErrNotFound
		}
		return nil, nil, err
	}
	return row, inv, nil
}

func (u *UseCaseImpl) AcceptInvitation(studentID, invitationID string) (*teacherclass.ClassDTO, error) {
	row, inv, err := u.studentInvitation(studentID, invitationID)
	if err != nil {
		return nil, err
	}
	if !inv.IsActive {
		return nil, teacherclass.ErrNotFound
	}
	// Join first: a failed join leaves the invitation open to try again.
	dto, err := u.joinChecked(studentID, inv)
	if err != nil {
		return nil, err
	}
	if _, err := u.gw.CloseMemberInvitation(row.ID, models.InvitationAccepted, studentID, time.Now().UTC()); err != nil {
		log.Printf("teacherclass: close invitation %s: %v", row.ID, err)
	}
	return dto, nil
}

func (u *UseCaseImpl) DeclineInvitation(studentID, invitationID string) error {
	row, _, err := u.studentInvitation(studentID, invitationID)
	if err != nil {
		return err
	}
	ok, err := u.gw.CloseMemberInvitation(row.ID, models.InvitationDeclined, studentID, time.Now().UTC())
	if err != nil {
		return err
	}
	if !ok {
		return teacherclass.ErrNotFound
	}
	return nil
}
