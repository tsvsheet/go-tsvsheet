package engine_test

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tsvsheet/go-tsvsheet/internal/engine"
)

func TestFinancial_Values(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"round(pmt(0.05 / 12, 60, 20000), 2)":  "-377.42",
		"pmt(0, 10, 1000)":                     "-100", // zero rate
		"round(fv(0.05 / 12, 60, -377.42), 2)": "25666.86",
		"fv(0, 5, -100)":                       "500", // zero rate
		"round(pv(0.05, 10, -1000), 2)":        "7721.73",
		"pv(0, 5, -100)":                       "500", // zero rate
		"round(npv(0.1, 100, 200, 300), 2)":    "481.59",
		"sln(10000, 1000, 5)":                  "1800",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}

func TestFinancial_Errors(t *testing.T) {
	t.Parallel()

	assert.Equal(t, string(engine.ErrDiv), formula1(t, "sln(1000, 0, 0)")) // zero life

	// A1 is text; a non-numeric argument in any position propagates #VALUE!.
	for _, expr := range []string{
		"=pmt(A1, 10, 1000)", "=pmt(0.05, 10, 1000, A1)", "=fv(A1, 5, -100)",
		"=pv(A1, 5, -100)", "=npv(A1, 100)", "=npv(0.1, A1)", "=sln(A1, 0, 5)",
	} {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, "#VALUE!", cellAt(t, compute(t, "hi\t"+expr+"\n"), 0, 1))
		})
	}
}

func TestFinancial_NpvAtMinusOneHundredPercent(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		`npv(-1,5)`:   "#DIV/0!",
		`npv(-0.5,1)`: "2",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}

// balanceAfter pays an annuity off period by period, as its definition says:
// each period adds the interest, and the payment comes before it (due 1) or
// after it (due 0). Excel counts what is received as positive.
func balanceAfter(rate float64, periods int, payment, present float64, due int) float64 {
	balance := present
	for range periods {
		balance = (balance+payment*float64(due))*(1+rate) + payment*float64(1-due)
	}
	return balance
}

// TestFinancial_AnnuityBalances checks PMT, FV and PV against that schedule, with
// each of their arguments in use: at the end, the balance and the future value
// cancel out.
func TestFinancial_AnnuityBalances(t *testing.T) {
	t.Parallel()

	const periods, payment, present, future = 12, -150.0, 1000.0, 250.0
	for _, rate := range []float64{0, 0.02} {
		for due := range 2 {
			call := func(name string, third, fourth float64) float64 {
				expr := fmt.Sprintf("%s(%v, %d, %v, %v, %d)", name, rate, periods, third, fourth, due)
				value, err := strconv.ParseFloat(formula1(t, expr), 64)
				require.NoError(t, err, expr)
				return value
			}
			assert.InDelta(t, -future, balanceAfter(rate, periods, call("pmt", present, future), present, due), 1e-6)
			assert.InDelta(t, -call("fv", payment, present), balanceAfter(rate, periods, payment, present, due), 1e-6)
			assert.InDelta(t, -future, balanceAfter(rate, periods, payment, call("pv", payment, future), due), 1e-6)
		}
	}
}
