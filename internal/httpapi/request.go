package httpapi

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"cian/internal/core"
	"cian/internal/entity"
)

const (
	decimalBase = 10
	int64Bits   = 64
)

type request struct {
	context.Context
	*http.Request
	actor entity.Actor
	id    int64
	page  core.Page
	query url.Values
}

func (q *request) parse() error {
	var err error
	if s := q.PathValue("id"); s != "" {
		q.id, err = strconv.ParseInt(s, decimalBase, int64Bits)
		if err != nil || q.id < 1 {
			return core.ErrInvalid
		}
	}
	q.query, err = url.ParseQuery(q.URL.RawQuery)
	if err != nil {
		return core.ErrInvalid
	}
	for _, vs := range q.query {
		if len(vs) != 1 || strings.ContainsRune(vs[0], 0) {
			return core.ErrInvalid
		}
	}
	q.page.Limit = core.DefaultPageSize
	if q.query.Has("limit") {
		q.page.Limit, err = strconv.Atoi(q.query.Get("limit"))
		if err != nil || q.page.Limit < 1 || q.page.Limit > core.MaxPageSize {
			return core.ErrInvalid
		}
	}
	if q.query.Has("offset") {
		q.page.Offset, err = strconv.Atoi(q.query.Get("offset"))
		if err != nil || q.page.Offset < 0 {
			return core.ErrInvalid
		}
	}
	return nil
}

var errJSON = errors.New("expected a single JSON object with unique, known fields")
var errUnexpectedBody = errors.New("expected an empty request body")

func body[T any](q request) (T, error) {
	var in *T
	// v2 rejects duplicate struct fields even when their JSON spellings differ.
	// Retain the existing case-insensitive mapping and significant underscores.
	err := jsonv2.UnmarshalRead(q.Body, &in, jsonv2.RejectUnknownMembers(true),
		jsonv2.MatchCaseInsensitiveNames(true), json.MatchCaseSensitiveDelimiter(true))
	if err != nil || in == nil {
		var zero T
		return zero, errJSON
	}
	return *in, nil
}
