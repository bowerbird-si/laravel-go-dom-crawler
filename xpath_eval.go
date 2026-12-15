package domcrawler

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

type xpNodeKind int

const (
	xpKindDOM xpNodeKind = iota
	xpKindAttr
	xpKindNS
)

type xpNode struct {
	kind    xpNodeKind
	node    *Node
	attrIdx int // index into node.Attrs when kind == xpKindAttr
	nsPref  string
	nsURI   string
}

func (x xpNode) isSame(other xpNode) bool {
	if x.kind != other.kind || x.node != other.node {
		return false
	}
	switch x.kind {
	case xpKindAttr:
		return x.attrIdx == other.attrIdx
	case xpKindNS:
		return x.nsPref == other.nsPref
	default:
		return true
	}
}

func (x xpNode) docOrder() (int, int, int) {
	ord := 0
	if x.node != nil {
		ord = x.node.docOrder
	}
	switch x.kind {
	case xpKindDOM:
		return ord, 0, 0
	case xpKindNS:
		return ord, 1, 0
	case xpKindAttr:
		return ord, 2, x.attrIdx
	default:
		return ord, 3, 0
	}
}

func (x xpNode) stringValue() string {
	switch x.kind {
	case xpKindAttr:
		if x.node != nil && x.attrIdx >= 0 && x.attrIdx < len(x.node.Attrs) {
			return x.node.Attrs[x.attrIdx].Value
		}
		return ""
	case xpKindNS:
		return x.nsURI
	default:
		if x.node == nil {
			return ""
		}
		return x.node.NodeValue()
	}
}

func (x xpNode) name() string {
	switch x.kind {
	case xpKindAttr:
		return x.node.Attrs[x.attrIdx].Name
	case xpKindNS:
		return x.nsPref
	default:
		if x.node == nil {
			return ""
		}
		if x.node.Type == ElementNode || x.node.Type == ProcessingInstructionNode {
			return x.node.Name
		}
		return ""
	}
}

func (x xpNode) localName() string {
	switch x.kind {
	case xpKindAttr:
		return x.node.Attrs[x.attrIdx].LocalName
	case xpKindNS:
		return x.nsPref
	default:
		if x.node == nil {
			return ""
		}
		if x.node.Type == ElementNode {
			return x.node.LocalName
		}
		if x.node.Type == ProcessingInstructionNode {
			return x.node.Name
		}
		return ""
	}
}

func (x xpNode) namespaceURI() string {
	switch x.kind {
	case xpKindAttr:
		return x.node.Attrs[x.attrIdx].NamespaceURI
	case xpKindNS:
		return ""
	default:
		if x.node != nil && x.node.Type == ElementNode {
			return x.node.NamespaceURI
		}
		return ""
	}
}

type xpValKind int

const (
	xpValNodeSet xpValKind = iota
	xpValBool
	xpValNumber
	xpValString
)

type xpVal struct {
	kind  xpValKind
	nodes []xpNode
	b     bool
	num   float64
	str   string
}

func (v xpVal) toBool() bool {
	switch v.kind {
	case xpValBool:
		return v.b
	case xpValNumber:
		return !math.IsNaN(v.num) && v.num != 0
	case xpValString:
		return v.str != ""
	case xpValNodeSet:
		return len(v.nodes) > 0
	default:
		return false
	}
}

func (v xpVal) toString() string {
	switch v.kind {
	case xpValString:
		return v.str
	case xpValBool:
		if v.b {
			return "true"
		}
		return "false"
	case xpValNumber:
		return xpathNumberToString(v.num)
	case xpValNodeSet:
		if len(v.nodes) == 0 {
			return ""
		}
		return v.nodes[0].stringValue()
	default:
		return ""
	}
}

func (v xpVal) toNumber() float64 {
	switch v.kind {
	case xpValNumber:
		return v.num
	case xpValBool:
		if v.b {
			return 1
		}
		return 0
	case xpValString:
		return xpathStringToNumber(v.str)
	case xpValNodeSet:
		return xpathStringToNumber(v.toString())
	default:
		return math.NaN()
	}
}

func xpathStringToNumber(s string) float64 {
	trimmed := strings.Trim(s, " \t\r\n")
	if trimmed == "" {
		return math.NaN()
	}
	// XPath 1.0 numbers are optional '-' followed by digits/dot (no '+', no 'e', no Inf/NaN).
	i := 0
	if trimmed[0] == '-' {
		i++
	}
	if i >= len(trimmed) {
		return math.NaN()
	}
	hasDigit := false
	seenDot := false
	for ; i < len(trimmed); i++ {
		c := trimmed[i]
		if c >= '0' && c <= '9' {
			hasDigit = true
		} else if c == '.' && !seenDot {
			seenDot = true
		} else {
			return math.NaN()
		}
	}
	if !hasDigit {
		return math.NaN()
	}
	f, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return math.NaN()
	}
	return f
}

func xpathNumberToString(f float64) string {
	if math.IsNaN(f) {
		return "NaN"
	}
	if f == 0 {
		return "0"
	}
	if math.IsInf(f, 1) {
		return "Infinity"
	}
	if math.IsInf(f, -1) {
		return "-Infinity"
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

type xpEvalCtx struct {
	doc        *Document
	namespaces map[string]string
	steps      int
	maxSteps   int
}

func (c *xpEvalCtx) tick() error {
	c.steps++
	if c.steps > c.maxSteps {
		return limitExceeded("XPath evaluation exceeded %d steps", c.maxSteps)
	}
	return nil
}

func evalXPath(expr xpExpr, doc *Document, ctxNode *Node, namespaces map[string]string, limits Limits) (xpVal, error) {
	ctx := &xpEvalCtx{
		doc:        doc,
		namespaces: namespaces,
		maxSteps:   limits.MaxXPathSteps,
	}
	if ctxNode == nil && doc != nil {
		ctxNode = doc.Root
	}
	return ctx.eval(expr, xpNode{kind: xpKindDOM, node: ctxNode}, 1, 1)
}

func (c *xpEvalCtx) eval(expr xpExpr, cur xpNode, pos, size int) (xpVal, error) {
	if err := c.tick(); err != nil {
		return xpVal{}, err
	}

	switch e := expr.(type) {
	case *xpLiteralExpr:
		return xpVal{kind: xpValString, str: e.val}, nil
	case *xpNumberExpr:
		return xpVal{kind: xpValNumber, num: e.val}, nil
	case *xpUnaryExpr:
		v, err := c.eval(e.inner, cur, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValNumber, num: -v.toNumber()}, nil
	case *xpBinaryExpr:
		return c.evalBinary(e, cur, pos, size)
	case *xpUnionExpr:
		l, err := c.eval(e.left, cur, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		r, err := c.eval(e.right, cur, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		if l.kind != xpValNodeSet || r.kind != xpValNodeSet {
			return xpVal{}, fmt.Errorf("%w: union operator requires node-sets", ErrInvalidXPath)
		}
		combined := make([]xpNode, 0, len(l.nodes)+len(r.nodes))
		combined = append(combined, l.nodes...)
		combined = append(combined, r.nodes...)
		return xpVal{kind: xpValNodeSet, nodes: sortAndDedupeXPNodes(combined)}, nil
	case *xpFuncCallExpr:
		return c.evalFunc(e, cur, pos, size)
	case *xpFilterExpr:
		base, err := c.eval(e.primary, cur, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		if base.kind != xpValNodeSet {
			return xpVal{}, fmt.Errorf("%w: predicate requires a node-set", ErrInvalidXPath)
		}
		nodes := sortAndDedupeXPNodes(base.nodes)
		nodes, err = c.applyPredicates(nodes, e.predicates)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValNodeSet, nodes: nodes}, nil
	case *xpPathExpr:
		return c.evalPath(e, cur, pos, size)
	default:
		return xpVal{}, fmt.Errorf("%w: unsupported expression", ErrInvalidXPath)
	}
}

func (c *xpEvalCtx) evalBinary(e *xpBinaryExpr, cur xpNode, pos, size int) (xpVal, error) {
	// Short-circuit boolean operators.
	if e.op == xpOr {
		l, err := c.eval(e.left, cur, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		if l.toBool() {
			return xpVal{kind: xpValBool, b: true}, nil
		}
		r, err := c.eval(e.right, cur, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValBool, b: r.toBool()}, nil
	}
	if e.op == xpAnd {
		l, err := c.eval(e.left, cur, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		if !l.toBool() {
			return xpVal{kind: xpValBool, b: false}, nil
		}
		r, err := c.eval(e.right, cur, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValBool, b: r.toBool()}, nil
	}

	l, err := c.eval(e.left, cur, pos, size)
	if err != nil {
		return xpVal{}, err
	}
	r, err := c.eval(e.right, cur, pos, size)
	if err != nil {
		return xpVal{}, err
	}

	switch e.op {
	case xpEq, xpNeq:
		return xpVal{kind: xpValBool, b: compareEquality(l, r, e.op == xpEq)}, nil
	case xpLt, xpLte, xpGt, xpGte:
		return xpVal{kind: xpValBool, b: compareRelational(l, r, e.op)}, nil
	case xpPlus:
		return xpVal{kind: xpValNumber, num: l.toNumber() + r.toNumber()}, nil
	case xpMinus:
		return xpVal{kind: xpValNumber, num: l.toNumber() - r.toNumber()}, nil
	case xpStar:
		return xpVal{kind: xpValNumber, num: l.toNumber() * r.toNumber()}, nil
	case xpDiv:
		return xpVal{kind: xpValNumber, num: l.toNumber() / r.toNumber()}, nil
	case xpMod:
		return xpVal{kind: xpValNumber, num: math.Mod(l.toNumber(), r.toNumber())}, nil
	default:
		return xpVal{}, fmt.Errorf("%w: unsupported binary operator", ErrInvalidXPath)
	}
}

func compareEquality(l, r xpVal, eq bool) bool {
	if l.kind == xpValNodeSet && r.kind == xpValNodeSet {
		for _, ln := range l.nodes {
			ls := ln.stringValue()
			for _, rn := range r.nodes {
				if (ls == rn.stringValue()) == eq {
					return true
				}
			}
		}
		return false
	}
	if l.kind == xpValNodeSet {
		return compareNodeSetScalarEq(l.nodes, r, eq)
	}
	if r.kind == xpValNodeSet {
		return compareNodeSetScalarEq(r.nodes, l, eq)
	}
	if l.kind == xpValBool || r.kind == xpValBool {
		return (l.toBool() == r.toBool()) == eq
	}
	if l.kind == xpValNumber || r.kind == xpValNumber {
		ln, rn := l.toNumber(), r.toNumber()
		if eq {
			return ln == rn
		}
		return ln != rn
	}
	if eq {
		return l.toString() == r.toString()
	}
	return l.toString() != r.toString()
}

func compareNodeSetScalarEq(nodes []xpNode, scalar xpVal, eq bool) bool {
	if scalar.kind == xpValBool {
		b := len(nodes) > 0
		return (b == scalar.b) == eq
	}
	if scalar.kind == xpValNumber {
		for _, n := range nodes {
			ln := xpathStringToNumber(n.stringValue())
			if eq {
				if ln == scalar.num {
					return true
				}
			} else {
				if ln != scalar.num {
					return true
				}
			}
		}
		return false
	}
	target := scalar.toString()
	for _, n := range nodes {
		if (n.stringValue() == target) == eq {
			return true
		}
	}
	return false
}

func compareRelational(l, r xpVal, op xpTokenKind) bool {
	cmp := func(a, b float64) bool {
		switch op {
		case xpLt:
			return a < b
		case xpLte:
			return a <= b
		case xpGt:
			return a > b
		case xpGte:
			return a >= b
		default:
			return false
		}
	}

	if l.kind == xpValNodeSet && r.kind == xpValNodeSet {
		for _, ln := range l.nodes {
			la := xpathStringToNumber(ln.stringValue())
			for _, rn := range r.nodes {
				if cmp(la, xpathStringToNumber(rn.stringValue())) {
					return true
				}
			}
		}
		return false
	}
	if l.kind == xpValNodeSet {
		rb := r.toNumber()
		for _, ln := range l.nodes {
			if cmp(xpathStringToNumber(ln.stringValue()), rb) {
				return true
			}
		}
		return false
	}
	if r.kind == xpValNodeSet {
		la := l.toNumber()
		for _, rn := range r.nodes {
			if cmp(la, xpathStringToNumber(rn.stringValue())) {
				return true
			}
		}
		return false
	}
	return cmp(l.toNumber(), r.toNumber())
}

func (c *xpEvalCtx) evalPath(e *xpPathExpr, cur xpNode, pos, size int) (xpVal, error) {
	var current []xpNode
	if e.filter != nil {
		base, err := c.eval(e.filter, cur, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		if base.kind != xpValNodeSet {
			return xpVal{}, fmt.Errorf("%w: path prefix must evaluate to a node-set", ErrInvalidXPath)
		}
		current = base.nodes
	} else if e.abs {
		root := c.doc.Root
		if root == nil && cur.node != nil {
			root = cur.node
			for root.Parent != nil {
				root = root.Parent
			}
		}
		if root != nil {
			current = []xpNode{{kind: xpKindDOM, node: root}}
		}
	} else {
		current = []xpNode{cur}
	}

	for _, step := range e.steps {
		var nextNodes []xpNode
		for _, n := range current {
			stepNodes, err := c.evalStep(step, n)
			if err != nil {
				return xpVal{}, err
			}
			nextNodes = append(nextNodes, stepNodes...)
		}
		current = sortAndDedupeXPNodes(nextNodes)
		if len(current) == 0 {
			break
		}
	}

	return xpVal{kind: xpValNodeSet, nodes: current}, nil
}

func (c *xpEvalCtx) evalStep(step xpStep, cur xpNode) ([]xpNode, error) {
	if err := c.tick(); err != nil {
		return nil, err
	}

	// Validate namespace prefix in node test even if no nodes exist, matching libxml2.
	var wantNS string
	if step.test.kind == nodeTestName && step.test.prefix != "" {
		if step.test.prefix == "xml" {
			wantNS = xmlNamespaceURI
		} else if uri, ok := c.namespaces[step.test.prefix]; ok {
			wantNS = uri
		} else {
			return nil, fmt.Errorf("%w: %q", ErrUnknownNamespace, step.test.prefix)
		}
	}

	candidates := c.collectAxis(step.axis, cur)
	matched := make([]xpNode, 0, len(candidates))
	for _, cand := range candidates {
		if err := c.tick(); err != nil {
			return nil, err
		}
		if matchNodeTest(step.axis, step.test, wantNS, cand) {
			matched = append(matched, cand)
		}
	}

	if len(step.predicates) == 0 || len(matched) == 0 {
		return matched, nil
	}
	return c.applyPredicates(matched, step.predicates)
}

func (c *xpEvalCtx) applyPredicates(nodes []xpNode, predicates []xpExpr) ([]xpNode, error) {
	current := nodes
	for _, pred := range predicates {
		if len(current) == 0 {
			break
		}
		next := make([]xpNode, 0, len(current))
		total := len(current)
		for i, n := range current {
			val, err := c.eval(pred, n, i+1, total)
			if err != nil {
				return nil, err
			}
			keep := false
			if val.kind == xpValNumber {
				keep = val.num == float64(i+1)
			} else {
				keep = val.toBool()
			}
			if keep {
				next = append(next, n)
			}
		}
		current = next
	}
	return current, nil
}

func (c *xpEvalCtx) collectAxis(axis xpAxisKind, cur xpNode) []xpNode {
	var out []xpNode
	switch axis {
	case axisSelf:
		return []xpNode{cur}

	case axisParent:
		if cur.kind == xpKindAttr || cur.kind == xpKindNS {
			if cur.node != nil {
				return []xpNode{{kind: xpKindDOM, node: cur.node}}
			}
			return nil
		}
		if cur.node != nil && cur.node.Parent != nil {
			return []xpNode{{kind: xpKindDOM, node: cur.node.Parent}}
		}
		return nil

	case axisChild:
		if cur.kind != xpKindDOM || cur.node == nil {
			return nil
		}
		for ch := cur.node.FirstChild; ch != nil; ch = ch.NextSibling {
			out = append(out, xpNode{kind: xpKindDOM, node: ch})
		}
		return out

	case axisDescendant:
		if cur.kind != xpKindDOM || cur.node == nil {
			return nil
		}
		collectDescendants(cur.node, false, &out)
		return out

	case axisDescendantOrSelf:
		if cur.kind != xpKindDOM || cur.node == nil {
			return []xpNode{cur}
		}
		collectDescendants(cur.node, true, &out)
		return out

	case axisAncestor:
		var p *Node
		if cur.kind == xpKindDOM {
			if cur.node != nil {
				p = cur.node.Parent
			}
		} else {
			p = cur.node
		}
		for p != nil {
			out = append(out, xpNode{kind: xpKindDOM, node: p})
			p = p.Parent
		}
		return out

	case axisAncestorOrSelf:
		out = append(out, cur)
		var p *Node
		if cur.kind == xpKindDOM {
			if cur.node != nil {
				p = cur.node.Parent
			}
		} else {
			p = cur.node
		}
		for p != nil {
			out = append(out, xpNode{kind: xpKindDOM, node: p})
			p = p.Parent
		}
		return out

	case axisFollowingSibling:
		if cur.kind != xpKindDOM || cur.node == nil {
			return nil
		}
		for s := cur.node.NextSibling; s != nil; s = s.NextSibling {
			out = append(out, xpNode{kind: xpKindDOM, node: s})
		}
		return out

	case axisPrecedingSibling:
		if cur.kind != xpKindDOM || cur.node == nil {
			return nil
		}
		// Reverse document order so [1] is the immediately preceding sibling.
		for s := cur.node.PrevSibling; s != nil; s = s.PrevSibling {
			out = append(out, xpNode{kind: xpKindDOM, node: s})
		}
		return out

	case axisFollowing:
		n := cur.node
		if n == nil {
			return nil
		}
		for walk := n; walk != nil; walk = walk.Parent {
			for s := walk.NextSibling; s != nil; s = s.NextSibling {
				collectDescendants(s, true, &out)
			}
		}
		return out

	case axisPreceding:
		n := cur.node
		if n == nil {
			return nil
		}
		// Collect in reverse document order.
		for walk := n; walk != nil; walk = walk.Parent {
			for s := walk.PrevSibling; s != nil; s = s.PrevSibling {
				collectDescendantsReverse(s, &out)
			}
		}
		return out

	case axisAttribute:
		if cur.kind != xpKindDOM || cur.node == nil || cur.node.Type != ElementNode {
			return nil
		}
		for i, a := range cur.node.Attrs {
			// In XML, xmlns and xmlns:* are namespace nodes, not attributes.
			if cur.node.OwnerDocument != nil && !cur.node.OwnerDocument.IsHTML {
				if a.Name == "xmlns" || a.Prefix == "xmlns" {
					continue
				}
			}
			out = append(out, xpNode{kind: xpKindAttr, node: cur.node, attrIdx: i})
		}
		return out

	case axisNamespace:
		if cur.kind != xpKindDOM || cur.node == nil || cur.node.Type != ElementNode {
			return nil
		}
		seen := map[string]bool{"xml": true}
		out = append(out, xpNode{kind: xpKindNS, node: cur.node, nsPref: "xml", nsURI: xmlNamespaceURI})
		for el := cur.node; el != nil; el = el.Parent {
			if el.Type != ElementNode {
				continue
			}
			for _, a := range el.Attrs {
				if a.Name == "xmlns" {
					if !seen[""] {
						seen[""] = true
						if a.Value != "" {
							out = append(out, xpNode{kind: xpKindNS, node: cur.node, nsPref: "", nsURI: a.Value})
						}
					}
				} else if a.Prefix == "xmlns" {
					if !seen[a.LocalName] {
						seen[a.LocalName] = true
						if a.Value != "" {
							out = append(out, xpNode{kind: xpKindNS, node: cur.node, nsPref: a.LocalName, nsURI: a.Value})
						}
					}
				}
			}
		}
		return out
	}
	return nil
}

func collectDescendants(root *Node, includeSelf bool, out *[]xpNode) {
	stack := make([]*Node, 0, 16)
	if includeSelf {
		stack = append(stack, root)
	} else {
		for c := root.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, c)
		}
	}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		*out = append(*out, xpNode{kind: xpKindDOM, node: n})
		for c := n.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, c)
		}
	}
}

func collectDescendantsReverse(root *Node, out *[]xpNode) {
	// Reverse pre-order: visit last child's subtree before earlier siblings, then root last.
	var fwd []xpNode
	collectDescendants(root, true, &fwd)
	for i := len(fwd) - 1; i >= 0; i-- {
		*out = append(*out, fwd[i])
	}
}

func matchNodeTest(axis xpAxisKind, test xpNodeTest, wantNS string, cand xpNode) bool {
	switch test.kind {
	case nodeTestNode:
		return true
	case nodeTestText:
		return cand.kind == xpKindDOM && cand.node != nil &&
			(cand.node.Type == TextNode || cand.node.Type == CDATASectionNode)
	case nodeTestComment:
		return cand.kind == xpKindDOM && cand.node != nil && cand.node.Type == CommentNode
	case nodeTestPI:
		if cand.kind != xpKindDOM || cand.node == nil || cand.node.Type != ProcessingInstructionNode {
			return false
		}
		return test.local == "" || cand.node.Name == test.local
	case nodeTestAny:
		switch axis {
		case axisAttribute:
			return cand.kind == xpKindAttr
		case axisNamespace:
			return cand.kind == xpKindNS
		default:
			return cand.kind == xpKindDOM && cand.node != nil && cand.node.Type == ElementNode
		}
	case nodeTestName:
		switch axis {
		case axisAttribute:
			if cand.kind != xpKindAttr {
				return false
			}
			a := cand.node.Attrs[cand.attrIdx]
			if test.prefix != "" {
				if a.NamespaceURI != wantNS {
					// In HTML mode, attributes like foo:bar have Prefix == "foo" and empty NamespaceURI.
					if cand.node.OwnerDocument != nil && cand.node.OwnerDocument.IsHTML && a.Prefix == test.prefix {
						return test.local == "*" || a.LocalName == test.local
					}
					return false
				}
				return test.local == "*" || a.LocalName == test.local
			}
			return a.NamespaceURI == "" && a.Name == test.local
		case axisNamespace:
			if cand.kind != xpKindNS {
				return false
			}
			return test.prefix == "" && cand.nsPref == test.local
		default:
			if cand.kind != xpKindDOM || cand.node == nil || cand.node.Type != ElementNode {
				return false
			}
			if test.prefix != "" {
				if cand.node.NamespaceURI != wantNS {
					return false
				}
				return test.local == "*" || cand.node.LocalName == test.local
			}
			return cand.node.NamespaceURI == "" && cand.node.LocalName == test.local
		}
	}
	return false
}

func sortAndDedupeXPNodes(nodes []xpNode) []xpNode {
	if len(nodes) <= 1 {
		return nodes
	}
	sort.Slice(nodes, func(i, j int) bool {
		a1, a2, a3 := nodes[i].docOrder()
		b1, b2, b3 := nodes[j].docOrder()
		if a1 != b1 {
			return a1 < b1
		}
		if a2 != b2 {
			return a2 < b2
		}
		if a3 != b3 {
			return a3 < b3
		}
		return nodes[i].nsPref < nodes[j].nsPref
	})
	out := nodes[:1]
	for i := 1; i < len(nodes); i++ {
		if !nodes[i].isSame(out[len(out)-1]) {
			out = append(out, nodes[i])
		}
	}
	return out
}

func (c *xpEvalCtx) evalFunc(e *xpFuncCallExpr, cur xpNode, pos, size int) (xpVal, error) {
	evalArg := func(i int) (xpVal, error) {
		return c.eval(e.args[i], cur, pos, size)
	}
	expectArgs := func(minArgs, maxArgs int) error {
		if len(e.args) < minArgs || (maxArgs >= 0 && len(e.args) > maxArgs) {
			return fmt.Errorf("%w: function %s() expects %d..%d arguments, got %d", ErrInvalidXPath, e.name, minArgs, maxArgs, len(e.args))
		}
		return nil
	}

	switch e.name {
	case "last":
		if err := expectArgs(0, 0); err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValNumber, num: float64(size)}, nil

	case "position":
		if err := expectArgs(0, 0); err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValNumber, num: float64(pos)}, nil

	case "count":
		if err := expectArgs(1, 1); err != nil {
			return xpVal{}, err
		}
		v, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		if v.kind != xpValNodeSet {
			return xpVal{}, fmt.Errorf("%w: count() argument must be a node-set", ErrInvalidXPath)
		}
		return xpVal{kind: xpValNumber, num: float64(len(v.nodes))}, nil

	case "id":
		if err := expectArgs(1, 1); err != nil {
			return xpVal{}, err
		}
		v, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		var idStrings []string
		if v.kind == xpValNodeSet {
			for _, n := range v.nodes {
				idStrings = append(idStrings, strings.Fields(n.stringValue())...)
			}
		} else {
			idStrings = strings.Fields(v.toString())
		}
		var found []xpNode
		for _, id := range idStrings {
			if el := c.doc.GetElementByID(id); el != nil {
				found = append(found, xpNode{kind: xpKindDOM, node: el})
			}
		}
		return xpVal{kind: xpValNodeSet, nodes: sortAndDedupeXPNodes(found)}, nil

	case "local-name":
		if err := expectArgs(0, 1); err != nil {
			return xpVal{}, err
		}
		target := cur
		if len(e.args) == 1 {
			v, err := evalArg(0)
			if err != nil {
				return xpVal{}, err
			}
			if v.kind != xpValNodeSet {
				return xpVal{}, fmt.Errorf("%w: local-name() argument must be a node-set", ErrInvalidXPath)
			}
			if len(v.nodes) == 0 {
				return xpVal{kind: xpValString, str: ""}, nil
			}
			target = v.nodes[0]
		}
		return xpVal{kind: xpValString, str: target.localName()}, nil

	case "namespace-uri":
		if err := expectArgs(0, 1); err != nil {
			return xpVal{}, err
		}
		target := cur
		if len(e.args) == 1 {
			v, err := evalArg(0)
			if err != nil {
				return xpVal{}, err
			}
			if v.kind != xpValNodeSet {
				return xpVal{}, fmt.Errorf("%w: namespace-uri() argument must be a node-set", ErrInvalidXPath)
			}
			if len(v.nodes) == 0 {
				return xpVal{kind: xpValString, str: ""}, nil
			}
			target = v.nodes[0]
		}
		return xpVal{kind: xpValString, str: target.namespaceURI()}, nil

	case "name":
		if err := expectArgs(0, 1); err != nil {
			return xpVal{}, err
		}
		target := cur
		if len(e.args) == 1 {
			v, err := evalArg(0)
			if err != nil {
				return xpVal{}, err
			}
			if v.kind != xpValNodeSet {
				return xpVal{}, fmt.Errorf("%w: name() argument must be a node-set", ErrInvalidXPath)
			}
			if len(v.nodes) == 0 {
				return xpVal{kind: xpValString, str: ""}, nil
			}
			target = v.nodes[0]
		}
		return xpVal{kind: xpValString, str: target.name()}, nil

	case "string":
		if err := expectArgs(0, 1); err != nil {
			return xpVal{}, err
		}
		if len(e.args) == 0 {
			return xpVal{kind: xpValString, str: cur.stringValue()}, nil
		}
		v, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValString, str: v.toString()}, nil

	case "concat":
		if err := expectArgs(2, -1); err != nil {
			return xpVal{}, err
		}
		var b strings.Builder
		for i := range e.args {
			v, err := evalArg(i)
			if err != nil {
				return xpVal{}, err
			}
			b.WriteString(v.toString())
		}
		return xpVal{kind: xpValString, str: b.String()}, nil

	case "starts-with":
		if err := expectArgs(2, 2); err != nil {
			return xpVal{}, err
		}
		a, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		b, err := evalArg(1)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValBool, b: strings.HasPrefix(a.toString(), b.toString())}, nil

	case "contains":
		if err := expectArgs(2, 2); err != nil {
			return xpVal{}, err
		}
		a, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		b, err := evalArg(1)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValBool, b: strings.Contains(a.toString(), b.toString())}, nil

	case "substring-before":
		if err := expectArgs(2, 2); err != nil {
			return xpVal{}, err
		}
		a, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		b, err := evalArg(1)
		if err != nil {
			return xpVal{}, err
		}
		s, sep := a.toString(), b.toString()
		if idx := strings.Index(s, sep); idx >= 0 {
			return xpVal{kind: xpValString, str: s[:idx]}, nil
		}
		return xpVal{kind: xpValString, str: ""}, nil

	case "substring-after":
		if err := expectArgs(2, 2); err != nil {
			return xpVal{}, err
		}
		a, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		b, err := evalArg(1)
		if err != nil {
			return xpVal{}, err
		}
		s, sep := a.toString(), b.toString()
		if idx := strings.Index(s, sep); idx >= 0 {
			return xpVal{kind: xpValString, str: s[idx+len(sep):]}, nil
		}
		return xpVal{kind: xpValString, str: ""}, nil

	case "substring":
		if err := expectArgs(2, 3); err != nil {
			return xpVal{}, err
		}
		sv, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		startV, err := evalArg(1)
		if err != nil {
			return xpVal{}, err
		}
		startF := xpathRound(startV.toNumber())
		if math.IsNaN(startF) {
			return xpVal{kind: xpValString, str: ""}, nil
		}
		runes := []rune(sv.toString())
		endF := float64(len(runes)) + 1
		if len(e.args) == 3 {
			lenV, err := evalArg(2)
			if err != nil {
				return xpVal{}, err
			}
			lenF := xpathRound(lenV.toNumber())
			if math.IsNaN(lenF) {
				return xpVal{kind: xpValString, str: ""}, nil
			}
			endF = startF + lenF
			if math.IsNaN(endF) {
				return xpVal{kind: xpValString, str: ""}, nil
			}
		}
		var out []rune
		for i, r := range runes {
			p := float64(i + 1)
			if p >= startF && p < endF {
				out = append(out, r)
			}
		}
		return xpVal{kind: xpValString, str: string(out)}, nil

	case "string-length":
		if err := expectArgs(0, 1); err != nil {
			return xpVal{}, err
		}
		s := cur.stringValue()
		if len(e.args) == 1 {
			v, err := evalArg(0)
			if err != nil {
				return xpVal{}, err
			}
			s = v.toString()
		}
		return xpVal{kind: xpValNumber, num: float64(len([]rune(s)))}, nil

	case "normalize-space":
		if err := expectArgs(0, 1); err != nil {
			return xpVal{}, err
		}
		s := cur.stringValue()
		if len(e.args) == 1 {
			v, err := evalArg(0)
			if err != nil {
				return xpVal{}, err
			}
			s = v.toString()
		}
		return xpVal{kind: xpValString, str: xpathNormalizeSpace(s)}, nil

	case "translate":
		if err := expectArgs(3, 3); err != nil {
			return xpVal{}, err
		}
		sv, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		fromV, err := evalArg(1)
		if err != nil {
			return xpVal{}, err
		}
		toV, err := evalArg(2)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValString, str: xpathTranslate(sv.toString(), fromV.toString(), toV.toString())}, nil

	case "boolean":
		if err := expectArgs(1, 1); err != nil {
			return xpVal{}, err
		}
		v, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValBool, b: v.toBool()}, nil

	case "not":
		if err := expectArgs(1, 1); err != nil {
			return xpVal{}, err
		}
		v, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValBool, b: !v.toBool()}, nil

	case "true":
		if err := expectArgs(0, 0); err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValBool, b: true}, nil

	case "false":
		if err := expectArgs(0, 0); err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValBool, b: false}, nil

	case "lang":
		if err := expectArgs(1, 1); err != nil {
			return xpVal{}, err
		}
		v, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		want := strings.ToLower(v.toString())
		for el := cur.node; el != nil; el = el.Parent {
			if el.Type != ElementNode {
				continue
			}
			for _, a := range el.Attrs {
				if a.Name == "xml:lang" || (a.LocalName == "lang" && a.NamespaceURI == xmlNamespaceURI) {
					got := strings.ToLower(a.Value)
					return xpVal{kind: xpValBool, b: got == want || strings.HasPrefix(got, want+"-")}, nil
				}
			}
		}
		return xpVal{kind: xpValBool, b: false}, nil

	case "number":
		if err := expectArgs(0, 1); err != nil {
			return xpVal{}, err
		}
		if len(e.args) == 0 {
			return xpVal{kind: xpValNumber, num: xpathStringToNumber(cur.stringValue())}, nil
		}
		v, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValNumber, num: v.toNumber()}, nil

	case "sum":
		if err := expectArgs(1, 1); err != nil {
			return xpVal{}, err
		}
		v, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		if v.kind != xpValNodeSet {
			return xpVal{}, fmt.Errorf("%w: sum() argument must be a node-set", ErrInvalidXPath)
		}
		total := 0.0
		for _, n := range v.nodes {
			total += xpathStringToNumber(n.stringValue())
		}
		return xpVal{kind: xpValNumber, num: total}, nil

	case "floor":
		if err := expectArgs(1, 1); err != nil {
			return xpVal{}, err
		}
		v, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValNumber, num: math.Floor(v.toNumber())}, nil

	case "ceiling":
		if err := expectArgs(1, 1); err != nil {
			return xpVal{}, err
		}
		v, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValNumber, num: math.Ceil(v.toNumber())}, nil

	case "round":
		if err := expectArgs(1, 1); err != nil {
			return xpVal{}, err
		}
		v, err := evalArg(0)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValNumber, num: xpathRound(v.toNumber())}, nil

	default:
		return xpVal{}, fmt.Errorf("%w: unknown XPath function %q", ErrInvalidXPath, e.name)
	}
}

func xpathRound(f float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) || f == 0 {
		return f
	}
	if f >= -0.5 && f < 0 {
		return math.Copysign(0, -1)
	}
	return math.Floor(f + 0.5)
}

func xpathNormalizeSpace(s string) string {
	var b strings.Builder
	inSpace := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
		} else {
			b.WriteByte(c)
			inSpace = false
		}
	}
	res := b.String()
	return strings.TrimSuffix(res, " ")
}

func xpathTranslate(s, from, to string) string {
	fromRunes := []rune(from)
	toRunes := []rune(to)
	mapping := make(map[rune]int, len(fromRunes))
	for i, r := range fromRunes {
		if _, exists := mapping[r]; !exists {
			mapping[r] = i
		}
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if idx, ok := mapping[r]; ok {
			if idx < len(toRunes) {
				b.WriteRune(toRunes[idx])
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
