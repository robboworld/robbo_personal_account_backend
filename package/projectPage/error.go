package projectPage

import (
	"errors"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/storage"
)

var (
	ErrPageNotFound        = errors.New("page not found")
	ErrSb3ArchiveNotFound  = errors.New("project file not found")
	ErrInternalServerLevel = errors.New("internal server error")
	ErrBadRequest          = errors.New("bad request")
	ErrBadRequestBody      = errors.New("bad request body")
	ErrProjectSizeExceeded = errors.New("PROJECT_SIZE_EXCEEDED")
	// ErrStorageQuotaExceeded — the account total is used up; only growth is refused.
	// The same value as storage.ErrStorageQuotaExceeded (callers compare with ==).
	ErrStorageQuotaExceeded = storage.ErrStorageQuotaExceeded
	// ErrInvalidProjectFile — project.json / .sb3 не проходит проверку Scratch (Stage + meta.semver).
	ErrInvalidProjectFile = errors.New("INVALID_PROJECT_FILE")
	// ErrCloudQuotaExceeded is kept as an alias for older clients.
	ErrCloudQuotaExceeded = ErrProjectSizeExceeded
	ErrProfanityDetected  = errors.New("profanity_detected")
	ErrCommentNotFound    = errors.New("comment not found")
	// ErrHomeworkLocked — the assignment copy is with the teacher (submitted, accepted or shown
	// in class): nothing may change it until the teacher returns it for rework.
	ErrHomeworkLocked = errors.New("HOMEWORK_LOCKED")
	// ErrWorkNotWithTeacher — the work went back to the student while a teacher was editing it.
	ErrWorkNotWithTeacher = errors.New("WORK_NOT_WITH_TEACHER")
	// ErrKidCannotPublish — a kid account's projects do not go to the public gallery.
	ErrKidCannotPublish = errors.New("KID_CANNOT_PUBLISH")
)
