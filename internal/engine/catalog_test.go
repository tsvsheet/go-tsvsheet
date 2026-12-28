package engine

import (
	"math"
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
	none := function{}
	assert.True(t, none.accepts(0))
	assert.False(t, none.accepts(1), "1 of none")
	for n, want := range map[argCount]bool{0: false, 1: true, 100: true} {
		assert.Equal(t, want, variadic.accepts(n), "%d of 1 or more", n)
	}
}

// lazyCall is how a function that reads its own arguments is called: valid
// arguments in order, and how many of them it takes at least. A step of 2 means
// that the arguments come in pairs. isVariadic marks a function without a most.
type lazyCall struct {
	args       string
	atLeast    int
	step       int
	isVariadic boolResult
}

// lazyCalls has an entry for every function that is not in the eager registry.
var lazyCalls = map[string]lazyCall{
	"if":           {args: "TRUE; 1; 2", atLeast: 3},
	"ifs":          {args: "FALSE; 1; TRUE; 2", atLeast: 2, step: 2, isVariadic: true},
	"iferror":      {args: "1; 2", atLeast: 2},
	"ifna":         {args: "1; 2", atLeast: 2},
	"switch":       {args: "1; 1; 3; 2; 4", atLeast: 3, isVariadic: true},
	"choose":       {args: "1; 1; 2", atLeast: 2, isVariadic: true},
	"today":        {},
	"now":          {},
	"isnow":        {args: `"M noon"`, atLeast: 1},
	"volatile":     {args: `1; "5s"`, atLeast: 1},
	"rand":         {},
	"random":       {},
	"randbetween":  {args: "1; 2", atLeast: 2},
	"randarray":    {args: "2; 2", atLeast: 1},
	"tick":         {},
	"frame":        {},
	"rows":         {args: "B1:C2", atLeast: 1},
	"columns":      {args: "B1:C2", atLeast: 1},
	"index":        {args: "B1:C2; 1; 1", atLeast: 2},
	"match":        {args: "1; B1:B2; 0", atLeast: 2},
	"vlookup":      {args: "1; B1:C2; 1; FALSE", atLeast: 3},
	"hlookup":      {args: "1; B1:C2; 1; FALSE", atLeast: 3},
	"countif":      {args: "B1:B2; 1", atLeast: 2},
	"sumif":        {args: "B1:B2; 1; C1:C2", atLeast: 2},
	"averageif":    {args: "B1:B2; 1; C1:C2", atLeast: 2},
	"sequence":     {args: "2; 2", atLeast: 1},
	"transpose":    {args: "B1:C2", atLeast: 1},
	"unique":       {args: "B1:B2", atLeast: 1},
	"sort":         {args: "B1:B2", atLeast: 1},
	"filter":       {args: "B1:B2; B1:B2", atLeast: 2},
	"flatten":      {args: "B1:C2", atLeast: 1},
	"movingavg":    {args: "B1:B2; 1", atLeast: 2},
	"ema":          {args: "B1:B2; 1", atLeast: 2},
	"rollingmin":   {args: "B1:B2; 1", atLeast: 2},
	"rollingmax":   {args: "B1:B2; 1", atLeast: 2},
	"cumsum":       {args: "B1:B2", atLeast: 1},
	"digest":       {args: `B1:C2; "sha256"`, atLeast: 1},
	"verify":       {args: `rept("00",64); rept("00",32); B1:C2`, atLeast: 3},
	"rept":         {args: `"a"; 2`, atLeast: 2},
	"concat":       {args: "1; 2", atLeast: 1, isVariadic: true},
	"concatenate":  {args: "1; 2", atLeast: 1, isVariadic: true},
	"textjoin":     {args: `","; TRUE; 1; 2`, atLeast: 3, isVariadic: true},
	"substitute":   {args: `"aa"; "a"; "b"; 1`, atLeast: 3},
	"regexreplace": {args: `"a"; "a"; "b"`, atLeast: 3},
	"sheet":        {args: `"other.tsvt"; 1`, atLeast: 1, isVariadic: true},
	"input":        {args: "1", atLeast: 1},
	"importcell":   {args: `"x"`, atLeast: 1},
	"importrow":    {args: `"x"`, atLeast: 1},
	"importcolumn": {args: `"x"`, atLeast: 1},
	"importrange":  {args: `"x"`, atLeast: 1},
	"importsheet":  {args: `"x"`, atLeast: 1},
}

// TestLazyFunctionsTakeTheirArity calls each of them with every number of
// arguments up to one too many. #VALUE! is the answer to a wrong number and to
// no other.
func TestLazyFunctionsTakeTheirArity(t *testing.T) {
	t.Parallel()

	for name, call := range lazyCalls {
		var args []string
		if call.args != "" {
			args = strings.Split(call.args, "; ")
		}
		most := len(args)
		for n := range most + 2 {
			given := append(slices.Clone(args), "1")[:min(n, most+1)]
			isTaken := n >= call.atLeast && (bool(call.isVariadic) || n <= most) && n%max(call.step, 1) == 0

			got := computedFormula(t, name+"("+strings.Join(given, ",")+")")
			assert.Equal(t, !isTaken, got == string(ErrValue), "%s with %d arguments is %s", name, n, got)
		}
	}
}

// TestEveryFunctionHasAnArity proves that the two lists together are the catalog.
func TestEveryFunctionHasAnArity(t *testing.T) {
	t.Parallel()

	for _, fn := range Functions() {
		_, isEager := functions[string(fn)]
		_, isLazy := lazyCalls[string(fn)]
		_, isInspector := inspectors[string(fn)]
		assert.True(t, isEager || isLazy || isInspector, "%s is in no list", fn)
	}
	for name := range inspectors {
		assert.NotEqual(t, string(ErrValue), computedFormula(t, name+"(1)"), name)
		assert.Equal(t, string(ErrValue), computedFormula(t, name+"()"), name)
		assert.Equal(t, string(ErrValue), computedFormula(t, name+"(1,1)"), name)
	}
}

// computedFormula is the value of a formula in A1, beside the numbers 1 to 4 in
// B1:C2.
func computedFormula(t *testing.T, formula string) string {
	t.Helper()
	sheet, err := Parse([]byte("=" + formula + "\t1\t2\n\t3\t4\n"))
	require.NoError(t, err, formula)
	return sheet.Compute()[0][0]
}

// TestPassRNG_IsSplitMix64 holds the generator to the published sequence of the
// algorithm for the seed 0. A sheet shows the same draws on every host only while
// each implementation follows it.
func TestPassRNG_IsSplitMix64(t *testing.T) {
	t.Parallel()

	rng := newPassRNG(0)
	for _, want := range []uint64{0xE220A8397B1DCDAF, 0x6E789E6AA1B965F4, 0x06C45D188009454F, 0xF88BB8A8724C81EC} {
		assert.Equal(t, want, rng.next())
	}

	assert.Equal(t, math.Ldexp(0xE220A8397B1DCDAF>>11, -53), newPassRNG(0).float64(), "the top 53 bits as a fraction")
}

// TestChainLink_VisitsEveryCellOfItsSpans walks two spans, one of them named from
// its far corner, row by row.
func TestChainLink_VisitsEveryCellOfItsSpans(t *testing.T) {
	t.Parallel()

	link := chainLink{spans: []Span{
		{From: Address{Row: 2, Col: 3}, To: Address{Row: 1, Col: 1}},
		{From: Address{Row: 5, Col: 0}, To: Address{Row: 5, Col: 0}},
	}}
	var visited []Address
	for at, rest, isFound := link.next(); isFound; at, rest, isFound = rest.next() {
		visited = append(visited, at)
	}
	assert.Equal(t, []Address{
		{Row: 1, Col: 1},
		{Row: 1, Col: 2},
		{Row: 1, Col: 3},
		{Row: 2, Col: 1},
		{Row: 2, Col: 2},
		{Row: 2, Col: 3},
		{Row: 5, Col: 0},
	}, visited)
}
