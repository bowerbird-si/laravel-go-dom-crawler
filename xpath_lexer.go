package domcrawler

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type xpTokenKind int

const (
	xpEOF xpTokenKind = iota
	xpLParen
	xpRParen
	xpLBracket
	xpRBracket
	xpDot
	xpDotDot
	xpAt
	xpComma
	xpColonColon
	xpSlash
	xpSlashSlash
	xpPipe
	xpPlus
	xpMinus
	xpStar
	xpEq
	xpNeq
	xpLt
	xpLte
	xpGt
	xpGte
	xpAnd
	xpOr
	xpMod
	xpDiv
	xpNumber
	xpLiteral
	xpName     // NCName, prefix:local, or prefix:*
	xpAxis     // axis name before '::'
	xpFuncName // function name before '('
	xpNodeType // node, text, comment, processing-instruction before '('
)

type xpToken struct {
	kind xpTokenKind
	val  string
	pos  int
}

func lexXPath(input string, maxBytes int) ([]xpToken, error) {
	if len(input) > maxBytes {
		return nil, limitExceeded("XPath length %d exceeds limit %d", len(input), maxBytes)
	}

	var tokens []xpToken
	pos := 0
	n := len(input)

	prevAllowsOperator := func() bool {
		if len(tokens) == 0 {
			return false
		}
		switch tokens[len(tokens)-1].kind {
		case xpAt, xpColonColon, xpLParen, xpLBracket, xpComma,
			xpAnd, xpOr, xpMod, xpDiv, xpStar, xpSlash, xpSlashSlash,
			xpPipe, xpPlus, xpMinus, xpEq, xpNeq, xpLt, xpLte, xpGt, xpGte:
			return false
		default:
			return true
		}
	}

	skipWS := func() {
		for pos < n && (input[pos] == ' ' || input[pos] == '\t' || input[pos] == '\r' || input[pos] == '\n') {
			pos++
		}
	}

	peekNonWS := func(from int) int {
		for from < n && (input[from] == ' ' || input[from] == '\t' || input[from] == '\r' || input[from] == '\n') {
			from++
		}
		return from
	}

	for {
		skipWS()
		if pos >= n {
			break
		}
		start := pos
		c := input[pos]

		// Strings
		if c == '\'' || c == '"' {
			quote := c
			pos++
			end := strings.IndexByte(input[pos:], quote)
			if end < 0 {
				return nil, fmt.Errorf("%w: unclosed string literal at %d", ErrInvalidXPath, start)
			}
			tokens = append(tokens, xpToken{kind: xpLiteral, val: input[pos : pos+end], pos: start})
			pos += end + 1
			continue
		}

		// Two-character tokens
		if pos+1 < n {
			two := input[pos : pos+2]
			switch two {
			case "//":
				tokens = append(tokens, xpToken{kind: xpSlashSlash, val: two, pos: start})
				pos += 2
				continue
			case "..":
				tokens = append(tokens, xpToken{kind: xpDotDot, val: two, pos: start})
				pos += 2
				continue
			case "::":
				tokens = append(tokens, xpToken{kind: xpColonColon, val: two, pos: start})
				pos += 2
				continue
			case "!=":
				tokens = append(tokens, xpToken{kind: xpNeq, val: two, pos: start})
				pos += 2
				continue
			case "<=":
				tokens = append(tokens, xpToken{kind: xpLte, val: two, pos: start})
				pos += 2
				continue
			case ">=":
				tokens = append(tokens, xpToken{kind: xpGte, val: two, pos: start})
				pos += 2
				continue
			}
		}

		// Numbers: digits(.digits?)? or .digits
		if (c >= '0' && c <= '9') || (c == '.' && pos+1 < n && input[pos+1] >= '0' && input[pos+1] <= '9') {
			if c == '.' {
				pos++
				for pos < n && input[pos] >= '0' && input[pos] <= '9' {
					pos++
				}
			} else {
				for pos < n && input[pos] >= '0' && input[pos] <= '9' {
					pos++
				}
				if pos < n && input[pos] == '.' {
					pos++
					for pos < n && input[pos] >= '0' && input[pos] <= '9' {
						pos++
					}
				}
			}
			tokens = append(tokens, xpToken{kind: xpNumber, val: input[start:pos], pos: start})
			continue
		}

		// Single-character punctuation/operators
		switch c {
		case '(':
			tokens = append(tokens, xpToken{kind: xpLParen, val: "(", pos: start})
			pos++
			continue
		case ')':
			tokens = append(tokens, xpToken{kind: xpRParen, val: ")", pos: start})
			pos++
			continue
		case '[':
			tokens = append(tokens, xpToken{kind: xpLBracket, val: "[", pos: start})
			pos++
			continue
		case ']':
			tokens = append(tokens, xpToken{kind: xpRBracket, val: "]", pos: start})
			pos++
			continue
		case '.':
			tokens = append(tokens, xpToken{kind: xpDot, val: ".", pos: start})
			pos++
			continue
		case '@':
			tokens = append(tokens, xpToken{kind: xpAt, val: "@", pos: start})
			pos++
			continue
		case ',':
			tokens = append(tokens, xpToken{kind: xpComma, val: ",", pos: start})
			pos++
			continue
		case '/':
			tokens = append(tokens, xpToken{kind: xpSlash, val: "/", pos: start})
			pos++
			continue
		case '|':
			tokens = append(tokens, xpToken{kind: xpPipe, val: "|", pos: start})
			pos++
			continue
		case '+':
			tokens = append(tokens, xpToken{kind: xpPlus, val: "+", pos: start})
			pos++
			continue
		case '-':
			tokens = append(tokens, xpToken{kind: xpMinus, val: "-", pos: start})
			pos++
			continue
		case '=':
			tokens = append(tokens, xpToken{kind: xpEq, val: "=", pos: start})
			pos++
			continue
		case '<':
			tokens = append(tokens, xpToken{kind: xpLt, val: "<", pos: start})
			pos++
			continue
		case '>':
			tokens = append(tokens, xpToken{kind: xpGt, val: ">", pos: start})
			pos++
			continue
		case '*':
			if prevAllowsOperator() {
				tokens = append(tokens, xpToken{kind: xpStar, val: "*", pos: start})
			} else {
				tokens = append(tokens, xpToken{kind: xpName, val: "*", pos: start})
			}
			pos++
			continue
		}

		// NCName / QName / OperatorName / AxisName / FunctionName / NodeType
		if end, ok := scanNCName(input, pos); ok {
			name := input[start:end]
			pos = end

			// Disambiguate operator names first when preceded by an expression token.
			if prevAllowsOperator() {
				switch name {
				case "and":
					tokens = append(tokens, xpToken{kind: xpAnd, val: name, pos: start})
					continue
				case "or":
					tokens = append(tokens, xpToken{kind: xpOr, val: name, pos: start})
					continue
				case "mod":
					tokens = append(tokens, xpToken{kind: xpMod, val: name, pos: start})
					continue
				case "div":
					tokens = append(tokens, xpToken{kind: xpDiv, val: name, pos: start})
					continue
				}
			}

			// Check for prefix:local or prefix:* (not '::')
			if pos < n && input[pos] == ':' && !(pos+1 < n && input[pos+1] == ':') {
				pos++
				if pos < n && input[pos] == '*' {
					pos++
					name = input[start:pos]
				} else if localEnd, ok := scanNCName(input, pos); ok {
					pos = localEnd
					name = input[start:pos]
				} else {
					return nil, fmt.Errorf("%w: invalid qualified name at %d", ErrInvalidXPath, start)
				}
			}

			nextNonWS := peekNonWS(pos)
			// Axis name followed by '::'
			if nextNonWS+1 < n && input[nextNonWS] == ':' && input[nextNonWS+1] == ':' && !strings.Contains(name, ":") {
				tokens = append(tokens, xpToken{kind: xpAxis, val: name, pos: start})
				continue
			}
			// NodeType or FunctionName followed by '('
			if nextNonWS < n && input[nextNonWS] == '(' {
				switch name {
				case "node", "text", "comment", "processing-instruction":
					tokens = append(tokens, xpToken{kind: xpNodeType, val: name, pos: start})
				default:
					tokens = append(tokens, xpToken{kind: xpFuncName, val: name, pos: start})
				}
				continue
			}

			tokens = append(tokens, xpToken{kind: xpName, val: name, pos: start})
			continue
		}

		return nil, fmt.Errorf("%w: unexpected character %q at %d", ErrInvalidXPath, c, start)
	}

	tokens = append(tokens, xpToken{kind: xpEOF, pos: n})
	return tokens, nil
}

func scanNCName(s string, pos int) (int, bool) {
	if pos >= len(s) {
		return 0, false
	}
	r, sz := utf8.DecodeRuneInString(s[pos:])
	if !isNCNameStart(r) {
		return 0, false
	}
	pos += sz
	for pos < len(s) {
		r, sz = utf8.DecodeRuneInString(s[pos:])
		if !isNCNameChar(r) {
			break
		}
		pos += sz
	}
	return pos, true
}

func isNCNameStart(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || r >= 0x80
}

func isNCNameChar(r rune) bool {
	return isNCNameStart(r) || (r >= '0' && r <= '9') || r == '-' || r == '.'
}
