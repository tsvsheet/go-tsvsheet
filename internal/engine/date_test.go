package engine_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tsvsheet/go-tsvsheet/internal/engine"
)

func TestDate_SerialRange(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"date(2200,1,1)": "2200-01-01", "date(2500,6,30)": "2500-06-30", "date(1600,2,29)": "1600-02-29",
		"date(1,1,1)": "0001-01-01", "date(1,1,0)": "#NUM!", "0+date(1,1,1)": "-693593",
		"date(9999,12,31)": "9999-12-31", "date(9999,12,32)": "#NUM!", "0+date(9999,12,31)": "2958465",
		"year(2958466)": "#NUM!", "year(2958465.9)": "9999", "year(-693594)": "#NUM!",
		"date(584554051280,1,1)": "#NUM!", "date(-584554047228,1,1)": "#NUM!", "date(10^9,1,1)": "#NUM!", "date(2026,-10^9,1)": "#NUM!", "date(2026,1,10^8)": "#NUM!",
		"edate(45000,10^9)": "#NUM!", "eomonth(45000,-10^9)": "#NUM!", "edate(45000,10^30)": "#VALUE!",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}

func TestDate_MonthsEndWhereTheMonthEnds(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"edate(date(2026,1,31),1)": "2026-02-28", "edate(date(2024,1,31),1)": "2024-02-29",
		"edate(date(2026,3,31),-1)": "2026-02-28", "edate(date(2026,3,30),1)": "2026-04-30",
		"edate(date(2024,2,29),12)": "2025-02-28", "edate(date(2026,12,1),1)": "2027-01-01",
		"eomonth(date(2026,1,31),1)": "2026-02-28", "eomonth(date(2026,12,5),0)": "2026-12-31",
		"days(date(2026,1,2)+0.1,date(2026,1,1)+0.9)": "1", "days(1.5,3.2)": "-2", "days(-0.5,0)": "-1",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}

// TestDate_EverySecondOfADayReadsBack holds the conversion to whole seconds:
// the serial of a clock time names that time again.
func TestDate_EverySecondOfADayReadsBack(t *testing.T) {
	t.Parallel()

	sheet, err := engine.Parse([]byte("=now()\t=hour(A1)&\":\"&minute(A1)&\":\"&second(A1)\n"))
	require.NoError(t, err)
	midnight := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, engine.Grid{{"2026-12-26", "0:0:0"}}, sheet.ComputeAt(midnight))
	for second := 1; second < 24*60*60; second += 7 {
		at := midnight.Add(time.Duration(second) * time.Second)
		clock := fmt.Sprintf("%d:%d:%d", at.Hour(), at.Minute(), at.Second())
		require.Equal(t, engine.Grid{{at.Format(time.DateTime), clock}}, sheet.ComputeAt(at))
	}
}

func TestDate_IsANumber(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"isnumber(date(2026,1,1))": "TRUE", "n(date(2026,1,1))": "46023", "type(date(2026,1,1))": "1",
		"istext(date(2026,1,1))": "FALSE", "count(date(2026,1,1),1)": "2", "value(date(2026,1,1))": "46023",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}
