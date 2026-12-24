// Provenance: ported from symfony/css-selector v8.2.1 (MIT), derived from
// cssselect v0.7.1 (BSD-3-Clause). See NOTICE and LICENSES/BSD-3-Clause.txt.

package cssselector

import "strings"

// Parse parses a CSS selector list into its syntax trees, within the limits.
func Parse(source string, opts ...Option) ([]*SelectorNode, error) {
	cfg := defaultConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	limits, err := cfg.limits.normalized()
	if err != nil {
		return nil, err
	}
	return parseSelectors(source, limits)
}

// parseSelectors parses a CSS selector list with Symfony's shortcut parsers first, then the full
// parser.
func parseSelectors(source string, limits Limits) ([]*SelectorNode, error) {
	if len(source) > limits.MaxSelectorBytes {
		return nil, &LimitError{Limit: "max_selector_bytes", Max: limits.MaxSelectorBytes}
	}

	// Shortcut 1: EmptyStringParser
	if source == "" {
		return []*SelectorNode{newSelectorNode(&ElementNode{Element: "*"}, "")}, nil
	}

	// Shortcut 2: ElementParser, ClassParser, HashParser
	if selectors, ok := tryShortcuts(source); ok {
		return selectors, nil
	}

	stream, err := tokenize(source)
	if err != nil {
		return nil, err
	}
	return (&parser{limits: limits}).parseSelectorList(stream, false)
}

func tryShortcuts(source string) ([]*SelectorNode, bool) {
	trimmed := phpTrim(source)
	if trimmed == "" {
		return nil, false
	}

	// An ASCII alphabetic namespace prefix: `([a-zA-Z]+)|`
	namespace, rest := "", trimmed
	if pipe := strings.IndexByte(trimmed, '|'); pipe >= 0 {
		prefix := trimmed[:pipe]
		if prefix == "" {
			return nil, false
		}
		if !isASCIIAlphaText(prefix) {
			return nil, false
		}
		namespace, rest = prefix, trimmed[pipe+1:]
	}

	// ElementParser: `^([\w-]+|\*)$`
	if rest == "*" || rest != "" && isWordOrHyphen(rest) {
		return []*SelectorNode{newSelectorNode(&ElementNode{Namespace: namespace, Element: rest}, "")}, true
	}

	// ClassParser: `^([\w-]+|\*)?\.([\w-]+)$`
	if dot := strings.IndexByte(rest, '.'); dot >= 0 {
		elPart, clsPart := rest[:dot], rest[dot+1:]
		if clsPart != "" && isWordOrHyphen(clsPart) && (elPart == "" || elPart == "*" || isWordOrHyphen(elPart)) {
			return []*SelectorNode{newSelectorNode(&ClassNode{
				Selector: &ElementNode{Namespace: namespace, Element: elPart},
				Name:     clsPart,
			}, "")}, true
		}
	}

	// HashParser: `^([\w-]+|\*)?#([\w-]+)$`
	if hash := strings.IndexByte(rest, '#'); hash >= 0 {
		elPart, idPart := rest[:hash], rest[hash+1:]
		if idPart != "" && isWordOrHyphen(idPart) && (elPart == "" || elPart == "*" || isWordOrHyphen(elPart)) {
			return []*SelectorNode{newSelectorNode(&HashNode{
				Selector: &ElementNode{Namespace: namespace, Element: elPart},
				ID:       idPart,
			}, "")}, true
		}
	}

	return nil, false
}

func isASCIIAlphaText(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}

func isWordOrHyphen(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || isASCIIDigit(c) || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

type parser struct {
	limits          Limits
	hasNestingDepth int
	nestingDepth    int
	parts           int
}

func (p *parser) countPart() error {
	p.parts++
	if p.parts > p.limits.MaxParts {
		return syntaxError("CSS selectors cannot have more than %d simple selectors and combinators.", p.limits.MaxParts)
	}
	return nil
}

func (p *parser) parseSelectorList(stream *tokenStream, isArgument bool) ([]*SelectorNode, error) {
	stream.skipWhitespace()
	var selectors []*SelectorNode

	for {
		peek := stream.peek()
		if isArgument && peek.isDelimiter(")") {
			break
		}
		if !isArgument {
			p.parts = 0
		}

		selector, err := p.parseSelectorNode(stream, isArgument, false)
		if err != nil {
			return nil, err
		}
		selectors = append(selectors, selector)

		if stream.peek().isDelimiter(",") {
			if _, err := stream.next(); err != nil {
				return nil, err
			}
			stream.skipWhitespace()
		} else {
			break
		}
	}

	return selectors, nil
}

// pseudoElementFound is `SyntaxErrorException::pseudoElementFound()`.
func pseudoElementFound(pseudoElement, location string) error {
	return syntaxError("Unexpected pseudo-element \"::%s\" found %s.", pseudoElement, location)
}

func (p *parser) parseSelectorNode(stream *tokenStream, isArgument, insideRelative bool) (*SelectorNode, error) {
	result, pseudoElement, err := p.parseSimpleSelector(stream, false, isArgument, insideRelative)
	if err != nil {
		return nil, err
	}

	for {
		stream.skipWhitespace()
		peek := stream.peek()
		if peek.isFileEnd() || peek.isDelimiter(",") || isArgument && peek.isDelimiter(")") {
			break
		}
		if pseudoElement != "" {
			return nil, pseudoElementFound(pseudoElement, "not at the end of a selector")
		}

		combinator := " "
		if peek.isDelimiter("+", ">", "~") {
			token, err := stream.next()
			if err != nil {
				return nil, err
			}
			combinator = token.Value
			stream.skipWhitespace()
		}

		if err := p.countPart(); err != nil {
			return nil, err
		}
		nextSelector, nextPseudoElement, err := p.parseSimpleSelector(stream, false, isArgument, insideRelative)
		if err != nil {
			return nil, err
		}
		pseudoElement = nextPseudoElement
		result = &CombinedSelectorNode{Selector: result, Combinator: combinator, SubSelector: nextSelector}
	}

	return newSelectorNode(result, pseudoElement), nil
}

func (p *parser) parseRelativeSelector(stream *tokenStream) ([]RelativeSelector, error) {
	if p.hasNestingDepth >= p.limits.MaxHasNestingDepth {
		return nil, syntaxError("Got too deeply nested :has().")
	}
	p.hasNestingDepth++
	defer func() { p.hasNestingDepth-- }()

	var arguments []RelativeSelector
	for {
		stream.skipWhitespace()
		combinator := " "
		if stream.peek().isDelimiter("+", ">", "~") {
			token, err := stream.next()
			if err != nil {
				return nil, err
			}
			combinator = token.Value
			stream.skipWhitespace()
		}

		if peek := stream.peek(); peek.isString() || peek.isNumber() {
			token, _ := stream.next()
			return nil, syntaxError("Expected an argument, but %s found.", token)
		}

		selector, err := p.parseSelectorNode(stream, true, true)
		if err != nil {
			return nil, err
		}
		if selector.PseudoElement != "" {
			return nil, pseudoElementFound(selector.PseudoElement, "inside :has()")
		}

		arguments = append(arguments, RelativeSelector{Combinator: combinator, Selector: selector})

		if !stream.peek().isDelimiter(",") {
			break
		}
		if _, err := stream.next(); err != nil {
			return nil, err
		}
	}

	next, err := stream.next()
	if err != nil {
		return nil, err
	}
	if !next.isDelimiter(")") {
		return nil, syntaxError("Expected \")\", but %s found.", next)
	}
	return arguments, nil
}

func (p *parser) parseSimpleSelector(stream *tokenStream, insideNegation, isArgument, insideRelative bool) (Node, string, error) {
	stream.skipWhitespace()

	selectorStart := stream.usedLen()
	result, err := p.parseElementNode(stream)
	if err != nil {
		return nil, "", err
	}
	pseudoElement := ""

	for {
		peek := stream.peek()
		if peek.isWhitespace() || peek.isFileEnd() || peek.isDelimiter(",", "+", ">", "~") ||
			isArgument && peek.isDelimiter(")") {
			break
		}
		if pseudoElement != "" {
			return nil, "", pseudoElementFound(pseudoElement, "not at the end of a selector")
		}

		if err := p.countPart(); err != nil {
			return nil, "", err
		}

		switch {
		case peek.isHash():
			token, err := stream.next()
			if err != nil {
				return nil, "", err
			}
			result = &HashNode{Selector: result, ID: token.Value}
		case peek.isDelimiter("."):
			if _, err := stream.next(); err != nil {
				return nil, "", err
			}
			className, err := stream.nextIdentifier()
			if err != nil {
				return nil, "", err
			}
			result = &ClassNode{Selector: result, Name: className}
		case peek.isDelimiter("["):
			if _, err := stream.next(); err != nil {
				return nil, "", err
			}
			if result, err = p.parseAttributeNode(result, stream); err != nil {
				return nil, "", err
			}
		case peek.isDelimiter(":"):
			if _, err := stream.next(); err != nil {
				return nil, "", err
			}
			if stream.peek().isDelimiter(":") {
				if _, err := stream.next(); err != nil {
					return nil, "", err
				}
				if pseudoElement, err = stream.nextIdentifier(); err != nil {
					return nil, "", err
				}
				continue
			}

			identifier, err := stream.nextIdentifier()
			if err != nil {
				return nil, "", err
			}
			// PHP reads the name of a pseudo-class without regard to the case of its ASCII letters.
			lower := asciiLowercase(identifier)
			switch lower {
			case "first-line", "first-letter", "before", "after":
				pseudoElement = identifier
				continue
			}

			if !stream.peek().isDelimiter("(") {
				node := newPseudoNode(result, identifier)
				if isPlainScope(node) {
					// `:scope` stands for the context the selector is read from, so it has to
					// be the first thing of the selector.
					used := stream.usedLen()
					if !scopeAtStart(stream, used, insideRelative) {
						return nil, "", syntaxError("Got immediate child pseudo-element \":scope\" not at the start of a selector")
					}
				}
				result = node
				continue
			}

			if _, err := stream.next(); err != nil { // consume '('
				return nil, "", err
			}
			stream.skipWhitespace()

			switch lower {
			case "not":
				if insideNegation {
					return nil, "", syntaxError("Got nested :not().")
				}
				argument, argPseudoElement, err := p.parseSimpleSelector(stream, true, true, false)
				if err != nil {
					return nil, "", err
				}
				next, err := stream.next()
				if err != nil {
					return nil, "", err
				}
				if argPseudoElement != "" {
					return nil, "", pseudoElementFound(argPseudoElement, "inside :not()")
				}
				if !next.isDelimiter(")") {
					return nil, "", syntaxError("Expected \")\", but %s found.", next)
				}
				result = &NegationNode{Selector: result, SubSelector: argument}
			case "is", "where":
				selectors, err := p.parseNestedSelectorList(stream, identifier)
				if err != nil {
					return nil, "", err
				}
				next, err := stream.next()
				if err != nil {
					return nil, "", err
				}
				if !next.isDelimiter(")") {
					return nil, "", syntaxError("Expected \")\", but %s found.", next)
				}
				if lower == "is" {
					result = &MatchingNode{Selector: result, Arguments: selectors}
				} else {
					result = &SpecificityAdjustmentNode{Selector: result, Arguments: selectors}
				}
			case "has":
				relArgs, err := p.parseRelativeSelector(stream)
				if err != nil {
					return nil, "", err
				}
				result = &RelationNode{Selector: result, Arguments: relArgs}
			default:
				var arguments []Token
				var closing Token
				for {
					stream.skipWhitespace()
					next, err := stream.next()
					if err != nil {
						return nil, "", err
					}
					if next.isIdentifier() || next.isString() || next.isNumber() || next.isDelimiter("+", "-") {
						arguments = append(arguments, next)
					} else if next.isDelimiter(")") {
						closing = next
						break
					} else {
						return nil, "", syntaxError("Expected an argument, but %s found.", next)
					}
				}
				if len(arguments) == 0 {
					return nil, "", syntaxError("Expected at least one argument, but %s found.", closing)
				}
				result = newFunctionNode(result, identifier, arguments)
			}
		default:
			return nil, "", syntaxError("Expected selector, but %s found.", peek)
		}
	}

	if stream.usedLen() == selectorStart {
		return nil, "", syntaxError("Expected selector, but %s found.", stream.peek())
	}

	return result, pseudoElement, nil
}

// scopeAtStart tells whether the `:scope` just read is at the start of the selector: the second
// token of the stream, or after whitespace that follows a comma, or inside `:has()` after one of
// its separators.
func scopeAtStart(stream *tokenStream, used int, insideRelative bool) bool {
	separators := []string{","}
	if insideRelative {
		separators = []string{",", "(", ">", "+", "~"}
	}
	isSeparator := func(token Token, ok bool) bool { return ok && token.isDelimiter(separators...) }
	isWhitespace := func(token Token, ok bool) bool { return ok && token.isWhitespace() }
	return used == 2 ||
		used == 3 && isWhitespace(stream.usedAt(0)) ||
		used >= 3 && isSeparator(stream.usedAt(used-3)) ||
		used >= 4 && isWhitespace(stream.usedAt(used-3)) && isSeparator(stream.usedAt(used-4))
}

func (p *parser) parseNestedSelectorList(stream *tokenStream, identifier string) ([]*SelectorNode, error) {
	if p.nestingDepth >= p.limits.MaxNestingDepth {
		return nil, syntaxError("Got too deeply nested :%s().", identifier)
	}
	p.nestingDepth++
	selectors, err := p.parseSelectorList(stream, true)
	p.nestingDepth--
	if err != nil {
		return nil, err
	}
	kept := selectors[:0]
	for _, selector := range selectors {
		if selector.PseudoElement == "" {
			kept = append(kept, selector)
		}
	}
	return kept, nil
}

func (p *parser) parseElementNode(stream *tokenStream) (Node, error) {
	peek := stream.peek()
	if !peek.isIdentifier() && !peek.isDelimiter("*") {
		return &ElementNode{}, nil
	}
	if err := p.countPart(); err != nil {
		return nil, err
	}
	first := ""
	if peek.isIdentifier() {
		token, err := stream.next()
		if err != nil {
			return nil, err
		}
		first = token.Value
	} else if _, err := stream.next(); err != nil {
		return nil, err
	}

	if stream.peek().isDelimiter("|") {
		if _, err := stream.next(); err != nil {
			return nil, err
		}
		element, hasElement, err := stream.nextIdentifierOrStar()
		if err != nil {
			return nil, err
		}
		if !hasElement {
			element = ""
		}
		return &ElementNode{Namespace: first, Element: element}, nil
	}
	return &ElementNode{Element: first}, nil
}

func (p *parser) parseAttributeNode(selector Node, stream *tokenStream) (Node, error) {
	stream.skipWhitespace()
	attribute, hasAttribute, err := stream.nextIdentifierOrStar()
	if err != nil {
		return nil, err
	}
	if !hasAttribute && !stream.peek().isDelimiter("|") {
		return nil, syntaxError("Expected \"|\", but %s found.", stream.peek())
	}

	namespace, operator := "", ""
	if stream.peek().isDelimiter("|") {
		if _, err := stream.next(); err != nil {
			return nil, err
		}
		if stream.peek().isDelimiter("=") {
			if _, err := stream.next(); err != nil {
				return nil, err
			}
			operator = "|="
		} else {
			namespace = attribute
			if attribute, err = stream.nextIdentifier(); err != nil {
				return nil, err
			}
			hasAttribute = true
		}
	}

	if operator == "" {
		stream.skipWhitespace()
		next, err := stream.next()
		if err != nil {
			return nil, err
		}
		switch {
		case next.isDelimiter("]"):
			return &AttributeNode{Selector: selector, Namespace: namespace, Attribute: attribute, Operator: "exists"}, nil
		case next.isDelimiter("="):
			operator = "="
		case next.isDelimiter("^", "$", "*", "~", "|", "!") && stream.peek().isDelimiter("="):
			if _, err := stream.next(); err != nil {
				return nil, err
			}
			operator = next.Value + "="
		default:
			return nil, syntaxError("Expected operator, but %s found.", next)
		}
	}

	stream.skipWhitespace()
	valueToken, err := stream.next()
	if err != nil {
		return nil, err
	}
	if !valueToken.isIdentifier() && !valueToken.isString() && !valueToken.isNumber() {
		return nil, syntaxError("Expected string or identifier, but %s found.", valueToken)
	}

	stream.skipWhitespace()
	next, err := stream.next()
	if err != nil {
		return nil, err
	}
	if !next.isDelimiter("]") {
		return nil, syntaxError("Expected \"]\", but %s found.", next)
	}

	// `[*|=x]` names no attribute. PHP builds the node with a null name and stops with a
	// `TypeError`; the port reports the missing name where PHP builds the node.
	if !hasAttribute {
		return nil, syntaxError("An attribute selector with \"|=\" needs an attribute name.")
	}

	return &AttributeNode{Selector: selector, Namespace: namespace, Attribute: attribute, Operator: operator, Value: valueToken.Value, HasValue: true}, nil
}

// ParseSeries parses the `An+B` series argument of `:nth-child()` and the like, matching
// `Parser::parseSeries()`.
func ParseSeries(tokens []Token) (int64, int64, error) {
	return parseSeries(tokens)
}

func parseSeries(tokens []Token) (int64, int64, error) {
	for _, token := range tokens {
		if token.isString() {
			return 0, 0, syntaxError("String not allowed as function argument.")
		}
	}

	var joined strings.Builder
	for _, token := range tokens {
		joined.WriteString(token.Value)
	}
	joinedText := asciiLowercase(phpTrim(joined.String()))

	parseInt := func(s string) (int64, error) {
		value, ok := phpNumericInt(s)
		if !ok {
			return 0, syntaxError("String not allowed as function argument.")
		}
		return value, nil
	}

	switch joinedText {
	case "odd":
		return 2, 1, nil
	case "even":
		return 2, 0, nil
	case "n":
		return 1, 0, nil
	}
	if !strings.Contains(joinedText, "n") {
		n, err := parseInt(joinedText)
		if err != nil {
			return 0, 0, err
		}
		return 0, n, nil
	}

	// PHP `explode('n', $joined)`: the first two pieces, so the text before the first `n` and
	// the text between the first and the second `n`.
	pieces := strings.Split(joinedText, "n")
	first, second := pieces[0], ""
	if len(pieces) > 1 {
		second = pieces[1]
	}

	var a int64
	var err error
	switch first {
	case "":
		a = 1
	case "-", "+":
		if a, err = parseInt(first + "1"); err != nil {
			return 0, 0, err
		}
	default:
		if a, err = parseInt(first); err != nil {
			return 0, 0, err
		}
	}

	b := int64(0)
	if second != "" {
		if b, err = parseInt(second); err != nil {
			return 0, 0, err
		}
	}
	return a, b, nil
}

// asciiEqualFold tells whether two strings are equal without regard to the case of their ASCII
// letters, as PHP's `strcasecmp()` compares them.
func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if x >= 'A' && x <= 'Z' {
			x += 'a' - 'A'
		}
		if y >= 'A' && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

func asciiLowercase(s string) string {
	hasUpper := false
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			hasUpper = true
			break
		}
	}
	if !hasUpper {
		return s
	}
	out := []byte(s)
	for i, c := range out {
		if c >= 'A' && c <= 'Z' {
			out[i] = c - 'A' + 'a'
		}
	}
	return string(out)
}
