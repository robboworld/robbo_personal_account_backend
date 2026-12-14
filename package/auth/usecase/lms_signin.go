package usecase

import (
	"log"
	"strconv"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/auth"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/lmsdb"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/moderation"
)

func (a *AuthUseCaseImpl) signInLMS(email, password string, client auth.ClientInfo) (accessToken, refreshToken string, err error) {
	if auth.LoginLocked(email) {
		return "", "", auth.ErrTooManyLoginAttempts
	}
	reader, err := lmsdb.NewReaderFromConfig()
	if err != nil {
		return "", "", err
	}
	defer reader.Close()

	u, err := reader.LookupAuthUserForLogin(email)
	if err != nil {
		return "", "", err
	}
	// Unknown login, wrong password and (below) a disabled account all cost one password check,
	// and the account state is told only to someone who knows the password: otherwise anyone
	// could list which logins exist and read a ban reason (as verifyLMSCredentials in oidc does).
	if u == nil {
		lmsdb.VerifyDjangoPassword(password, dummyPasswordHash)
		auth.LoginFailed(email)
		return "", "", auth.ErrInvalidCredentials
	}
	if !lmsdb.VerifyDjangoPassword(password, u.Password) {
		auth.LoginFailed(email)
		return "", "", auth.ErrInvalidCredentials
	}
	auth.LoginSucceeded(email)
	if !u.IsActive {
		edxID := strconv.FormatInt(u.ID, 10)
		if ban := moderation.LookupPublicBanInfo(edxID); ban != nil {
			return "", "", auth.NewAccountInactiveError(ban.Reason, ban.ExpiresAt, true)
		}
		return "", "", auth.NewAccountInactiveError("", nil, false)
	}
	touchLastLogin(u.ID)
	edxID := strconv.FormatInt(u.ID, 10)
	if a.streak != nil {
		if _, streakErr := a.streak.RecordVisit(edxID, "UTC"); streakErr != nil {
			log.Printf("lms auth: record streak for user %s: %v", edxID, streakErr)
		}
	}

	user := &models.UserCore{
		Id:    edxID,
		Email: u.Email,
		Role:  reader.ResolveRole(u.ID, u.IsStaff, u.IsSuperuser),
	}

	return a.issueTokensWithSession(user, "lms_db", client)
}

func touchLastLogin(userID int64) {
	writer, err := lmsdb.NewWriterFromConfig()
	if err != nil {
		log.Printf("lms auth: writer for last_login: %v", err)
		return
	}
	defer writer.Close()
	if err := writer.TouchLastLogin(userID); err != nil {
		log.Printf("lms auth: touch last_login for user %d: %v", userID, err)
	}
}

// dummyPasswordHash keeps unknown-login answers as slow as wrong passwords (no timing oracle);
// same value as in oidc/http.
const dummyPasswordHash = "pbkdf2_sha256$870000$robbodummysalt$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
