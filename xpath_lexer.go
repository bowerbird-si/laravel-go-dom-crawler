// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT); the tokens are those libxml2's XPath
// lexer reads, as PHP's `DOMXPath` shows them. See NOTICE.

package domcrawler

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

type xpTokenKind uint8

const (
	tokLParen xpTokenKind = iota
	tokRParen
	tokLBracket
	tokRBracket
	tokDot
	tokDotDot
	tokAt
	tokComma
	tokDoubleColon
	tokSlash
	tokDoubleSlash
	tokPipe
	tokPlus
	tokMinus
	tokEq
	tokNe
	tokLt
	tokLe
	tokGt
	tokGe
	tokStar
	tokAnd
	tokOr
	tokDiv
	tokMod
	tokNumber
	tokLiteral
	tokName
	tokPrefixWildcard
	tokEof
)

// xpToken is one token of an XPath expression. For tokName, prefix is nil or bound, and text the
// local name; for tokPrefixWildcard, text is the prefix; for tokNumber, number its value; for
// tokLiteral, text its text.
type xpToken struct {
	kind   xpTokenKind
	text   string
	prefix *string
	number float64
}

// lexXPath reads an XPath expression as libxml2's `xmlXPathCompExpr()` reads it.
func lexXPath(input string) ([]xpToken, error) {
	length := len(input)
	tokens := make([]xpToken, 0, 16)
	isValue := func(n int) bool {
		switch tokens[n].kind {
		case tokRParen, tokRBracket, tokDot, tokDotDot, tokNumber, tokLiteral, tokName,
			tokPrefixWildcard, tokStar:
			return true
		}
		return false
	}
	push := func(kind xpTokenKind) {
		tokens = append(tokens, xpToken{kind: kind})
	}
	for i := 0; i < length; {
		// XML's blanks only: libxml2 stops with "Invalid expression" on any other control
		// character outside a literal.
		c := input[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}

		// The previous token decides whether `*`, `and`, `or`, `div` and `mod` are operators. A
		// `*` that follows a value is the multiplication operator, so a name after it, `div`
		// included, is a node test.
		prevIsValue := false
		if n := len(tokens) - 1; n >= 0 {
			prevIsValue = isValue(n) && !(tokens[n].kind == tokStar && n >= 1 && isValue(n-1))
		}

		switch c {
		case '(':
			push(tokLParen)
			i++
		case ')':
			push(tokRParen)
			i++
		case '[':
			push(tokLBracket)
			i++
		case ']':
			push(tokRBracket)
			i++
		case '@':
			push(tokAt)
			i++
		case ',':
			push(tokComma)
			i++
		case '|':
			push(tokPipe)
			i++
		case '+':
			push(tokPlus)
			i++
		case '-':
			push(tokMinus)
			i++
		case '=':
			push(tokEq)
			i++
		case '!':
			if i+1 < length && input[i+1] == '=' {
				push(tokNe)
				i += 2
				continue
			}
			return nil, xpathSyntax("Unexpected character '%c' at offset %d in XPath expression.", c, i)
		case '<':
			if i+1 < length && input[i+1] == '=' {
				push(tokLe)
				i += 2
			} else {
				push(tokLt)
				i++
			}
		case '>':
			if i+1 < length && input[i+1] == '=' {
				push(tokGe)
				i += 2
			} else {
				push(tokGt)
				i++
			}
		case '/':
			if i+1 < length && input[i+1] == '/' {
				push(tokDoubleSlash)
				i += 2
			} else {
				push(tokSlash)
				i++
			}
		case ':':
			if i+1 < length && input[i+1] == ':' {
				push(tokDoubleColon)
				i += 2
				continue
			}
			return nil, xpathSyntax("Unexpected character '%c' at offset %d in XPath expression.", c, i)
		case '*':
			push(tokStar)
			i++
		case '.':
			if i+1 < length && input[i+1] == '.' {
				push(tokDotDot)
				i += 2
			} else if i+1 < length && isASCIIDigit(input[i+1]) {
				end, number := lexXPathNumber(input, i)
				tokens = append(tokens, xpToken{kind: tokNumber, number: number})
				i = end
			} else {
				push(tokDot)
				i++
			}
		case '\'', '"':
			i++
			start := i
			for i < length && input[i] != c {
				// A control character that XML 1.0 does not allow as a character ends the
				// literal where it stands: libxml2 stops with "Unfinished literal".
				if input[i] < 0x20 && input[i] != '\t' && input[i] != '\n' && input[i] != '\r' {
					return nil, xpathSyntax("Unclosed XPath string literal.")
				}
				i++
			}
			if i >= length {
				return nil, xpathSyntax("Unclosed XPath string literal.")
			}
			tokens = append(tokens, xpToken{kind: tokLiteral, text: input[start:i]})
			i++
		default:
			if isASCIIDigit(c) {
				end, number := lexXPathNumber(input, i)
				tokens = append(tokens, xpToken{kind: tokNumber, number: number})
				i = end
				continue
			}
			r, _ := utf8.DecodeRuneInString(input[i:])
			if !isNCNameStart(r) {
				return nil, xpathSyntax("Unexpected character '%c' at offset %d in XPath expression.", r, i)
			}
			start := i
			i = scanNCName(input, i)
			first := input[start:i]

			// Operator keywords where an operator can stand. libxml2 reads one by its first two
			// or three characters, so `or(` and `divx` after a value are `or` and `div`.
			if prevIsValue {
				operator, found := "", false
				for _, candidate := range [...]string{"and", "or", "div", "mod"} {
					if strings.HasPrefix(first, candidate) {
						operator, found = candidate, true
						break
					}
				}
				if found {
					push(map[string]xpTokenKind{"and": tokAnd, "or": tokOr, "div": tokDiv, "mod": tokMod}[operator])
					i = start + len(operator)
					continue
				}
			}

			// `prefix:*` or `prefix:local`, not `::`.
			if i < length && input[i] == ':' && (i+1 >= length || input[i+1] != ':') {
				i++
				if i < length && input[i] == '*' {
					i++
					tokens = append(tokens, xpToken{kind: tokPrefixWildcard, text: first})
				} else if r, _ := utf8.DecodeRuneInString(input[i:]); i < length && isNCNameStart(r) {
					localStart := i
					i = scanNCName(input, i)
					prefix := first
					tokens = append(tokens, xpToken{kind: tokName, prefix: &prefix, text: input[localStart:i]})
				} else {
					return nil, xpathSyntax("Invalid QName after '%s:' in XPath expression.", first)
				}
				continue
			}
			tokens = append(tokens, xpToken{kind: tokName, text: first})
		}
	}
	return append(tokens, xpToken{kind: tokEof}), nil
}

// lexXPathNumber reads a number literal from start as libxml2's `xmlXPathCompNumber()` does:
// digits, an optional fraction, and an optional exponent whose digits may be missing (`1e` is 1).
func lexXPathNumber(input string, start int) (end int, number float64) {
	i := start
	for i < len(input) && isASCIIDigit(input[i]) {
		i++
	}
	if i < len(input) && input[i] == '.' {
		i++
		for i < len(input) && isASCIIDigit(input[i]) {
			i++
		}
	}
	if i < len(input) && (input[i] == 'e' || input[i] == 'E') {
		i++
		if i < len(input) && (input[i] == '+' || input[i] == '-') {
			i++
		}
		for i < len(input) && isASCIIDigit(input[i]) {
			i++
		}
	}
	return i, parseXPathNumber(input[start:i])
}

// scanNCName is the end of the `NCName` that starts at pos.
func scanNCName(s string, pos int) int {
	for pos < len(s) {
		r, size := utf8.DecodeRuneInString(s[pos:])
		if !isNCNameChar(r) {
			break
		}
		pos += size
	}
	return pos
}

// debug is the token as the parser names it in its messages.
func (t xpToken) debug() string {
	quoted := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	switch t.kind {
	case tokName:
		if t.prefix != nil {
			return "Name { prefix: Some(" + quoted(*t.prefix) + "), local: " + quoted(t.text) + " }"
		}
		return "Name { prefix: None, local: " + quoted(t.text) + " }"
	case tokPrefixWildcard:
		return "PrefixWildcard(" + quoted(t.text) + ")"
	case tokLiteral:
		return "Literal(" + quoted(t.text) + ")"
	case tokNumber:
		return "Number(" + debugFloat(t.number) + ")"
	}
	return [...]string{
		tokLParen: "LParen", tokRParen: "RParen", tokLBracket: "LBracket", tokRBracket: "RBracket",
		tokDot: "Dot", tokDotDot: "DotDot", tokAt: "At", tokComma: "Comma", tokDoubleColon: "DoubleColon",
		tokSlash: "Slash", tokDoubleSlash: "DoubleSlash", tokPipe: "Pipe", tokPlus: "Plus", tokMinus: "Minus",
		tokEq: "Eq", tokNe: "Ne", tokLt: "Lt", tokLe: "Le", tokGt: "Gt", tokGe: "Ge", tokStar: "Star",
		tokAnd: "And", tokOr: "Or", tokDiv: "Div", tokMod: "Mod", tokEof: "Eof",
	}[t.kind]
}

// debugFloat writes a number as the parser's debug messages do, which is the shortest text that
// reads back as the number: `1.0`, `1.5`, `1e21`, `1.5e-5`.
func debugFloat(n float64) string {
	switch {
	case math.IsNaN(n):
		return "NaN"
	case math.IsInf(n, 1):
		return "inf"
	case math.IsInf(n, -1):
		return "-inf"
	}
	if abs := math.Abs(n); n != 0 && (abs < 1e-4 || abs >= 1e16) {
		scientific := strconv.FormatFloat(n, 'e', -1, 64)
		mantissa, exponent, _ := strings.Cut(scientific, "e")
		// The exponent has no `+` and no leading zero: `1e21`, `1e-6`.
		sign := ""
		if exponent[0] == '+' {
			exponent = exponent[1:]
		} else if exponent[0] == '-' {
			sign, exponent = "-", exponent[1:]
		}
		return mantissa + "e" + sign + strings.TrimLeft(exponent, "0")
	}
	plain := strconv.FormatFloat(n, 'f', -1, 64)
	if !strings.Contains(plain, ".") {
		plain += ".0"
	}
	return plain
}
