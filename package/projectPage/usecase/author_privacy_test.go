package usecase

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/lmsdb"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/projectPage"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/projectPage/access"
)

// Fictional people. 101 is an adult author, 102 a kid account, 103 has an email for a username.
var privacyProfiles = map[string]*lmsdb.AuthUserProfile{
	"101": {ID: 101, Username: "robo_fox", Email: "fox.mail@example.test", ProfileName: "Вымышленная Лиса Тестовна"},
	"102": {ID: 102, Username: "k-abc123", Email: "k-abc123@kids.robbo.invalid", ProfileName: "Вымышленный Ребёнок"},
	"103": {ID: 103, Username: "owl@example.test", Email: "owl@example.test", ProfileName: "Вымышленная Сова"},
}

func stubLMS(t *testing.T) {
	t.Helper()
	oldLoad, oldSearch, oldReader := loadAuthorProfile, searchPublicAuthorIDs, access.CohortTeacherReader
	t.Cleanup(func() {
		loadAuthorProfile, searchPublicAuthorIDs, access.CohortTeacherReader = oldLoad, oldSearch, oldReader
	})
	loadAuthorProfile = func(id string) (*lmsdb.AuthUserProfile, error) { return privacyProfiles[id], nil }
	access.CohortTeacherReader = func(teacherID, _, cohortID string) bool {
		return teacherID == "teacher-own" && cohortID == "c1"
	}
}

func privacyUseCase(ownerID string) (*ProjectPageUseCaseImpl, *models.ScratchProjectDB) {
	cohort := "c1"
	row := &models.ScratchProjectDB{ID: "p1", OwnerUserID: ownerID, IsPublic: true, EdxCohortID: &cohort}
	pages := &lockPageGateway{row: row}
	return &ProjectPageUseCaseImpl{projectPageGateway: pages, projectGateway: &lockProjectsGateway{pages: pages}}, row
}

func TestAuthorNameByRole(t *testing.T) {
	stubLMS(t)
	const full, public = "Вымышленная Лиса Тестовна", "robo_fox"
	cases := []struct {
		name   string
		viewer string
		role   models.Role
		want   string
	}{
		{"guest", "", models.Anonymous, public},
		{"other student", "555", models.Student, public},
		{"class teacher", "teacher-own", models.Teacher, full},
		{"other teacher", "teacher-other", models.Teacher, public},
		{"owner", "101", models.Student, full},
		{"super admin", "1", models.SuperAdmin, full},
	}
	for _, c := range cases {
		uc, _ := privacyUseCase("101")
		core, err := uc.GetProjectPageById("p1", c.viewer, c.role)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if core.AuthorName != c.want {
			t.Errorf("%s: author = %q, want %q", c.name, core.AuthorName, c.want)
		}
	}
}

func TestGuestIsNotTheOwnerOfAnOwnerlessProject(t *testing.T) {
	if seesAuthorFullName("", models.Anonymous, &models.ScratchProjectDB{}) {
		t.Fatal("an empty viewer id must not match an empty owner id")
	}
}

func TestPublicAuthorName(t *testing.T) {
	for id, want := range map[string]string{
		"101": "robo_fox",
		"102": "Ученик",
		"103": "User 103",
		"999": "User 999",
	} {
		if got := publicAuthorName(id, privacyProfiles[id]); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}

func TestPublicAuthorNameWhenLMSFails(t *testing.T) {
	stubLMS(t)
	loadAuthorProfile = func(string) (*lmsdb.AuthUserProfile, error) { return nil, errors.New("lms down") }
	if got := lookupPublicAuthorInfo("101").Name; got != "User 101" {
		t.Fatalf("name = %q", got)
	}
}

// The catalog gives the public name to everyone, so nothing in it depends on the viewer.
func TestPublicListHasNoFullName(t *testing.T) {
	stubLMS(t)
	searchPublicAuthorIDs = func(string) ([]int64, error) { return nil, nil }
	for id, profile := range privacyProfiles {
		uc, _ := privacyUseCase(id)
		pages := []*models.ProjectPageCore{{ProjectPageId: "p1"}}
		uc.enrichPublicList(pages)
		raw, _ := json.Marshal(pages[0])
		for _, secret := range []string{profile.ProfileName, profile.Email} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("author %s: the list holds %q", id, secret)
			}
		}
	}
}

func TestCommentAuthorHasNoFullName(t *testing.T) {
	stubLMS(t)
	for id, want := range map[string]string{"101": "robo_fox", "102": "Ученик", "103": "User 103"} {
		got := lookupCommentAuthor(id)
		if got.FullName != "" || got.Nickname != want || got.ID != id {
			t.Errorf("%s: %+v, want nickname %q and no full name", id, got, want)
		}
	}
}

func TestPublicSearchAsksOnlyForPublicNames(t *testing.T) {
	stubLMS(t)
	var asked string
	searchPublicAuthorIDs = func(q string) ([]int64, error) {
		asked = q
		return []int64{101, 0}, nil
	}
	if got := lookupAuthorIDsForQuery(" fox "); asked != "fox" || len(got) != 1 || got[0] != "101" {
		t.Fatalf("asked %q, got %v", asked, got)
	}
	searchPublicAuthorIDs = func(string) ([]int64, error) { return nil, errors.New("lms down") }
	if got := lookupAuthorIDsForQuery("fox"); got != nil {
		t.Fatalf("LMS error: got %v, want none", got)
	}
}

func TestKidAccountCannotPublish(t *testing.T) {
	stubLMS(t)
	uc, row := privacyUseCase("102")
	row.IsPublic, row.EdxCohortID = false, nil
	_, err := uc.UpdateProjectPage(&models.ProjectPageCore{ProjectPageId: "p1", IsShared: true}, "102", models.Student)
	if !errors.Is(err, projectPage.ErrKidCannotPublish) {
		t.Fatalf("err = %v, want ErrKidCannotPublish", err)
	}
	if w := uc.projectPageGateway.(*lockPageGateway).writes; len(w) != 0 {
		t.Fatalf("writes reached storage: %v", w)
	}
	// A kid still edits a private project.
	if _, err := uc.UpdateProjectPage(&models.ProjectPageCore{ProjectPageId: "p1", Title: "Игра"}, "102", models.Student); err != nil {
		t.Fatalf("private edit: %v", err)
	}
}

func TestPublishCheckFailsClosed(t *testing.T) {
	stubLMS(t)
	if err := checkOwnerMayPublish("101"); err != nil {
		t.Fatalf("adult: %v", err)
	}
	loadAuthorProfile = func(string) (*lmsdb.AuthUserProfile, error) { return nil, errors.New("lms down") }
	if err := checkOwnerMayPublish("102"); err == nil {
		t.Fatal("without the LMS the server cannot tell a kid account, so it must refuse")
	}
}
