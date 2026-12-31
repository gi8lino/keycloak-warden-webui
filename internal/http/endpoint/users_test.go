package endpoint

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDirectoryPage(t *testing.T) {
	t.Parallel()
	items := make([]int, listPageSize+1)
	items[listPageSize] = 42
	rows, nav := listPage(items, url.Values{"page": {"2"}, "links-page": {"3"}}, "page", "/ui/admin/users")
	assert.Equal(t, []int{42}, rows)
	assert.Equal(t, "/ui/admin/users?links-page=3", nav.Previous)
	assert.Empty(t, nav.Next)
}
