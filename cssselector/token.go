// Provenance: ported from symfony/css-selector v8.2.1 (MIT), derived from
// cssselect v0.7.1 (BSD-3-Clause). See NOTICE and LICENSES/BSD-3-Clause.txt.

package cssselector

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// TokenType identifies the kind of CSS selector token, as Symfony names it.
type TokenType string

const (
	TokenFileEnd    TokenType = "eof"
	TokenDelimiter  TokenType = "delimiter"
	TokenWhitespace TokenType = "whitespace"
	TokenIdentifier TokenType = "identifier"
	TokenHash       TokenType = "hash"
	TokenNumber     TokenType = "number"
	TokenString     TokenType = "string"
)

// Token is a single token produced by tokenizing a CSS selector.
type Token struct {
	Type     TokenType
	Value    string
	Position int
}

// String formats the token as PHP's `Token::__toString()` prints it in an error message: PHP
// prints the value only when it is truthy, so an empty value and "0" print without it.
func (t Token) String() string {
	if t.Value != "" && t.Value != "0" {
		return fmt.Sprintf("<%s \"%s\" at %d>", t.Type, t.Value, t.Position)
	}
	return fmt.Sprintf("<%s at %d>", t.Type, t.Position)
}

func (t Token) isFileEnd() bool    { return t.Type == TokenFileEnd }
func (t Token) isWhitespace() bool { return t.Type == TokenWhitespace }
func (t Token) isIdentifier() bool { return t.Type == TokenIdentifier }
func (t Token) isHash() bool       { return t.Type == TokenHash }
func (t Token) isNumber() bool     { return t.Type == TokenNumber }
func (t Token) isString() bool     { return t.Type == TokenString }

func (t Token) isDelimiter(values ...string) bool {
	if t.Type != TokenDelimiter {
		return false
	}
	for _, v := range values {
		if t.Value == v {
			return true
		}
	}
	return false
}

// tokenStream reads the tokens of a selector, keeping its place.
type tokenStream struct {
	tokens []Token
	cursor int
}

// usedLen is how many tokens were read.
func (s *tokenStream) usedLen() int { return s.cursor }

// usedAt is the token at idx, when the stream holds it.
func (s *tokenStream) usedAt(idx int) (Token, bool) {
	if idx >= 0 && idx < len(s.tokens) {
		return s.tokens[idx], true
	}
	return Token{}, false
}

// peek is the next token; past the end, the last one.
func (s *tokenStream) peek() Token {
	if s.cursor >= len(s.tokens) {
		return s.tokens[len(s.tokens)-1]
	}
	return s.tokens[s.cursor]
}

// next reads the next token.
func (s *tokenStream) next() (Token, error) {
	if s.cursor >= len(s.tokens) {
		return Token{}, syntaxError("Unexpected end of selector.")
	}
	token := s.tokens[s.cursor]
	s.cursor++
	return token, nil
}

// skipWhitespace passes over every whitespace token in a row: a comment between two spaces
// leaves two of them.
func (s *tokenStream) skipWhitespace() {
	for s.peek().isWhitespace() {
		s.cursor++
	}
}

func (s *tokenStream) nextIdentifier() (string, error) {
	token, err := s.next()
	if err != nil {
		return "", err
	}
	if !token.isIdentifier() {
		return "", syntaxError("Expected identifier, but %s found.", token)
	}
	return token.Value, nil
}

// nextIdentifierOrStar reads an identifier, or "*" as no identifier.
func (s *tokenStream) nextIdentifierOrStar() (identifier string, hasIdentifier bool, err error) {
	token, err := s.next()
	if err != nil {
		return "", false, err
	}
	if token.isIdentifier() {
		return token.Value, true, nil
	}
	if token.isDelimiter("*") {
		return "", false, nil
	}
	return "", false, syntaxError("Expected identifier or \"*\", but %s found.", token)
}

// tokenize reads a CSS selector into tokens, the last of which is a [TokenFileEnd].
func tokenize(source string) (*tokenStream, error) {
	length := len(source)
	pos := 0
	var tokens []Token
	for pos < length {
		b := source[pos]
		// 1. WhitespaceHandler: [ \t\r\n\f]+
		if isCSSWhitespace(b) {
			start := pos
			for pos < length && isCSSWhitespace(source[pos]) {
				pos++
			}
			tokens = append(tokens, Token{Type: TokenWhitespace, Value: source[start:pos], Position: start})
			continue
		}
		// 2. IdentifierHandler: -?(nmStart)(nmChar)*
		if end, value, ok := scanIdentifier(source, pos); ok {
			tokens = append(tokens, Token{Type: TokenIdentifier, Value: value, Position: pos})
			pos = end
			continue
		}
		// 3. HashHandler: #((?:nmChar)+)
		if b == '#' {
			if end, value, ok := scanHash(source, pos); ok {
				tokens = append(tokens, Token{Type: TokenHash, Value: value, Position: pos})
				pos = end
				continue
			}
		}
		// 4. StringHandler: '...' or "..."
		if b == '\'' || b == '"' {
			end, value, err := scanString(source, pos)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, Token{Type: TokenString, Value: value, Position: pos + 1})
			pos = end
			continue
		}
		// 5. NumberHandler: [+-]?(?:[0-9]*\.[0-9]+|[0-9]+)
		if end, ok := scanNumber(source, pos); ok {
			tokens = append(tokens, Token{Type: TokenNumber, Value: source[pos:end], Position: pos})
			pos = end
			continue
		}
		// 6. CommentHandler: /* ... */
		if pos+1 < length && b == '/' && source[pos+1] == '*' {
			if rel := strings.Index(source[pos+2:], "*/"); rel >= 0 {
				pos = pos + 2 + rel + 2
			} else {
				pos = length
			}
			continue
		}
		// 7. Delimiter: one character
		ch, size := utf8.DecodeRuneInString(source[pos:])
		tokens = append(tokens, Token{Type: TokenDelimiter, Value: string(ch), Position: pos})
		pos += size
	}
	tokens = append(tokens, Token{Type: TokenFileEnd, Position: length})
	return &tokenStream{tokens: tokens}, nil
}

func isCSSWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == '\f'
}

func isHexDigit(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

func isASCIIDigit(b byte) bool { return b >= '0' && b <= '9' }

// scanEscape reads a CSS escape sequence that starts at pos, and adds what it stands for to out.
// With allowNewline it also reads `\(\r\n|\n|\r|\f)`, which stands for nothing.
func scanEscape(source string, pos int, allowNewline bool, out *strings.Builder) (int, bool) {
	length := len(source)
	if pos >= length || source[pos] != '\\' || pos+1 >= length {
		return 0, false
	}
	next := source[pos+1]
	// A newline escape in a string.
	if next == '\n' || next == '\r' || next == '\f' {
		if !allowNewline {
			return 0, false
		}
		if next == '\r' && pos+2 < length && source[pos+2] == '\n' {
			return pos + 3, true
		}
		return pos + 2, true
	}
	// A unicode escape: \([0-9a-fA-F]{1,6})(?:\r\n|[ \n\r\t\f])?
	if isHexDigit(next) {
		end := pos + 1
		maxEnd := min(pos+1+6, length)
		for end < maxEnd && isHexDigit(source[end]) {
			end++
		}
		code, _ := strconv.ParseUint(source[pos+1:end], 16, 32)
		var ch rune
		switch {
		case code == 0 || code > 0x10FFFF || code >= 0xD800 && code <= 0xDFFF:
			ch = utf8.RuneError
		default:
			ch = rune(code)
		}
		out.WriteRune(ch)
		if end < length {
			if source[end] == '\r' && end+1 < length && source[end+1] == '\n' {
				end += 2
			} else if isCSSWhitespace(source[end]) {
				end++
			}
		}
		return end, true
	}
	// A simple escape: \[^\n\r\f0-9a-fA-F]
	ch, size := utf8.DecodeRuneInString(source[pos+1:])
	out.WriteRune(ch)
	return pos + 1 + size, true
}

func scanNMStart(source string, pos int, out *strings.Builder) (int, bool) {
	if pos >= len(source) {
		return 0, false
	}
	b := source[pos]
	if b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' {
		out.WriteByte(b)
		return pos + 1, true
	}
	if b >= 0x80 {
		ch, size := utf8.DecodeRuneInString(source[pos:])
		out.WriteRune(ch)
		return pos + size, true
	}
	if b == '\\' {
		return scanEscape(source, pos, false, out)
	}
	return 0, false
}

func scanNMChar(source string, pos int, out *strings.Builder) (int, bool) {
	if pos >= len(source) {
		return 0, false
	}
	b := source[pos]
	if b == '_' || b == '-' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || isASCIIDigit(b) {
		out.WriteByte(b)
		return pos + 1, true
	}
	if b >= 0x80 {
		ch, size := utf8.DecodeRuneInString(source[pos:])
		out.WriteRune(ch)
		return pos + size, true
	}
	if b == '\\' {
		return scanEscape(source, pos, false, out)
	}
	return 0, false
}

// scanIdentifier reads `-?nmStartnmChar*`, as its escapes stand for it.
func scanIdentifier(source string, start int) (end int, value string, ok bool) {
	pos := start
	var out strings.Builder
	if pos < len(source) && source[pos] == '-' {
		out.WriteByte('-')
		pos++
	}
	if pos, ok = scanNMStart(source, pos, &out); !ok {
		return 0, "", false
	}
	for {
		next, ok := scanNMChar(source, pos, &out)
		if !ok {
			break
		}
		pos = next
	}
	return pos, out.String(), true
}

// scanHash reads `#nmChar+`, as its escapes stand for it.
func scanHash(source string, start int) (end int, value string, ok bool) {
	pos := start + 1
	var out strings.Builder
	if pos, ok = scanNMChar(source, pos, &out); !ok {
		return 0, "", false
	}
	for {
		next, ok := scanNMChar(source, pos, &out)
		if !ok {
			break
		}
		pos = next
	}
	return pos, out.String(), true
}

// scanString reads a quoted string, as its escapes stand for it.
func scanString(source string, start int) (end int, value string, err error) {
	quote := source[start]
	length := len(source)
	pos := start + 1
	var out strings.Builder
	for pos < length {
		b := source[pos]
		if b == quote {
			return pos + 1, out.String(), nil
		}
		if b == '\n' || b == '\r' || b == '\f' {
			return 0, "", syntaxError("Unclosed/invalid string at %d.", start)
		}
		if b == '\\' {
			if next, ok := scanEscape(source, pos, true, &out); ok {
				pos = next
				continue
			}
			return 0, "", syntaxError("Unclosed/invalid string at %d.", start)
		}
		ch, size := utf8.DecodeRuneInString(source[pos:])
		out.WriteRune(ch)
		pos += size
	}
	return 0, "", syntaxError("Unclosed/invalid string at %d.", start)
}

// scanNumber reads `[+-]?(?:[0-9]*\.[0-9]+|[0-9]+)`.
func scanNumber(source string, start int) (int, bool) {
	length := len(source)
	pos := start
	if pos < length && (source[pos] == '+' || source[pos] == '-') {
		pos++
	}
	digitsBefore := countDigits(source, pos)
	pos += digitsBefore
	if pos < length && source[pos] == '.' {
		digitsAfter := countDigits(source, pos+1)
		if digitsAfter > 0 {
			return pos + 1 + digitsAfter, true
		}
	}
	if digitsBefore > 0 {
		return pos, true
	}
	return 0, false
}

func countDigits(source string, pos int) int {
	start := pos
	for pos < len(source) && isASCIIDigit(source[pos]) {
		pos++
	}
	return pos - start
}
