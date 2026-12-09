package lmsdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/auth"
	"github.com/spf13/viper"
)

// Reader provides read-only SQL access to Open edX MySQL (auth_user, enrollments).
// Use only from workers/scripts — not from HTTP GraphQL handlers.
type Reader struct {
	db     *sql.DB
	shared bool // process-wide pool from sharedDB: Close is a no-op
}

func readDSN() string {
	if dsn := viper.GetString("lmsMysql.dsn"); dsn != "" {
		return dsn
	}
	return viper.GetString("LMS_MYSQL_DSN")
}

// NewReaderFromConfig opens the shared pool without a caller deadline: the first ping is
// bounded only by the DSN timeouts (5s each by default, see ensureParseTimeDSN).
func NewReaderFromConfig() (*Reader, error) {
	dsn := readDSN()
	if dsn == "" {
		return nil, errors.New("lmsMysql.dsn or LMS_MYSQL_DSN is not configured")
	}
	db, err := sharedDB(context.Background(), dsn, "lms mysql")
	if err != nil {
		return nil, err
	}
	return &Reader{db: db, shared: true}, nil
}

func (r *Reader) Close() error {
	if r == nil || r.db == nil || r.shared {
		return nil
	}
	return r.db.Close()
}

type AuthUserRow struct {
	ID       int64
	Username string
	Email    string
}

// AuthUserLogin row used for email/password authentication against LMS dump.
type AuthUserLogin struct {
	ID          int64
	Username    string
	Email       string
	Password    string
	IsStaff     bool
	IsSuperuser bool
	IsActive    bool
}

// LookupAuthUserForLogin loads auth_user by email or username for password verification.
// It reads auth_user.password, so only the LMS password fallback (AUTH_LMS_PASSWORD_FALLBACK,
// dev stand) may call it: on the servers lk_readonly must not read that column
// (robbo-openedx-stack docs/lk-mysql-access.md). Use LookupAuthUserStatusByID for anything else.
func (r *Reader) LookupAuthUserForLogin(login string) (*AuthUserLogin, error) {
	const q = `SELECT id, username, email, password, is_staff, is_superuser, is_active
		FROM auth_user WHERE LOWER(email) = LOWER(?) OR LOWER(username) = LOWER(?) LIMIT 1`
	row := r.db.QueryRow(q, login, login)
	var u AuthUserLogin
	var isStaff, isSuper, isActive int
	if err := row.Scan(&u.ID, &u.Username, &u.Email, &u.Password, &isStaff, &isSuper, &isActive); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	u.IsStaff = isStaff != 0
	u.IsSuperuser = isSuper != 0
	u.IsActive = isActive != 0
	return &u, nil
}

// LookupAuthUserByID returns auth_user username/email for an LMS user id.
func (r *Reader) LookupAuthUserByID(id int64) (*AuthUserRow, error) {
	const q = `SELECT id, username, email FROM auth_user WHERE id = ? LIMIT 1`
	row := r.db.QueryRow(q, id)
	var u AuthUserRow
	if err := row.Scan(&u.ID, &u.Username, &u.Email); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

// AuthUserStatus is an auth_user row with its activity flag, without the password hash.
type AuthUserStatus struct {
	ID       int64
	Username string
	Email    string
	IsActive bool
}

// LookupAuthUserStatusByID returns username, email and is_active of an LMS user id (nil when
// there is no such user). It does not read auth_user.password.
func (r *Reader) LookupAuthUserStatusByID(id int64) (*AuthUserStatus, error) {
	const q = `SELECT id, username, email, is_active FROM auth_user WHERE id = ? LIMIT 1`
	var u AuthUserStatus
	var isActive int
	if err := r.db.QueryRow(q, id).Scan(&u.ID, &u.Username, &u.Email, &isActive); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	u.IsActive = isActive != 0
	return &u, nil
}

// LookupAuthUserByEmail returns auth_user.id for an active user email.
func (r *Reader) LookupAuthUserByEmail(email string) (*AuthUserRow, error) {
	const q = `SELECT id, username, email FROM auth_user WHERE email = ? AND is_active = 1 LIMIT 1`
	row := r.db.QueryRow(q, email)
	var u AuthUserRow
	if err := row.Scan(&u.ID, &u.Username, &u.Email); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

// LookupAuthUserByUsername returns an active auth_user by username (case-insensitive).
func (r *Reader) LookupAuthUserByUsername(username string) (*AuthUserRow, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, nil
	}
	const q = `SELECT id, username, email FROM auth_user WHERE LOWER(username) = LOWER(?) AND is_active = 1 LIMIT 1`
	row := r.db.QueryRow(q, username)
	var u AuthUserRow
	if err := row.Scan(&u.ID, &u.Username, &u.Email); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

// AuthUserSearchHit is a compact user row for admin typeahead / ES indexing.
type AuthUserSearchHit struct {
	ID          int64
	Username    string
	Email       string
	FullName    string
	IsActive    bool
	IsStaff     bool
	IsSuperuser bool
}

// IsUserActive returns whether auth_user.is_active is set for the given LMS user id.
func (r *Reader) IsUserActive(userID int64) (bool, error) {
	if userID <= 0 {
		return false, nil
	}
	const q = `SELECT is_active FROM auth_user WHERE id = ? LIMIT 1`
	var isActive int
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := r.db.QueryRowContext(ctx, q, userID).Scan(&isActive)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return isActive != 0, nil
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// authUserFullName is the display name of auth_user u: auth_userprofile.name (where Open edX
// and the LK keep it), else auth_user first/last name. Needs authUserProfileJoin.
const authUserFullName = `COALESCE(NULLIF(TRIM(p.name), ''), TRIM(CONCAT(COALESCE(u.first_name, ''), ' ', COALESCE(u.last_name, ''))))`

// authUserProfileJoin adds the profile (one per user, may be missing) as p.
const authUserProfileJoin = `LEFT JOIN auth_userprofile p ON p.user_id = u.id`

// SearchAuthUsersPrefix finds users by username/email/name prefix or substring.
// When includeInactive is false, only active users are returned.
func (r *Reader) SearchAuthUsersPrefix(q string, limit int, includeInactive bool) ([]AuthUserSearchHit, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	pattern := "%" + escapeLike(q) + "%"
	prefix := escapeLike(q) + "%"
	activeFilter := "u.is_active = 1 AND"
	if includeInactive {
		activeFilter = ""
	}
	sqlQ := fmt.Sprintf(`
		SELECT u.id, u.username, u.email,
			`+authUserFullName+` AS full_name,
			u.is_active, u.is_staff, u.is_superuser
		FROM auth_user u
		`+authUserProfileJoin+`
		WHERE %s (
			LOWER(u.username) LIKE LOWER(?) ESCAPE '\\'
			OR LOWER(u.email) LIKE LOWER(?) ESCAPE '\\'
			OR LOWER(`+authUserFullName+`) LIKE LOWER(?) ESCAPE '\\'
		  )
		ORDER BY
			CASE WHEN LOWER(u.username) LIKE LOWER(?) ESCAPE '\\' THEN 0 ELSE 1 END,
			u.username ASC
		LIMIT ?`, activeFilter)
	rows, err := r.db.Query(sqlQ, pattern, pattern, pattern, prefix, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AuthUserSearchHit
	for rows.Next() {
		var h AuthUserSearchHit
		var isActive, isStaff, isSuper int
		if err := rows.Scan(&h.ID, &h.Username, &h.Email, &h.FullName, &isActive, &isStaff, &isSuper); err != nil {
			return nil, err
		}
		h.IsActive = isActive != 0
		h.IsStaff = isStaff != 0
		h.IsSuperuser = isSuper != 0
		out = append(out, h)
	}
	return out, rows.Err()
}

// SearchPublicAuthorIDs finds active users by a username substring, for the search open to guests:
// never by email or full name. Kid accounts and usernames that are an email address are left out,
// because neither is shown to guests.
func (r *Reader) SearchPublicAuthorIDs(q string, limit int) ([]int64, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	if limit < 1 || limit > 50 {
		limit = 50
	}
	pattern := "%" + escapeLike(q) + "%"
	prefix := escapeLike(q) + "%"
	rows, err := r.db.Query(`
		SELECT u.id
		FROM auth_user u
		WHERE u.is_active = 1
		  AND LOWER(u.username) LIKE LOWER(?) ESCAPE '\\'
		  AND u.username NOT LIKE '%@%'
		  AND LOWER(u.email) NOT LIKE ?
		ORDER BY
			CASE WHEN LOWER(u.username) LIKE LOWER(?) ESCAPE '\\' THEN 0 ELSE 1 END,
			u.username ASC
		LIMIT ?`, pattern, "%@"+auth.KidEmailDomain, prefix, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// GetAuthUserForIndex loads one auth_user row for ES upsert (includes inactive).
func (r *Reader) GetAuthUserForIndex(userID int64) (*AuthUserSearchHit, error) {
	if userID <= 0 {
		return nil, sql.ErrNoRows
	}
	const sqlQ = `
		SELECT u.id, u.username, u.email,
			` + authUserFullName + ` AS full_name,
			u.is_active, u.is_staff, u.is_superuser
		FROM auth_user u
		` + authUserProfileJoin + `
		WHERE u.id = ?
		LIMIT 1`
	var h AuthUserSearchHit
	var isActive, isStaff, isSuper int
	err := r.db.QueryRow(sqlQ, userID).Scan(
		&h.ID, &h.Username, &h.Email, &h.FullName, &isActive, &isStaff, &isSuper,
	)
	if err != nil {
		return nil, err
	}
	h.IsActive = isActive != 0
	h.IsStaff = isStaff != 0
	h.IsSuperuser = isSuper != 0
	return &h, nil
}

// ListAuthUsersForIndex returns all auth_user rows for ES bulk indexing.
func (r *Reader) ListAuthUsersForIndex(limit, offset int) ([]AuthUserSearchHit, error) {
	if limit < 1 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	const sqlQ = `
		SELECT u.id, u.username, u.email,
			` + authUserFullName + ` AS full_name,
			u.is_active, u.is_staff, u.is_superuser
		FROM auth_user u
		` + authUserProfileJoin + `
		ORDER BY u.id ASC
		LIMIT ? OFFSET ?`
	rows, err := r.db.Query(sqlQ, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AuthUserSearchHit
	for rows.Next() {
		var h AuthUserSearchHit
		var isActive, isStaff, isSuper int
		if err := rows.Scan(&h.ID, &h.Username, &h.Email, &h.FullName, &isActive, &isStaff, &isSuper); err != nil {
			return nil, err
		}
		h.IsActive = isActive != 0
		h.IsStaff = isStaff != 0
		h.IsSuperuser = isSuper != 0
		out = append(out, h)
	}
	return out, rows.Err()
}

// ListRecentAuthUsers pages through users newest first (highest auth_user.id), for the admin
// users page before a query is typed. beforeID > 0 continues after the last user of the
// previous page, so sign-ups and bans between pages neither repeat nor skip anyone.
// When includeInactive is false, only active users.
func (r *Reader) ListRecentAuthUsers(limit int, beforeID int64, includeInactive bool) ([]AuthUserSearchHit, error) {
	if limit < 1 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	where := []string{}
	args := []any{}
	if beforeID > 0 {
		where = append(where, "u.id < ?")
		args = append(args, beforeID)
	}
	if !includeInactive {
		where = append(where, "u.is_active = 1")
	}
	filter := ""
	if len(where) > 0 {
		filter = "WHERE " + strings.Join(where, " AND ")
	}
	sqlQ := `
		SELECT u.id, u.username, u.email,
			` + authUserFullName + ` AS full_name,
			u.is_active, u.is_staff, u.is_superuser
		FROM auth_user u
		` + authUserProfileJoin + `
		` + filter + `
		ORDER BY u.id DESC
		LIMIT ?`
	args = append(args, limit)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := r.db.QueryContext(ctx, sqlQ, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AuthUserSearchHit
	for rows.Next() {
		var h AuthUserSearchHit
		var isActive, isStaff, isSuper int
		if err := rows.Scan(&h.ID, &h.Username, &h.Email, &h.FullName, &isActive, &isStaff, &isSuper); err != nil {
			return nil, err
		}
		h.IsActive = isActive != 0
		h.IsStaff = isStaff != 0
		h.IsSuperuser = isSuper != 0
		out = append(out, h)
	}
	return out, rows.Err()
}

// CourseRow is one Open edX course for pickers.
type CourseRow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ListCourses returns courses that have not ended, newest first.
func (r *Reader) ListCourses(limit int) ([]CourseRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	const q = `SELECT id, display_name FROM course_overviews_courseoverview
		WHERE end IS NULL OR end > UTC_TIMESTAMP()
		ORDER BY created DESC LIMIT ?`
	rows, err := r.db.Query(q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CourseRow, 0)
	for rows.Next() {
		var row CourseRow
		var name sql.NullString
		if err := rows.Scan(&row.ID, &name); err != nil {
			return nil, err
		}
		row.Name = strings.TrimSpace(name.String)
		out = append(out, row)
	}
	return out, rows.Err()
}

// ListUserCohortIDs returns every Open edX cohort (course_user_group) the user is in.
func (r *Reader) ListUserCohortIDs(userID int64) ([]int64, error) {
	if userID <= 0 {
		return nil, nil
	}
	rows, err := r.db.Query(`SELECT course_user_group_id FROM course_groups_cohortmembership WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// IsUserInAnyCohort reports whether userID belongs to one of the given Open edX cohorts.
func (r *Reader) IsUserInAnyCohort(userID int64, cohortIDs []int64) (bool, error) {
	if userID <= 0 || len(cohortIDs) == 0 {
		return false, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(cohortIDs)), ",")
	q := `SELECT 1 FROM course_groups_cohortmembership WHERE user_id = ? AND course_user_group_id IN (` +
		placeholders + `) LIMIT 1`
	args := make([]interface{}, 0, len(cohortIDs)+1)
	args = append(args, userID)
	for _, id := range cohortIDs {
		args = append(args, id)
	}
	var one int
	err := r.db.QueryRow(q, args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// HasEnrollment checks student_courseenrollment for idempotency before API enroll.
func (r *Reader) HasEnrollment(userID int64, courseID string) (bool, error) {
	const q = `SELECT 1 FROM student_courseenrollment WHERE user_id = ? AND course_id = ? AND is_active = 1 LIMIT 1`
	row := r.db.QueryRow(q, userID, courseID)
	var one int
	err := row.Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// maxLookupIDs caps one IN (...) list.
const maxLookupIDs = 500

// LookupAuthUsersByIDs loads several auth_user rows at once (inactive ones too), by id.
// Missing ids are absent from the map.
func (r *Reader) LookupAuthUsersByIDs(ids []int64) (map[int64]AuthUserSearchHit, error) {
	out := map[int64]AuthUserSearchHit{}
	var valid []int64
	seen := map[int64]bool{}
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			valid = append(valid, id)
		}
	}
	for start := 0; start < len(valid); start += maxLookupIDs {
		chunk := valid[start:min(start+maxLookupIDs, len(valid))]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, err := r.db.Query(`
			SELECT u.id, u.username, u.email,
				`+authUserFullName+` AS full_name,
				u.is_active, u.is_staff, u.is_superuser
			FROM auth_user u
			`+authUserProfileJoin+`
			WHERE u.id IN (`+placeholders+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var h AuthUserSearchHit
			var isActive, isStaff, isSuper int
			if err := rows.Scan(&h.ID, &h.Username, &h.Email, &h.FullName, &isActive, &isStaff, &isSuper); err != nil {
				rows.Close()
				return nil, err
			}
			h.IsActive = isActive != 0
			h.IsStaff = isStaff != 0
			h.IsSuperuser = isSuper != 0
			out[h.ID] = h
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ListActiveSuperuserIDs returns the ids of active LMS superusers (ЛК super admins).
func (r *Reader) ListActiveSuperuserIDs() ([]int64, error) {
	rows, err := r.db.Query(`SELECT id FROM auth_user WHERE is_superuser = 1 AND is_active = 1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
