// Provenance: ported from symfony/css-selector v8.2.1 (MIT), derived from
// cssselect v0.7.1 (BSD-3-Clause). See NOTICE and LICENSES/BSD-3-Clause.txt.

package cssselector

import (
	"regexp"
	"strconv"
	"strings"
)

type parser struct {
	limits          Limits
	hasNestingDepth int
	nestingDepth    int
	parts           int
}

func newParser(limits Limits) *parser {
	return &parser{limits: limits}
}

// Parse parses a CSS selector list into AST nodes.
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
	if len(source) > limits.MaxSelectorBytes {
		return nil, limitError("selector length %d exceeds limit %d", len(source), limits.MaxSelectorBytes)
	}
	return newParser(limits).parse(source)
}

func (p *parser) parse(source string) ([]*SelectorNode, error) {
	stream, err := tokenize(source)
	if err != nil {
		return nil, err
	}
	return p.parseSelectorList(stream, false)
}

// ParseSeries parses the An+B argument of :nth-child() and related functions,
// matching Symfony's Parser::parseSeries().
func ParseSeries(tokens []Token) (int, int, error) {
	var b strings.Builder
	for _, tok := range tokens {
		if tok.isString() {
			return 0, 0, syntaxError("string tokens are not allowed in series")
		}
		b.WriteString(tok.Value)
	}

	joined := strings.ToLower(phpTrim(b.String()))
	parseInt := func(s string) (int, error) {
		v, ok := parsePHPInt(s)
		if !ok {
			return 0, syntaxError("invalid series integer %q", s)
		}
		return v, nil
	}

	switch {
	case joined == "odd":
		return 2, 1, nil
	case joined == "even":
		return 2, 0, nil
	case joined == "n":
		return 1, 0, nil
	case !strings.Contains(joined, "n"):
		n, err := parseInt(joined)
		if err != nil {
			return 0, 0, err
		}
		return 0, n, nil
	}

	split := strings.Split(joined, "n")
	first := split[0]
	var aVal int
	var err error
	if first == "" {
		aVal = 1
	} else if first == "-" || first == "+" {
		aVal, err = parseInt(first + "1")
		if err != nil {
			return 0, 0, err
		}
	} else {
		aVal, err = parseInt(first)
		if err != nil {
			return 0, 0, err
		}
	}

	bVal := 0
	if len(split) > 1 && split[1] != "" {
		bVal, err = parseInt(split[1])
		if err != nil {
			return 0, 0, err
		}
	}

	return aVal, bVal, nil
}

// parsePHPInt mirrors PHP's is_numeric($s) followed by (int)$s for series parsing.
func parsePHPInt(s string) (int, bool) {
	trimmed := strings.Trim(s, " \t\n\r\x0b\f")
	if trimmed == "" {
		return 0, false
	}
	if v, err := strconv.Atoi(trimmed); err == nil {
		return v, true
	}
	// PHP is_numeric also accepts floats/exponents like "2.0" or "1e2" and truncates via (int).
	if f, err := strconv.ParseFloat(trimmed, 64); err == nil {
		// Reject NaN/Inf/underscores (Go's ParseFloat accepts underscores and inf/nan).
		if strings.ContainsAny(trimmed, "_iInNaA") {
			return 0, false
		}
		return int(f), true
	}
	return 0, false
}

func phpTrim(s string) string {
	return strings.Trim(s, " \t\n\r\x00\x0b")
}

func (p *parser) countPart() error {
	p.parts++
	if p.parts > p.limits.MaxParts {
		return limitError("CSS selectors cannot have more than %d simple selectors and combinators", p.limits.MaxParts)
	}
	return nil
}

func (p *parser) parseSelectorList(stream *tokenStream, isArgument bool) ([]*SelectorNode, error) {
	if err := stream.skipWhitespace(); err != nil {
		return nil, err
	}
	var selectors []*SelectorNode

	for {
		peek, err := stream.getPeek()
		if err != nil {
			return nil, err
		}
		if isArgument && peek.isDelimiter(")") {
			break
		}
		if !isArgument {
			p.parts = 0
		}

		sel, err := p.parseSelectorNode(stream, isArgument, false)
		if err != nil {
			return nil, err
		}
		selectors = append(selectors, sel)

		peek, err = stream.getPeek()
		if err != nil {
			return nil, err
		}
		if peek.isDelimiter(",") {
			if _, err := stream.getNext(); err != nil {
				return nil, err
			}
			if err := stream.skipWhitespace(); err != nil {
				return nil, err
			}
		} else {
			break
		}
	}

	return selectors, nil
}

func (p *parser) parseSelectorNode(stream *tokenStream, isArgument, insideRelativeSelector bool) (*SelectorNode, error) {
	result, pseudoElement, err := p.parseSimpleSelector(stream, false, isArgument, insideRelativeSelector)
	if err != nil {
		return nil, err
	}

	for {
		if err := stream.skipWhitespace(); err != nil {
			return nil, err
		}
		peek, err := stream.getPeek()
		if err != nil {
			return nil, err
		}
		if peek.isFileEnd() || peek.isDelimiter(",") || (isArgument && peek.isDelimiter(")")) {
			break
		}

		if pseudoElement != "" {
			return nil, syntaxError("got pseudo-element ::%s not at the end of a selector", pseudoElement)
		}

		combinator := " "
		if peek.isDelimiter("+", ">", "~") {
			tok, err := stream.getNext()
			if err != nil {
				return nil, err
			}
			combinator = tok.Value
			if err := stream.skipWhitespace(); err != nil {
				return nil, err
			}
		}

		if err := p.countPart(); err != nil {
			return nil, err
		}

		var nextSelector Node
		nextSelector, pseudoElement, err = p.parseSimpleSelector(stream, false, isArgument, insideRelativeSelector)
		if err != nil {
			return nil, err
		}
		result = &CombinedSelectorNode{
			Selector:    result,
			Combinator:  combinator,
			SubSelector: nextSelector,
		}
	}

	return newSelectorNode(result, pseudoElement), nil
}

func (p *parser) parseRelativeSelector(stream *tokenStream) ([]RelativeSelector, error) {
	if p.hasNestingDepth >= p.limits.MaxHasNestingDepth {
		return nil, limitError("got nested :has()")
	}
	p.hasNestingDepth++
	defer func() { p.hasNestingDepth-- }()

	var arguments []RelativeSelector
	for {
		if err := stream.skipWhitespace(); err != nil {
			return nil, err
		}
		peek, err := stream.getPeek()
		if err != nil {
			return nil, err
		}

		combinator := " "
		if peek.isDelimiter("+", ">", "~") {
			tok, err := stream.getNext()
			if err != nil {
				return nil, err
			}
			combinator = tok.Value
			if err := stream.skipWhitespace(); err != nil {
				return nil, err
			}
			peek, err = stream.getPeek()
			if err != nil {
				return nil, err
			}
		}

		if peek.isString() || peek.isNumber() {
			tok, _ := stream.getNext()
			return nil, syntaxError("expected an argument, but %s found", tok)
		}

		selector, err := p.parseSelectorNode(stream, true, true)
		if err != nil {
			return nil, err
		}
		if selector.PseudoElement != "" {
			return nil, syntaxError("got pseudo-element ::%s inside :has()", selector.PseudoElement)
		}

		arguments = append(arguments, RelativeSelector{
			Combinator: combinator,
			Selector:   selector,
		})

		peek, err = stream.getPeek()
		if err != nil {
			return nil, err
		}
		if peek.isDelimiter(",") {
			if _, err := stream.getNext(); err != nil {
				return nil, err
			}
			continue
		}
		break
	}

	next, err := stream.getNext()
	if err != nil {
		return nil, err
	}
	if !next.isDelimiter(")") {
		return nil, syntaxError("expected \")\", but %s found", next)
	}

	return arguments, nil
}

func (p *parser) parseSimpleSelector(stream *tokenStream, insideNegation, isArgument, insideRelativeSelector bool) (Node, string, error) {
	if err := stream.skipWhitespace(); err != nil {
		return nil, "", err
	}

	selectorStart := len(stream.used)
	var result Node
	elem, err := p.parseElementNode(stream)
	if err != nil {
		return nil, "", err
	}
	result = elem
	pseudoElement := ""

	for {
		peek, err := stream.getPeek()
		if err != nil {
			return nil, "", err
		}
		if peek.isWhitespace() || peek.isFileEnd() || peek.isDelimiter(",", "+", ">", "~") || (isArgument && peek.isDelimiter(")")) {
			break
		}

		if pseudoElement != "" {
			return nil, "", syntaxError("got pseudo-element ::%s not at the end of a selector", pseudoElement)
		}

		if err := p.countPart(); err != nil {
			return nil, "", err
		}

		switch {
		case peek.isHash():
			tok, err := stream.getNext()
			if err != nil {
				return nil, "", err
			}
			result = &HashNode{Selector: result, ID: tok.Value}

		case peek.isDelimiter("."):
			if _, err := stream.getNext(); err != nil {
				return nil, "", err
			}
			ident, err := stream.getNextIdentifier()
			if err != nil {
				return nil, "", err
			}
			result = &ClassNode{Selector: result, Name: ident}

		case peek.isDelimiter("["):
			if _, err := stream.getNext(); err != nil {
				return nil, "", err
			}
			attr, err := p.parseAttributeNode(result, stream)
			if err != nil {
				return nil, "", err
			}
			result = attr

		case peek.isDelimiter(":"):
			if _, err := stream.getNext(); err != nil {
				return nil, "", err
			}
			nextPeek, err := stream.getPeek()
			if err != nil {
				return nil, "", err
			}
			if nextPeek.isDelimiter(":") {
				if _, err := stream.getNext(); err != nil {
					return nil, "", err
				}
				pseudoElement, err = stream.getNextIdentifier()
				if err != nil {
					return nil, "", err
				}
				continue
			}

			ident, err := stream.getNextIdentifier()
			if err != nil {
				return nil, "", err
			}
			lowerIdent := strings.ToLower(ident)
			if lowerIdent == "first-line" || lowerIdent == "first-letter" || lowerIdent == "before" || lowerIdent == "after" {
				pseudoElement = ident
				continue
			}

			nextPeek, err = stream.getPeek()
			if err != nil {
				return nil, "", err
			}
			if !nextPeek.isDelimiter("(") {
				pn := newPseudoNode(result, ident)
				result = pn
				if _, isElem := pn.Selector.(*ElementNode); isElem && pn.String() == "Pseudo[Element[*]:scope]" {
					used := len(stream.used)
					prevSeparators := []string{","}
					if insideRelativeSelector {
						prevSeparators = []string{",", "(", ">", "+", "~"}
					}
					valid := used == 2 ||
						(used == 3 && stream.used[0].isWhitespace()) ||
						(used >= 3 && stream.used[used-3].isDelimiter(prevSeparators...)) ||
						(used >= 4 && stream.used[used-3].isWhitespace() && stream.used[used-4].isDelimiter(prevSeparators...))
					if !valid {
						return nil, "", syntaxError("the :scope pseudo-class must be at the start of a selector")
					}
				}
				continue
			}

			// Consume '('
			if _, err := stream.getNext(); err != nil {
				return nil, "", err
			}
			if err := stream.skipWhitespace(); err != nil {
				return nil, "", err
			}

			switch lowerIdent {
			case "not":
				if insideNegation {
					return nil, "", syntaxError("got nested :not()")
				}
				arg, argPseudo, err := p.parseSimpleSelector(stream, true, true, false)
				if err != nil {
					return nil, "", err
				}
				next, err := stream.getNext()
				if err != nil {
					return nil, "", err
				}
				if argPseudo != "" {
					return nil, "", syntaxError("got pseudo-element ::%s inside :not()", argPseudo)
				}
				if !next.isDelimiter(")") {
					return nil, "", syntaxError("expected \")\", but %s found", next)
				}
				result = &NegationNode{Selector: result, SubSelector: arg}

			case "is":
				selectors, err := p.parseNestedSelectorList(stream, "is")
				if err != nil {
					return nil, "", err
				}
				next, err := stream.getNext()
				if err != nil {
					return nil, "", err
				}
				if !next.isDelimiter(")") {
					return nil, "", syntaxError("expected \")\", but %s found", next)
				}
				result = &MatchingNode{Selector: result, Arguments: selectors}

			case "where":
				selectors, err := p.parseNestedSelectorList(stream, "where")
				if err != nil {
					return nil, "", err
				}
				next, err := stream.getNext()
				if err != nil {
					return nil, "", err
				}
				if !next.isDelimiter(")") {
					return nil, "", syntaxError("expected \")\", but %s found", next)
				}
				result = &SpecificityAdjustmentNode{Selector: result, Arguments: selectors}

			case "has":
				args, err := p.parseRelativeSelector(stream)
				if err != nil {
					return nil, "", err
				}
				result = &RelationNode{Selector: result, Arguments: args}

			default:
				var args []Token
				var lastTok Token
				for {
					if err := stream.skipWhitespace(); err != nil {
						return nil, "", err
					}
					next, err := stream.getNext()
					if err != nil {
						return nil, "", err
					}
					lastTok = next
					if next.isIdentifier() || next.isString() || next.isNumber() || next.isDelimiter("+", "-") {
						args = append(args, next)
					} else if next.isDelimiter(")") {
						break
					} else {
						return nil, "", syntaxError("expected an argument, but %s found", next)
					}
				}
				if len(args) == 0 {
					return nil, "", syntaxError("expected at least one argument, but %s found", lastTok)
				}
				result = newFunctionNode(result, ident, args)
			}

		default:
			return nil, "", syntaxError("expected selector, but %s found", peek)
		}
	}

	if len(stream.used) == selectorStart {
		peek, _ := stream.getPeek()
		return nil, "", syntaxError("expected selector, but %s found", peek)
	}

	return result, pseudoElement, nil
}

func (p *parser) parseNestedSelectorList(stream *tokenStream, ident string) ([]*SelectorNode, error) {
	if p.nestingDepth >= p.limits.MaxNestingDepth {
		return nil, limitError("got too deeply nested :%s()", ident)
	}
	p.nestingDepth++
	selectors, err := p.parseSelectorList(stream, true)
	p.nestingDepth--
	if err != nil {
		return nil, err
	}

	// Forgiving selector list: drop selectors with pseudo-elements.
	filtered := make([]*SelectorNode, 0, len(selectors))
	for _, sel := range selectors {
		if sel.PseudoElement == "" {
			filtered = append(filtered, sel)
		}
	}
	return filtered, nil
}

func (p *parser) parseElementNode(stream *tokenStream) (*ElementNode, error) {
	peek, err := stream.getPeek()
	if err != nil {
		return nil, err
	}

	var namespace, element string
	if peek.isIdentifier() || peek.isDelimiter("*") {
		if err := p.countPart(); err != nil {
			return nil, err
		}
		if peek.isIdentifier() {
			tok, err := stream.getNext()
			if err != nil {
				return nil, err
			}
			namespace = tok.Value
		} else {
			if _, err := stream.getNext(); err != nil {
				return nil, err
			}
		}

		nextPeek, err := stream.getPeek()
		if err != nil {
			return nil, err
		}
		if nextPeek.isDelimiter("|") {
			if _, err := stream.getNext(); err != nil {
				return nil, err
			}
			el, _, err := stream.getNextIdentifierOrStar()
			if err != nil {
				return nil, err
			}
			element = el
		} else {
			element = namespace
			namespace = ""
		}
	}

	return &ElementNode{Namespace: namespace, Element: element}, nil
}

func (p *parser) parseAttributeNode(selector Node, stream *tokenStream) (*AttributeNode, error) {
	if err := stream.skipWhitespace(); err != nil {
		return nil, err
	}
	attribute, hasAttr, err := stream.getNextIdentifierOrStar()
	if err != nil {
		return nil, err
	}

	peek, err := stream.getPeek()
	if err != nil {
		return nil, err
	}
	if !hasAttr && !peek.isDelimiter("|") {
		return nil, syntaxError("expected \"|\", but %s found", peek)
	}

	var namespace, operator string
	if peek.isDelimiter("|") {
		if _, err := stream.getNext(); err != nil {
			return nil, err
		}
		nextPeek, err := stream.getPeek()
		if err != nil {
			return nil, err
		}
		if nextPeek.isDelimiter("=") {
			namespace = ""
			if _, err := stream.getNext(); err != nil {
				return nil, err
			}
			operator = "|="
		} else {
			namespace = attribute
			attribute, err = stream.getNextIdentifier()
			if err != nil {
				return nil, err
			}
		}
	}

	if operator == "" {
		if err := stream.skipWhitespace(); err != nil {
			return nil, err
		}
		next, err := stream.getNext()
		if err != nil {
			return nil, err
		}
		if next.isDelimiter("]") {
			return &AttributeNode{
				Selector:  selector,
				Namespace: namespace,
				Attribute: attribute,
				Operator:  "exists",
			}, nil
		}
		if next.isDelimiter("=") {
			operator = "="
		} else if next.isDelimiter("^", "$", "*", "~", "|", "!") {
			nextPeek, err := stream.getPeek()
			if err != nil {
				return nil, err
			}
			if !nextPeek.isDelimiter("=") {
				return nil, syntaxError("expected operator, but %s found", next)
			}
			operator = next.Value + "="
			if _, err := stream.getNext(); err != nil {
				return nil, err
			}
		} else {
			return nil, syntaxError("expected operator, but %s found", next)
		}
	}

	if err := stream.skipWhitespace(); err != nil {
		return nil, err
	}
	valTok, err := stream.getNext()
	if err != nil {
		return nil, err
	}
	if valTok.isNumber() {
		valTok = Token{Type: TokenString, Value: valTok.Value, Position: valTok.Position}
	}
	if !valTok.isIdentifier() && !valTok.isString() {
		return nil, syntaxError("expected string or identifier, but %s found", valTok)
	}

	if err := stream.skipWhitespace(); err != nil {
		return nil, err
	}
	closeTok, err := stream.getNext()
	if err != nil {
		return nil, err
	}
	if !closeTok.isDelimiter("]") {
		return nil, syntaxError("expected \"]\", but %s found", closeTok)
	}

	return &AttributeNode{
		Selector:  selector,
		Namespace: namespace,
		Attribute: attribute,
		Operator:  operator,
		Value:     valTok.Value,
		HasValue:  true,
	}, nil
}

// Shortcut parsers matching Symfony's Parser\Shortcut\* classes.
var (
	shortcutElementRe = regexp.MustCompile(`(?i)^(?:([a-z]+)\|)?([a-z0-9_-]+|\*)$`)
	shortcutClassRe   = regexp.MustCompile(`(?i)^(?:([a-z]+)\|)?([a-z0-9_-]+|\*)?\.([a-z0-9_-]+)$`)
	shortcutHashRe    = regexp.MustCompile(`(?i)^(?:([a-z]+)\|)?([a-z0-9_-]+|\*)?#([a-z0-9_-]+)$`)
)

func parseShortcut(source string) []*SelectorNode {
	// EmptyStringParser
	if source == "" {
		return []*SelectorNode{newSelectorNode(&ElementNode{Element: "*"}, "")}
	}
	trimmed := phpTrim(source)
	// ElementParser
	if m := shortcutElementRe.FindStringSubmatch(trimmed); m != nil {
		return []*SelectorNode{newSelectorNode(&ElementNode{Namespace: m[1], Element: m[2]}, "")}
	}
	// ClassParser
	if m := shortcutClassRe.FindStringSubmatch(trimmed); m != nil {
		return []*SelectorNode{newSelectorNode(&ClassNode{
			Selector: &ElementNode{Namespace: m[1], Element: m[2]},
			Name:     m[3],
		}, "")}
	}
	// HashParser
	if m := shortcutHashRe.FindStringSubmatch(trimmed); m != nil {
		return []*SelectorNode{newSelectorNode(&HashNode{
			Selector: &ElementNode{Namespace: m[1], Element: m[2]},
			ID:       m[3],
		}, "")}
	}
	return nil
}
