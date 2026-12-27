package engine_test

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tsvsheet/go-tsvsheet/internal/engine"
)

func TestRegexReplace_AgreesWithTheStandardLibrary(t *testing.T) {
	t.Parallel()

	texts := []string{"", "a", "abcabc", "a1b22c", "héé", "$1"}
	patterns := []string{"", "a", "(a)(b)?", "[0-9]+", "b*", "(?P<name>[a-c])", "é", "z"}
	replacements := []string{
		"",
		"x",
		"$0$0",
		"$1-$2",
		"${name}!",
		"$$",
		"$$1",
		"$",
		"a$",
		"${1",
		"$1x",
		"${1}x",
		"$$$0",
	}
	for _, pattern := range patterns {
		for _, text := range texts {
			for _, replacement := range replacements {
				want := regexp.MustCompile(pattern).ReplaceAllString(text, replacement)
				got := formula1(t, `regexreplace("`+text+`","`+pattern+`","`+replacement+`")`)
				assert.Equal(t, want, got, "%q in %q by %q", pattern, text, replacement)
			}
		}
	}
}

func TestRegexReplace_Refusals(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "#VALUE!", formula1(t, `regexreplace("a","(","b")`))
	assert.Equal(t, "#VALUE!", formula1(t, `regexreplace("a","b")`))
	assert.Equal(t, "#DIV/0!", formula1(t, `regexreplace(1/0,"a","b")`))

	limits := engine.DefaultLimits()
	limits.ResultBytes = 8
	assert.Equal(t, "aaaaaaaa", computeWithCell(t, `=regexreplace("aaaa","a","$0$0")`+"\n", limits))
	assert.Equal(t, "#LIMIT!", computeWithCell(t, `=regexreplace("aaaa","a","$0$0$0")`+"\n", limits))
	assert.Equal(t, "#LIMIT!", computeWithCell(t, `=regexreplace("aaaaaa","^a","bbbb")`+"\n", limits))
}
