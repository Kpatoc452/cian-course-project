package entity

import (
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MinRating       = 1
	MaxRating       = 5
	MaxReviewLength = 2000
)

type ReviewDetails struct {
	Rating  int    `json:"rating"`
	Comment string `json:"comment"`
}

type ReviewInput struct {
	ContractID int64 `json:"contract_id"`
	ReviewDetails
}

type Review struct {
	ReviewInput
	CreatedAt time.Time `json:"created_at"`
}

func (d ReviewDetails) Valid() bool {
	return d.Rating >= MinRating && d.Rating <= MaxRating && strings.TrimSpace(d.Comment) != "" && !strings.ContainsRune(d.Comment, 0) && utf8.RuneCountInString(d.Comment) <= MaxReviewLength
}
