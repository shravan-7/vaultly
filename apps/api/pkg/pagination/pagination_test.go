package pagination_test

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/pkg/pagination"
)

func TestFromQuery(t *testing.T) {
	cases := []struct {
		query         string
		page, perPage int
	}{
		{"", 1, 20},
		{"page=3&perPage=10", 3, 10},
		{"page=2&per_page=5", 2, 5},
		{"page=0&perPage=0", 1, 20},
		{"page=-4&perPage=-1", 1, 20},
		{"page=x&perPage=y", 1, 20},
		{"perPage=1000", 1, 100},
	}
	for _, tc := range cases {
		q, err := url.ParseQuery(tc.query)
		require.NoError(t, err)
		p := pagination.FromQuery(q)
		assert.Equalf(t, tc.page, p.Page, "page for %q", tc.query)
		assert.Equalf(t, tc.perPage, p.PerPage, "perPage for %q", tc.query)
	}
	assert.Equal(t, 20, pagination.Params{Page: 3, PerPage: 10}.Offset())
}
