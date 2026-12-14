package usecase

import (
	"errors"
	"testing"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/edx"
)

func TestValidCourseKey(t *testing.T) {
	for _, id := range []string{"course-v1:TestOrg+02+2022", "course-v1:ROBBO+scratch_1.0+2026-T1"} {
		if !validCourseKey(id) {
			t.Errorf("%q must be accepted", id)
		}
	}
	for _, id := range []string{
		"", "..", "../../../user/v1/accounts/someone", "course-v1:A+B+C/../../x",
		"course-v1:A+B+C?username=x", "course-v1:A+B+C#x", "course-v1:A+B", "course-v1:A+B+C%2F..",
		"Org/Course/Run",
	} {
		if validCourseKey(id) {
			t.Errorf("%q must be refused", id)
		}
	}
}

// A malformed key is refused before any request: the LMS is called with the service token.
func TestGetCourseContentRefusesMalformedKey(t *testing.T) {
	p := &EdxApiUseCaseImpl{}
	if _, err := p.GetCourseContent("../../../user/v1/accounts/someone"); !errors.Is(err, edx.ErrIncorrectInputParam) {
		t.Fatalf("err = %v, want ErrIncorrectInputParam", err)
	}
}
