package render

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tsvsheet/go-tsvsheet"
)

func TestCSVKeepsEachRow(t *testing.T) {
	t.Parallel()
	grid := tsvsheet.Grid{{"1"}, {""}, {}, {"", ""}, {"a\"b", "c,d", "e\nf"}, {"2"}}
	assert.Equal(t, "1\n\"\"\n\"\"\n,\n\"a\"\"b\",\"c,d\",\"e\nf\"\n2\n", written(t, All(grid, tsvsheet.View{}), CSV))
}
