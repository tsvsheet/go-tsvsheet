// Date serials: a date is a count of days from 1899-12-30, and the time of day
// is the fraction. The conversions work in whole seconds, so a serial whose
// fraction binary floating point stores a hair short of 09:00:00 reads as
// 09:00:00 and not as 08:59:59.
package engine

import (
	"math"
	"time"
)

// secondsPerDay is the number of seconds one unit of a date serial holds.
const secondsPerDay = 24 * 60 * 60

// The date serials this engine reads: 0001-01-01 up to the last second of
// 9999-12-31 — the dates an ISO date can write. TestDate_SerialRange states the
// two ends.
const (
	firstDateSerial  floatVal = -693593
	beyondDateSerial floatVal = 2958466
)

// maxDatePart bounds the year, month, day and month-offset arguments of the
// date functions, so that the calendar arithmetic stays within range.
const maxDatePart = 10_000_000

// excelEpoch is serial 0 (1899-12-30), so 1900-01-01 is serial 2. tsvsheet uses
// a plain day count from this epoch (no 1900 leap-year bug).
func excelEpoch() time.Time { return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC) }

// isDateSerial reports whether a serial names a date that can be written.
func isDateSerial(serial floatVal) bool {
	return serial >= firstDateSerial && serial < beyondDateSerial
}

// serialToTime converts a date serial to the UTC time at its nearest second.
func serialToTime(serial floatVal) time.Time {
	seconds := math.Round(float64(serial) * secondsPerDay)
	return time.Unix(excelEpoch().Unix()+int64(seconds), 0).UTC()
}

// daySerial is the whole-day serial for a time's calendar date.
func daySerial(t time.Time) floatVal {
	return elapsedDays(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC))
}

// datetimeSerial is the serial including the time-of-day fraction.
func datetimeSerial(t time.Time) floatVal {
	return elapsedDays(time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC))
}

// elapsedDays is how many days, with their fraction, a moment is past the
// epoch.
func elapsedDays(moment time.Time) floatVal {
	return floatVal(float64(moment.Unix()-excelEpoch().Unix()) / secondsPerDay)
}

// dateValue wraps a date/time serial number; it renders as an ISO date and
// coerces to its serial in arithmetic. A serial that names no writable date is
// #NUM!.
func dateValue(serial floatVal) Value {
	if !isDateSerial(serial) {
		return errorValue(ErrNum)
	}
	return Value{kind: kindDate, num: float64(serial)}
}

// renderSerial renders a serial as an ISO date, adding a time when the serial
// is not at midnight.
func renderSerial(serial floatVal) string {
	t := serialToTime(serial)
	if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
		return t.Format(time.DateOnly)
	}
	return t.Format(time.DateTime)
}
