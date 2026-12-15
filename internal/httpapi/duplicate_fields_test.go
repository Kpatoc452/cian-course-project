package httpapi

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"cian/internal/entity"
)

func TestDuplicatePaymentFieldAliases(t *testing.T) {
	for _, raw := range []string{
		`{"amount_kopecks":5000,"AMOUNT_KOPECKS":15000}`,
		`{"amount_kopecks":5000,"amount_\u006bopecks":15000}`,
	} {
		q := request{Request: httptest.NewRequest("POST", "/payments", strings.NewReader(raw))}
		if _, err := body[entity.PaymentDetails](q); !errors.Is(err, errJSON) {
			t.Errorf("expected invalid JSON for %s, got %v", raw, err)
		}
	}
}
