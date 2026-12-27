package render

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tsvsheet/go-tsvsheet"
)

func TestHTMLShowsAValueAsText(t *testing.T) {
	t.Parallel()
	table := All(tsvsheet.Grid{{`<b>&"`}}, tsvsheet.View{}).WithClass(`x"y`)
	assert.Equal(
		t,
		"<table class=\"x&#34;y\">\n<tr><td>&lt;b&gt;&amp;&#34;</td></tr>\n</table>\n",
		written(t, table, HTML),
	)
}

func TestHTMLOfHeaderRowsOnly(t *testing.T) {
	t.Parallel()
	table := All(tsvsheet.Grid{{"a"}}, tsvsheet.View{HeaderRows: tsvsheet.Selection{1: true, 2: true}})
	want := "<table class=\"tsvsheet\">\n<thead>\n<tr><th>a</th></tr>\n</thead>\n</table>\n"
	assert.Equal(t, want, written(t, table, HTML))
}
