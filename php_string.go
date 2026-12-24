// Provenance: PHP's `==` between two strings, with which symfony/dom-crawler v8.2.1 (MIT) matches
// the values of a choice field, modelled here. See NOTICE.

package domcrawler

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// numericString is what PHP's `_is_numeric_string_ex()` read in a string: an integer, or a double
// that oflow says came from an integer with too many digits for an `int` (1, or -1 below zero),
// or else from a fraction or an exponent (0).
type numericString struct {
	isDouble bool
	int      int64
	double   float64
	oflow    int8
}

// smartStrcmp is PHP's `zendi_smart_strcmp()`: the order of `<`, `==` and `>` between two strings,
// as -1, 0 and 1.
//
// Two numeric strings compare as numbers, so "1" == "1.0" and "01" == "1", and two other strings
// as bytes. PHP reads the numbers with care where a double could lose what tells two long
// integers apart.
func smartStrcmp(first, second string) int {
	asBytes := func() int { return strings.Compare(first, second) }
	a, aOK := isNumericString(first)
	b, bOK := isNumericString(second)
	if !aOK || !bOK {
		return asBytes()
	}

	// Two integers with too many digits on the same side, and the doubles may have lost what
	// tells them apart.
	if a.oflow != 0 && a.oflow == b.oflow && a.double-b.double == 0 {
		return asBytes()
	}
	if a.isDouble || b.isDouble {
		switch {
		case !a.isDouble:
			// An integer against an integer with too many digits: the side of that one counts.
			if b.oflow != 0 {
				if b.oflow > 0 {
					return -1
				}
				return 1
			}
			a.double = float64(a.int)
		case !b.isDouble:
			if a.oflow != 0 {
				if a.oflow > 0 {
					return 1
				}
				return -1
			}
			b.double = float64(b.int)
		case a.double == b.double && !isFinite(a.double):
			// Two that overflowed with the same sign: a numeric comparison would be inaccurate.
			return asBytes()
		}
		switch difference := a.double - b.double; {
		case difference > 0:
			return 1
		case difference < 0:
			return -1
		default:
			return 0
		}
	}
	switch {
	case a.int < b.int:
		return -1
	case a.int > b.int:
		return 1
	}
	return 0
}

func isFinite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

// phpFloatString writes a float as PHP's `(string)` cast does: 14 significant digits, and a
// mantissa with a decimal point before an exponent.
func phpFloatString(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NAN"
	case math.IsInf(v, 1):
		return "INF"
	case math.IsInf(v, -1):
		return "-INF"
	}
	out := strconv.FormatFloat(v, 'G', 14, 64)
	// PHP writes 1.0E+18 where Go writes 1E+18.
	if i := strings.IndexAny(out, "Ee"); i > 0 && !strings.ContainsAny(out[:i], ".") {
		out = out[:i] + ".0" + out[i:]
	}
	return out
}

// phpLooseEq tells whether two option values are equal as PHP's `==` compares them, which
// `ChoiceFormField` relies on: "1" equals "1.0" and "01".
func phpLooseEq(first, second string) bool {
	return smartStrcmp(first, second) == 0
}

// isNumericString is PHP's `_is_numeric_string_ex()` with no error allowed: whitespace, a sign,
// digits, a fraction or an exponent, and whitespace again make a number; anything else is not one.
func isNumericString(text string) (numericString, bool) {
	isWhitespace := func(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == 0x0B || b == 0x0C }
	at := -1
	for i := 0; i < len(text); i++ {
		if !isWhitespace(text[i]) {
			at = i
			break
		}
	}
	if at < 0 {
		return numericString{}, false
	}
	start := at
	negative := text[at] == '-'
	if text[at] == '-' || text[at] == '+' {
		at++
	}

	digits := 0
	var value uint64
	var oflow int8
	var number float64
	hasDouble := false
	byteAt := func(i int) byte {
		if i < len(text) {
			return text[i]
		}
		return 0
	}
	if isASCIIDigit(byteAt(at)) {
		for at < len(text) && text[at] == '0' {
			at++
		}

		// Up to 20 digits make an integer; a fraction, an exponent or one digit more makes a
		// double.
		isDouble := false
		for digits < 20 && at < len(text) {
			b := text[at]
			if isASCIIDigit(b) {
				value = value*10 + uint64(b-'0')
				digits++
				at++
				continue
			}
			switch b {
			case '.':
				isDouble = true
			case 'e', 'E':
				exponent := at + 1
				if e := byteAt(exponent); e == '-' || e == '+' {
					exponent++
				}
				isDouble = isASCIIDigit(byteAt(exponent))
			}
			break
		}
		if digits >= 20 {
			isDouble = true
			oflow = 1
			if negative {
				oflow = -1
			}
		}
		if isDouble {
			end, parsed := phpStrtod(text[start:])
			at = start + end
			number, hasDouble = parsed, true
		}
	} else if byteAt(at) == '.' && isASCIIDigit(byteAt(at+1)) {
		end, parsed := phpStrtod(text[start:])
		at = start + end
		number, hasDouble = parsed, true
	} else {
		return numericString{}, false
	}

	digitsEnd := at

	// Whitespace may follow; anything else does not make the string a number.
	for at < len(text) && isWhitespace(text[at]) {
		at++
	}
	if at != len(text) {
		return numericString{}, false
	}
	if hasDouble {
		return numericString{isDouble: true, double: number, oflow: oflow}, true
	}

	// 19 digits overflow unless they come before the smallest integer, or are that very one.
	if digits == 19 {
		comparison := 0
		const smallest = "9223372036854775808"
		for i := 0; i < 19; i++ {
			if digit, bound := text[digitsEnd-19+i], smallest[i]; digit != bound {
				if digit < bound {
					comparison = -1
				} else {
					comparison = 1
				}
				break
			}
		}
		if comparison == 0 && digitsEnd < len(text) {
			comparison = 1
		}
		if comparison > 0 || comparison == 0 && !negative {
			_, parsed := phpStrtod(text[start:])
			oflow = 1
			if negative {
				oflow = -1
			}
			return numericString{isDouble: true, double: parsed, oflow: oflow}, true
		}
	}

	integer := int64(value)
	if negative {
		integer = -integer
	}
	return numericString{int: integer, oflow: oflow}, true
}

// phpStrtod is `zend_strtod()` on the number at the start of text, which is its sign or first
// digit: how many bytes it took, and the double. Its grammar is that of `strtod()`: digits, a
// fraction, and an exponent that has digits.
func phpStrtod(text string) (int, float64) {
	digits := func(from int) int {
		for from < len(text) && isASCIIDigit(text[from]) {
			from++
		}
		return from
	}
	end := 0
	if len(text) > 0 && (text[0] == '-' || text[0] == '+') {
		end = 1
	}
	end = digits(end)
	if end < len(text) && text[end] == '.' {
		end = digits(end + 1)
	}
	if end < len(text) && (text[end] == 'e' || text[end] == 'E') {
		exponent := end + 1
		if exponent < len(text) && (text[exponent] == '-' || text[exponent] == '+') {
			exponent++
		}
		if after := digits(exponent); after > exponent {
			end = after
		}
	}
	number, err := strconv.ParseFloat(text[:end], 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return end, 0
	}
	return end, number
}
