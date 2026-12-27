// Rounding a number the way a reader sees it.
//
// Binary floating point stores 1.005 as a hair less than 1.005, so scaling it
// by a hundred and rounding gives 1 where every reader of the cell expects
// 1.01. The rounding therefore works on the decimal digits a cell shows
// (formatNumber), not on the binary value behind them: what is rounded is what
// is written.
package engine

import (
	"math/big"
	"strconv"
	"strings"
)

// digitString is a run of decimal digits.
type digitString string

// round rounds half away from zero to the given number of decimal places; a
// negative count rounds to tens, hundreds, and so on. A number that has no
// digit to drop is returned as it is.
func round(n floatVal, places decimalPlaces) floatVal {
	unsigned, isNegative := strings.CutPrefix(formatNumber(n), "-")
	whole, fraction, _ := strings.Cut(unsigned, ".")
	digits := digitString(whole + fraction)
	dropped := len(fraction) - int(places)
	if dropped <= 0 {
		return n
	}
	if dropped > len(digits) {
		return 0
	}
	rounded := scaled(roundedUp(digits, decimalPlaces(dropped)), places)
	if isNegative {
		return -rounded
	}
	return rounded
}

// roundedUp drops the last digits, adding one to what is left when the first
// dropped digit is five or more.
func roundedUp(digits digitString, dropped decimalPlaces) *big.Int {
	cut := len(digits) - int(dropped)
	kept, _ := new(big.Int).SetString("0"+string(digits[:cut]), 10)
	if digits[cut] >= '5' {
		kept.Add(kept, big.NewInt(1))
	}
	return kept
}

// scaled is the float nearest to digits × 10^-places.
func scaled(digits *big.Int, places decimalPlaces) floatVal {
	n, _ := strconv.ParseFloat(digits.String()+"e"+strconv.Itoa(-int(places)), 64)
	return floatVal(n)
}
