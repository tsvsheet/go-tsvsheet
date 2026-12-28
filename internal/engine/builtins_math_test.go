package engine_test

import (
	"math"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tsvsheet/go-tsvsheet/internal/engine"
)

// num formats a float as tsvsheet renders it.
func num(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }

// displayed is what a reader sees for a value whose exact float needs more
// than the fifteen significant digits a computed number is written with
// (SPECIFICATION §5.2). It is spelled out rather than derived from the
// engine's own formatter: a test that formats the expectation the same way the
// code does would agree with any rule, including a wrong one.
func displayed(x float64) string {
	switch x {
	case math.Pi:
		return "3.14159265358979"
	case math.Sqrt(math.Pi):
		return "1.77245385090552"
	case math.Pi / 4:
		return "0.785398163397448"
	default:
		return num(x)
	}
}

func TestMath_HappyPaths(t *testing.T) {
	t.Parallel()

	// A1=2, C1=3, D1=4 (B1 holds the formula).
	cases := map[string]string{
		"pi()":                displayed(math.Pi),
		"sign(-D1)":           "-1",
		"sign(D1)":            "1",
		"sign(D1 - D1)":       "0",
		"sign(0.5)":           "1",
		"sign(-0.5)":          "-1",
		"int(3.9)":            "3",
		"trunc(-3.9)":         "-3",
		"sqrt(144)":           "12",
		"sqrtpi(1)":           displayed(math.Sqrt(math.Pi)),
		"power(A1, 10)":       "1024",
		"exp(0)":              "1",
		"ln(1)":               "0",
		"log10(1000)":         "3",
		"log(8, A1)":          "3", // base 2
		"log(100)":            "2", // default base 10
		"quotient(17, 5)":     "3",
		"product(A1, C1, D1)": "24",
		"sumsq(C1, D1)":       "25", // 9 + 16
		"cos(0)":              "1",
		"sin(0)":              "0",
		"tan(0)":              "0",
		"asin(0)":             "0",
		"acos(1)":             "0",
		"atan(0)":             "0",
		"atan2(1, 1)":         displayed(math.Atan2(1, 1)),
		"sinh(0)":             "0",
		"cosh(0)":             "1",
		"tanh(0)":             "0",
		"degrees(pi())":       "180",
		"radians(180)":        displayed(math.Pi),
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}

func TestMath_DomainErrorsAreNum(t *testing.T) {
	t.Parallel()

	// A NaN or infinite result is #NUM! (Excel domain error / overflow).
	for _, expr := range []string{"sqrt(-1)", "ln(-1)", "asin(2)", "exp(1000)"} {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, string(engine.ErrNum), formula1(t, expr))
		})
	}
}

func TestMath_ZeroAndEmptyEdges(t *testing.T) {
	t.Parallel()

	assert.Equal(t, string(engine.ErrDiv), formula1(t, "quotient(1, 0)")) // divide by zero
	assert.Equal(t, "1", cellAt(t, compute(t, "\t=product(A1)\n"), 0, 1)) // empty product is 1
}

func TestMath_NonNumericIsValueError(t *testing.T) {
	t.Parallel()

	// A1 is text; each numeric math builtin reports #VALUE! via its operands.
	cases := []string{
		"=sqrt(A1)", "=power(A1, 2)", "=power(2, A1)", "=log(A1)", "=log(8, A1)",
		"=quotient(A1, 1)", "=quotient(1, A1)", "=product(A1)", "=sumsq(A1)",
		"=atan2(A1, 1)", "=atan2(1, A1)", "=sign(A1)",
	}
	for _, expr := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, "#VALUE!", cellAt(t, compute(t, "hi\t"+expr+"\n"), 0, 1))
		})
	}
}

func TestMath_ExactPowersHaveWholeLogarithms(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		`int(log(1000))`:    "3",
		`int(log(1000,10))`: "3",
		`int(log10(1000))`:  "3",
		`int(log(8,2))`:     "3",
		`int(log(125,5))`:   "3",
		`int(log(243,3))`:   "5",
		`log(0.001,10)`:     "-3",
		`log(2,4)`:          "0.5",
		`log(1,7)`:          "0",
		`log(5,1)`:          "#DIV/0!",
		`log(1,1)`:          "#DIV/0!",
		`log(0)`:            "#NUM!",
		`log(-1)`:           "#NUM!",
		`log(2,0)`:          "#NUM!",
		`log(2,-2)`:         "#NUM!",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}

func TestMath_Atan2OfTheOriginHasNoAngle(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		`atan2(0,0)`:        "#DIV/0!",
		`atan2(1,0)`:        "0",
		`atan2(0,1)=pi()/2`: "TRUE",
		`atan2(-1,0)=pi()`:  "TRUE",
		`atan2("x",1)`:      "#VALUE!",
		`atan2(1,"x")`:      "#VALUE!",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}
