package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRounding_WorksOnTheShownDecimal(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"round(1.005,2)": "1.01", "round(0.285,2)": "0.29", "round(1.15*3,1)": "3.5", // 3.4499999999999997
		"round(-1.005,2)": "-1.01", "round(2.5)": "3", "round(-2.5)": "-3", "round(0.5)": "1", "round(0.49)": "0",
		"round(1234.5678,-2)": "1200", "round(1250,-2)": "1300", "round(50,-2)": "100", "round(49,-2)": "0",
		"round(5,-2)": "0", "round(-5,-3)": "0", "round(99.995,2)": "100", "round(0.0004,3)": "0",
		"round(5,400)": "5", "round(5,10^30)": "5", "round(5,-10^30)": "0", "round(1.25,1)": "1.3",
		"round(2/3,20)=2/3": "TRUE",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}
