package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFunctionsIsSortedUniqueLowercase states the catalog's shape contract:
// sorted, duplicate-free, and canonical-lowercase throughout, so a consumer
// can binary-search it and render it without normalizing.
func TestFunctionsIsSortedUniqueLowercase(t *testing.T) {
	t.Parallel()

	fns := Functions()
	require.NotEmpty(t, fns)
	assert.True(t, slices.IsSorted(fns))
	assert.Len(t, slices.Compact(slices.Clone(fns)), len(fns), "no duplicates")
	for _, fn := range fns {
		assert.Equal(t, FunctionName(funcName(fn)), fn)
		assert.NotContains(t, string(fn), " ")
	}
}

// TestFunctionsAgreesWithIsKnownFunc holds the catalog and the dispatch
// answer together from both sides reachable by a test: every listed name is
// known, and the family lists the catalog enumerates are the very slices the
// predicates read — so a name added to a family cannot appear in one surface
// and not the other.
func TestFunctionsAgreesWithIsKnownFunc(t *testing.T) {
	t.Parallel()

	for _, fn := range Functions() {
		assert.True(t, bool(isKnownFunc(funcName(fn))), "catalog lists %q; dispatch must know it", fn)
	}
}

// TestFunctionsCarriesEveryFamily spot-pins one member of each contributing
// surface — the eager registry, the inspectors, and every lazy family — so a
// family silently dropped from the enumeration is a named failure.
func TestFunctionsCarriesEveryFamily(t *testing.T) {
	t.Parallel()

	fns := Functions()
	for _, want := range []FunctionName{
		"sum",        // eager registry
		"isblank",    // inspectors
		"if",         // conditionals
		"now",        // clocks
		"volatile",   // the volatility wrapper
		"rand",       // draws
		"vlookup",    // table
		"countif",    // criteria
		"sort",       // arrays
		"movingavg",  // timeseries
		"digest",     // crypto ranges
		"textjoin",   // lazy text
		"sheet",      // embedding
		"importcell", // imports
	} {
		assert.Contains(t, fns, want)
	}
}

// TestFunctionsExcludesTheMetaFunction states the deliberate absence: `named`
// is not callable — it exists only in the |@ clause — and a catalog offering
// it as a function would teach the misplacement Check refuses.
func TestFunctionsExcludesTheMetaFunction(t *testing.T) {
	t.Parallel()

	assert.NotContains(t, Functions(), FunctionName(metaFnNamed))
}

// arities is how many arguments each eager builtin takes: the fewest and the
// most, where -1 is any number. Every sheet that calls a function relies on it,
// so a change here is a change of the language and not of the registry alone.
var arities = map[[2]argCount]string{
	{0, 0}: "false na pi true",
	{1, -1}: "and average avg count counta countblank geomean max median min mode or product stdev stdevp sum " +
		"sumsq var varp xor",
	{1, 1}: "abs acos asin atan base64 char clean code cos cosh crc32 datevalue day degrees emaildomain " +
		"emailuser emailvalid exp hex hour int len ln log10 lower minute month not output proper radians " +
		"second sha256 sha512 sign sin sinh sqrt sqrtpi t tan tanh trim trunc unbase64 unhex unichar " +
		"unicode upper urldecode urlencode urlfragment urlhost urlpath urlscheme value year",
	{1, 2}:  "jsonkeys jsonlen jsontype left log right round weekday",
	{2, -1}: "large npv small",
	{2, 2}:  "atan2 days edate eomonth exact jsonget mod power quotient regexextract regexmatch urlquery",
	{2, 3}:  "find hmac search",
	{3, 3}:  "date jsonset mid sln",
	{3, 5}:  "fv pmt pv",
	{4, 4}:  "replace",
}

// TestEagerFunctionsTakeTheirArity holds the registry to that list.
func TestEagerFunctionsTakeTheirArity(t *testing.T) {
	t.Parallel()

	listed := 0
	for bounds, names := range arities {
		for name := range strings.FieldsSeq(names) {
			listed++
			fn, isKnown := functions[name]
			require.True(t, isKnown, name)
			assert.Equal(t, bounds, [2]argCount{fn.minArgs, fn.maxArgs}, name)
		}
	}
	assert.Len(t, functions, listed, "a function without an entry in the list")
}

// TestAcceptsTheBoundsOfTheArity proves that the fewest and the most arguments
// are both allowed, and no others.
func TestAcceptsTheBoundsOfTheArity(t *testing.T) {
	t.Parallel()

	bounded, variadic := function{minArgs: 2, maxArgs: 3}, function{minArgs: 1, maxArgs: -1}
	for n, want := range map[argCount]bool{1: false, 2: true, 3: true, 4: false} {
		assert.Equal(t, want, bounded.accepts(n), "%d of 2 to 3", n)
	}
	for n, want := range map[argCount]bool{0: false, 1: true, 100: true} {
		assert.Equal(t, want, variadic.accepts(n), "%d of 1 or more", n)
	}
}
