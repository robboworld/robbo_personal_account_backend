package delegate

import (
	"errors"
	"testing"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/auth"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
)

type deniedUseCase struct{}

func (deniedUseCase) GetProjectById(string, string) (*models.ProjectCore, error) {
	return nil, auth.ErrNotAccess
}

// Someone else's private project: the handler must get ErrNotAccess (403), not a nil-pointer panic (500).
func TestGetProjectByIdPassesAccessErrorThrough(t *testing.T) {
	d := &ProjectDelegateImpl{deniedUseCase{}}
	if _, err := d.GetProjectById("p1", "u2"); !errors.Is(err, auth.ErrNotAccess) {
		t.Fatalf("err = %v, want auth.ErrNotAccess", err)
	}
}
