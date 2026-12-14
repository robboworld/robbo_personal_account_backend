package http

import (
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/auth"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/teacherclass"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/userfiles"
	ufhttp "github.com/skinnykaen/robbo_student_personal_account.git/package/userfiles/http"
)

type Handler struct {
	authDelegate auth.Delegate
	uc           teacherclass.UseCase
}

func NewTeacherClassHandler(authDelegate auth.Delegate, uc teacherclass.UseCase) Handler {
	return Handler{authDelegate: authDelegate, uc: uc}
}

func teacherRoles() []models.Role {
	return []models.Role{models.Teacher, models.SuperAdmin}
}

func studentRoles() []models.Role {
	return []models.Role{models.Student, models.Teacher, models.Parent, models.FreeListener, models.UnitAdmin, models.SuperAdmin}
}

func (h *Handler) InitRoutes(router *gin.Engine) {
	join := router.Group("/api/join")
	{
		join.GET("/preview", h.PreviewJoin)
		join.GET("/:slug/preview", h.PreviewJoinSlug)
		join.POST("", h.JoinClass)
	}

	api := router.Group("/api/teacher")
	{
		api.GET("/classes", h.ListMyClasses)
		api.GET("/courses", h.ListCourses)
		api.POST("/classes", h.CreateClass)
		api.GET("/classes/:classId", h.GetClass)
		api.PATCH("/classes/:classId", h.RenameClass)
		api.DELETE("/classes/:classId", h.ArchiveClass)
		api.POST("/classes/:classId/rotate-invite", h.RotateInvite)
		api.GET("/classes/:classId/members", h.ListMembers)
		api.POST("/classes/:classId/members", h.AddMembers)
		api.DELETE("/classes/:classId/members/:username", h.RemoveMember)
		api.GET("/classes/:classId/invitations", h.ListMemberInvitations)
		api.DELETE("/classes/:classId/invitations/:invitationId", h.CancelMemberInvitation)
		api.GET("/classes/:classId/co-teachers", h.ListCoTeachers)
		api.POST("/classes/:classId/co-teachers", h.AddCoTeacher)
		api.PATCH("/classes/:classId/co-teachers/:teacherId", h.ExtendCoTeacher)
		api.DELETE("/classes/:classId/co-teachers/:teacherId", h.RemoveCoTeacher)
		api.GET("/classes/:classId/history", h.ListHistory)
		api.GET("/classes/:classId/assignments", h.ListAssignmentsTeacher)
		api.POST("/classes/:classId/assignments", h.CreateAssignment)
		api.POST("/classes/:classId/assignments/:assignmentId/issue-late", h.IssueLate)
		api.POST("/classes/:classId/assignments/:assignmentId/close", h.CloseAssignment)
		api.POST("/classes/:classId/assignments/:assignmentId/reopen", h.ReopenAssignment)
		api.DELETE("/classes/:classId/assignments/:assignmentId", h.DeleteAssignment)
		api.GET("/classes/:classId/assignments/:assignmentId/submissions", h.ListSubmissions)
		api.GET("/classes/:classId/progress", h.Progress)
		api.POST("/submissions/:projectId/review", h.ReviewSubmission)
		api.GET("/file-submissions/:submissionId/files/:fileId/download", h.DownloadSubmissionFile)
		api.POST("/file-submissions/:submissionId/review", h.ReviewFileSubmission)
		api.PATCH("/assignments/:assignmentId/gallery/:itemId", h.UpdateGalleryItem)
		api.PUT("/assignments/:assignmentId/gallery/order", h.ReorderGallery)
		api.POST("/assignments/:assignmentId/gallery/close", h.CloseGallery)
		api.POST("/assignments/:assignmentId/gallery/reopen", h.ReopenGallery)
	}

	student := router.Group("/api/student")
	{
		student.GET("/classes", h.ListStudentClasses)
		student.GET("/invitations", h.ListStudentInvitations)
		student.POST("/invitations/:invitationId/accept", h.AcceptInvitation)
		student.POST("/invitations/:invitationId/decline", h.DeclineInvitation)
		student.POST("/classes/:classId/leave", h.LeaveClass)
		student.GET("/classes/:classId/assignments", h.ListAssignmentsStudent)
		student.POST("/projects/:projectId/submit", h.SubmitProject)
		student.PUT("/projects/:projectId/note", h.UpdateProjectNote)
		student.POST("/assignments/:assignmentId/files", h.AttachFile)
		student.DELETE("/assignments/:assignmentId/files/:fileId", h.DetachFile)
		student.POST("/assignments/:assignmentId/submit", h.SubmitFiles)
		student.PUT("/assignments/:assignmentId/note", h.UpdateFileNote)
		student.GET("/assignments/:assignmentId/starter", h.DownloadStarterFile)
		// The lesson gallery: the class's members and its teachers alike.
		student.GET("/assignments/:assignmentId/gallery", h.GetGallery)
		student.POST("/assignments/:assignmentId/gallery", h.AddGalleryFile)
		student.DELETE("/assignments/:assignmentId/gallery/:itemId", h.RemoveGalleryItem)
		student.GET("/assignments/:assignmentId/gallery/:itemId/download", h.DownloadGalleryFile)
	}
}

func (h *Handler) identity(c *gin.Context, roles []models.Role) (userID string, role models.Role, ok bool) {
	userID, role, err := h.authDelegate.UserIdentity(c)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return "", 0, false
	}
	if err := h.authDelegate.UserAccess(role, roles, c); err != nil {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return "", 0, false
	}
	return userID, role, true
}

func writeErr(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, teacherclass.ErrBadRequest), errors.Is(err, teacherclass.ErrBadCoTeacherTerm):
		status = http.StatusBadRequest
	case errors.Is(err, teacherclass.ErrUnauthorized):
		status = http.StatusUnauthorized
	case errors.Is(err, teacherclass.ErrForbidden), errors.Is(err, teacherclass.ErrCoTeacherCannotJoin):
		status = http.StatusForbidden
	case errors.Is(err, teacherclass.ErrNotFound), errors.Is(err, teacherclass.ErrNotATeacher):
		status = http.StatusNotFound
	case errors.Is(err, teacherclass.ErrConflict), errors.Is(err, teacherclass.ErrAlreadyIn),
		errors.Is(err, teacherclass.ErrAssignmentClosed), errors.Is(err, teacherclass.ErrAlreadyHandedIn),
		errors.Is(err, teacherclass.ErrFileAssignmentsDisabled), errors.Is(err, teacherclass.ErrFileKindNotAllowed),
		errors.Is(err, teacherclass.ErrTooManySubmissionFiles), errors.Is(err, teacherclass.ErrNoSubmissionFiles),
		errors.Is(err, teacherclass.ErrNotOnReview),
		errors.Is(err, teacherclass.ErrWorkNotEdited), errors.Is(err, teacherclass.ErrAlreadyCoTeacher),
		errors.Is(err, teacherclass.ErrTooManyCoTeachers),
		errors.Is(err, teacherclass.ErrGalleryClosed), errors.Is(err, teacherclass.ErrTooManyGalleryFiles),
		errors.Is(err, teacherclass.ErrKidAccount):
		status = http.StatusConflict
	// From "Мои файлы": the ЛК shows the same messages as on upload.
	case errors.Is(err, teacherclass.ErrTooManyInvitations):
		status = http.StatusTooManyRequests
	case errors.Is(err, userfiles.ErrFileInfected):
		status = http.StatusUnsupportedMediaType
	case errors.Is(err, userfiles.ErrScanUnavailable):
		status = http.StatusServiceUnavailable
	}
	if status == http.StatusInternalServerError {
		// Unexpected errors carry internal hosts and SQL; log them, answer with a code.
		log.Printf("teacherclass: %s %s: %v", c.Request.Method, c.FullPath(), err)
		c.AbortWithStatusJSON(status, gin.H{"error": teacherclass.ErrInternal.Error(), "code": "INTERNAL"})
		return
	}
	c.AbortWithStatusJSON(status, gin.H{"error": err.Error()})
}

// joinMissLimiter counts wrong class codes per IP over the open preview and the join. A code is
// 6 of 32 characters (about 10^9): unlimited, the preview would find live classes, with their
// names and teachers, in hours. Only misses count, so a class joining from one school address
// is not held up; 30 misses in 10 minutes make guessing take years from one address.
var joinMissLimiter = newKeyedLimiter(30, 10*time.Minute)

var errJoinRateLimit = gin.H{"error": "too_many_requests", "code": "RATE_LIMITED"}

// joinBlocked answers 429 once the client IP has used up its misses.
func joinBlocked(c *gin.Context) bool {
	if joinMissLimiter.full(c.ClientIP()) {
		c.AbortWithStatusJSON(http.StatusTooManyRequests, errJoinRateLimit)
		return true
	}
	return false
}

// countJoinMiss spends one miss of the client IP on a code that matched no class.
func countJoinMiss(c *gin.Context, err error) {
	if errors.Is(err, teacherclass.ErrNotFound) || errors.Is(err, teacherclass.ErrBadRequest) {
		joinMissLimiter.allow(c.ClientIP())
	}
}

func (h *Handler) PreviewJoin(c *gin.Context) {
	if joinBlocked(c) {
		return
	}
	code := c.Query("code")
	if code == "" {
		code = c.Query("slug")
	}
	dto, err := h.uc.PreviewJoin(code)
	if err != nil {
		countJoinMiss(c, err)
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto)
}

func (h *Handler) PreviewJoinSlug(c *gin.Context) {
	if joinBlocked(c) {
		return
	}
	dto, err := h.uc.PreviewJoin(c.Param("slug"))
	if err != nil {
		countJoinMiss(c, err)
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto)
}

func (h *Handler) JoinClass(c *gin.Context) {
	userID, _, ok := h.identity(c, studentRoles())
	if !ok {
		return
	}
	var body struct {
		Code string `json:"code"`
		Slug string `json:"slug"`
	}
	_ = c.ShouldBindJSON(&body)
	key := body.Slug
	if key == "" {
		key = body.Code
	}
	if joinBlocked(c) {
		return
	}
	dto, err := h.uc.JoinClass(userID, key)
	if err != nil {
		countJoinMiss(c, err)
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto)
}

func (h *Handler) ListCourses(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	list, err := h.uc.ListCourses(userID, role)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (h *Handler) ListMyClasses(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	list, err := h.uc.ListMyClasses(userID, role)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (h *Handler) CreateClass(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	var body struct {
		CourseID    string `json:"courseId"`
		DisplayName string `json:"displayName"`
		LinkLMS     *bool  `json:"linkLms"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeErr(c, teacherclass.ErrBadRequest)
		return
	}
	// A client that predates linkLms sends only courseId and still gets a cohort.
	linkLMS := strings.TrimSpace(body.CourseID) != ""
	if body.LinkLMS != nil {
		linkLMS = *body.LinkLMS
	}
	dto, err := h.uc.CreateClass(userID, role, teacherclass.CreateClassInput{
		CourseID:    body.CourseID,
		DisplayName: body.DisplayName,
		LinkLMS:     linkLMS,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, dto)
}

func (h *Handler) GetClass(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	dto, err := h.uc.GetClass(userID, role, c.Param("classId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto)
}

func (h *Handler) RenameClass(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	var body struct {
		DisplayName string `json:"displayName"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeErr(c, teacherclass.ErrBadRequest)
		return
	}
	dto, err := h.uc.RenameClass(userID, role, c.Param("classId"), body.DisplayName)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto)
}

func (h *Handler) ArchiveClass(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	if err := h.uc.ArchiveClass(userID, role, c.Param("classId")); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) RotateInvite(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	dto, err := h.uc.RotateInvite(userID, role, c.Param("classId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto)
}

func (h *Handler) ListMembers(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	list, err := h.uc.ListMembers(userID, role, c.Param("classId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (h *Handler) AddMembers(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	var body struct {
		Emails []string `json:"emails"`
		Text   string   `json:"text"`
	}
	_ = c.ShouldBindJSON(&body)
	emails := body.Emails
	if body.Text != "" {
		for _, part := range strings.FieldsFunc(body.Text, func(r rune) bool {
			return r == ',' || r == ';' || r == '\n' || r == '\r' || r == ' '
		}) {
			if part != "" {
				emails = append(emails, part)
			}
		}
	}
	invited, invalid, err := h.uc.InviteMembersByEmail(userID, role, c.Param("classId"), emails)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"invited": invited, "invalid": invalid})
}

func (h *Handler) ListMemberInvitations(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	list, err := h.uc.ListMemberInvitations(userID, role, c.Param("classId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (h *Handler) CancelMemberInvitation(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	if err := h.uc.CancelMemberInvitation(userID, role, c.Param("classId"), c.Param("invitationId")); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) ListStudentInvitations(c *gin.Context) {
	userID, _, ok := h.identity(c, studentRoles())
	if !ok {
		return
	}
	list, err := h.uc.ListStudentInvitations(userID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (h *Handler) AcceptInvitation(c *gin.Context) {
	userID, _, ok := h.identity(c, studentRoles())
	if !ok {
		return
	}
	dto, err := h.uc.AcceptInvitation(userID, c.Param("invitationId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto)
}

func (h *Handler) DeclineInvitation(c *gin.Context) {
	userID, _, ok := h.identity(c, studentRoles())
	if !ok {
		return
	}
	if err := h.uc.DeclineInvitation(userID, c.Param("invitationId")); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) RemoveMember(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	if err := h.uc.RemoveMember(userID, role, c.Param("classId"), c.Param("username")); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) ListCoTeachers(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	list, err := h.uc.ListCoTeachers(userID, role, c.Param("classId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

// coTeacherExpiry reads the end of a term; a missing or malformed one is a bad request.
func coTeacherExpiry(c *gin.Context, raw string) (time.Time, bool) {
	expiresAt, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		writeErr(c, teacherclass.ErrBadRequest)
		return time.Time{}, false
	}
	return expiresAt, true
}

func (h *Handler) AddCoTeacher(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	var body struct {
		Email     string `json:"email"`
		ExpiresAt string `json:"expiresAt"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeErr(c, teacherclass.ErrBadRequest)
		return
	}
	expiresAt, ok := coTeacherExpiry(c, body.ExpiresAt)
	if !ok {
		return
	}
	dto, err := h.uc.AddCoTeacher(userID, role, c.Param("classId"), body.Email, expiresAt)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, dto)
}

func (h *Handler) ExtendCoTeacher(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	var body struct {
		ExpiresAt string `json:"expiresAt"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeErr(c, teacherclass.ErrBadRequest)
		return
	}
	expiresAt, ok := coTeacherExpiry(c, body.ExpiresAt)
	if !ok {
		return
	}
	dto, err := h.uc.ExtendCoTeacher(userID, role, c.Param("classId"), c.Param("teacherId"), expiresAt)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto)
}

func (h *Handler) RemoveCoTeacher(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	// "me" is a co-teacher stepping down: the ЛК has no user id at hand on the board.
	coTeacherID := c.Param("teacherId")
	if coTeacherID == "me" {
		coTeacherID = userID
	}
	if err := h.uc.RemoveCoTeacher(userID, role, c.Param("classId"), coTeacherID); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) ListHistory(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	page, err := h.uc.ListHistory(userID, role, c.Param("classId"), c.Query("category"), c.Query("cursor"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}

func (h *Handler) LeaveClass(c *gin.Context) {
	userID, _, ok := h.identity(c, studentRoles())
	if !ok {
		return
	}
	// A kid account lives in its one class: leaving it would close the class sign-in.
	if auth.AbortIfKidAccount(c) {
		return
	}
	if err := h.uc.LeaveClass(userID, c.Param("classId")); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) CreateAssignment(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	var body struct {
		Title             string  `json:"title"`
		Instructions      string  `json:"instructions"`
		AssignmentKey     string  `json:"assignmentKey"`
		TemplateProjectID string  `json:"templateProjectId"`
		DueAt             *string `json:"dueAt"`
		// File assignments: kind "file", the accepted user_files kinds, a starter file id.
		Kind           string   `json:"kind"`
		AllowedKinds   []string `json:"allowedKinds"`
		TemplateFileID string   `json:"templateFileId"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeErr(c, teacherclass.ErrBadRequest)
		return
	}
	var due *time.Time
	if body.DueAt != nil && *body.DueAt != "" {
		t, err := time.Parse(time.RFC3339, *body.DueAt)
		if err != nil {
			writeErr(c, teacherclass.ErrBadRequest)
			return
		}
		due = &t
	}
	key := body.AssignmentKey
	if key == "" {
		key = strings.ToLower(strings.ReplaceAll(body.Title, " ", "-"))
	}
	dto, err := h.uc.CreateAssignment(userID, role, c.Param("classId"), teacherclass.CreateAssignmentInput{
		Title:             body.Title,
		Instructions:      body.Instructions,
		AssignmentKey:     key,
		TemplateProjectID: body.TemplateProjectID,
		DueAt:             due,
		Kind:              body.Kind,
		AllowedKinds:      body.AllowedKinds,
		TemplateFileID:    body.TemplateFileID,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, dto)
}

func (h *Handler) ListAssignmentsTeacher(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	list, err := h.uc.ListAssignments(userID, role, c.Param("classId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (h *Handler) IssueLate(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	n, err := h.uc.IssueToLatecomers(userID, role, c.Param("classId"), c.Param("assignmentId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"issued": n})
}

func (h *Handler) CloseAssignment(c *gin.Context)  { h.setAssignmentClosed(c, true) }
func (h *Handler) ReopenAssignment(c *gin.Context) { h.setAssignmentClosed(c, false) }

func (h *Handler) setAssignmentClosed(c *gin.Context, closed bool) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	dto, err := h.uc.SetAssignmentClosed(userID, role, c.Param("classId"), c.Param("assignmentId"), closed)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto)
}

func (h *Handler) DeleteAssignment(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	if err := h.uc.DeleteAssignment(userID, role, c.Param("classId"), c.Param("assignmentId")); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) ListSubmissions(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	list, err := h.uc.ListSubmissions(userID, role, c.Param("classId"), c.Param("assignmentId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (h *Handler) Progress(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	assignments, rows, err := h.uc.ProgressMatrix(userID, role, c.Param("classId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"assignments": assignments, "rows": rows})
}

func (h *Handler) ReviewSubmission(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	var body struct {
		Status  string `json:"status"`
		Comment string `json:"comment"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeErr(c, teacherclass.ErrBadRequest)
		return
	}
	if err := h.uc.ReviewSubmission(userID, role, c.Param("projectId"), body.Status, body.Comment); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) ListStudentClasses(c *gin.Context) {
	userID, _, ok := h.identity(c, studentRoles())
	if !ok {
		return
	}
	list, err := h.uc.ListStudentClasses(userID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

func (h *Handler) ListAssignmentsStudent(c *gin.Context) {
	userID, role, ok := h.identity(c, studentRoles())
	if !ok {
		return
	}
	list, err := h.uc.ListAssignments(userID, role, c.Param("classId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": list})
}

// submissionNoteBody reads the optional text of a hand-in. An empty body is a hand-in without
// one: an ЛК tab opened before the text appeared still sends that.
func submissionNoteBody(c *gin.Context) (string, bool) {
	var body struct {
		Note string `json:"note"`
	}
	if err := c.ShouldBindJSON(&body); err != nil && !errors.Is(err, io.EOF) {
		writeErr(c, teacherclass.ErrBadRequest)
		return "", false
	}
	return body.Note, true
}

// noteEditBody reads a changed note. Unlike a hand-in, an empty body is an error: only an
// explicit "" removes the text.
func noteEditBody(c *gin.Context) (string, bool) {
	var body struct {
		Note *string `json:"note"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Note == nil {
		writeErr(c, teacherclass.ErrBadRequest)
		return "", false
	}
	return *body.Note, true
}

func (h *Handler) UpdateProjectNote(c *gin.Context) {
	userID, _, ok := h.identity(c, fileWorkRoles())
	if !ok {
		return
	}
	note, ok := noteEditBody(c)
	if !ok {
		return
	}
	if err := h.uc.UpdateProjectNote(userID, c.Param("projectId"), note); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) UpdateFileNote(c *gin.Context) {
	userID, _, ok := h.identity(c, fileWorkRoles())
	if !ok {
		return
	}
	note, ok := noteEditBody(c)
	if !ok {
		return
	}
	if err := h.uc.UpdateFileNote(userID, c.Param("assignmentId"), note); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) SubmitProject(c *gin.Context) {
	userID, _, ok := h.identity(c, []models.Role{models.Student, models.Teacher, models.SuperAdmin})
	if !ok {
		return
	}
	note, ok := submissionNoteBody(c)
	if !ok {
		return
	}
	if err := h.uc.SubmitAssignment(userID, c.Param("projectId"), note); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) DownloadSubmissionFile(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	row, rc, err := h.uc.OpenSubmissionFile(userID, role, c.Param("submissionId"), c.Param("fileId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	defer rc.Close()
	ufhttp.ServeFile(c, row, rc)
}

func (h *Handler) ReviewFileSubmission(c *gin.Context) {
	userID, role, ok := h.identity(c, teacherRoles())
	if !ok {
		return
	}
	var body struct {
		Status  string `json:"status"`
		Comment string `json:"comment"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeErr(c, teacherclass.ErrBadRequest)
		return
	}
	if err := h.uc.ReviewFileSubmission(userID, role, c.Param("submissionId"), body.Status, body.Comment); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// fileWorkRoles may hand in files: as SubmitProject.
func fileWorkRoles() []models.Role {
	return []models.Role{models.Student, models.Teacher, models.SuperAdmin}
}

func (h *Handler) AttachFile(c *gin.Context) {
	userID, _, ok := h.identity(c, fileWorkRoles())
	if !ok {
		return
	}
	var body struct {
		FileID string `json:"fileId"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.FileID) == "" {
		writeErr(c, teacherclass.ErrBadRequest)
		return
	}
	dto, err := h.uc.AttachFile(userID, c.Param("assignmentId"), strings.TrimSpace(body.FileID))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto)
}

func (h *Handler) DetachFile(c *gin.Context) {
	userID, _, ok := h.identity(c, fileWorkRoles())
	if !ok {
		return
	}
	dto, err := h.uc.DetachFile(userID, c.Param("assignmentId"), c.Param("fileId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto)
}

func (h *Handler) SubmitFiles(c *gin.Context) {
	userID, _, ok := h.identity(c, fileWorkRoles())
	if !ok {
		return
	}
	note, ok := submissionNoteBody(c)
	if !ok {
		return
	}
	if err := h.uc.SubmitFiles(userID, c.Param("assignmentId"), note); err != nil {
		writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) DownloadStarterFile(c *gin.Context) {
	userID, role, ok := h.identity(c, studentRoles())
	if !ok {
		return
	}
	row, rc, err := h.uc.OpenStarterFile(userID, role, c.Param("assignmentId"))
	if err != nil {
		writeErr(c, err)
		return
	}
	defer rc.Close()
	ufhttp.ServeFile(c, row, rc)
}
