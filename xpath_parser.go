// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT); the grammar is XPath 1.0 as libxml2
// compiles it, which PHP's `DOMXPath` runs. See NOTICE.

package domcrawler

import (
	"strings"
	"unicode/utf8"
)

// xpBinaryOp is an operator between two operands.
type xpBinaryOp uint8

const (
	xpOpOr xpBinaryOp = iota
	xpOpAnd
	xpOpEq
	xpOpNe
	xpOpLt
	xpOpLe
	xpOpGt
	xpOpGe
	xpOpAdd
	xpOpSub
	xpOpMul
	xpOpDiv
	xpOpMod
)

// xpAxis is an XPath 1.0 axis.
type xpAxis uint8

const (
	axisChild xpAxis = iota
	axisDescendant
	axisDescendantOrSelf
	axisParent
	axisAncestor
	axisAncestorOrSelf
	axisFollowingSibling
	axisPrecedingSibling
	axisFollowing
	axisPreceding
	axisAttribute
	axisCurrent
	axisNamespace
)

var xpAxisNames = map[string]xpAxis{
	"child":              axisChild,
	"descendant":         axisDescendant,
	"descendant-or-self": axisDescendantOrSelf,
	"parent":             axisParent,
	"ancestor":           axisAncestor,
	"ancestor-or-self":   axisAncestorOrSelf,
	"following-sibling":  axisFollowingSibling,
	"preceding-sibling":  axisPrecedingSibling,
	"following":          axisFollowing,
	"preceding":          axisPreceding,
	"attribute":          axisAttribute,
	"self":               axisCurrent,
	"namespace":          axisNamespace,
}

// isReverse tells whether the axis lists its nodes from the context node outwards.
func (a xpAxis) isReverse() bool {
	switch a {
	case axisAncestor, axisAncestorOrSelf, axisPrecedingSibling, axisPreceding:
		return true
	}
	return false
}

// xpNodeTestKind is the kind of the node test of a location step.
type xpNodeTestKind uint8

const (
	nodeTestAny xpNodeTestKind = iota
	nodeTestPrefixWildcard
	nodeTestName
	nodeTestNode
	nodeTestText
	nodeTestComment
	nodeTestPI
)

// xpNodeTest is the node test of a location step: `*`, `prefix:*`, a name, `node()`, `text()`,
// `comment()` or `processing-instruction()`.
type xpNodeTest struct {
	kind xpNodeTestKind
	// prefix is the prefix of a name test or of `prefix:*`, and nil without one.
	prefix *string
	// local is the local name of a name test, or the target of a processing instruction.
	local string
	// hasTarget tells whether the processing instruction test names a target.
	hasTarget bool
}

// xpStep is one location step: `axis::node-test[predicate]…`.
type xpStep struct {
	axis       xpAxis
	test       xpNodeTest
	predicates []xpExpr
}

// xpExpr is a node of an XPath 1.0 expression.
type xpExpr interface{ xpExprNode() }

type xpBinaryExpr struct {
	op          xpBinaryOp
	left, right xpExpr
}
type xpNegExpr struct{ inner xpExpr }
type xpUnionExpr struct{ branches []xpExpr }
type xpPathExpr struct {
	absolute bool
	steps    []xpStep
}
type xpFilterExpr struct {
	primary    xpExpr
	predicates []xpExpr
	tailSteps  []xpStep
}
type xpLiteralExpr struct{ val string }
type xpNumberExpr struct{ val float64 }
type xpFuncCallExpr struct {
	name string
	args []xpExpr
}

func (*xpBinaryExpr) xpExprNode()   {}
func (*xpNegExpr) xpExprNode()      {}
func (*xpUnionExpr) xpExprNode()    {}
func (*xpPathExpr) xpExprNode()     {}
func (*xpFilterExpr) xpExprNode()   {}
func (*xpLiteralExpr) xpExprNode()  {}
func (*xpNumberExpr) xpExprNode()   {}
func (*xpFuncCallExpr) xpExprNode() {}

// isContextFree tells whether the expression reads nothing of its context node, its position or
// its size: literals, absolute paths and filter expressions, and what is built from those with
// functions that take their argument explicitly.
func isContextFree(expr xpExpr) bool {
	switch e := expr.(type) {
	case *xpLiteralExpr, *xpNumberExpr:
		return true
	case *xpPathExpr:
		// An absolute path gives a context of its own to all it holds.
		return e.absolute
	case *xpFilterExpr:
		return isContextFree(e.primary)
	case *xpNegExpr:
		return isContextFree(e.inner)
	case *xpUnionExpr:
		for _, branch := range e.branches {
			if !isContextFree(branch) {
				return false
			}
		}
		return true
	case *xpBinaryExpr:
		return isContextFree(e.left) && isContextFree(e.right)
	case *xpFuncCallExpr:
		// `lang()` reads the `xml:lang` of the context node, with or without an argument.
		if e.name == "lang" {
			return false
		}
		if len(e.args) == 0 && readsItsContext(e.name) {
			return false
		}
		for _, arg := range e.args {
			if !isContextFree(arg) {
				return false
			}
		}
		return true
	}
	return false
}

// readsItsContext tells whether the function name, called without an argument, reads its argument
// from the context node or its position.
func readsItsContext(name string) bool {
	switch name {
	case "id", "local-name", "name", "namespace-uri", "normalize-space", "number", "string",
		"string-length", "position", "last":
		return true
	}
	return false
}

// parseXPath reads an XPath 1.0 expression into its tree, within the limits.
func parseXPath(input string, limits Limits) (xpExpr, error) {
	if len(input) > limits.MaxXPathBytes {
		return nil, limitExceeded("max_xpath_bytes", limits.MaxXPathBytes)
	}
	tokens, err := lexXPath(input)
	if err != nil {
		return nil, err
	}
	parser := &xpParser{tokens: tokens, maxDepth: limits.MaxXPathDepth}
	expr, err := parser.parseExpr()
	if err != nil {
		return nil, err
	}
	if parser.peek().kind != tokEof {
		return nil, xpathSyntax("Unexpected trailing token %s in XPath expression.", parser.peek().debug())
	}
	return expr, nil
}

type xpParser struct {
	tokens   []xpToken
	pos      int
	depth    int
	maxDepth int
}

func (p *xpParser) peek() xpToken {
	if p.pos < len(p.tokens) {
		return p.tokens[p.pos]
	}
	return xpToken{kind: tokEof}
}

func (p *xpParser) peekAt(offset int) xpToken {
	if p.pos+offset < len(p.tokens) {
		return p.tokens[p.pos+offset]
	}
	return xpToken{kind: tokEof}
}

func (p *xpParser) next() xpToken {
	token := p.peek()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return token
}

func (p *xpParser) enter() error {
	p.depth++
	if p.depth > p.maxDepth {
		return limitExceeded("max_xpath_depth", p.maxDepth)
	}
	return nil
}

func (p *xpParser) leave() {
	if p.depth > 0 {
		p.depth--
	}
}

func (p *xpParser) parseExpr() (xpExpr, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	expr, err := p.parseOr()
	p.leave()
	return expr, err
}

// parseOr reads a chain of `or`. An operator chain nests one level per operator (`a or b or c` is
// `(a or b) or c`), so each one counts towards the depth.
func (p *xpParser) parseOr() (xpExpr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	levels := 0
	for p.peek().kind == tokOr {
		p.next()
		if err := p.enter(); err != nil {
			return nil, err
		}
		levels++
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &xpBinaryExpr{op: xpOpOr, left: left, right: right}
	}
	p.depth -= levels
	return left, nil
}

func (p *xpParser) parseAnd() (xpExpr, error) {
	left, err := p.parseEquality()
	if err != nil {
		return nil, err
	}
	levels := 0
	for p.peek().kind == tokAnd {
		p.next()
		if err := p.enter(); err != nil {
			return nil, err
		}
		levels++
		right, err := p.parseEquality()
		if err != nil {
			return nil, err
		}
		left = &xpBinaryExpr{op: xpOpAnd, left: left, right: right}
	}
	p.depth -= levels
	return left, nil
}

func (p *xpParser) parseEquality() (xpExpr, error) {
	left, err := p.parseRelational()
	if err != nil {
		return nil, err
	}
	levels := 0
	for {
		var op xpBinaryOp
		switch p.peek().kind {
		case tokEq:
			op = xpOpEq
		case tokNe:
			op = xpOpNe
		default:
			p.depth -= levels
			return left, nil
		}
		p.next()
		if err := p.enter(); err != nil {
			return nil, err
		}
		levels++
		right, err := p.parseRelational()
		if err != nil {
			return nil, err
		}
		left = &xpBinaryExpr{op: op, left: left, right: right}
	}
}

func (p *xpParser) parseRelational() (xpExpr, error) {
	left, err := p.parseAdditive()
	if err != nil {
		return nil, err
	}
	levels := 0
	for {
		var op xpBinaryOp
		switch p.peek().kind {
		case tokLt:
			op = xpOpLt
		case tokLe:
			op = xpOpLe
		case tokGt:
			op = xpOpGt
		case tokGe:
			op = xpOpGe
		default:
			p.depth -= levels
			return left, nil
		}
		p.next()
		if err := p.enter(); err != nil {
			return nil, err
		}
		levels++
		right, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		left = &xpBinaryExpr{op: op, left: left, right: right}
	}
}

func (p *xpParser) parseAdditive() (xpExpr, error) {
	left, err := p.parseMultiplicative()
	if err != nil {
		return nil, err
	}
	levels := 0
	for {
		var op xpBinaryOp
		switch p.peek().kind {
		case tokPlus:
			op = xpOpAdd
		case tokMinus:
			op = xpOpSub
		default:
			p.depth -= levels
			return left, nil
		}
		p.next()
		if err := p.enter(); err != nil {
			return nil, err
		}
		levels++
		right, err := p.parseMultiplicative()
		if err != nil {
			return nil, err
		}
		left = &xpBinaryExpr{op: op, left: left, right: right}
	}
}

func (p *xpParser) parseMultiplicative() (xpExpr, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	levels := 0
	for {
		var op xpBinaryOp
		switch p.peek().kind {
		case tokStar:
			op = xpOpMul
		case tokDiv:
			op = xpOpDiv
		case tokMod:
			op = xpOpMod
		default:
			p.depth -= levels
			return left, nil
		}
		p.next()
		if err := p.enter(); err != nil {
			return nil, err
		}
		levels++
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &xpBinaryExpr{op: op, left: left, right: right}
	}
}

func (p *xpParser) parseUnary() (xpExpr, error) {
	if p.peek().kind == tokMinus {
		p.next()
		if err := p.enter(); err != nil {
			return nil, err
		}
		inner, err := p.parseUnary()
		p.leave()
		if err != nil {
			return nil, err
		}
		return &xpNegExpr{inner: inner}, nil
	}
	return p.parseUnion()
}

func (p *xpParser) parseUnion() (xpExpr, error) {
	first, err := p.parsePathExpr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tokPipe {
		return first, nil
	}
	branches := []xpExpr{first}
	for p.peek().kind == tokPipe {
		p.next()
		branch, err := p.parsePathExpr()
		if err != nil {
			return nil, err
		}
		branches = append(branches, branch)
	}
	return &xpUnionExpr{branches: branches}, nil
}

func (p *xpParser) parsePathExpr() (xpExpr, error) {
	// A primary or filter expression, or a location path.
	primary := false
	switch token := p.peek(); token.kind {
	case tokLParen, tokLiteral, tokNumber:
		primary = true
	case tokName:
		if token.prefix == nil && p.peekAt(1).kind == tokLParen {
			switch token.text {
			case "node", "text", "comment", "processing-instruction":
			default:
				primary = true
			}
		}
	}

	if primary {
		base, err := p.parsePrimary()
		if err != nil {
			return nil, err
		}
		predicates, err := p.parsePredicates()
		if err != nil {
			return nil, err
		}
		var tailSteps []xpStep
		if kind := p.peek().kind; kind == tokSlash || kind == tokDoubleSlash {
			if kind == tokDoubleSlash {
				p.next()
				tailSteps = append(tailSteps, xpStep{axis: axisDescendantOrSelf, test: xpNodeTest{kind: nodeTestNode}})
			} else {
				p.next()
			}
			tailSteps, err = p.parseRelativeSteps(tailSteps)
			if err != nil {
				return nil, err
			}
		}
		if len(predicates) == 0 && len(tailSteps) == 0 {
			return base, nil
		}
		return &xpFilterExpr{primary: base, predicates: predicates, tailSteps: tailSteps}, nil
	}
	return p.parseLocationPath()
}

func (p *xpParser) parsePrimary() (xpExpr, error) {
	token := p.next()
	switch token.kind {
	case tokLParen:
		inner, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if p.next().kind != tokRParen {
			return nil, xpathSyntax("Expected ')' in XPath expression.")
		}
		return inner, nil
	case tokLiteral:
		return &xpLiteralExpr{val: token.text}, nil
	case tokNumber:
		return &xpNumberExpr{val: token.number}, nil
	case tokName:
		if token.prefix != nil {
			break
		}
		if p.next().kind != tokLParen {
			return nil, xpathSyntax("Expected '(' after function %s.", token.text)
		}
		var args []xpExpr
		if p.peek().kind != tokRParen {
			for {
				arg, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				args = append(args, arg)
				if p.peek().kind != tokComma {
					break
				}
				p.next()
			}
		}
		if p.next().kind != tokRParen {
			return nil, xpathSyntax("Expected ')' after arguments to %s().", token.text)
		}
		return &xpFuncCallExpr{name: token.text, args: args}, nil
	}
	return nil, xpathSyntax("Unexpected token %s in XPath primary expression.", token.debug())
}

func (p *xpParser) parseLocationPath() (xpExpr, error) {
	var steps []xpStep
	absolute := false
	switch p.peek().kind {
	case tokSlash:
		p.next()
		if p.canStartStep() {
			var err error
			steps, err = p.parseRelativeSteps(steps)
			if err != nil {
				return nil, err
			}
		}
		absolute = true
	case tokDoubleSlash:
		p.next()
		steps = append(steps, xpStep{axis: axisDescendantOrSelf, test: xpNodeTest{kind: nodeTestNode}})
		var err error
		steps, err = p.parseRelativeSteps(steps)
		if err != nil {
			return nil, err
		}
		absolute = true
	default:
		var err error
		steps, err = p.parseRelativeSteps(steps)
		if err != nil {
			return nil, err
		}
	}
	return &xpPathExpr{absolute: absolute, steps: steps}, nil
}

func (p *xpParser) canStartStep() bool {
	switch p.peek().kind {
	case tokDot, tokDotDot, tokAt, tokStar, tokName, tokPrefixWildcard:
		return true
	}
	return false
}

func (p *xpParser) parseRelativeSteps(steps []xpStep) ([]xpStep, error) {
	step, err := p.parseStep()
	if err != nil {
		return nil, err
	}
	steps = append(steps, step)
	for {
		switch p.peek().kind {
		case tokSlash:
			p.next()
		case tokDoubleSlash:
			p.next()
			steps = append(steps, xpStep{axis: axisDescendantOrSelf, test: xpNodeTest{kind: nodeTestNode}})
		default:
			return steps, nil
		}
		step, err = p.parseStep()
		if err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}
}

func (p *xpParser) parseStep() (xpStep, error) {
	switch p.peek().kind {
	case tokDot:
		p.next()
		predicates, err := p.parsePredicates()
		if err != nil {
			return xpStep{}, err
		}
		return xpStep{axis: axisCurrent, test: xpNodeTest{kind: nodeTestNode}, predicates: predicates}, nil
	case tokDotDot:
		p.next()
		predicates, err := p.parsePredicates()
		if err != nil {
			return xpStep{}, err
		}
		return xpStep{axis: axisParent, test: xpNodeTest{kind: nodeTestNode}, predicates: predicates}, nil
	}

	axis := axisChild
	switch {
	case p.peek().kind == tokAt:
		p.next()
		axis = axisAttribute
	case p.peek().kind == tokName && p.peek().prefix == nil && p.peekAt(1).kind == tokDoubleColon:
		name := p.next().text
		p.next()
		var known bool
		axis, known = xpAxisNames[name]
		if !known {
			return xpStep{}, xpathSyntax("Unknown XPath axis '%s'.", name)
		}
	}

	test, err := p.parseNodeTest()
	if err != nil {
		return xpStep{}, err
	}
	predicates, err := p.parsePredicates()
	if err != nil {
		return xpStep{}, err
	}
	return xpStep{axis: axis, test: test, predicates: predicates}, nil
}

func (p *xpParser) parseNodeTest() (xpNodeTest, error) {
	token := p.next()
	switch token.kind {
	case tokStar:
		return xpNodeTest{kind: nodeTestAny}, nil
	case tokPrefixWildcard:
		prefix := token.text
		return xpNodeTest{kind: nodeTestPrefixWildcard, prefix: &prefix}, nil
	case tokName:
		if token.prefix == nil && p.peek().kind == tokLParen {
			p.next() // consume '('
			switch token.text {
			case "node":
				if p.next().kind != tokRParen {
					return xpNodeTest{}, xpathSyntax("Expected ')' in node().")
				}
				return xpNodeTest{kind: nodeTestNode}, nil
			case "text":
				if p.next().kind != tokRParen {
					return xpNodeTest{}, xpathSyntax("Expected ')' in text().")
				}
				return xpNodeTest{kind: nodeTestText}, nil
			case "comment":
				if p.next().kind != tokRParen {
					return xpNodeTest{}, xpathSyntax("Expected ')' in comment().")
				}
				return xpNodeTest{kind: nodeTestComment}, nil
			case "processing-instruction":
				test := xpNodeTest{kind: nodeTestPI}
				if next := p.peek(); next.kind == tokLiteral {
					p.next()
					test.local, test.hasTarget = next.text, true
				}
				if p.next().kind != tokRParen {
					return xpNodeTest{}, xpathSyntax("Expected ')' in processing-instruction().")
				}
				return test, nil
			default:
				return xpNodeTest{}, xpathSyntax("Unknown XPath node type test '%s()'.", token.text)
			}
		}
		return xpNodeTest{kind: nodeTestName, prefix: token.prefix, local: token.text}, nil
	}
	return xpNodeTest{}, xpathSyntax("Expected XPath node test, got %s.", token.debug())
}

func (p *xpParser) parsePredicates() ([]xpExpr, error) {
	var predicates []xpExpr
	for p.peek().kind == tokLBracket {
		p.next()
		predicate, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		predicates = append(predicates, predicate)
		if p.next().kind != tokRBracket {
			return nil, xpathSyntax("Expected ']' after XPath predicate.")
		}
	}
	return predicates, nil
}

// relativizeXPath makes an XPath expression relative to the crawler's context, its "fake parent",
// matching `Crawler::relativize()`.
func relativizeXPath(xpath string) string {
	const nonMatching = `a[name() = "b"]`
	var forbiddenAxes = [...]string{
		"ancestor::", "ancestor-or-self::", "attribute::", "following::", "following-sibling::",
		"namespace::", "parent::", "preceding::", "preceding-sibling::",
	}

	length := len(xpath)
	var expressions []string
	openedBrackets := 0
	startPosition := skipPHPWS(xpath, 0)
	i := startPosition

	for i <= length {
		// Scan until quote, bracket, or pipe.
		for i < length && !strings.ContainsRune("\"'[]|", rune(xpath[i])) {
			i++
		}

		if i < length {
			switch xpath[i] {
			case '"', '\'':
				quote := xpath[i]
				if rel := strings.IndexByte(xpath[i+1:], quote); rel >= 0 {
					i = i + 1 + rel + 1
					continue
				}
				return xpath // Invalid XPath
			case '[':
				openedBrackets++
				i++
				continue
			case ']':
				openedBrackets--
				i++
				continue
			}
		}

		if openedBrackets != 0 {
			if i == length {
				break
			}
			i++
			continue
		}

		parenthesis := ""
		if startPosition < length && xpath[startPosition] == '(' {
			j := startPosition + 1
			for j < length && strings.ContainsRune("( \t\n\r\x00\x0b", rune(xpath[j])) {
				j++
			}
			parenthesis = xpath[startPosition:j]
			startPosition = j
		}

		expr := strings.TrimRight(xpath[startPosition:i], " \t\n\r\x00\x0b")
		if rest, ok := strings.CutPrefix(expr, "self::*/"); ok {
			expr = "./" + rest
		}

		rewritten := expr
		switch {
		case expr == "":
			rewritten = nonMatching
		default:
			if rest, ok := strings.CutPrefix(expr, "//"); ok {
				rewritten = "descendant-or-self::" + rest
			} else if rest, ok := strings.CutPrefix(expr, ".//"); ok {
				rewritten = "descendant-or-self::" + rest
			} else if rest, ok := strings.CutPrefix(expr, "./"); ok {
				rewritten = "self::" + rest
			} else if rest, ok := strings.CutPrefix(expr, "child::"); ok {
				rewritten = "self::" + rest
			} else if strings.HasPrefix(expr, "/") || strings.HasPrefix(expr, ".") || strings.HasPrefix(expr, "self::") {
				rewritten = nonMatching
			} else if rest, ok := strings.CutPrefix(expr, "descendant::"); ok {
				rewritten = "descendant-or-self::" + rest
			} else if hasAnyPrefix(expr, forbiddenAxes[:]) {
				rewritten = nonMatching
			} else if !strings.HasPrefix(expr, "descendant-or-self::") {
				rewritten = "self::" + expr
			}
		}

		expressions = append(expressions, parenthesis+rewritten)

		if i == length {
			return strings.Join(expressions, " | ")
		}

		// Skip pipe + following whitespace
		i = skipPHPWS(xpath, i+1)
		startPosition = i
	}

	return xpath
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

func skipPHPWS(s string, i int) int {
	for i < len(s) && strings.ContainsRune(" \t\n\r\x00\x0b", rune(s[i])) {
		i++
	}
	return i
}

// findNamespacePrefixes lists the distinct namespace prefixes an XPath expression uses, matching
// `Crawler::findNamespacePrefixes()`.
func findNamespacePrefixes(xpath string) []string {
	length := len(xpath)
	i := 0
	var prefixes []string

	for i < length {
		// Skip quoted strings
		if xpath[i] == '"' || xpath[i] == '\'' {
			quote := xpath[i]
			i++
			for i < length && xpath[i] != quote {
				i++
			}
			if i < length {
				i++
			}
			continue
		}

		if r, _ := utf8.DecodeRuneInString(xpath[i:]); isNCNameStart(r) {
			start := i
			i = scanNCName(xpath, i)
			if i < length && xpath[i] == ':' {
				next := byte(0)
				if i+1 < length {
					next = xpath[i+1]
				}
				if !(i+1 >= length || next == ':' || next == '"' || next == '/') {
					prefix := xpath[start:i]
					if !containsString(prefixes, prefix) {
						prefixes = append(prefixes, prefix)
					}
				}
			}
			continue
		}

		_, size := utf8.DecodeRuneInString(xpath[i:])
		i += size
	}

	return prefixes
}

func containsString(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}
