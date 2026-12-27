package render

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tsvsheet/go-tsvsheet"
)

func TestMarkdownShowsAValueAsText(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]string{
		"a|b": `a\|b`, `a\|b`: `a\\\|b`, "<b>": `\<b\>`, "*x*": `\*x\*`, "_x_": `\_x\_`, "~~x~~": `\~\~x\~\~`,
		"[x](y)": `\[x\](y)`, "`x`": "\\`x\\`", "&lt;": `\&lt;`, "a\r\nb\rc\nd": "a<br>b<br>c<br>d",
	} {
		assert.Equal(t, "| "+want+" |\n| --- |\n", written(t, All(tsvsheet.Grid{{value}}, tsvsheet.View{}), Markdown))
	}
}

// A Markdown reader drops the cells of a row that is wider than the header.
func TestMarkdownRowsHaveTheSameWidth(t *testing.T) {
	t.Parallel()
	table := All(tsvsheet.Grid{{}, {"a", "b"}, {"c"}}, tsvsheet.View{})
	assert.Equal(t, "|  |  |\n| --- | --- |\n| a | b |\n| c |  |\n", written(t, table, Markdown))
	assert.Equal(t, "|  |\n| --- |\n", written(t, All(tsvsheet.Grid{{}}, tsvsheet.View{}), Markdown))
}
