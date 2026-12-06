// Package pagination parses offset-pagination query parameters and renders the
// matching response meta (API_SPEC §1: `?page=1&perPage=20` →
// `{"page":1,"perPage":20,"total":142}`).
package pagination

import (
	"net/url"
	"strconv"
)

// Defaults and bounds for offset pagination. MaxPage keeps the row offset
// ((page-1) * perPage) far inside the int32 the database queries take: an
// unbounded page wrapped the offset negative, and Postgres refused it with a
// 500. A page that far out is empty anyway.
const (
	DefaultPerPage = 20
	MaxPerPage     = 100
	MaxPage        = 1_000_000
)

// Params is a validated page request. Page is 1-based.
type Params struct {
	Page    int
	PerPage int
}

// Offset is the row offset for Page.
func (p Params) Offset() int {
	return (p.Page - 1) * p.PerPage
}

// FromQuery reads page and perPage (per_page is accepted as an alias).
// Missing, malformed or out-of-range values fall back to the defaults or are
// clamped, so a list request never fails on its paging parameters.
func FromQuery(q url.Values) Params {
	page := atoiOr(q.Get("page"), 1)
	switch {
	case page < 1:
		page = 1
	case page > MaxPage:
		page = MaxPage
	}
	raw := q.Get("perPage")
	if raw == "" {
		raw = q.Get("per_page")
	}
	perPage := atoiOr(raw, DefaultPerPage)
	switch {
	case perPage < 1:
		perPage = DefaultPerPage
	case perPage > MaxPerPage:
		perPage = MaxPerPage
	}
	return Params{Page: page, PerPage: perPage}
}

func atoiOr(s string, fallback int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return n
}

// Meta is the offset-pagination response meta. Unlike response.Meta it always
// emits every field, so an empty page still reports total 0.
type Meta struct {
	Page    int `json:"page"`
	PerPage int `json:"perPage"`
	Total   int `json:"total"`
}

// NewMeta builds the meta for a page of results out of total.
func NewMeta(p Params, total int) Meta {
	return Meta{Page: p.Page, PerPage: p.PerPage, Total: total}
}
