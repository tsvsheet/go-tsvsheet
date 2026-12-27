package engine

import (
	"math"
	"time"
)

// argTime decodes the first argument as a date serial into a time; a
// non-numeric argument is #VALUE!, and a serial that names no date is #NUM!.
func argTime(args []Value) (time.Time, Value) {
	serial, bad := args[0].asNumber()
	if bad.isError() {
		return time.Time{}, bad
	}
	if !isDateSerial(floatVal(serial)) {
		return time.Time{}, errorValue(ErrNum)
	}
	return serialToTime(floatVal(serial)), Value{}
}

// The date-component builtins decode a serial and read one field.
func fnYear(args []Value) Value   { return dateField(args, timeYear) }
func fnMonth(args []Value) Value  { return dateField(args, timeMonth) }
func fnDay(args []Value) Value    { return dateField(args, timeDay) }
func fnHour(args []Value) Value   { return dateField(args, timeHour) }
func fnMinute(args []Value) Value { return dateField(args, timeMinute) }
func fnSecond(args []Value) Value { return dateField(args, timeSecond) }

func timeYear(t time.Time) floatVal   { return floatVal(t.Year()) }
func timeMonth(t time.Time) floatVal  { return floatVal(t.Month()) }
func timeDay(t time.Time) floatVal    { return floatVal(t.Day()) }
func timeHour(t time.Time) floatVal   { return floatVal(t.Hour()) }
func timeMinute(t time.Time) floatVal { return floatVal(t.Minute()) }
func timeSecond(t time.Time) floatVal { return floatVal(t.Second()) }

// dateField reads one numeric field from the first argument's date.
func dateField(args []Value, field func(t time.Time) floatVal) Value {
	t, bad := argTime(args)
	if bad.isError() {
		return bad
	}
	return numberValue(field(t))
}

// fnWeekday is the day of week of the first argument's date. The optional second
// argument is Excel's return_type numbering: 1 (default) Sunday=1..Saturday=7;
// 2 Monday=1..Sunday=7; 3 Monday=0..Sunday=6. Any other type is #NUM!.
func fnWeekday(args []Value) Value {
	t, bad := argTime(args)
	if bad.isError() {
		return bad
	}
	return weekdayNumber(t.Weekday(), args)
}

// weekdayType reads the optional return_type argument, defaulting to 1.
func weekdayType(args []Value) (int, Value) {
	if len(args) < 2 {
		return 1, Value{}
	}
	n, bad := intArg(args[1])
	return int(n), bad
}

// weekdayNumber maps a Go weekday (Sunday=0..Saturday=6) to Excel's numbering for
// the requested return_type.
func weekdayNumber(wd time.Weekday, args []Value) Value {
	kind, bad := weekdayType(args)
	if bad.isError() {
		return bad
	}
	sun := int(wd) // Sunday=0 … Saturday=6
	switch kind {
	case 1:
		return numberValue(floatVal(sun + 1)) // Sunday=1 … Saturday=7
	case 2:
		return numberValue(floatVal((sun+6)%7 + 1)) // Monday=1 … Sunday=7
	case 3:
		return numberValue(floatVal((sun + 6) % 7)) // Monday=0 … Sunday=6
	default:
		return errorValue(ErrNum)
	}
}

// fnDate builds a date serial from year, month, day (each normalized).
func fnDate(args []Value) Value {
	parts, bad := threeInts(args)
	if bad.isError() {
		return bad
	}
	t := time.Date(parts[0], time.Month(parts[1]), parts[2], 0, 0, 0, 0, time.UTC)
	return dateValue(daySerial(t))
}

// threeInts reads the first three arguments as calendar parts.
func threeInts(args []Value) ([3]int, Value) {
	var out [3]int
	for i := range out {
		n, bad := datePart(args[i])
		if bad.isError() {
			return out, bad
		}
		out[i] = n
	}
	return out, Value{}
}

// datePart reads a year, month, day or month offset; one too large for any
// calendar is #NUM!.
func datePart(arg Value) (int, Value) {
	n, bad := intArg(arg)
	if bad.isError() {
		return 0, bad
	}
	if n < -maxDatePart || n > maxDatePart {
		return 0, errorValue(ErrNum)
	}
	return int(n), Value{}
}

// fnEdate is the date the given whole number of months from a serial. The day
// of the month stays, except where the month is too short for it: one month
// after January 31 is the last day of February, not a day in March.
func fnEdate(args []Value) Value {
	t, months, bad := timeAndOffset(args)
	if bad.isError() {
		return bad
	}
	last := monthEnd(t, monthOffset(months))
	return dateValue(daySerial(last) - floatVal(last.Day()-min(t.Day(), last.Day())))
}

// monthOffset is a number of whole months, which may be negative.
type monthOffset int

// monthEnd is the last day of the month that is offset months from t's month.
func monthEnd(t time.Time, offset monthOffset) time.Time {
	return time.Date(t.Year(), t.Month()+time.Month(offset)+1, 0, 0, 0, 0, 0, time.UTC)
}

// fnEomonth is the last day of the month, offset by whole months.
func fnEomonth(args []Value) Value {
	t, months, bad := timeAndOffset(args)
	if bad.isError() {
		return bad
	}
	return dateValue(daySerial(monthEnd(t, monthOffset(months))))
}

// timeAndOffset reads a serial and a whole-month offset.
func timeAndOffset(args []Value) (time.Time, int, Value) {
	t, bad := argTime(args)
	if bad.isError() {
		return time.Time{}, 0, bad
	}
	months, bad := datePart(args[1])
	if bad.isError() {
		return time.Time{}, 0, bad
	}
	return t, months, Value{}
}

// fnDays is the number of days from the second date to the first.
func fnDays(args []Value) Value {
	end, be := args[0].asNumber()
	if be.isError() {
		return be
	}
	start, bs := args[1].asNumber()
	if bs.isError() {
		return bs
	}
	return numberValue(floatVal(math.Floor(end) - math.Floor(start)))
}

// fnDatevalue parses an ISO date (YYYY-MM-DD) to a serial; a bad date is
// #VALUE!.
func fnDatevalue(args []Value) Value {
	t, err := time.Parse(time.DateOnly, argText(args, 0))
	if err != nil {
		return errorValue(ErrValue)
	}
	return dateValue(daySerial(t))
}
