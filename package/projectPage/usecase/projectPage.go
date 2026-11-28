package usecase

import (
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/adminaudit"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/auth"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/licensing"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/notifications"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/projectPage"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/projectPage/access"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/projectPage/playtoken"
	projecttags "github.com/skinnykaen/robbo_student_personal_account.git/package/projectPage/tags"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/projects"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/storage"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/users"
	"github.com/spf13/viper"
	"go.uber.org/fx"
)

type ProjectPageUseCaseImpl struct {
	projectPageGateway  projectPage.Gateway
	projectGateway      projects.Gateway
	notificationGateway notifications.Gateway
	licensingGateway    licensing.Gateway
	quota               *storage.Quota
	audit               adminaudit.Gateway
}

type ProjectPageUseCaseModule struct {
	fx.Out
	projectPage.UseCase
}

func SetupProjectPageUseCase(
	projectPageGateway projectPage.Gateway,
	projectGateway projects.Gateway,
	notificationGateway notifications.Gateway,
	licensingGateway licensing.Gateway,
	quota *storage.Quota,
	audit adminaudit.Gateway,
	_ users.Gateway,
) ProjectPageUseCaseModule {
	return ProjectPageUseCaseModule{
		UseCase: &ProjectPageUseCaseImpl{
			projectPageGateway:  projectPageGateway,
			projectGateway:      projectGateway,
			notificationGateway: notificationGateway,
			licensingGateway:    licensingGateway,
			quota:               quota,
			audit:               audit,
		},
	}
}

const emptyProjectJson2 = "{\"targets\":[{\"isStage\":true,\"name\":\"Stage\",\"variables\":{\"`jEk@4|i[#Fk?(8x)AV." +
	"-my variable\":[\"my variable\",0]},\"lists\":{},\"broadcasts\":{},\"blocks\":{},\"currentCostume\":0,\"costum" +
	"es\":[{\"assetId\":\"cd21514d0531fdffb22204e0ec5ed84a\",\"name\":\"backdrop1\",\"md5ext\":\"cd21514d0531fdffb2" +
	"2204e0ec5ed84a.svg\",\"dataFormat\":\"svg\",\"rotationCenterX\":240,\"rotationCenterY\":180}],\"sounds\":[{\"a" +
	"ssetId\":\"83a9787d4cb6f3b7632b4ddfebf74367\",\"name\":\"pop\",\"dataFormat\":\"wav\",\"format\":\"\",\"rate\"" +
	":11025,\"sampleCount\":258,\"md5ext\":\"83a9787d4cb6f3b7632b4ddfebf74367.wav\"}],\"volume\":100},{\"isStage\":" +
	"false,\"name\":\"Sprite1\",\"variables\":{},\"lists\":{},\"broadcasts\":{},\"blocks\":{},\"currentCostume\":0," +
	"\"costumes\":[{\"assetId\":\"f8e72b8244738d0b448e46b38c5db6c2\",\"name\":\"costume1\",\"md5ext\":\"f8e72b82447" +
	"38d0b448e46b38c5db6c2.svg\",\"dataFormat\":\"svg\",\"bitmapResolution\":1,\"rotationCenterX\":67,\"rotationCen" +
	"terY\":95},{\"assetId\":\"bb3a866c4db08353f6faf43c54990f10\",\"name\":\"costume2\",\"md5ext\":\"bb3a866c4db083" +
	"53f6faf43c54990f10.svg\",\"dataFormat\":\"svg\",\"bitmapResolution\":1,\"rotationCenterX\":67,\"rotationCenter" +
	"Y\":95},{\"assetId\":\"bb6b82c9fa7c432c552ca2f251ae2078\",\"name\":\"costume3\",\"md5ext\":\"bb6b82c9fa7c432c5" +
	"52ca2f251ae2078.svg\",\"dataFormat\":\"svg\",\"bitmapResolution\":1,\"rotationCenterX\":67,\"rotationCenterY\"" +
	":95},{\"assetId\":\"be2345a4417ff516f9c1a5ece86a8c64\",\"name\":\"costume4\",\"md5ext\":\"be2345a4417ff516f9c1" +
	"a5ece86a8c64.svg\",\"dataFormat\":\"svg\",\"bitmapResolution\":1,\"rotationCenterX\":67,\"rotationCenterY\":95" +
	"}],\"sounds\":[{\"assetId\":\"28c76b6bebd04be1383fe9ba4933d263\",\"name\":\"Beep\",\"dataFormat\":\"wav\",\"fo" +
	"rmat\":\"\",\"rate\":11025,\"sampleCount\":9536,\"md5ext\":\"28c76b6bebd04be1383fe9ba4933d263.wav\"}],\"volume" +
	"\":100,\"visible\":true,\"x\":0,\"y\":0,\"size\":100,\"direction\":90,\"draggable\":false,\"rotationStyle\":\"" +
	"all around\"}],\"meta\":{\"semver\":\"3.0.0\",\"vm\":\"0.1.0\",\"agent\":\"Mozilla/5.0 (Macintosh; Intel Mac O" +
	"S X 10_13_3) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/65.0.3325.181 Safari/537.36\"}}"

const emptyProjectJson = "{\"targets\":[{\"isStage\":true,\"name\":\"Stage\",\"variables\":{\"`jEk@4|i[#Fk?(8x)AV." +
	"-my variable\":[\"my variable\",0]},\"lists\":{},\"broadcasts\":{},\"blocks\":{},\"comments\":{},\"currentCos" +
	"tume\":0,\"costumes\":[{\"assetId\":\"cd21514d0531fdffb22204e0ec5ed84a\",\"name\":\"backdrop1\",\"md5ext\":\"" +
	"cd21514d0531fdffb22204e0ec5ed84a.svg\",\"dataFormat\":\"svg\",\"rotationCenterX\":240,\"rotationCenterY\":180" +
	"}],\"sounds\":[{\"assetId\":\"83a9787d4cb6f3b7632b4ddfebf74367\",\"name\":\"pop\",\"dataFormat\":\"wav\",\"fo" +
	"rmat\":\"\",\"rate\":44100,\"sampleCount\":1032,\"md5ext\":\"83a9787d4cb6f3b7632b4ddfebf74367.wav\"}],\"volum" +
	"e\":100,\"layerOrder\":0,\"tempo\":60,\"videoTransparency\":50,\"videoState\":\"on\",\"textToSpeechLanguage\"" +
	":null},{\"isStage\":false,\"name\":\"Sprite1\",\"variables\":{},\"lists\":{},\"broadcasts\":{},\"blocks\":{}," +
	"\"comments\":{},\"currentCostume\":0,\"costumes\":[{\"assetId\":\"bcf454acf82e4504149f7ffe07081dbc\",\"name\"" +
	":\"costume1\",\"bitmapResolution\":1,\"md5ext\":\"bcf454acf82e4504149f7ffe07081dbc.svg\",\"dataFormat\":\"svg" +
	"\",\"rotationCenterX\":48,\"rotationCenterY\":50},{\"assetId\":\"0fb9be3e8397c983338cb71dc84d0b25\",\"name\":" +
	"\"costume2\",\"bitmapResolution\":1,\"md5ext\":\"0fb9be3e8397c983338cb71dc84d0b25.svg\",\"dataFormat\":\"svg\"" +
	",\"rotationCenterX\":46,\"rotationCenterY\":53}],\"sounds\":[{\"assetId\":\"83c36d806dc92327b9e7049a565c6bff\"" +
	",\"name\":\"Meow\",\"dataFormat\":\"wav\",\"format\":\"\",\"rate\":44100,\"sampleCount\":37376,\"md5ext\":\"8" +
	"3c36d806dc92327b9e7049a565c6bff.wav\"}],\"volume\":100,\"layerOrder\":1,\"visible\":true,\"x\":0,\"y\":0,\"si" +
	"ze\":100,\"direction\":90,\"draggable\":false,\"rotationStyle\":\"all around\"}],\"monitors\":[],\"extensions" +
	"\":[],\"meta\":{\"semver\":\"3.0.0\",\"vm\":\"0.2.0-prerelease.20220519142410\",\"agent\":\"Mozilla/5.0 (X11;" +
	" Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/103.0.0.0 Safari/537.36\"}}"

func (p *ProjectPageUseCaseImpl) CreateProjectPage(authorId string, locale string) (newProjectPage *models.ProjectPageCore, err error) {
	if err := p.enforceStorageQuota(authorId, "", 0); err != nil {
		return nil, err
	}
	return p.createProject(authorId, projectPage.DefaultProjectTitle(locale), emptyProjectJson2)
}

// maxImportTitleRunes caps the title given with an uploaded .sb3.
const maxImportTitleRunes = 200

// ImportProjectSb3 creates a project from an .sb3 uploaded in the LK, without opening Scratch.
// Every check runs before anything is created, so a rejected file leaves no empty project.
func (p *ProjectPageUseCaseImpl) ImportProjectSb3(authorId, title, locale string, data []byte) (*models.ProjectPageCore, error) {
	if err := p.enforceProjectSizeLimit(authorId, int64(len(data))); err != nil {
		return nil, err
	}
	if err := p.quota.AllowGrowth(authorId, 0, int64(len(data))); err != nil {
		return nil, err
	}
	if err := validateSb3Archive(data); err != nil {
		return nil, err
	}
	vmJSON, err := models.ProjectJSONFromSb3(data)
	if err != nil {
		return nil, projectPage.ErrInvalidProjectFile
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = projectPage.DefaultProjectTitle(locale)
	}
	if utf8.RuneCountInString(title) > maxImportTitleRunes {
		title = string([]rune(title)[:maxImportTitleRunes])
	}

	created, err := p.createProject(authorId, title, vmJSON)
	if err != nil {
		return nil, err
	}
	if err := p.projectPageGateway.SaveSb3Archive(created.ProjectPageId, authorId, data, "lk.import"); err != nil {
		if delErr := p.projectGateway.DeleteProject(created.ProjectId); delErr != nil {
			log.Printf("projectPage: roll back import %s: %v", created.ProjectId, delErr)
		}
		return nil, err
	}
	return created, nil
}

func (p *ProjectPageUseCaseImpl) createProject(authorId, title, vmJSON string) (newProjectPage *models.ProjectPageCore, err error) {
	project := models.ProjectCore{}
	project.AuthorId = authorId
	project.Json = vmJSON
	project.Name = title

	projectId, createProjectErr := p.projectGateway.CreateProject(&project)
	if createProjectErr != nil {
		return nil, createProjectErr
	}

	page := &models.ProjectPageCore{
		Title:       title,
		ProjectId:   projectId,
		Instruction: "",
		Notes:       "",
		Preview:     "",
		LinkScratch: viper.GetString("projectPage.scratchLink") + "?#" + projectId,
		IsShared:    false,
	}
	newProjectPage, err = p.projectPageGateway.CreateProjectPage(page)
	if err == nil && newProjectPage != nil {
		newProjectPage.AuthorUserId = authorId
		author := lookupAuthorInfo(authorId)
		newProjectPage.AuthorName = author.Name
		newProjectPage.AuthorAvatarId = author.AvatarID
		newProjectPage.IsOwner = true
	}
	return
}

func (p *ProjectPageUseCaseImpl) enrichAndCheckRead(projectPageId, viewerId string, role models.Role) (
	core *models.ProjectPageCore,
	row *models.ScratchProjectDB,
	acc access.ProjectAccess,
	err error,
) {
	row, err = p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return nil, nil, access.ProjectAccess{}, err
	}
	acc = access.Resolve(viewerId, row)
	if !acc.CanRead && !access.SuperAdminReadsClassWork(role, row) {
		return nil, nil, acc, auth.ErrNotAccess
	}
	core, err = p.projectPageGateway.GetProjectPageById(projectPageId)
	if err != nil {
		return nil, nil, acc, err
	}
	core.AuthorUserId = row.OwnerUserID
	author := lookupAuthorInfoFor(viewerId, role, row)
	core.AuthorName = author.Name
	core.AuthorAvatarId = author.AvatarID
	core.IsOwner = acc.IsOwner
	core.ReviewLocked = access.HomeworkLocked(row)
	fillTeacherEdit(core, row, viewerId, acc.IsOwner)
	return core, row, acc, nil
}

// fillTeacherEdit: a copy can be public, but what its teacher did is for the class only.
func fillTeacherEdit(core *models.ProjectPageCore, row *models.ScratchProjectDB, viewerId string, isOwner bool) {
	core.TeacherCanEdit = access.TeacherCanEdit(viewerId, row)
	if row.TeacherEditedAt == nil || (!isOwner && !access.RunsClass(viewerId, row)) {
		return
	}
	core.TeacherEditedAt = models.RFC3339UTC(*row.TeacherEditedAt)
	if row.TeacherEditedBy != nil {
		core.TeacherEditedByName = lookupAuthorInfo(*row.TeacherEditedBy).Name
	}
}

// checkOwnerWrite: only the owner writes to a project, and not to homework handed in to the
// teacher (submitted, accepted, shown in class) — the teacher reviews what was handed in.
func checkOwnerWrite(viewerId string, row *models.ScratchProjectDB) error {
	if !access.Resolve(viewerId, row).CanWrite {
		return auth.ErrNotAccess
	}
	if access.HomeworkLocked(row) {
		return projectPage.ErrHomeworkLocked
	}
	return nil
}

// checkTeacherEdit: a teacher hears why work they just had is refused, so the editor can offer to
// keep their changes. Anyone else gets a plain 403 that says nothing about the review.
func checkTeacherEdit(viewerId string, row *models.ScratchProjectDB) error {
	if access.TeacherCanEdit(viewerId, row) {
		return nil
	}
	if row.ReviewStatus != nil && *row.ReviewStatus == models.ReviewReturned && access.RunsClass(viewerId, row) {
		return projectPage.ErrWorkNotWithTeacher
	}
	return auth.ErrNotAccess
}

// checkSaveAccess: the owner saves their project, a teacher of the class saves work that is with
// the teachers. teacherEdit tells the two apart.
func checkSaveAccess(viewerId string, row *models.ScratchProjectDB) (teacherEdit bool, err error) {
	if access.Resolve(viewerId, row).IsOwner {
		return false, checkOwnerWrite(viewerId, row)
	}
	return true, checkTeacherEdit(viewerId, row)
}

// enrichPublicList always gives the public author name: the list goes to guests.
func (p *ProjectPageUseCaseImpl) enrichPublicList(pages []*models.ProjectPageCore) {
	for _, core := range pages {
		if core == nil {
			continue
		}
		row, err := p.projectPageGateway.GetScratchProjectById(core.ProjectPageId)
		if err != nil {
			continue
		}
		core.AuthorUserId = row.OwnerUserID
		author := lookupPublicAuthorInfo(row.OwnerUserID)
		core.AuthorName = author.Name
		core.AuthorAvatarId = author.AvatarID
		core.IsOwner = false
		core.LandingFeatured = row.LandingFeatured
		core.LandingSortOrder = row.LandingSortOrder
		if core.Tags == nil {
			core.Tags = append([]string(nil), []string(row.Tags)...)
		}
	}
}

func (p *ProjectPageUseCaseImpl) UpdateProjectPage(projectPage *models.ProjectPageCore, authorId string, role models.Role) (
	projectPageUpdated *models.ProjectPageCore,
	err error,
) {
	existing, err := p.projectPageGateway.GetProjectPageById(projectPage.ProjectPageId)
	if err != nil {
		return nil, err
	}
	row, err := p.projectPageGateway.GetScratchProjectById(existing.ProjectPageId)
	if err != nil {
		return nil, err
	}
	acc := access.Resolve(authorId, row)
	isSuperAdmin := role == models.SuperAdmin
	if !acc.CanWrite && !isSuperAdmin {
		return nil, auth.ErrNotAccess
	}
	// The owner may not rename or publish handed-in homework; a SuperAdmin's tags-only edit stays.
	if acc.CanWrite {
		if err := checkOwnerWrite(authorId, row); err != nil {
			return nil, err
		}
	}

	if projectPage.Tags == nil {
		projectPage.Tags = append([]string(nil), existing.Tags...)
	} else {
		normalized, normErr := projecttags.NormalizeList(projectPage.Tags)
		if normErr != nil {
			return nil, normErr
		}
		projectPage.Tags = normalized
	}

	if !acc.CanWrite {
		// SuperAdmin may update tags only on others' projects.
		projectPage.Title = existing.Title
		projectPage.Instruction = existing.Instruction
		projectPage.Notes = existing.Notes
		projectPage.IsShared = existing.IsShared
	}

	projectPage.ProjectId = existing.ProjectId

	if acc.CanWrite && !existing.IsShared && projectPage.IsShared {
		if err := checkOwnerMayPublish(row.OwnerUserID); err != nil {
			return nil, err
		}
		if err := p.enforcePublishSizeLimit(authorId, existing.ProjectPageId); err != nil {
			return nil, err
		}
		if err := p.enforcePublishProjectValid(existing.ProjectPageId, row); err != nil {
			return nil, err
		}
	}

	updated, err := p.projectPageGateway.UpdateProjectPage(projectPage)
	if err != nil {
		return nil, err
	}
	updated.AuthorUserId = row.OwnerUserID
	author := lookupAuthorInfo(row.OwnerUserID)
	updated.AuthorName = author.Name
	updated.AuthorAvatarId = author.AvatarID
	updated.IsOwner = acc.IsOwner
	updated.ReviewLocked = access.HomeworkLocked(row)
	return updated, nil
}

func (p *ProjectPageUseCaseImpl) DeleteProjectPage(projectPageId string, authorId string) (err error) {
	row, err := p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return err
	}
	if err := checkOwnerWrite(authorId, row); err != nil {
		return err
	}
	return p.projectGateway.DeleteProject(row.ID)
}

// maxAuthorListPageSize caps one page of an author's project list.
const maxAuthorListPageSize = 50

// GetAllProjectPageByUserId lists authorId's projects as seen by viewerId: the author gets
// every project, anyone else only the shared ones, exactly as the public catalog shows them.
func (p *ProjectPageUseCaseImpl) GetAllProjectPageByUserId(authorId, viewerId string, page, pageSize int) (
	projectPages []*models.ProjectPageCore,
	countRows int64,
	err error,
) {
	authorId = strings.TrimSpace(authorId)
	if pageSize > maxAuthorListPageSize {
		pageSize = maxAuthorListPageSize
	}
	if authorId == "" {
		return nil, 0, nil
	}
	if strings.TrimSpace(viewerId) != authorId {
		return p.GetPublicProjectPages(page, pageSize, projectPage.PublicListFilter{OwnerUserID: authorId})
	}
	projects, countRows, err := p.projectGateway.GetProjectsByAuthorId(authorId, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	author := lookupAuthorInfo(authorId)
	for _, project := range projects {
		projectPage, errGetProjectPageById := p.projectPageGateway.GetProjectPageByProjectId(project.ID)
		if errGetProjectPageById != nil {
			return []*models.ProjectPageCore{}, 0, errGetProjectPageById
		}
		projectPage.AuthorUserId = authorId
		projectPage.AuthorName = author.Name
		projectPage.AuthorAvatarId = author.AvatarID
		projectPage.IsOwner = true
		projectPages = append(projectPages, projectPage)
	}
	return
}

func (p *ProjectPageUseCaseImpl) GetProjectPageById(projectPageId string, viewerId string, role models.Role) (
	projectPage *models.ProjectPageCore,
	err error,
) {
	core, row, acc, err := p.enrichAndCheckRead(projectPageId, viewerId, role)
	if err != nil {
		return nil, err
	}
	p.fillEditing(core, row, viewerId, acc.IsOwner)
	return core, nil
}

// fillEditing is not in enrichAndCheckRead: that one also runs for every preview and download.
// The mark is not worth failing the page: an error is only logged.
func (p *ProjectPageUseCaseImpl) fillEditing(core *models.ProjectPageCore, row *models.ScratchProjectDB, viewerId string, isOwner bool) {
	core.EditingTracked = access.EditingRole(viewerId, row) != ""
	if row.AssignmentID == nil || !models.IsHandedIn(row.ReviewStatus) {
		return
	}
	if !isOwner && !access.RunsClass(viewerId, row) {
		return
	}
	rows, err := p.projectPageGateway.ListProjectEditors(row.ID)
	if err != nil {
		log.Printf("projectPage: editors of %s: %v", row.ID, err)
		return
	}
	for _, e := range rows {
		if !isOwner || e.Role == models.EditorTeacher {
			core.Editors = append(core.Editors, projectEditor(e))
		}
	}
}

func projectEditor(e models.ScratchProjectEditorDB) models.ProjectEditor {
	return models.ProjectEditor{Role: e.Role, Name: lookupAuthorInfo(e.UserID).Name}
}

// TouchEditing is the editor's signal that the viewer still has the work open. Someone who does
// not count as editing gets Tracked false, not an error: the status may change while the tab is open.
func (p *ProjectPageUseCaseImpl) TouchEditing(projectPageId string, userId string) (*projectPage.EditingState, error) {
	row, err := p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return nil, err
	}
	role := access.EditingRole(userId, row)
	if role == "" {
		return &projectPage.EditingState{}, nil
	}
	if err := p.projectPageGateway.TouchProjectEditor(row.ID, userId, role); err != nil {
		return nil, err
	}
	rows, err := p.projectPageGateway.ListProjectEditors(row.ID)
	if err != nil {
		return nil, err
	}
	state := &projectPage.EditingState{Tracked: true}
	for _, e := range rows {
		if e.UserID != userId {
			state.Others = append(state.Others, projectEditor(e))
		}
	}
	return state, nil
}

func (p *ProjectPageUseCaseImpl) GetPublicProjectPages(page, pageSize int, filter projectPage.PublicListFilter) (
	projectPages []*models.ProjectPageCore,
	countRows int64,
	err error,
) {
	filter.Query = strings.TrimSpace(filter.Query)
	if len(filter.Tags) > 0 {
		normalized, normErr := projecttags.NormalizeFilterList(filter.Tags)
		if normErr != nil {
			return nil, 0, normErr
		}
		filter.Tags = normalized
	} else {
		filter.Tags = nil
	}
	if filter.Query != "" {
		filter.AuthorUserIDs = lookupAuthorIDsForQuery(filter.Query)
	}
	projectPages, countRows, err = p.projectPageGateway.GetPublicProjectPages(page, pageSize, filter)
	if err != nil {
		return nil, 0, err
	}
	p.enrichPublicList(projectPages)
	return projectPages, countRows, nil
}

func (p *ProjectPageUseCaseImpl) GetPreviewImage(projectPageId string, viewerId string, role models.Role) (data []byte, mime string, err error) {
	_, _, _, err = p.enrichAndCheckRead(projectPageId, viewerId, role)
	if err != nil {
		return nil, "", err
	}
	return p.projectPageGateway.GetPreviewImage(projectPageId)
}

func (p *ProjectPageUseCaseImpl) SavePreviewImage(projectPageId string, ownerId string, data []byte, mime string) error {
	row, err := p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return err
	}
	if _, err := checkSaveAccess(ownerId, row); err != nil {
		return err
	}
	return p.projectPageGateway.SavePreviewImage(projectPageId, data, mime)
}

// SB3DownloadFilename is the .sb3 file name a download of the project gets.
func SB3DownloadFilename(title, projectPageID string) string {
	return sb3DownloadFilename(title, projectPageID)
}

func sb3DownloadFilename(title, fallbackPageID string) string {
	base := strings.TrimSpace(title)
	if base == "" {
		base = "project"
	}
	var b strings.Builder
	for _, r := range base {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteRune('_')
		case r == '.':
			b.WriteRune('.')
		default:
			if r < 128 {
				b.WriteRune('_')
			} else {
				b.WriteRune(r)
			}
		}
	}
	out := strings.Trim(b.String(), "._")
	if out == "" {
		short := fallbackPageID
		if len(short) > 12 {
			short = short[:12]
		}
		out = "project-" + short
	}
	const maxRunes = 120
	runes := []rune(out)
	if len(runes) > maxRunes {
		out = string(runes[:maxRunes])
	}
	return out + ".sb3"
}

func (p *ProjectPageUseCaseImpl) DownloadProjectSb3(projectPageId string, viewerId string, role models.Role) (data []byte, filename string, err error) {
	core, err := p.GetProjectPageById(projectPageId, viewerId, role)
	if err != nil {
		return nil, "", err
	}
	data, err = p.sb3Archive(projectPageId)
	if err != nil {
		return nil, "", err
	}
	filename = sb3DownloadFilename(core.Title, core.ProjectPageId)
	return data, filename, nil
}

func (p *ProjectPageUseCaseImpl) PlayProjectSb3(projectPageId string, viewerId string) (data []byte, filename string, err error) {
	return p.DownloadProjectSb3(projectPageId, viewerId, models.Anonymous)
}

func (p *ProjectPageUseCaseImpl) PlayProjectSb3ByToken(projectPageId string, token string) (data []byte, filename string, err error) {
	claims, err := playtoken.Parse(token)
	if err != nil {
		return nil, "", auth.ErrInvalidAccessToken
	}
	if claims.ProjectPageID != projectPageId {
		return nil, "", auth.ErrInvalidAccessToken
	}
	row, err := p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return nil, "", err
	}
	if !row.IsPublic && claims.ProjectID != row.ID {
		return nil, "", auth.ErrInvalidAccessToken
	}
	data, err = p.sb3Archive(projectPageId)
	if err != nil {
		return nil, "", err
	}
	filename = sb3DownloadFilename(row.Title, projectPageId)
	return data, filename, nil
}

func (p *ProjectPageUseCaseImpl) ListEnabledReactionTypes() ([]models.ReactionTypeHTTP, error) {
	return p.projectPageGateway.ListEnabledReactionTypes()
}

func (p *ProjectPageUseCaseImpl) GetProjectReactions(
	projectPageId string,
	viewerId string,
	role models.Role,
) (*models.ProjectReactionsHTTP, error) {
	row, err := p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return nil, err
	}
	if !access.Resolve(viewerId, row).CanRead && !access.SuperAdminReadsClassWork(role, row) {
		return nil, auth.ErrNotAccess
	}
	return p.projectPageGateway.GetProjectReactionSummary(projectPageId, strings.TrimSpace(viewerId))
}

func (p *ProjectPageUseCaseImpl) PutProjectReaction(
	projectPageId string,
	userId string,
	reactionCode string,
) (*models.ProjectReactionsHTTP, error) {
	userId = strings.TrimSpace(userId)
	reactionCode = strings.TrimSpace(reactionCode)
	if userId == "" || reactionCode == "" {
		return nil, projectPage.ErrBadRequest
	}

	row, err := p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return nil, err
	}
	if !access.Resolve(userId, row).CanRead {
		return nil, auth.ErrNotAccess
	}

	types, err := p.projectPageGateway.ListEnabledReactionTypes()
	if err != nil {
		return nil, err
	}
	var emoji string
	for _, reactionType := range types {
		if reactionType.Code == reactionCode {
			emoji = reactionType.Emoji
			break
		}
	}
	if emoji == "" {
		return nil, projectPage.ErrBadRequest
	}

	if err := p.projectPageGateway.UpsertProjectReaction(projectPageId, userId, reactionCode); err != nil {
		return nil, err
	}

	if strings.TrimSpace(row.OwnerUserID) != userId {
		actionURL := "/projects/" + projectPageId
		dedupeKey := "project_reaction:" + projectPageId + ":" + userId
		if err := p.notificationGateway.CreateOrUpdateByDedupe(&models.UserNotificationDB{
			RecipientUserID: strings.TrimSpace(row.OwnerUserID),
			Title:           "Новая реакция на проект",
			Body:            fmt.Sprintf("На ваш проект «%s» поставили %s", row.Title, emoji),
			Kind:            "project_reaction",
			Severity:        "INFO",
			Source:          "system",
			ActionURL:       &actionURL,
			DedupeKey:       &dedupeKey,
		}); err != nil {
			return nil, err
		}
	}

	return p.projectPageGateway.GetProjectReactionSummary(projectPageId, userId)
}

func (p *ProjectPageUseCaseImpl) DeleteProjectReaction(
	projectPageId string,
	userId string,
) (*models.ProjectReactionsHTTP, error) {
	userId = strings.TrimSpace(userId)
	if userId == "" {
		return nil, projectPage.ErrBadRequest
	}
	row, err := p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return nil, err
	}
	if !access.Resolve(userId, row).CanRead {
		return nil, auth.ErrNotAccess
	}
	if err := p.projectPageGateway.DeleteProjectReaction(projectPageId, userId); err != nil {
		return nil, err
	}
	return p.projectPageGateway.GetProjectReactionSummary(projectPageId, userId)
}

// ModerateDeleteProjectPage deletes someone's project for good with a reason, writes the
// admin audit record first (no record, no deletion) and tells the owner.
func (p *ProjectPageUseCaseImpl) ModerateDeleteProjectPage(
	projectPageId string,
	moderatorId string,
	reason string,
) error {
	reason, err := adminaudit.NormalizeReason(reason)
	if err != nil {
		return projectPage.ErrBadRequest
	}
	row, err := p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return err
	}
	ownerID := strings.TrimSpace(row.OwnerUserID)
	title := strings.TrimSpace(row.Title)
	if title == "" {
		title = "Untitled"
	}
	if p.audit != nil {
		size, _ := p.projectPageGateway.GetCurrentVersionSizeBytes(row.ID)
		if err := p.audit.Write(&models.AdminContentAuditDB{
			ActorUserID:  moderatorId,
			TargetUserID: ownerID,
			Action:       models.AuditProjectDelete,
			ObjectType:   "project",
			ObjectID:     row.ID,
			ObjectName:   title,
			SizeBytes:    size,
			Reason:       reason,
		}); err != nil {
			return err
		}
	}
	if err := p.projectGateway.DeleteProject(row.ID); err != nil {
		return err
	}
	if ownerID == "" || p.notificationGateway == nil {
		return nil
	}
	actionURL := "/projects/my"
	dedupeKey := "project_deleted:" + row.ID
	body := fmt.Sprintf("Ваш проект «%s» удалён модератором.\nПричина: %s", title, reason)
	_ = p.notificationGateway.CreateOrUpdateByDedupe(&models.UserNotificationDB{
		RecipientUserID: ownerID,
		Title:           "Проект удалён модератором",
		Body:            body,
		Kind:            "project_deleted",
		Severity:        "WARNING",
		Source:          "system",
		ActionURL:       &actionURL,
		DedupeKey:       &dedupeKey,
	})
	return nil
}

func (p *ProjectPageUseCaseImpl) SetLandingFeatured(
	projectPageId string,
	featured bool,
	sortOrder int,
) (*models.ProjectPageCore, error) {
	row, err := p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return nil, err
	}
	if featured {
		if !row.IsPublic {
			return nil, projectPage.ErrBadRequest
		}
		if sortOrder < 0 {
			sortOrder = 0
		}
	} else {
		sortOrder = 0
	}
	core, err := p.projectPageGateway.SetLandingFeatured(projectPageId, featured, sortOrder)
	if err != nil {
		return nil, err
	}
	core.AuthorUserId = row.OwnerUserID
	author := lookupAuthorInfo(row.OwnerUserID)
	core.AuthorName = author.Name
	core.AuthorAvatarId = author.AvatarID
	return core, nil
}

func (p *ProjectPageUseCaseImpl) ReorderLandingFeatured(items []projectPage.LandingFeaturedOrderItem) error {
	if len(items) == 0 {
		return projectPage.ErrBadRequest
	}
	return p.projectPageGateway.ReorderLandingFeatured(items)
}

func (p *ProjectPageUseCaseImpl) GetProjectJSONByToken(projectId string, token string) (string, error) {
	claims, err := playtoken.Parse(token)
	if err != nil {
		return "", auth.ErrInvalidAccessToken
	}
	if claims.ProjectID != projectId {
		return "", auth.ErrInvalidAccessToken
	}
	row, err := p.projectPageGateway.GetScratchProjectById(projectId)
	if err != nil {
		return "", err
	}
	if row.ID != projectId {
		return "", auth.ErrInvalidAccessToken
	}
	vmJSON := row.ScratchVMJSON
	// A copy issued without a template holds "{}" until the first save, and the player has only
	// this JSON then: scratch-vm cannot load it ("Non-ascii character in FixedAsciiString").
	if vmJSON == "" || vmJSON == "{}" {
		vmJSON = emptyProjectJson2
	}
	return vmJSON, nil
}

func (p *ProjectPageUseCaseImpl) IssuePlayToken(projectPageId string, viewerId string, role models.Role, backendBaseURL string) (*projectPage.PlayTokenHTTP, error) {
	row, err := p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return nil, err
	}
	if !access.Resolve(viewerId, row).CanRead && !access.SuperAdminReadsClassWork(role, row) {
		return nil, auth.ErrNotAccess
	}
	core, err := p.projectPageGateway.GetProjectPageById(projectPageId)
	if err != nil {
		return nil, err
	}
	token, expiresAt, err := playtoken.Issue(core.ProjectPageId, core.ProjectId)
	if err != nil {
		return nil, err
	}
	base := strings.TrimRight(backendBaseURL, "/")
	q := url.QueryEscape(token)
	playURL := ""
	if _, errSb3 := p.sb3Archive(projectPageId); errSb3 == nil {
		playURL = fmt.Sprintf("%s/projectPage/%s/play?token=%s", base, url.PathEscape(projectPageId), q)
	}
	jsonURL := fmt.Sprintf("%s/project/%s?token=%s", base, url.PathEscape(row.ID), q)
	return &projectPage.PlayTokenHTTP{
		PlayURL:   playURL,
		JSONURL:   jsonURL,
		ExpiresAt: expiresAt.UTC().Format("2006-01-02T15:04:05Z"),
	}, nil
}

func (p *ProjectPageUseCaseImpl) UploadProjectSb3(projectPageId string, uploaderId string, data []byte) error {
	row, err := p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return err
	}
	teacherEdit, err := checkSaveAccess(uploaderId, row)
	if err != nil {
		return err
	}
	// Both limits are the owner's: the project takes the owner's storage, whoever saves it.
	if err := p.enforceProjectSizeLimit(row.OwnerUserID, int64(len(data))); err != nil {
		return err
	}
	if err := p.enforceStorageQuota(row.OwnerUserID, projectPageId, int64(len(data))); err != nil {
		return err
	}
	if err := validateSb3Archive(data); err != nil {
		return err
	}
	vmJSON, extractErr := models.ProjectJSONFromSb3(data)
	if teacherEdit {
		// Save without a change: the student must not hear that their work was changed.
		if extractErr == nil && models.SameScratchContent(vmJSON, row.ScratchVMJSON) {
			return nil
		}
		err = p.projectPageGateway.SaveTeacherEdit(projectPageId, uploaderId, data)
	} else {
		err = p.projectPageGateway.SaveSb3Archive(projectPageId, uploaderId, data, "lk.upload")
	}
	if err != nil {
		return err
	}
	p.pruneAfterSave(row.ID)
	if extractErr == nil && strings.TrimSpace(vmJSON) != "" {
		updateErr := p.projectGateway.UpdateProject(&models.ProjectCore{
			ID:   row.ID,
			Json: vmJSON,
		})
		if updateErr != nil {
			return updateErr
		}
	}
	if teacherEdit {
		recordTeacherEdit(uploaderId, row, false)
	}
	return nil
}

// RestoreStudentVersion undoes a teacher's edit: the work is again what the student handed in.
func (p *ProjectPageUseCaseImpl) RestoreStudentVersion(projectPageId string, teacherId string) error {
	row, err := p.projectPageGateway.GetScratchProjectById(projectPageId)
	if err != nil {
		return err
	}
	if err := checkTeacherEdit(teacherId, row); err != nil {
		return err
	}
	data, err := p.projectPageGateway.RestoreStudentVersion(projectPageId)
	if err != nil {
		return err
	}
	vmJSON, err := models.ProjectJSONFromSb3(data)
	if err != nil {
		return err
	}
	if err := p.projectGateway.UpdateProject(&models.ProjectCore{ID: row.ID, Json: vmJSON}); err != nil {
		return err
	}
	recordTeacherEdit(teacherId, row, true)
	return nil
}

func recordTeacherEdit(teacherId string, row *models.ScratchProjectDB, restored bool) {
	if projectPage.TeacherEditRecorder != nil {
		projectPage.TeacherEditRecorder(teacherId, row, restored)
	}
}

func (p *ProjectPageUseCaseImpl) enforceProjectSizeLimit(ownerId string, newSize int64) error {
	if p.licensingGateway == nil || newSize <= 0 {
		return nil
	}
	ent, err := licensing.ResolveEntitlements(p.licensingGateway, ownerId)
	if err != nil {
		return err
	}
	maxMB := ent.MaxProjectSizeMB
	if maxMB <= 0 {
		return nil
	}
	if newSize > int64(maxMB)*1024*1024 {
		return projectPage.ErrProjectSizeExceeded
	}
	return nil
}

// enforceStorageQuota refuses only growth past the owner's account total (projects and
// files together, see storage.Quota): a save that keeps or shrinks a project always passes.
// projectPageId "" with newSize 0 is a new project, refused once the quota is used up.
func (p *ProjectPageUseCaseImpl) enforceStorageQuota(ownerUserID, projectPageId string, newSize int64) error {
	if p.quota == nil {
		return nil
	}
	if projectPageId == "" {
		return p.quota.AllowNewItem(ownerUserID)
	}
	currentSize, err := p.projectPageGateway.GetCurrentVersionSizeBytes(projectPageId)
	if err != nil {
		return err
	}
	return p.quota.AllowGrowth(ownerUserID, currentSize, newSize)
}

const defaultMaxUploadMB = 50

// MaxSb3UploadBytes is the largest .sb3 the owner may upload: the tariff's per-project
// size, capped by projectPage.maxUploadMB (which is also the cap for unlimited tariffs).
// The HTTP layer limits the request body with it, so oversized files are never read into memory.
func (p *ProjectPageUseCaseImpl) MaxSb3UploadBytes(ownerId string) (int64, error) {
	ceilingMB := viper.GetInt64("projectPage.maxUploadMB")
	if ceilingMB <= 0 {
		ceilingMB = defaultMaxUploadMB
	}
	ceiling := ceilingMB << 20
	if p.licensingGateway == nil {
		return ceiling, nil
	}
	ent, err := licensing.ResolveEntitlements(p.licensingGateway, ownerId)
	if err != nil {
		return 0, err
	}
	if ent.MaxProjectSizeMB <= 0 {
		return ceiling, nil
	}
	return min(int64(ent.MaxProjectSizeMB)<<20, ceiling), nil
}

func (p *ProjectPageUseCaseImpl) enforcePublishSizeLimit(authorId, projectPageId string) error {
	if p.licensingGateway == nil {
		return nil
	}
	ent, err := licensing.ResolveEntitlements(p.licensingGateway, authorId)
	if err != nil {
		return err
	}
	maxMB := ent.MaxProjectSizeMB
	if maxMB <= 0 {
		return nil
	}
	size, err := p.projectPageGateway.GetCurrentVersionSizeBytes(projectPageId)
	if err != nil {
		return err
	}
	if size > int64(maxMB)*1024*1024 {
		return projectPage.ErrProjectSizeExceeded
	}
	return nil
}

func (p *ProjectPageUseCaseImpl) enforcePublishProjectValid(
	projectPageId string,
	row *models.ScratchProjectDB,
) error {
	archive, err := p.projectPageGateway.GetLatestSb3Archive(projectPageId)
	if err != nil {
		if !errors.Is(err, projectPage.ErrSb3ArchiveNotFound) {
			return err
		}
		vmJSON := ""
		if row != nil {
			vmJSON = row.ScratchVMJSON
		}
		if vErr := validateScratchVMJSON(vmJSON); vErr != nil {
			return projectPage.ErrInvalidProjectFile
		}
		return nil
	}
	if vErr := validateSb3Archive(archive); vErr != nil {
		return projectPage.ErrInvalidProjectFile
	}
	return nil
}
