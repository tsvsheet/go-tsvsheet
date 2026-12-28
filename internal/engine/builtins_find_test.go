package engine_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tsvsheet/go-tsvsheet/internal/engine"
)

func TestFind_PositionsCountCharacters(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		`find("b","éb")`: "2", `search("B","ééb")`: "3", `find("é","éaé",2)`: "3", `find("","é",2)`: "2",
		`find("B","abB")`: "3", `search("B","abB")`: "2", `find("a","aa",1)`: "1", `search("x","aXx",2)`: "2",
		`find("b","é",3)`: "#VALUE!", `find("a","éa",0)`: "#VALUE!",
		`mid("ééb",find("b","ééb"),1)`: "b", `replace("ééb",find("b","ééb"),1,"c")`: "ééc",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}

func TestSubstitute_ReplacesOccurrences(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		`substitute("abc","","x")`: "abc", `substitute("","a","x")`: "", `substitute("aaa","a","")`: "",
		`substitute("aaa","a","b",1)`: "baa", `substitute("aaa","a","b",3)`: "aab", `substitute("aaa","a","b",4)`: "aaa",
		`substitute("aXbXc","X","--",2)`: "aXb--c", `substitute("aaaa","aa","b")`: "bb",
		`substitute("a","a","b",-1)`: "#VALUE!", `substitute("a","a","b",10^30)`: "#VALUE!",
		`substitute("a","b")`: "#VALUE!", `substitute("a","b","c",1,2)`: "#VALUE!", `substitute(1/0,"b","c")`: "#DIV/0!",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}

func TestSubstitute_StopsAtTheByteBudget(t *testing.T) {
	t.Parallel()

	limits := engine.DefaultLimits()
	limits.ResultBytes = 8
	assert.Equal(t, "bbbbbbbb", computeWithCell(t, `=substitute("aaaa","a","bb")`+"\n", limits))
	assert.Equal(t, "#LIMIT!", computeWithCell(t, `=substitute("aaaa","a","bbb")`+"\n", limits))
	assert.Equal(t, "#LIMIT!", computeWithCell(t, `=substitute("aaaa","a","bbbbbb",1)`+"\n", limits))
	assert.Equal(t, "#LIMIT!", computeWithCell(t, `=replace("aaaa",1,0,"bbbbb")`+"\n", limits))
	assert.Equal(t, strings.Repeat("a", 4), computeWithCell(t, `=substitute("aaaa","b","cccccccc")`+"\n", limits))
}
