package gateway

import (
	"time"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CreateMemberInvitation adds a pending invitation unless one for the class and email is still
// fresh. A stale one (created before notBefore) is marked expired first, so the email can be
// invited again. created reports whether a new row was written.
func (g *GatewayImpl) CreateMemberInvitation(row *models.ClassMemberInvitationDB, notBefore time.Time) (created bool, err error) {
	err = g.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.ClassMemberInvitationDB{}).
			Where("class_id = ? AND email = ? AND status = ? AND created_at < ?",
				row.ClassID, row.Email, models.InvitationPending, notBefore).
			Update("status", models.InvitationExpired).Error; err != nil {
			return err
		}
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(row)
		if res.Error != nil {
			return res.Error
		}
		created = res.RowsAffected > 0
		return nil
	})
	return created, err
}

// ListClassMemberInvitations: the pending invitations of a class created since notBefore, oldest first.
func (g *GatewayImpl) ListClassMemberInvitations(classID string, notBefore time.Time) ([]models.ClassMemberInvitationDB, error) {
	var list []models.ClassMemberInvitationDB
	err := g.db.Where("class_id = ? AND status = ? AND created_at >= ?", classID, models.InvitationPending, notBefore).
		Order("created_at ASC").Find(&list).Error
	return list, err
}

// ListMemberInvitationsByEmail: the pending invitations for an email created since notBefore, newest first.
func (g *GatewayImpl) ListMemberInvitationsByEmail(email string, notBefore time.Time) ([]models.ClassMemberInvitationDB, error) {
	var list []models.ClassMemberInvitationDB
	err := g.db.Where("email = ? AND status = ? AND created_at >= ?", email, models.InvitationPending, notBefore).
		Order("created_at DESC").Find(&list).Error
	return list, err
}

func (g *GatewayImpl) GetMemberInvitation(id string) (*models.ClassMemberInvitationDB, error) {
	var row models.ClassMemberInvitationDB
	if err := g.db.Where("id = ?", id).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// CloseMemberInvitation moves a pending invitation to status. ok is false when it was not pending
// any more (answered twice, or cancelled meanwhile).
func (g *GatewayImpl) CloseMemberInvitation(id, status, by string, at time.Time) (ok bool, err error) {
	res := g.db.Model(&models.ClassMemberInvitationDB{}).
		Where("id = ? AND status = ?", id, models.InvitationPending).
		Updates(map[string]interface{}{"status": status, "responded_at": at, "responded_by": by})
	return res.RowsAffected > 0, res.Error
}

// DeclinedMemberInvitationSince: the email declined an invitation to the class at or after since.
func (g *GatewayImpl) DeclinedMemberInvitationSince(classID, email string, since time.Time) (bool, error) {
	var n int64
	err := g.db.Model(&models.ClassMemberInvitationDB{}).
		Where("class_id = ? AND email = ? AND status = ? AND responded_at >= ?",
			classID, email, models.InvitationDeclined, since).
		Count(&n).Error
	return n > 0, err
}

// CountMemberInvitationsSince: how many invitations the teacher sent at or after since.
func (g *GatewayImpl) CountMemberInvitationsSince(teacherID string, since time.Time) (int64, error) {
	var n int64
	err := g.db.Model(&models.ClassMemberInvitationDB{}).
		Where("invited_by = ? AND created_at >= ?", teacherID, since).
		Count(&n).Error
	return n, err
}
