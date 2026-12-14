package usecase

import (
	"errors"
	"testing"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/payments"
)

func TestGetOrderOfSomeoneElseLooksMissing(t *testing.T) {
	gw := &fakeGateway{orders: map[string]*models.OrderCore{
		"1": {OrderNumber: "LK-1", LmsUserID: "797"},
	}}
	u := &PaymentsUseCaseImpl{gateway: gw}
	if _, err := u.GetOrder("797", "LK-1"); err != nil {
		t.Fatalf("owner: %v", err)
	}
	// The real gateway answers ErrOrderNotFound for a missing number; another's must match it.
	if _, err := u.GetOrder("798", "LK-1"); !errors.Is(err, payments.ErrOrderNotFound) {
		t.Fatalf("someone else's order: %v, want ErrOrderNotFound", err)
	}
}
