package domcrawler

import (
	"fmt"
	"strconv"
)

type xpExpr interface {
	xpExprNode()
}

type xpLiteralExpr struct{ val string }
type xpNumberExpr struct{ val float64 }
type xpUnaryExpr struct{ inner xpExpr }
type xpBinaryExpr struct {
	op          xpTokenKind
	left, right xpExpr
}
type xpUnionExpr struct{ left, right xpExpr }
type xpFuncCallExpr struct {
	name string
	args []xpExpr
}
type xpFilterExpr struct {
	primary    xpExpr
	predicates []xpExpr
}
type xpPathExpr struct {
	filter xpExpr // optional starting FilterExpr
	abs    bool   // starts with '/'
	steps  []xpStep
}

type xpAxisKind int

const (
	axisChild xpAxisKind = iota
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
	axisNamespace
	axisSelf
)

type xpNodeTestKind int

const (
	nodeTestAny xpNodeTestKind = iota
	nodeTestName
	nodeTestNode
	nodeTestText
	nodeTestComment
	nodeTestPI
)

type xpNodeTest struct {
	kind   xpNodeTestKind
	prefix string
	local  string // "*" for prefix:*, PI target for processing-instruction('target')
}

type xpStep struct {
	axis       xpAxisKind
	test       xpNodeTest
	predicates []xpExpr
}

func (*xpLiteralExpr) xpExprNode()  {}
func (*xpNumberExpr) xpExprNode()   {}
func (*xpUnaryExpr) xpExprNode()    {}
func (*xpBinaryExpr) xpExprNode()   {}
func (*xpUnionExpr) xpExprNode()    {}
func (*xpFuncCallExpr) xpExprNode() {}
func (*xpFilterExpr) xpExprNode()   {}
func (*xpPathExpr) xpExprNode()     {}

type xpParser struct {
	tokens   []xpToken
	pos      int
	depth    int
	maxDepth int
}

func parseXPath(input string, limits Limits) (xpExpr, error) {
	tokens, err := lexXPath(input, limits.MaxXPathBytes)
	if err != nil {
		return nil, err
	}
	p := &xpParser{
		tokens:   tokens,
		maxDepth: limits.MaxXPathDepth,
	}
	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != xpEOF {
		return nil, fmt.Errorf("%w: unexpected token %q at %d", ErrInvalidXPath, p.peek().val, p.peek().pos)
	}
	return expr, nil
}

func (p *xpParser) peek() xpToken {
	if p.pos < len(p.tokens) {
		return p.tokens[p.pos]
	}
	return xpToken{kind: xpEOF}
}

func (p *xpParser) next() xpToken {
	tok := p.peek()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return tok
}

func (p *xpParser) enter() error {
	p.depth++
	if p.depth > p.maxDepth {
		return limitExceeded("XPath nesting depth exceeds limit %d", p.maxDepth)
	}
	return nil
}

func (p *xpParser) leave() {
	p.depth--
}

func (p *xpParser) parseExpr() (xpExpr, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()
	return p.parseOrExpr()
}

func (p *xpParser) parseOrExpr() (xpExpr, error) {
	left, err := p.parseAndExpr()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == xpOr {
		op := p.next().kind
		right, err := p.parseAndExpr()
		if err != nil {
			return nil, err
		}
		left = &xpBinaryExpr{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *xpParser) parseAndExpr() (xpExpr, error) {
	left, err := p.parseEqualityExpr()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == xpAnd {
		op := p.next().kind
		right, err := p.parseEqualityExpr()
		if err != nil {
			return nil, err
		}
		left = &xpBinaryExpr{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *xpParser) parseEqualityExpr() (xpExpr, error) {
	left, err := p.parseRelationalExpr()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == xpEq || p.peek().kind == xpNeq {
		op := p.next().kind
		right, err := p.parseRelationalExpr()
		if err != nil {
			return nil, err
		}
		left = &xpBinaryExpr{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *xpParser) parseRelationalExpr() (xpExpr, error) {
	left, err := p.parseAdditiveExpr()
	if err != nil {
		return nil, err
	}
	for {
		k := p.peek().kind
		if k != xpLt && k != xpLte && k != xpGt && k != xpGte {
			break
		}
		p.next()
		right, err := p.parseAdditiveExpr()
		if err != nil {
			return nil, err
		}
		left = &xpBinaryExpr{op: k, left: left, right: right}
	}
	return left, nil
}

func (p *xpParser) parseAdditiveExpr() (xpExpr, error) {
	left, err := p.parseMultiplicativeExpr()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == xpPlus || p.peek().kind == xpMinus {
		op := p.next().kind
		right, err := p.parseMultiplicativeExpr()
		if err != nil {
			return nil, err
		}
		left = &xpBinaryExpr{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *xpParser) parseMultiplicativeExpr() (xpExpr, error) {
	left, err := p.parseUnaryExpr()
	if err != nil {
		return nil, err
	}
	for {
		k := p.peek().kind
		if k != xpStar && k != xpDiv && k != xpMod {
			break
		}
		p.next()
		right, err := p.parseUnaryExpr()
		if err != nil {
			return nil, err
		}
		left = &xpBinaryExpr{op: k, left: left, right: right}
	}
	return left, nil
}

func (p *xpParser) parseUnaryExpr() (xpExpr, error) {
	if p.peek().kind == xpMinus {
		if err := p.enter(); err != nil {
			return nil, err
		}
		defer p.leave()
		p.next()
		inner, err := p.parseUnaryExpr()
		if err != nil {
			return nil, err
		}
		return &xpUnaryExpr{inner: inner}, nil
	}
	return p.parseUnionExpr()
}

func (p *xpParser) parseUnionExpr() (xpExpr, error) {
	left, err := p.parsePathExpr()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == xpPipe {
		p.next()
		right, err := p.parsePathExpr()
		if err != nil {
			return nil, err
		}
		left = &xpUnionExpr{left: left, right: right}
	}
	return left, nil
}

func (p *xpParser) parsePathExpr() (xpExpr, error) {
	switch p.peek().kind {
	case xpLParen, xpLiteral, xpNumber, xpFuncName:
		filter, err := p.parseFilterExpr()
		if err != nil {
			return nil, err
		}
		if p.peek().kind == xpSlash || p.peek().kind == xpSlashSlash {
			path := &xpPathExpr{filter: filter}
			if err := p.parseTrailingSteps(path); err != nil {
				return nil, err
			}
			return path, nil
		}
		return filter, nil
	default:
		return p.parseLocationPath()
	}
}

func (p *xpParser) parseFilterExpr() (xpExpr, error) {
	primary, err := p.parsePrimaryExpr()
	if err != nil {
		return nil, err
	}
	preds, err := p.parsePredicates()
	if err != nil {
		return nil, err
	}
	if len(preds) == 0 {
		return primary, nil
	}
	return &xpFilterExpr{primary: primary, predicates: preds}, nil
}

func (p *xpParser) parsePrimaryExpr() (xpExpr, error) {
	tok := p.peek()
	switch tok.kind {
	case xpLParen:
		p.next()
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != xpRParen {
			return nil, fmt.Errorf("%w: expected ')' at %d", ErrInvalidXPath, p.peek().pos)
		}
		p.next()
		return expr, nil

	case xpLiteral:
		p.next()
		return &xpLiteralExpr{val: tok.val}, nil

	case xpNumber:
		p.next()
		f, err := strconv.ParseFloat(tok.val, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid number %q", ErrInvalidXPath, tok.val)
		}
		return &xpNumberExpr{val: f}, nil

	case xpFuncName:
		p.next()
		if p.peek().kind != xpLParen {
			return nil, fmt.Errorf("%w: expected '(' after function %q", ErrInvalidXPath, tok.val)
		}
		p.next()
		var args []xpExpr
		if p.peek().kind != xpRParen {
			for {
				arg, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				args = append(args, arg)
				if p.peek().kind == xpComma {
					p.next()
					continue
				}
				break
			}
		}
		if p.peek().kind != xpRParen {
			return nil, fmt.Errorf("%w: expected ')' after function arguments at %d", ErrInvalidXPath, p.peek().pos)
		}
		p.next()
		return &xpFuncCallExpr{name: tok.val, args: args}, nil

	default:
		return nil, fmt.Errorf("%w: unexpected token %q at %d", ErrInvalidXPath, tok.val, tok.pos)
	}
}

func (p *xpParser) parseLocationPath() (*xpPathExpr, error) {
	path := &xpPathExpr{}
	switch p.peek().kind {
	case xpSlash:
		p.next()
		path.abs = true
		if p.canStartStep() {
			step, err := p.parseStep()
			if err != nil {
				return nil, err
			}
			path.steps = append(path.steps, step)
			if err := p.parseTrailingSteps(path); err != nil {
				return nil, err
			}
		}
		return path, nil

	case xpSlashSlash:
		p.next()
		path.abs = true
		path.steps = append(path.steps, xpStep{
			axis: axisDescendantOrSelf,
			test: xpNodeTest{kind: nodeTestNode},
		})
		step, err := p.parseStep()
		if err != nil {
			return nil, err
		}
		path.steps = append(path.steps, step)
		if err := p.parseTrailingSteps(path); err != nil {
			return nil, err
		}
		return path, nil

	default:
		step, err := p.parseStep()
		if err != nil {
			return nil, err
		}
		path.steps = append(path.steps, step)
		if err := p.parseTrailingSteps(path); err != nil {
			return nil, err
		}
		return path, nil
	}
}

func (p *xpParser) parseTrailingSteps(path *xpPathExpr) error {
	for p.peek().kind == xpSlash || p.peek().kind == xpSlashSlash {
		if p.next().kind == xpSlashSlash {
			path.steps = append(path.steps, xpStep{
				axis: axisDescendantOrSelf,
				test: xpNodeTest{kind: nodeTestNode},
			})
		}
		step, err := p.parseStep()
		if err != nil {
			return err
		}
		path.steps = append(path.steps, step)
	}
	return nil
}

func (p *xpParser) canStartStep() bool {
	switch p.peek().kind {
	case xpDot, xpDotDot, xpAt, xpAxis, xpName, xpNodeType, xpStar:
		return true
	default:
		return false
	}
}

func (p *xpParser) parseStep() (xpStep, error) {
	switch p.peek().kind {
	case xpDot:
		p.next()
		return xpStep{axis: axisSelf, test: xpNodeTest{kind: nodeTestNode}}, nil
	case xpDotDot:
		p.next()
		return xpStep{axis: axisParent, test: xpNodeTest{kind: nodeTestNode}}, nil
	}

	axis := axisChild
	switch p.peek().kind {
	case xpAt:
		p.next()
		axis = axisAttribute
	case xpAxis:
		axisName := p.next().val
		if p.peek().kind != xpColonColon {
			return xpStep{}, fmt.Errorf("%w: expected '::' after axis %q", ErrInvalidXPath, axisName)
		}
		p.next()
		var ok bool
		axis, ok = parseAxisKind(axisName)
		if !ok {
			return xpStep{}, fmt.Errorf("%w: unknown axis %q", ErrInvalidXPath, axisName)
		}
	}

	test, err := p.parseNodeTest()
	if err != nil {
		return xpStep{}, err
	}
	preds, err := p.parsePredicates()
	if err != nil {
		return xpStep{}, err
	}
	return xpStep{axis: axis, test: test, predicates: preds}, nil
}

func parseAxisKind(name string) (xpAxisKind, bool) {
	switch name {
	case "child":
		return axisChild, true
	case "descendant":
		return axisDescendant, true
	case "descendant-or-self":
		return axisDescendantOrSelf, true
	case "parent":
		return axisParent, true
	case "ancestor":
		return axisAncestor, true
	case "ancestor-or-self":
		return axisAncestorOrSelf, true
	case "following-sibling":
		return axisFollowingSibling, true
	case "preceding-sibling":
		return axisPrecedingSibling, true
	case "following":
		return axisFollowing, true
	case "preceding":
		return axisPreceding, true
	case "attribute":
		return axisAttribute, true
	case "namespace":
		return axisNamespace, true
	case "self":
		return axisSelf, true
	default:
		return 0, false
	}
}

func (p *xpParser) parseNodeTest() (xpNodeTest, error) {
	tok := p.peek()
	switch tok.kind {
	case xpStar:
		p.next()
		return xpNodeTest{kind: nodeTestAny}, nil
	case xpName:
		p.next()
		if tok.val == "*" {
			return xpNodeTest{kind: nodeTestAny}, nil
		}
		prefix, local := splitQName(tok.val)
		return xpNodeTest{kind: nodeTestName, prefix: prefix, local: local}, nil
	case xpNodeType:
		p.next()
		if p.peek().kind != xpLParen {
			return xpNodeTest{}, fmt.Errorf("%w: expected '(' after %s", ErrInvalidXPath, tok.val)
		}
		p.next()
		var piTarget string
		if tok.val == "processing-instruction" && p.peek().kind == xpLiteral {
			piTarget = p.next().val
		}
		if p.peek().kind != xpRParen {
			return xpNodeTest{}, fmt.Errorf("%w: expected ')' after %s(", ErrInvalidXPath, tok.val)
		}
		p.next()
		switch tok.val {
		case "node":
			return xpNodeTest{kind: nodeTestNode}, nil
		case "text":
			return xpNodeTest{kind: nodeTestText}, nil
		case "comment":
			return xpNodeTest{kind: nodeTestComment}, nil
		case "processing-instruction":
			return xpNodeTest{kind: nodeTestPI, local: piTarget}, nil
		}
	}
	return xpNodeTest{}, fmt.Errorf("%w: expected node test, got %q at %d", ErrInvalidXPath, tok.val, tok.pos)
}

func (p *xpParser) parsePredicates() ([]xpExpr, error) {
	var preds []xpExpr
	for p.peek().kind == xpLBracket {
		p.next()
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != xpRBracket {
			return nil, fmt.Errorf("%w: expected ']' at %d", ErrInvalidXPath, p.peek().pos)
		}
		p.next()
		preds = append(preds, expr)
	}
	return preds, nil
}
