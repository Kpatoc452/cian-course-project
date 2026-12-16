package entity

import (
	"strings"
	"testing"
)

func TestReviewValidation(t *testing.T) {
	for _, tc := range []struct {
		rating  int
		comment string
		valid   bool
	}{
		{1, "Тихо", true}, {5, strings.Repeat("я", 2000), true},
		{0, "Тихо", false}, {6, "Тихо", false}, {4, " \n\t", false},
		{3, "a\x00b", false}, {2, strings.Repeat("я", 2001), false},
	} {
		d := ReviewDetails{Rating: tc.rating, Comment: tc.comment}
		if d.Valid() != tc.valid {
			t.Errorf("rating=%d, comment bytes=%d: want valid=%t", tc.rating, len(tc.comment), tc.valid)
		}
	}
}
