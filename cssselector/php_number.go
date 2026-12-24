// Provenance: how PHP reads the numbers a `:nth-child()` series holds, modelled for
// symfony/css-selector v8.2.1 (MIT). See NOTICE.

package cssselector

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// phpNumber is a PHP value that is an integer until an integer operation overflows it into a
// float.
type phpNumber struct {
	isFloat bool
	integer int64
	float   float64
}

func (n phpNumber) isZero() bool {
	if n.isFloat {
		return n.float == 0
	}
	return n.integer == 0
}

// String is PHP's `(string)` cast of the value.
func (n phpNumber) String() string {
	if n.isFloat {
		return phpFloatString(n.float)
	}
	return strconv.FormatInt(n.integer, 10)
}

// phpDecrement is PHP's `$n - 1` for an integer: below the smallest integer the value becomes a
// float.
func phpDecrement(n int64) phpNumber {
	if n == math.MinInt64 {
		return phpNumber{isFloat: true, float: -9_223_372_036_854_775_808.0}
	}
	return phpNumber{integer: n - 1}
}

// phpDecrementValue is [phpDecrement] for a value that may be a float already.
func phpDecrementValue(n phpNumber) phpNumber {
	if n.isFloat {
		return phpNumber{isFloat: true, float: -9_223_372_036_854_775_808.0}
	}
	return phpDecrement(n.integer)
}

// phpTrim is PHP's `trim()`: it strips ASCII space, tab, LF, CR, NUL and vertical tab.
func phpTrim(s string) string {
	return strings.Trim(s, " \t\n\r\x00\x0b")
}

// phpNumericInt is PHP's `(int)` cast of a string that `is_numeric()` accepts, or false for any
// other string.
//
// An integer string outside the integer range clamps to the largest or the smallest integer. Every
// other numeric string goes through its float first (see [phpFloatToInt]).
func phpNumericInt(s string) (int64, bool) {
	trimmed := phpTrim(s)
	negative := strings.HasPrefix(trimmed, "-")
	body := strings.TrimPrefix(strings.TrimPrefix(trimmed, "+"), "-")
	mantissa, exponent, hasExponent := strings.Cut(body, "e")
	if !hasExponent {
		mantissa, exponent, hasExponent = strings.Cut(body, "E")
	}
	before, after, hasAfter := strings.Cut(mantissa, ".")
	if !allDigits(before) || hasAfter && !allDigits(after) || before == "" && after == "" {
		return 0, false
	}
	if hasExponent {
		exponent = strings.TrimPrefix(strings.TrimPrefix(exponent, "+"), "-")
		if exponent == "" || !allDigits(exponent) {
			return 0, false
		}
	}
	if !hasAfter && !hasExponent {
		// An integer string.
		before = strings.TrimLeft(before, "0")
		if before == "" {
			return 0, true
		}
		if negative && before == "9223372036854775808" {
			return math.MinInt64, true
		}
		var value uint64
		if len(before) > 19 {
			value = uint64(math.MaxInt64)
		} else {
			parsed, err := strconv.ParseUint(before, 10, 64)
			if err != nil || parsed > uint64(math.MaxInt64) {
				parsed = uint64(math.MaxInt64)
			}
			value = parsed
		}
		if negative {
			return -int64(value), true
		}
		return int64(value), true
	}
	f, err := strconv.ParseFloat(trimmed, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, false
	}
	return phpFloatToInt(f), true
}

func allDigits(part string) bool {
	for i := 0; i < len(part); i++ {
		if !isASCIIDigit(part[i]) {
			return false
		}
	}
	return true
}

// phpFloatToInt is PHP's `(int)` cast of a float: towards zero, the largest or the smallest
// integer outside the range, and 0 for NaN and the infinities.
func phpFloatToInt(f float64) int64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	truncated := math.Trunc(f)
	switch {
	case truncated >= math.MaxInt64:
		return math.MaxInt64
	case truncated <= math.MinInt64:
		return math.MinInt64
	}
	return int64(truncated)
}

// phpFloatString is PHP's `(string)` cast of a float with the default precision of 14: at most 14
// significant digits, rounding half to even. Scientific notation (`1.0E+14`, `1.5E-7`) when the
// rounded value has 15 digits or more before the point, or starts with 4 zeros after it;
// otherwise plain, with trailing zeros dropped.
func phpFloatString(val float64) string {
	switch {
	case math.IsNaN(val):
		return "NAN"
	case math.IsInf(val, 1):
		return "INF"
	case math.IsInf(val, -1):
		return "-INF"
	case val == 0:
		if math.Signbit(val) {
			return "-0"
		}
		return "0"
	}

	mantissa, exponentText, _ := strings.Cut(strconv.FormatFloat(math.Abs(val), 'e', 13, 64), "e")
	exponent, _ := strconv.Atoi(exponentText)

	if exponent < -4 || exponent > 13 {
		digits := strings.ReplaceAll(mantissa, ".", "")
		trimmed := strings.TrimRight(digits, "0")
		fraction := "0"
		if len(trimmed) > 1 {
			fraction = trimmed[1:]
		}
		sign, exponentSign := "", "+"
		if math.Signbit(val) {
			sign = "-"
		}
		if exponent < 0 {
			exponentSign, exponent = "-", -exponent
		}
		return sign + trimmed[:1] + "." + fraction + "E" + exponentSign + strconv.Itoa(exponent)
	}

	decimals := 13 - exponent
	if decimals == 0 {
		return strconv.FormatFloat(val, 'f', 0, 64)
	}
	return strings.TrimSuffix(strings.TrimRight(strconv.FormatFloat(val, 'f', decimals, 64), "0"), ".")
}
