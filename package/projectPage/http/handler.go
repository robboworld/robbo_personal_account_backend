package http

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/auth"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/projectPage"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/projects"
)

func allAuthenticatedRoles() []models.Role {
	return []models.Role{
		models.Student,
		models.Teacher,
		models.Parent,
		models.FreeListener,
		models.UnitAdmin,
		models.SuperAdmin,
	}
}

func projectCreateRoles() []models.Role {
	return []models.Role{models.Student, models.Teacher, models.UnitAdmin, models.SuperAdmin}
}

func superAdminOnly() []models.Role {
	return []models.Role{models.SuperAdmin}
}

// backendBaseURL is the API origin as the browser sees it: play-token URLs are fetched by the
// Scratch player, so behind a proxy that rewrites Host (prod lk-proxy → 127.0.0.1:8080) the
// X-Forwarded-* headers must win.
func backendBaseURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if fwd := c.GetHeader("X-Forwarded-Proto"); fwd != "" {
		scheme = strings.TrimSpace(strings.Split(fwd, ",")[0])
	}
	host := c.Request.Host
	if fwd := strings.TrimSpace(strings.Split(c.GetHeader("X-Forwarded-Host"), ",")[0]); fwd != "" {
		host = fwd
	}
	if host == "" {
		host = "localhost:8080"
	}
	return fmt.Sprintf("%s://%s", scheme, host)
}

type Handler struct {
	authDelegate        auth.Delegate
	projectsDelegate    projects.Delegate
	projectPageDelegate projectPage.Delegate
}

func NewProjectPageHandler(
	authDelegate auth.Delegate,
	projectsDelegate projects.Delegate,
	projectPageDelegate projectPage.Delegate,
) Handler {
	return Handler{
		authDelegate:        authDelegate,
		projectsDelegate:    projectsDelegate,
		projectPageDelegate: projectPageDelegate,
	}
}

func (h *Handler) InitProjectRoutes(router *gin.Engine) {
	projectPageGroup := router.Group("/projectPage")
	{
		projectPageGroup.POST("/", h.CreateProjectPage)
		projectPageGroup.POST("/import", h.ImportProjectSb3)
		projectPageGroup.GET("/public", h.GetPublicProjectPages)
		projectPageGroup.PUT("/landing-featured/reorder", h.ReorderLandingFeatured)
		projectPageGroup.GET("/reaction-types", h.ListReactionTypes)
		projectPageGroup.GET("/:projectPageId/reactions", h.GetProjectReactions)
		projectPageGroup.PUT("/:projectPageId/reactions", h.PutProjectReaction)
		projectPageGroup.DELETE("/:projectPageId/reactions", h.DeleteProjectReaction)
		projectPageGroup.GET("/:projectPageId/comments", h.GetProjectComments)
		projectPageGroup.POST("/:projectPageId/comments", h.CreateProjectComment)
		projectPageGroup.DELETE("/:projectPageId/comments/:commentId", h.DeleteProjectComment)
		projectPageGroup.GET("/:projectPageId/comments/:commentId/reactions", h.GetCommentReactions)
		projectPageGroup.PUT("/:projectPageId/comments/:commentId/reactions", h.PutCommentReaction)
		projectPageGroup.DELETE("/:projectPageId/comments/:commentId/reactions", h.DeleteCommentReaction)
		projectPageGroup.GET("/:projectPageId/play-token", h.IssuePlayToken)
		projectPageGroup.GET("/:projectPageId/play", h.PlayProjectSb3)
		projectPageGroup.GET("/:projectPageId/download", h.DownloadProjectSb3)
		projectPageGroup.POST("/:projectPageId/upload", h.UploadProjectSb3)
		projectPageGroup.POST("/:projectPageId/restore-student-version", h.RestoreStudentVersion)
		projectPageGroup.POST("/:projectPageId/editing", h.TouchEditing)
		projectPageGroup.GET("/:projectPageId/preview", h.GetProjectPreview)
		projectPageGroup.POST("/:projectPageId/preview", h.UploadProjectPreview)
		projectPageGroup.PUT("/:projectPageId/landing-featured", h.SetLandingFeatured)
		projectPageGroup.DELETE("/:projectPageId/moderate", h.ModerateDeleteProjectPage)
		projectPageGroup.GET("/:projectPageId", h.GetProjectPageById)
		projectPageGroup.GET("/", h.GetAllProjectPageByUserId)
		projectPageGroup.PUT("/", h.UpdateProjectPage)
		projectPageGroup.DELETE("/:projectPageId", h.DeleteProjectPage)
	}
}

// optionalViewerID returns authenticated user id when present; empty string for guests.
func optionalViewerID(c *gin.Context, authDelegate auth.Delegate) string {
	if id, _, err := authDelegate.UserIdentity(c); err == nil {
		id = strings.TrimSpace(id)
		if id != "" && id != "0" {
			return id
		}
	}
	if v, ok := c.Get("user_id"); ok {
		if s, ok := v.(string); ok {
			s = strings.TrimSpace(s)
			if s != "" && s != "0" {
				return s
			}
		}
	}
	return ""
}

// optionalViewerRole returns the authenticated user's role; Anonymous for guests.
func optionalViewerRole(c *gin.Context, authDelegate auth.Delegate) models.Role {
	if _, role, err := authDelegate.UserIdentity(c); err == nil {
		return role
	}
	return models.Anonymous
}

func (h *Handler) ListReactionTypes(c *gin.Context) {
	types, err := h.projectPageDelegate.ListEnabledReactionTypes()
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	if types == nil {
		types = []models.ReactionTypeHTTP{}
	}
	c.JSON(http.StatusOK, gin.H{"types": types})
}

func (h *Handler) GetProjectReactions(c *gin.Context) {
	viewerID, role := "", models.Anonymous
	if id, r, err := h.authDelegate.UserIdentity(c); err == nil {
		viewerID, role = id, r
	}
	summary, err := h.projectPageDelegate.GetProjectReactions(c.Param("projectPageId"), viewerID, role)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (h *Handler) reactionIdentity(c *gin.Context) (string, bool) {
	userID, role, err := h.authDelegate.UserIdentity(c)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return "", false
	}
	if err := h.authDelegate.UserAccess(role, allAuthenticatedRoles(), c); err != nil {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return "", false
	}
	return userID, true
}

func (h *Handler) PutProjectReaction(c *gin.Context) {
	userID, ok := h.reactionIdentity(c)
	if !ok {
		return
	}
	var request struct {
		Code string `json:"code"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		ErrorHandling(projectPage.ErrBadRequestBody, c)
		return
	}
	summary, err := h.projectPageDelegate.PutProjectReaction(
		c.Param("projectPageId"),
		userID,
		request.Code,
	)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (h *Handler) GetProjectComments(c *gin.Context) {
	viewerID := optionalViewerID(c, h.authDelegate)
	comments, err := h.projectPageDelegate.GetProjectComments(c.Param("projectPageId"), viewerID)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, comments)
}

func (h *Handler) CreateProjectComment(c *gin.Context) {
	userID, ok := h.reactionIdentity(c)
	if !ok {
		return
	}
	var request models.CreateCommentRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		ErrorHandling(projectPage.ErrBadRequestBody, c)
		return
	}
	comment, err := h.projectPageDelegate.CreateProjectComment(
		c.Param("projectPageId"),
		userID,
		request.Body,
		request.ParentID,
	)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusCreated, comment)
}

func (h *Handler) DeleteProjectComment(c *gin.Context) {
	userID, role, err := h.authDelegate.UserIdentity(c)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	if accessErr := h.authDelegate.UserAccess(role, allAuthenticatedRoles(), c); accessErr != nil {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": accessErr.Error()})
		return
	}
	if err := h.projectPageDelegate.DeleteProjectComment(
		c.Param("projectPageId"),
		c.Param("commentId"),
		userID,
		role,
	); err != nil {
		ErrorHandling(err, c)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) GetCommentReactions(c *gin.Context) {
	viewerID := optionalViewerID(c, h.authDelegate)
	summary, err := h.projectPageDelegate.GetCommentReactions(
		c.Param("projectPageId"),
		c.Param("commentId"),
		viewerID,
	)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (h *Handler) PutCommentReaction(c *gin.Context) {
	userID, ok := h.reactionIdentity(c)
	if !ok {
		return
	}
	var request struct {
		Code string `json:"code"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		ErrorHandling(projectPage.ErrBadRequestBody, c)
		return
	}
	summary, err := h.projectPageDelegate.PutCommentReaction(
		c.Param("projectPageId"),
		c.Param("commentId"),
		userID,
		request.Code,
	)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (h *Handler) DeleteCommentReaction(c *gin.Context) {
	userID, ok := h.reactionIdentity(c)
	if !ok {
		return
	}
	summary, err := h.projectPageDelegate.DeleteCommentReaction(
		c.Param("projectPageId"),
		c.Param("commentId"),
		userID,
	)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (h *Handler) DeleteProjectReaction(c *gin.Context) {
	userID, ok := h.reactionIdentity(c)
	if !ok {
		return
	}
	summary, err := h.projectPageDelegate.DeleteProjectReaction(c.Param("projectPageId"), userID)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, summary)
}

type createProjectPageResponse struct {
	ProjectPage *models.ProjectPageHTTP `json:"projectPage"`
}

func (h *Handler) CreateProjectPage(c *gin.Context) {
	log.Println("Create Project Page")
	userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		log.Println(userIdentityErr)
		ErrorHandling(userIdentityErr, c)
		return
	}
	allowedRoles := projectCreateRoles()
	accessErr := h.authDelegate.UserAccess(role, allowedRoles, c)
	if accessErr != nil {
		log.Println(accessErr)
		ErrorHandling(accessErr, c)
		return
	}

	locale := projectPage.LocaleFromAcceptLanguage(c.GetHeader("Accept-Language"))
	created, err := h.projectPageDelegate.CreateProjectPage(userId, locale)

	if err != nil {
		log.Println(err)
		ErrorHandling(err, c)
		return
	}

	c.JSON(http.StatusOK, createProjectPageResponse{
		&created,
	})
}

type getProjectPageResponse struct {
	ProjectPage *models.ProjectPageHTTP    `json:"projectPage"`
	PlayToken   *projectPage.PlayTokenHTTP `json:"playToken,omitempty"`
}

func (h *Handler) GetProjectPageById(c *gin.Context) {
	log.Println("Get Project Page By ID")
	userId := optionalViewerID(c, h.authDelegate)
	role := optionalViewerRole(c, h.authDelegate)
	projectPageId := c.Param("projectPageId")
	page, err := h.projectPageDelegate.GetProjectPageById(projectPageId, userId, role)
	if err != nil {
		log.Println(err)
		ErrorHandling(err, c)
		return
	}

	var playToken *projectPage.PlayTokenHTTP
	if token, tokenErr := h.projectPageDelegate.IssuePlayToken(projectPageId, userId, role, backendBaseURL(c)); tokenErr == nil {
		playToken = token
	}

	c.JSON(http.StatusOK, getProjectPageResponse{
		ProjectPage: &page,
		PlayToken:   playToken,
	})
}

func asciiAttachmentFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if s == "" || s == ".sb3" || !strings.HasSuffix(strings.ToLower(s), ".sb3") {
		return "scratch-project.sb3"
	}
	return s
}

func (h *Handler) DownloadProjectSb3(c *gin.Context) {
	projectPageId := c.Param("projectPageId")
	var data []byte
	var filename string
	var err error
	if playToken := strings.TrimSpace(c.Query("token")); playToken != "" {
		data, filename, err = h.projectPageDelegate.PlayProjectSb3ByToken(projectPageId, playToken)
	} else {
		userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
		if userIdentityErr != nil {
			log.Println(userIdentityErr)
			ErrorHandling(userIdentityErr, c)
			return
		}
		allowedRoles := allAuthenticatedRoles()
		accessErr := h.authDelegate.UserAccess(role, allowedRoles, c)
		if accessErr != nil {
			log.Println(accessErr)
			ErrorHandling(accessErr, c)
			return
		}
		data, filename, err = h.projectPageDelegate.DownloadProjectSb3(projectPageId, userId, role)
	}
	if err != nil {
		log.Println(err)
		ErrorHandling(err, c)
		return
	}

	cd := fmt.Sprintf(
		`attachment; filename="%s"; filename*=UTF-8''%s`,
		asciiAttachmentFilename(filename),
		url.PathEscape(filename),
	)
	c.Header("Content-Disposition", cd)
	c.Header("Content-Type", "application/zip")
	c.Data(http.StatusOK, "application/zip", data)
}

const (
	sb3MultipartSlackBytes  = 1 << 20
	sb3MultipartMemoryBytes = 32 << 20 // larger parts go to a temp file
)

// readSb3Upload reads the multipart "file" field as an .sb3 of at most maxBytes. On failure it
// has already written the response and returns ok=false.
func readSb3Upload(c *gin.Context, maxBytes int64) (data []byte, ok bool) {
	// Cut the body off while it streams in; the slack covers multipart headers and boundaries.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes+sb3MultipartSlackBytes)
	if err := c.Request.ParseMultipartForm(sb3MultipartMemoryBytes); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			ErrorHandling(projectPage.ErrProjectSizeExceeded, c)
			return nil, false
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, "invalid multipart form")
		return nil, false
	}
	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, "file is required")
		return nil, false
	}
	if !strings.HasSuffix(strings.ToLower(fileHeader.Filename), ".sb3") {
		c.AbortWithStatusJSON(http.StatusBadRequest, "only .sb3 files are supported")
		return nil, false
	}
	if fileHeader.Size > maxBytes {
		ErrorHandling(projectPage.ErrProjectSizeExceeded, c)
		return nil, false
	}
	file, err := fileHeader.Open()
	if err != nil {
		ErrorHandling(err, c)
		return nil, false
	}
	defer file.Close()
	data, err = io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		ErrorHandling(err, c)
		return nil, false
	}
	if int64(len(data)) > maxBytes {
		ErrorHandling(projectPage.ErrProjectSizeExceeded, c)
		return nil, false
	}
	return data, true
}

func (h *Handler) UploadProjectSb3(c *gin.Context) {
	userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		ErrorHandling(userIdentityErr, c)
		return
	}
	if accessErr := h.authDelegate.UserAccess(role, projectCreateRoles(), c); accessErr != nil {
		ErrorHandling(accessErr, c)
		return
	}
	projectPageId := c.Param("projectPageId")
	maxBytes, err := h.projectPageDelegate.MaxSb3UploadBytes(userId)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	data, ok := readSb3Upload(c, maxBytes)
	if !ok {
		return
	}
	if err := h.projectPageDelegate.UploadProjectSb3(projectPageId, userId, data); err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// RestoreStudentVersion undoes a teacher's edit of handed-in work.
func (h *Handler) RestoreStudentVersion(c *gin.Context) {
	userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		ErrorHandling(userIdentityErr, c)
		return
	}
	if accessErr := h.authDelegate.UserAccess(role, projectCreateRoles(), c); accessErr != nil {
		ErrorHandling(accessErr, c)
		return
	}
	if err := h.projectPageDelegate.RestoreStudentVersion(c.Param("projectPageId"), userId); err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// TouchEditing is the editor's signal that the work is still open in it.
func (h *Handler) TouchEditing(c *gin.Context) {
	userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		ErrorHandling(userIdentityErr, c)
		return
	}
	if accessErr := h.authDelegate.UserAccess(role, projectCreateRoles(), c); accessErr != nil {
		ErrorHandling(accessErr, c)
		return
	}
	state, err := h.projectPageDelegate.TouchEditing(c.Param("projectPageId"), userId)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, state)
}

// ImportProjectSb3 creates a new project from an uploaded .sb3 (multipart "file" and "title").
func (h *Handler) ImportProjectSb3(c *gin.Context) {
	userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		ErrorHandling(userIdentityErr, c)
		return
	}
	if accessErr := h.authDelegate.UserAccess(role, projectCreateRoles(), c); accessErr != nil {
		ErrorHandling(accessErr, c)
		return
	}
	maxBytes, err := h.projectPageDelegate.MaxSb3UploadBytes(userId)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	data, ok := readSb3Upload(c, maxBytes)
	if !ok {
		return
	}
	locale := projectPage.LocaleFromAcceptLanguage(c.GetHeader("Accept-Language"))
	created, err := h.projectPageDelegate.ImportProjectSb3(userId, c.PostForm("title"), locale, data)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusCreated, createProjectPageResponse{&created})
}

type getAllProjectPageResponse struct {
	ProjectPages []*models.ProjectPageHTTP `json:"projectPages"`
}

func (h *Handler) GetAllProjectPageByUserId(c *gin.Context) {
	log.Println("Get All Project Page By User ID")
	userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		log.Println(userIdentityErr)
		ErrorHandling(userIdentityErr, c)
		return
	}
	allowedRoles := projectCreateRoles()
	accessErr := h.authDelegate.UserAccess(role, allowedRoles, c)
	if accessErr != nil {
		log.Println(accessErr)
		ErrorHandling(accessErr, c)
		return
	}

	projectPages, _, err := h.projectPageDelegate.GetAllProjectPagesByUserId(userId, userId, "1", "10")
	if err != nil {
		log.Println(err)
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, getAllProjectPageResponse{
		ProjectPages: projectPages,
	})
}

type updateProjectPageInput struct {
	ProjectPage *models.ProjectPageHTTP `json:"projectPage"`
}

func (h *Handler) UpdateProjectPage(c *gin.Context) {
	log.Println("Update Project Page")
	userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		log.Println(userIdentityErr)
		ErrorHandling(userIdentityErr, c)
		return
	}
	allowedRoles := projectCreateRoles()
	accessErr := h.authDelegate.UserAccess(role, allowedRoles, c)
	if accessErr != nil {
		log.Println(accessErr)
		ErrorHandling(accessErr, c)
		return
	}

	inp := new(updateProjectPageInput)
	if err := c.BindJSON(&inp); err != nil {
		err = projectPage.ErrBadRequestBody
		log.Println(err)
		ErrorHandling(err, c)
		return
	}
	log.Println(inp)
	_, err := h.projectPageDelegate.UpdateProjectPage(inp.ProjectPage, userId, role)
	if err != nil {
		log.Println(err)
		ErrorHandling(err, c)
		return
	}
	c.Status(http.StatusOK)
}

func (h *Handler) DeleteProjectPage(c *gin.Context) {
	log.Println("Delete Project Page")
	userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		log.Println(userIdentityErr)
		ErrorHandling(userIdentityErr, c)
		return
	}
	allowedRoles := projectCreateRoles()
	accessErr := h.authDelegate.UserAccess(role, allowedRoles, c)
	if accessErr != nil {
		log.Println(accessErr)
		ErrorHandling(accessErr, c)
		return
	}
	projectId := c.Param("projectPageId")

	err := h.projectPageDelegate.DeleteProjectPage(projectId, userId)
	if err != nil {
		log.Println(err)
		ErrorHandling(err, c)
		return
	}
	c.Status(http.StatusOK)
}

func (h *Handler) ModerateDeleteProjectPage(c *gin.Context) {
	userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		ErrorHandling(userIdentityErr, c)
		return
	}
	if accessErr := h.authDelegate.UserAccess(role, superAdminOnly(), c); accessErr != nil {
		ErrorHandling(accessErr, c)
		return
	}
	var request struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		ErrorHandling(projectPage.ErrBadRequestBody, c)
		return
	}
	err := h.projectPageDelegate.ModerateDeleteProjectPage(
		c.Param("projectPageId"),
		userId,
		request.Reason,
	)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.Status(http.StatusOK)
}

func (h *Handler) SetLandingFeatured(c *gin.Context) {
	_, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		ErrorHandling(userIdentityErr, c)
		return
	}
	if accessErr := h.authDelegate.UserAccess(role, superAdminOnly(), c); accessErr != nil {
		ErrorHandling(accessErr, c)
		return
	}
	var request struct {
		Featured  bool `json:"featured"`
		SortOrder int  `json:"sortOrder"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		ErrorHandling(projectPage.ErrBadRequestBody, c)
		return
	}
	page, err := h.projectPageDelegate.SetLandingFeatured(
		c.Param("projectPageId"),
		request.Featured,
		request.SortOrder,
	)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"projectPage": page})
}

func (h *Handler) ReorderLandingFeatured(c *gin.Context) {
	_, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		ErrorHandling(userIdentityErr, c)
		return
	}
	if accessErr := h.authDelegate.UserAccess(role, superAdminOnly(), c); accessErr != nil {
		ErrorHandling(accessErr, c)
		return
	}
	var request struct {
		Items []struct {
			ProjectPageID string `json:"projectPageId"`
			SortOrder     int    `json:"sortOrder"`
		} `json:"items"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		ErrorHandling(projectPage.ErrBadRequestBody, c)
		return
	}
	items := make([]projectPage.LandingFeaturedOrderItem, 0, len(request.Items))
	for _, item := range request.Items {
		items = append(items, projectPage.LandingFeaturedOrderItem{
			ProjectPageID: item.ProjectPageID,
			SortOrder:     item.SortOrder,
		})
	}
	if err := h.projectPageDelegate.ReorderLandingFeatured(items); err != nil {
		ErrorHandling(err, c)
		return
	}
	c.Status(http.StatusOK)
}

type playTokenResponse struct {
	PlayToken *projectPage.PlayTokenHTTP `json:"playToken"`
}

func (h *Handler) IssuePlayToken(c *gin.Context) {
	userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		ErrorHandling(userIdentityErr, c)
		return
	}
	if accessErr := h.authDelegate.UserAccess(role, allAuthenticatedRoles(), c); accessErr != nil {
		ErrorHandling(accessErr, c)
		return
	}
	projectPageId := c.Param("projectPageId")
	token, err := h.projectPageDelegate.IssuePlayToken(projectPageId, userId, role, backendBaseURL(c))
	if err != nil {
		log.Println(err)
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, playTokenResponse{PlayToken: token})
}

func (h *Handler) PlayProjectSb3(c *gin.Context) {
	projectPageId := c.Param("projectPageId")
	if playToken := strings.TrimSpace(c.Query("token")); playToken != "" {
		data, _, err := h.projectPageDelegate.PlayProjectSb3ByToken(projectPageId, playToken)
		if err != nil {
			ErrorHandling(err, c)
			return
		}
		c.Header("Content-Disposition", "inline")
		c.Header("Content-Type", "application/zip")
		c.Data(http.StatusOK, "application/zip", data)
		return
	}
	userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		ErrorHandling(userIdentityErr, c)
		return
	}
	if accessErr := h.authDelegate.UserAccess(role, allAuthenticatedRoles(), c); accessErr != nil {
		ErrorHandling(accessErr, c)
		return
	}
	data, _, err := h.projectPageDelegate.PlayProjectSb3(projectPageId, userId)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.Header("Content-Disposition", "inline")
	c.Header("Content-Type", "application/zip")
	c.Data(http.StatusOK, "application/zip", data)
}

type getPublicProjectPagesResponse struct {
	ProjectPages []*models.ProjectPageHTTP `json:"projectPages"`
	CountRows    int                       `json:"countRows"`
}

func (h *Handler) GetPublicProjectPages(c *gin.Context) {
	// Public catalog is guest-readable; do not require Authorization.
	page := c.DefaultQuery("page", "1")
	pageSize := c.DefaultQuery("pageSize", "10")
	featured := strings.ToLower(strings.TrimSpace(c.Query("featured")))
	landingFeaturedOnly := featured == "landing" || featured == "olympiad" || featured == "1" || featured == "true"
	filter := projectPage.PublicListFilter{
		LandingFeaturedOnly: landingFeaturedOnly,
		Query:               strings.TrimSpace(c.Query("q")),
		Tags:                collectTagQueryParams(c),
		Sort:                strings.ToLower(strings.TrimSpace(c.Query("sort"))),
	}
	projectPages, countRows, err := h.projectPageDelegate.GetPublicProjectPages(page, pageSize, filter)
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, getPublicProjectPagesResponse{
		ProjectPages: projectPages,
		CountRows:    countRows,
	})
}

// collectTagQueryParams reads repeated ?tag=a&tag=b and optional comma-separated ?tags=a,b.
func collectTagQueryParams(c *gin.Context) []string {
	var raw []string
	raw = append(raw, c.QueryArray("tag")...)
	if joined := strings.TrimSpace(c.Query("tags")); joined != "" {
		raw = append(raw, joined)
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

const maxPreviewUploadBytes = 2 * 1024 * 1024

func detectPreviewMime(data []byte, filename string) (string, bool) {
	mime := http.DetectContentType(data)
	switch mime {
	case "image/jpeg", "image/png", "image/webp":
		return mime, true
	}
	lower := strings.ToLower(filename)
	switch {
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
		return "image/jpeg", true
	case strings.HasSuffix(lower, ".png"):
		return "image/png", true
	case strings.HasSuffix(lower, ".webp"):
		return "image/webp", true
	}
	return "", false
}

func (h *Handler) GetProjectPreview(c *gin.Context) {
	userId := optionalViewerID(c, h.authDelegate)
	projectPageId := c.Param("projectPageId")
	data, mime, err := h.projectPageDelegate.GetPreviewImage(projectPageId, userId, optionalViewerRole(c, h.authDelegate))
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	c.Header("Cache-Control", "private, no-cache")
	c.Data(http.StatusOK, mime, data)
}

func (h *Handler) UploadProjectPreview(c *gin.Context) {
	userId, role, userIdentityErr := h.authDelegate.UserIdentity(c)
	if userIdentityErr != nil {
		ErrorHandling(userIdentityErr, c)
		return
	}
	if accessErr := h.authDelegate.UserAccess(role, projectCreateRoles(), c); accessErr != nil {
		ErrorHandling(accessErr, c)
		return
	}
	projectPageId := c.Param("projectPageId")
	fileHeader, err := c.FormFile("file")
	if err != nil {
		ErrorHandling(projectPage.ErrBadRequestBody, c)
		return
	}
	if fileHeader.Size > maxPreviewUploadBytes {
		c.AbortWithStatusJSON(http.StatusBadRequest, "preview image too large (max 2MB)")
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxPreviewUploadBytes+1))
	if err != nil {
		ErrorHandling(err, c)
		return
	}
	if len(data) == 0 || len(data) > maxPreviewUploadBytes {
		c.AbortWithStatusJSON(http.StatusBadRequest, "preview image too large (max 2MB)")
		return
	}
	mime, ok := detectPreviewMime(data, fileHeader.Filename)
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, "only jpeg/png/webp preview images are supported")
		return
	}
	if err := h.projectPageDelegate.SavePreviewImage(projectPageId, userId, data, mime); err != nil {
		ErrorHandling(err, c)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":      true,
		"preview": "/projectPage/" + projectPageId + "/preview",
	})
}

func ErrorHandling(err error, c *gin.Context) {
	switch {
	case errors.Is(err, projectPage.ErrBadRequest):
		c.AbortWithStatusJSON(http.StatusBadRequest, err.Error())
	case errors.Is(err, projectPage.ErrInternalServerLevel):
		c.AbortWithStatusJSON(http.StatusInternalServerError, err.Error())
	case errors.Is(err, projectPage.ErrPageNotFound):
		c.AbortWithStatusJSON(http.StatusNotFound, err.Error())
	case errors.Is(err, projectPage.ErrSb3ArchiveNotFound):
		c.AbortWithStatusJSON(http.StatusNotFound, err.Error())
	case errors.Is(err, projectPage.ErrBadRequestBody):
		c.AbortWithStatusJSON(http.StatusBadRequest, err.Error())
	case errors.Is(err, projectPage.ErrProjectSizeExceeded):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error": err.Error(),
			"code":  "PROJECT_SIZE_EXCEEDED",
		})
	case errors.Is(err, projectPage.ErrStorageQuotaExceeded):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error": err.Error(),
			"code":  "STORAGE_QUOTA_EXCEEDED",
		})
	case errors.Is(err, projectPage.ErrInvalidProjectFile):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
			"code":  "INVALID_PROJECT_FILE",
		})
	case errors.Is(err, projectPage.ErrHomeworkLocked):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error": err.Error(),
			"code":  "HOMEWORK_LOCKED",
		})
	case errors.Is(err, projectPage.ErrWorkNotWithTeacher):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error": err.Error(),
			"code":  "WORK_NOT_WITH_TEACHER",
		})
	case errors.Is(err, projectPage.ErrKidCannotPublish):
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"error": err.Error(),
			"code":  "KID_CANNOT_PUBLISH",
		})
	case errors.Is(err, projectPage.ErrProfanityDetected):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "profanity_detected"})
	case errors.Is(err, projectPage.ErrCommentNotFound):
		c.AbortWithStatusJSON(http.StatusNotFound, err.Error())
	case errors.Is(err, projects.ErrProjectNotFound):
		c.AbortWithStatusJSON(http.StatusNotFound, err.Error())
	case errors.Is(err, auth.ErrInvalidAccessToken):
		c.AbortWithStatusJSON(http.StatusUnauthorized, err.Error())
	case errors.Is(err, auth.ErrTokenNotFound):
		c.AbortWithStatusJSON(http.StatusUnauthorized, err.Error())
	case errors.Is(err, auth.ErrNotAccess):
		c.AbortWithStatusJSON(http.StatusForbidden, err.Error())
	default:
		log.Println(err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, err.Error())
	}
}
