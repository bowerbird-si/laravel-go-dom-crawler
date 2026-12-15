// Provenance: ported from symfony/css-selector v8.2.1 (MIT), derived from
// cssselect v0.7.1 (BSD-3-Clause). See NOTICE and LICENSES/BSD-3-Clause.txt.

package cssselector

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// TokenType identifies the kind of CSS selector token.
type TokenType string

// TokenType values matching Symfony's Parser\Token constants.
const (
	TokenFileEnd    TokenType = "eof"
	TokenDelimiter  TokenType = "delimiter"
	TokenWhitespace TokenType = "whitespace"
	TokenIdentifier TokenType = "identifier"
	TokenHash       TokenType = "hash"
	TokenNumber     TokenType = "number"
	TokenString     TokenType = "string"
)

// Token represents a single token produced by tokenizing a CSS selector.
type Token struct {
	Type     TokenType
	Value    string
	Position int
}

// String formats the token like Symfony's Token::__toString().
func (t Token) String() string {
	if t.Value != "" {
		return fmt.Sprintf("<%s '%s' at %d>", t.Type, t.Value, t.Position)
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
	if len(values) == 0 {
		return true
	}
	for _, v := range values {
		if t.Value == v {
			return true
		}
	}
	return false
}

// tokenStream mirrors Symfony's Parser\TokenStream, including peeking/used tracking.
type tokenStream struct {
	tokens  []Token
	used    []Token
	cursor  int
	peeked  Token
	peeking bool
}

func (s *tokenStream) push(tok Token) {
	s.tokens = append(s.tokens, tok)
}

func (s *tokenStream) getNext() (Token, error) {
	if s.peeking {
		s.peeking = false
		s.used = append(s.used, s.peeked)
		return s.peeked, nil
	}
	if s.cursor >= len(s.tokens) {
		return Token{}, fmt.Errorf("%w: unexpected token stream end", ErrInternal)
	}
	tok := s.tokens[s.cursor]
	s.cursor++
	return tok, nil
}

func (s *tokenStream) getPeek() (Token, error) {
	if !s.peeking {
		tok, err := s.getNext()
		if err != nil {
			return Token{}, err
		}
		s.peeked = tok
		s.peeking = true
	}
	return s.peeked, nil
}

func (s *tokenStream) skipWhitespace() error {
	for {
		tok, err := s.getPeek()
		if err != nil {
			return err
		}
		if !tok.isWhitespace() {
			return nil
		}
		if _, err := s.getNext(); err != nil {
			return err
		}
	}
}

func (s *tokenStream) getNextIdentifier() (string, error) {
	tok, err := s.getNext()
	if err != nil {
		return "", err
	}
	if !tok.isIdentifier() {
		return "", syntaxError("expected identifier, but %s found", tok)
	}
	return tok.Value, nil
}

// getNextIdentifierOrStar returns (ident, true, nil) for identifier,
// ("", false, nil) for "*", or an error otherwise.
func (s *tokenStream) getNextIdentifierOrStar() (string, bool, error) {
	tok, err := s.getNext()
	if err != nil {
		return "", false, err
	}
	if tok.isIdentifier() {
		return tok.Value, true, nil
	}
	if tok.isDelimiter("*") {
		return "", false, nil
	}
	return "", false, syntaxError("expected identifier or \"*\", but %s found", tok)
}

func tokenize(source string) (*tokenStream, error) {
	stream := &tokenStream{}
	pos := 0
	n := len(source)

	for pos < n {
		// 1. WhitespaceHandler: [ \t\r\n\f]+
		if isCSSWhitespace(source[pos]) {
			start := pos
			for pos < n && isCSSWhitespace(source[pos]) {
				pos++
			}
			stream.push(Token{Type: TokenWhitespace, Value: source[start:pos], Position: start})
			continue
		}

		// 2. IdentifierHandler: -?(nmStart)(nmChar)*
		if end, ok := matchIdentifier(source, pos); ok {
			val := unescapeCSS(source[pos:end], false)
			stream.push(Token{Type: TokenIdentifier, Value: val, Position: pos})
			pos = end
			continue
		}

		// 3. HashHandler: #(nmChar)+
		if source[pos] == '#' {
			if end, ok := matchHash(source, pos); ok {
				val := unescapeCSS(source[pos+1:end], false)
				stream.push(Token{Type: TokenHash, Value: val, Position: pos})
				pos = end
				continue
			}
		}

		// 4. StringHandler: '...' or "..."
		if source[pos] == '\'' || source[pos] == '"' {
			quote := source[pos]
			quotePos := pos
			pos++
			contentStart := pos
			closed := false
			for pos < n {
				c := source[pos]
				if c == quote {
					closed = true
					break
				}
				if c == '\n' || c == '\r' || c == '\f' {
					break
				}
				if c == '\\' {
					step, ok := matchStringEscape(source, pos)
					if !ok {
						break
					}
					pos += step
					continue
				}
				pos++
			}
			if !closed {
				return nil, syntaxError("unclosed/invalid string at %d", quotePos)
			}
			val := unescapeCSS(source[contentStart:pos], true)
			stream.push(Token{Type: TokenString, Value: val, Position: contentStart})
			pos++ // skip closing quote
			continue
		}

		// 5. NumberHandler: [+-]?(?:[0-9]*\.[0-9]+|[0-9]+)
		if end, ok := matchNumber(source, pos); ok {
			stream.push(Token{Type: TokenNumber, Value: source[pos:end], Position: pos})
			pos = end
			continue
		}

		// 6. CommentHandler: /* ... */
		if pos+1 < n && source[pos] == '/' && source[pos+1] == '*' {
			pos += 2
			idx := strings.Index(source[pos:], "*/")
			if idx < 0 {
				pos = n
			} else {
				pos += idx + 2
			}
			continue
		}

		// 7. Delimiter (single byte, matching Symfony Reader::getSubstring(1))
		stream.push(Token{Type: TokenDelimiter, Value: source[pos : pos+1], Position: pos})
		pos++
	}

	stream.push(Token{Type: TokenFileEnd, Value: "", Position: pos})
	return stream, nil
}

func isCSSWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == '\f'
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// matchEscape matches Symfony's escapePattern:
// \\([0-9a-f]{1,6})(?:\r\n|[ \n\r\t\f])? | \\[^\n\r\f0-9a-f]
func matchEscape(s string, pos int) (int, bool) {
	n := len(s)
	if pos >= n || s[pos] != '\\' || pos+1 >= n {
		return 0, false
	}
	next := s[pos+1]
	if isHexDigit(next) {
		i := pos + 1
		limit := min(n, pos+1+6)
		for i < limit && isHexDigit(s[i]) {
			i++
		}
		if i < n {
			if s[i] == '\r' && i+1 < n && s[i+1] == '\n' {
				i += 2
			} else if isCSSWhitespace(s[i]) {
				i++
			}
		}
		return i - pos, true
	}
	if next == '\n' || next == '\r' || next == '\f' {
		return 0, false
	}
	return 2, true
}

// matchStringEscape matches Symfony's stringEscapePattern:
// \\(?:\n|\r\n|\r|\f) | escapePattern
func matchStringEscape(s string, pos int) (int, bool) {
	n := len(s)
	if pos >= n || s[pos] != '\\' || pos+1 >= n {
		return 0, false
	}
	next := s[pos+1]
	if next == '\r' {
		if pos+2 < n && s[pos+2] == '\n' {
			return 3, true
		}
		return 2, true
	}
	if next == '\n' || next == '\f' {
		return 2, true
	}
	return matchEscape(s, pos)
}

func matchNMStart(s string, pos int) (int, bool) {
	if pos >= len(s) {
		return 0, false
	}
	b := s[pos]
	if b == '_' || isASCIIAlpha(b) || b >= 0x80 {
		return 1, true
	}
	if b == '\\' {
		return matchEscape(s, pos)
	}
	return 0, false
}

func matchNMChar(s string, pos int) (int, bool) {
	if pos >= len(s) {
		return 0, false
	}
	b := s[pos]
	if b == '_' || b == '-' || isASCIIAlpha(b) || isASCIIDigit(b) || b >= 0x80 {
		return 1, true
	}
	if b == '\\' {
		return matchEscape(s, pos)
	}
	return 0, false
}

func matchIdentifier(s string, pos int) (int, bool) {
	i := pos
	if i < len(s) && s[i] == '-' {
		i++
	}
	step, ok := matchNMStart(s, i)
	if !ok {
		return 0, false
	}
	i += step
	for i < len(s) {
		step, ok = matchNMChar(s, i)
		if !ok {
			break
		}
		i += step
	}
	return i, true
}

func matchHash(s string, pos int) (int, bool) {
	if pos >= len(s) || s[pos] != '#' {
		return 0, false
	}
	i := pos + 1
	step, ok := matchNMChar(s, i)
	if !ok {
		return 0, false
	}
	i += step
	for i < len(s) {
		step, ok = matchNMChar(s, i)
		if !ok {
			break
		}
		i += step
	}
	return i, true
}

func matchNumber(s string, pos int) (int, bool) {
	n := len(s)
	i := pos
	if i < n && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digitsBefore := 0
	for i < n && isASCIIDigit(s[i]) {
		i++
		digitsBefore++
	}
	if i < n && s[i] == '.' && i+1 < n && isASCIIDigit(s[i+1]) {
		i++
		for i < n && isASCIIDigit(s[i]) {
			i++
		}
		return i, true
	}
	if digitsBefore > 0 {
		return i, true
	}
	return 0, false
}

// unescapeCSS mirrors Symfony's TokenizerEscaping::escapeUnicode and escapeUnicodeAndNewLine.
func unescapeCSS(s string, stripEscapedNewlines bool) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	n := len(s)
	for i := 0; i < n; {
		if s[i] != '\\' || i+1 >= n {
			b.WriteByte(s[i])
			i++
			continue
		}
		next := s[i+1]
		if isHexDigit(next) {
			j := i + 1
			limit := min(n, i+1+6)
			for j < limit && isHexDigit(s[j]) {
				j++
			}
			hexStr := s[i+1 : j]
			if j < n {
				if s[j] == '\r' && j+1 < n && s[j+1] == '\n' {
					j += 2
				} else if isCSSWhitespace(s[j]) {
					j++
				}
			}
			code, err := strconv.ParseUint(hexStr, 16, 64)
			if err != nil || code == 0 || code > 0x10FFFF || (code >= 0xD800 && code <= 0xDFFF) {
				b.WriteRune(utf8.RuneError)
			} else {
				b.WriteRune(rune(code))
			}
			i = j
			continue
		}
		if stripEscapedNewlines {
			if next == '\r' {
				if i+2 < n && s[i+2] == '\n' {
					i += 3
				} else {
					i += 2
				}
				continue
			}
			if next == '\n' || next == '\f' {
				i += 2
				continue
			}
		}
		// Simple escape: \X -> X (in PCRE /\\(.)/ without /s, '.' does not match '\n',
		// so '\' followed by '\n' in non-string context is left as-is).
		if next == '\n' {
			b.WriteByte('\\')
			i++
			continue
		}
		b.WriteByte(next)
		i += 2
	}
	return b.String()
}
