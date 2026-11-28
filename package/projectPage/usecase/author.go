package usecase

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/auth"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/lmsdb"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/projectPage"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/projectPage/access"
)

type authorInfo struct {
	Name     string
	AvatarID string
}

// loadAuthorProfile reads one LMS profile; nil without an error means there is no such LMS user.
// A variable so tests run without LMS MySQL.
var loadAuthorProfile = func(userID string) (*lmsdb.AuthUserProfile, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(userID), 10, 64)
	if err != nil || id <= 0 {
		return nil, nil
	}
	reader, err := lmsdb.NewReaderFromConfig()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return reader.LookupAuthUserProfileByID(id)
}

// searchPublicAuthorIDs finds LMS user ids by what publicAuthorName shows. A variable, as above.
var searchPublicAuthorIDs = func(q string) ([]int64, error) {
	reader, err := lmsdb.NewReaderFromConfig()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return reader.SearchPublicAuthorIDs(q, 50)
}

func authorFallbackName(userID string) string {
	return fmt.Sprintf("User %s", userID)
}

// lookupAuthorInfo carries the person's full name: only for the owner, who runs the project's
// class and a SuperAdmin. Everyone else gets lookupPublicAuthorInfo.
func lookupAuthorInfo(ownerUserID string) authorInfo {
	ownerUserID = strings.TrimSpace(ownerUserID)
	if ownerUserID == "" {
		return authorInfo{}
	}
	profile, err := loadAuthorProfile(ownerUserID)
	if err != nil || profile == nil {
		return authorInfo{Name: authorFallbackName(ownerUserID)}
	}
	name := strings.TrimSpace(profile.ProfileName)
	if name == "" {
		parts := []string{strings.TrimSpace(profile.FirstName), strings.TrimSpace(profile.LastName)}
		var nonEmpty []string
		for _, p := range parts {
			if p != "" {
				nonEmpty = append(nonEmpty, p)
			}
		}
		name = strings.Join(nonEmpty, " ")
	}
	if name == "" {
		name = strings.TrimSpace(profile.Username)
	}
	if name == "" {
		name = authorFallbackName(ownerUserID)
	}
	return authorInfo{
		Name:     name,
		AvatarID: lmsdb.ParseAvatarIDFromMeta(profile.Meta),
	}
}

// kidPublicName replaces a kid account's username, which is service data (k-…).
const kidPublicName = "Ученик"

// publicAuthorName is the name anyone may see. Never the full name: the LMS does not keep the
// word order, so even its first word may be a surname. A username that is an email address
// (LMS allows "@" there) is not shown either.
func publicAuthorName(userID string, profile *lmsdb.AuthUserProfile) string {
	if profile == nil {
		return authorFallbackName(userID)
	}
	if auth.IsKidAccountEmail(profile.Email) {
		return kidPublicName
	}
	username := strings.TrimSpace(profile.Username)
	if username == "" || strings.Contains(username, "@") {
		return authorFallbackName(userID)
	}
	return username
}

func lookupPublicAuthorInfo(ownerUserID string) authorInfo {
	ownerUserID = strings.TrimSpace(ownerUserID)
	if ownerUserID == "" {
		return authorInfo{}
	}
	profile, err := loadAuthorProfile(ownerUserID)
	if err != nil || profile == nil {
		return authorInfo{Name: authorFallbackName(ownerUserID)}
	}
	return authorInfo{
		Name:     publicAuthorName(ownerUserID, profile),
		AvatarID: lmsdb.ParseAvatarIDFromMeta(profile.Meta),
	}
}

// seesAuthorFullName: the owner, who runs the class the project was issued in, a SuperAdmin.
func seesAuthorFullName(viewerID string, role models.Role, row *models.ScratchProjectDB) bool {
	if role == models.SuperAdmin {
		return true
	}
	viewerID = strings.TrimSpace(viewerID)
	if viewerID == "" {
		return false
	}
	return viewerID == strings.TrimSpace(row.OwnerUserID) || access.RunsClass(viewerID, row)
}

func lookupAuthorInfoFor(viewerID string, role models.Role, row *models.ScratchProjectDB) authorInfo {
	if seesAuthorFullName(viewerID, role, row) {
		return lookupAuthorInfo(row.OwnerUserID)
	}
	return lookupPublicAuthorInfo(row.OwnerUserID)
}

// checkOwnerMayPublish refuses the public gallery to a kid account: a title or a note there may
// name the child. Without an answer from the LMS the publication is refused too.
func checkOwnerMayPublish(ownerUserID string) error {
	profile, err := loadAuthorProfile(ownerUserID)
	if err != nil {
		return err
	}
	if profile != nil && auth.IsKidAccountEmail(profile.Email) {
		return projectPage.ErrKidCannotPublish
	}
	return nil
}

// lookupAuthorIDsForQuery returns LMS user IDs whose public name matches q (never by email or full
// name: the catalog is open to guests). On LMS errors returns nil so title/tag search still works.
func lookupAuthorIDsForQuery(q string) []string {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	ids, err := searchPublicAuthorIDs(q)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			out = append(out, strconv.FormatInt(id, 10))
		}
	}
	return out
}
