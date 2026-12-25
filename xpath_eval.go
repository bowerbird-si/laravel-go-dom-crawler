// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT); the semantics are those of libxml2's
// XPath 1.0, which PHP's `DOMXPath` runs, its limits and quirks included. See NOTICE.

package domcrawler

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The kinds of node an XPath node-set holds.
const (
	// refNode is an element, text, comment or other node of the document.
	refNode uint8 = iota
	// refAttribute is the attribute at Index of the element Node owns.
	refAttribute
	// refNamespace is the namespace node at Index of the list Node.namespacesInScope gives for
	// Node: one of the XPath `namespace` axis, which only an expression being evaluated sees.
	refNamespace
)

// xpNodeRef is a node of an XPath node-set.
type xpNodeRef struct {
	kind  uint8
	node  *Node
	index int
}

// xpValKind is the type of an XPath 1.0 value.
type xpValKind uint8

const (
	xpValNodeSet xpValKind = iota
	xpValBool
	xpValNumber
	xpValString
)

// xpVal is the scalar or node-set value of an XPath 1.0 expression.
type xpVal struct {
	kind  xpValKind
	nodes []xpNodeRef
	b     bool
	num   float64
	str   string
}

// Error texts of libxml2 for what it refuses in an expression it compiled.
const (
	// xpInvalidType: a predicate on a value that is not a node-set, a union of values that are
	// not node-sets, an argument of the wrong type.
	xpInvalidType = "XPath expression is not valid for its value: Invalid type."
	// xpInvalidArity: a call of a function with a number of arguments it does not take.
	xpInvalidArity = "XPath expression is not valid for its value: Invalid number of arguments."
	// xpInvalidContextSize: `last()` outside a predicate, where libxml2 gives the context node
	// no position and no size.
	xpInvalidContextSize = "XPath expression is not valid for its value: Invalid context size."
	// xpInvalidContextPosition: `position()` outside a predicate.
	xpInvalidContextPosition = "XPath expression is not valid for its value: Invalid context position."
)

// xpInvalidXPath is the error of what libxml2 refuses at run time.
var xpInvalidXPath = xpathSyntax("%s", xpInvalidType)

// keepsAnyValue tells whether a predicate is `[1]` or `[last()]`, the only ones libxml2 applies to
// a value that is not a node-set.
func keepsAnyValue(predicate xpExpr) bool {
	switch p := predicate.(type) {
	case *xpNumberExpr:
		return p.val == 1.0
	case *xpFuncCallExpr:
		return p.name == "last" && len(p.args) == 0
	}
	return false
}

// positionalPosition is the position of a last predicate `[n]` that
// `xmlXPathIsPositionalPredicate()` recognises: a number literal equal to an integer an `int` can
// hold. `[-1]` is not one, as libxml2 compiles its sign apart from the number.
func positionalPosition(predicate xpExpr) (int, bool) {
	number, ok := predicate.(*xpNumberExpr)
	if !ok {
		return 0, false
	}
	n := number.val
	if n > math.MinInt32 && n < math.MaxInt32 {
		if position := int32(n); float64(position) == n {
			return int(position), true
		}
	}
	return 0, false
}

// nthNodes is the n-th node of candidates, counting from 1; none when there is no such node.
func nthNodes(candidates []xpNodeRef, position int) []xpNodeRef {
	if position >= 1 && position <= len(candidates) {
		return candidates[position-1 : position : position]
	}
	return nil
}

// xpEvalCtx evaluates an XPath 1.0 expression against one document, for as many context nodes as
// it is asked.
//
// A part of the expression that reads nothing of its context (see [isContextFree]) is evaluated
// once, not once per context node: a predicate such as `[//th[contains(., 'Total')]]`, read again
// for every node of a table, would spend the step budget on a page of a thousand elements. What
// is cached holds for one set of namespace bindings: other bindings start over.
type xpEvalCtx struct {
	doc         *Document
	namespaces  map[string]string
	stepsUsed   int
	maxSteps    int
	contextFree map[xpExpr]xpVal
}

func newXPEvalCtx(doc *Document) *xpEvalCtx {
	return &xpEvalCtx{
		doc:         doc,
		maxSteps:    doc.limits.MaxXPathSteps,
		contextFree: map[xpExpr]xpVal{},
	}
}

// evaluate reads expr with contextNode, resolving prefixes with namespaces.
//
// Outside predicates the context node has neither a position nor a size, as in libxml2: there
// `position()` and `last()` are errors. The nodes of the `namespace` axis take part in an
// expression, as in `count(namespace::*)`, but a node-set the expression answers with leaves them
// out: PHP's crawler gives no node for them. The step budget starts again with each call.
func (c *xpEvalCtx) evaluate(expr xpExpr, contextNode xpNodeRef, namespaces map[string]string) (xpVal, error) {
	if !sameStringMaps(c.namespaces, namespaces) {
		c.namespaces = namespaces
		c.contextFree = map[xpExpr]xpVal{}
	}
	c.stepsUsed = 0
	value, err := c.evalExpr(expr, contextNode, 0, 0)
	if err != nil {
		return xpVal{}, err
	}
	if value.kind == xpValNodeSet {
		kept := value.nodes[:0]
		for _, node := range value.nodes {
			if node.kind != refNamespace {
				kept = append(kept, node)
			}
		}
		value.nodes = kept
	}
	return value, nil
}

func sameStringMaps(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if other, ok := b[key]; !ok || other != value {
			return false
		}
	}
	return true
}

func (c *xpEvalCtx) tick() error {
	c.stepsUsed++
	if c.stepsUsed > c.maxSteps {
		return limitExceeded("max_xpath_steps", c.maxSteps)
	}
	return nil
}

type xpOrder struct {
	rank, kind, index int
}

// order is where a node stands in document order: an element first, then its namespaces, then
// its attributes. A node outside the document comes last.
func (c *xpEvalCtx) order(node xpNodeRef) xpOrder {
	rank := int(^uint(0) >> 1)
	if node.node != nil && node.node.docOrder > 0 {
		rank = node.node.docOrder
	}
	switch node.kind {
	case refNamespace:
		return xpOrder{rank, 1, node.index}
	case refAttribute:
		return xpOrder{rank, 2, node.index}
	}
	return xpOrder{rank, 0, 0}
}

func (c *xpEvalCtx) sortAndDedup(nodes []xpNodeRef) []xpNodeRef {
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := c.order(nodes[i]), c.order(nodes[j])
		return a.rank < b.rank || a.rank == b.rank && (a.kind < b.kind || a.kind == b.kind && a.index < b.index)
	})
	return dedupeXPNodes(nodes)
}

func dedupeXPNodes(nodes []xpNodeRef) []xpNodeRef {
	kept := nodes[:0]
	for i, node := range nodes {
		if i == 0 || node != nodes[i-1] {
			kept = append(kept, node)
		}
	}
	return kept
}

func (c *xpEvalCtx) evalExpr(expr xpExpr, node xpNodeRef, pos, size int) (xpVal, error) {
	if err := c.tick(); err != nil {
		return xpVal{}, err
	}
	if isContextFree(expr) {
		if value, ok := c.contextFree[expr]; ok {
			if value.kind == xpValNodeSet {
				value.nodes = append([]xpNodeRef(nil), value.nodes...)
			}
			return value, nil
		}
		value, err := c.evalTree(expr, node, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		if value.kind == xpValNodeSet {
			cached := value
			cached.nodes = append([]xpNodeRef(nil), value.nodes...)
			c.contextFree[expr] = cached
		} else {
			c.contextFree[expr] = value
		}
		return value, nil
	}
	return c.evalTree(expr, node, pos, size)
}

func (c *xpEvalCtx) evalTree(expr xpExpr, node xpNodeRef, pos, size int) (xpVal, error) {
	switch e := expr.(type) {
	case *xpLiteralExpr:
		return xpVal{kind: xpValString, str: e.val}, nil
	case *xpNumberExpr:
		return xpVal{kind: xpValNumber, num: e.val}, nil
	case *xpNegExpr:
		inner, err := c.evalExpr(e.inner, node, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValNumber, num: -c.toNumber(inner)}, nil
	case *xpFilterExpr:
		return c.evalFilter(e.primary, e.predicates, e.tailSteps, node, pos, size)
	case *xpBinaryExpr:
		return c.evalBinary(e.op, e.left, e.right, node, pos, size)
	case *xpUnionExpr:
		var combined []xpNodeRef
		for _, branch := range e.branches {
			value, err := c.evalExpr(branch, node, pos, size)
			if err != nil {
				return xpVal{}, err
			}
			if value.kind != xpValNodeSet {
				return xpVal{}, xpInvalidXPath
			}
			combined = append(combined, value.nodes...)
		}
		return xpVal{kind: xpValNodeSet, nodes: c.sortAndDedup(combined)}, nil
	case *xpPathExpr:
		start := []xpNodeRef{node}
		if e.absolute {
			start = []xpNodeRef{{kind: refNode, node: rootNodeOf(node.node)}}
		}
		result, err := c.evalSteps(start, e.steps)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValNodeSet, nodes: result}, nil
	case *xpFuncCallExpr:
		return c.evalFunction(e.name, e.args, node, pos, size)
	}
	return xpVal{}, xpInvalidXPath
}

// evalFilter reads a filter expression, `$primary[$predicate]…`: the predicates select from a
// node-set.
//
// On any other value libxml2 keeps the value only for the single predicate `[1]` or `[last()]`,
// whatever the value is, and stops with "Invalid type" for anything else: other predicates, more
// than one, a number or string literal as the primary, or a step after the predicates.
func (c *xpEvalCtx) evalFilter(primary xpExpr, predicates []xpExpr, tailSteps []xpStep, node xpNodeRef, pos, size int) (xpVal, error) {
	base, err := c.evalExpr(primary, node, pos, size)
	if err != nil {
		return xpVal{}, err
	}
	if base.kind != xpValNodeSet {
		literalPrimary := false
		switch primary.(type) {
		case *xpLiteralExpr, *xpNumberExpr:
			literalPrimary = true
		}
		if len(predicates) != 1 || literalPrimary || len(tailSteps) > 0 || !keepsAnyValue(predicates[0]) {
			return xpVal{}, xpInvalidXPath
		}
		return base, nil
	}
	nodes := base.nodes
	for _, pred := range predicates {
		if nodes, err = c.applyPredicate(nodes, pred); err != nil {
			return xpVal{}, err
		}
	}
	if len(tailSteps) > 0 {
		if nodes, err = c.evalSteps(nodes, tailSteps); err != nil {
			return xpVal{}, err
		}
	}
	return xpVal{kind: xpValNodeSet, nodes: nodes}, nil
}

func (c *xpEvalCtx) evalBinary(op xpBinaryOp, left, right xpExpr, node xpNodeRef, pos, size int) (xpVal, error) {
	switch op {
	case xpOpOr, xpOpAnd:
		lv, err := c.evalExpr(left, node, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		if op == xpOpOr && c.toBool(lv) {
			return xpVal{kind: xpValBool, b: true}, nil
		}
		if op == xpOpAnd && !c.toBool(lv) {
			return xpVal{kind: xpValBool, b: false}, nil
		}
		rv, err := c.evalExpr(right, node, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		return xpVal{kind: xpValBool, b: c.toBool(rv)}, nil
	}
	lv, err := c.evalExpr(left, node, pos, size)
	if err != nil {
		return xpVal{}, err
	}
	rv, err := c.evalExpr(right, node, pos, size)
	if err != nil {
		return xpVal{}, err
	}
	switch op {
	case xpOpEq, xpOpNe:
		return xpVal{kind: xpValBool, b: c.compareEq(lv, rv, op == xpOpNe)}, nil
	case xpOpLt, xpOpLe, xpOpGt, xpOpGe:
		return xpVal{kind: xpValBool, b: c.compareRel(lv, rv, op)}, nil
	}
	a, b := c.toNumber(lv), c.toNumber(rv)
	var result float64
	switch op {
	case xpOpAdd:
		result = a + b
	case xpOpSub:
		result = a - b
	case xpOpMul:
		result = a * b
	case xpOpDiv:
		result = a / b
	default:
		result = math.Mod(a, b)
	}
	return xpVal{kind: xpValNumber, num: result}, nil
}

func (c *xpEvalCtx) evalSteps(current []xpNodeRef, steps []xpStep) ([]xpNodeRef, error) {
	// A step with a prefix no namespace answers for fails even where an earlier step found
	// nothing: libxml2 resolves the prefix when it evaluates the step, not per node.
	for i := range steps {
		if err := c.validateNodeTestPrefix(steps[i].test); err != nil {
			return nil, err
		}
	}
	for i := range steps {
		step := &steps[i]
		var nextAll []xpNodeRef
		for _, ctxNode := range current {
			if err := c.tick(); err != nil {
				return nil, err
			}
			candidates, err := c.selectAxis(ctxNode, step.axis, step.test)
			if err != nil {
				return nil, err
			}
			if len(step.predicates) > 0 {
				if step.axis.isReverse() {
					for l, r := 0, len(candidates)-1; l < r; l, r = l+1, r-1 {
						candidates[l], candidates[r] = candidates[r], candidates[l]
					}
				}
				if candidates, err = c.applyStepPredicates(candidates, step.predicates); err != nil {
					return nil, err
				}
			}
			nextAll = append(nextAll, candidates...)
		}
		current = c.sortAndDedup(nextAll)
		if len(current) == 0 {
			break
		}
	}
	return current, nil
}

// predicateHolds tells whether a predicate holds for the node at pos: a number selects that
// position, anything else is converted to a boolean.
func (c *xpEvalCtx) predicateHolds(value xpVal, pos int) bool {
	if value.kind == xpValNumber {
		return value.num == float64(pos)
	}
	return c.toBool(value)
}

// applyStepPredicates applies the predicates of a step as `xmlXPathNodeCollectAndTest()` does. A
// last predicate that is an integer literal, `[n]`, is positional: it takes the n-th of the nodes
// the other predicates keep. The last of those stops after the n-th node it keeps, and evaluates
// nothing at all once fewer than `n` nodes are left for it: on two `a` elements `//a[name('x')][3]`
// raises no error in PHP, where `//a[name('x')][1]` does.
func (c *xpEvalCtx) applyStepPredicates(candidates []xpNodeRef, predicates []xpExpr) ([]xpNodeRef, error) {
	if len(predicates) == 0 {
		return candidates, nil
	}
	last, inner := predicates[len(predicates)-1], predicates[:len(predicates)-1]
	if len(inner) == 0 {
		if position, ok := positionalPosition(last); ok {
			return nthNodes(candidates, position), nil
		}
		return c.applyPredicate(candidates, last)
	}
	lastInner, firstInner := inner[len(inner)-1], inner[:len(inner)-1]
	kept := candidates
	for _, pred := range firstInner {
		var err error
		if kept, err = c.applyPredicate(kept, pred); err != nil {
			return nil, err
		}
	}
	if position, ok := positionalPosition(last); ok {
		return c.applyPredicateRange(kept, lastInner, position, position)
	}
	var err error
	if kept, err = c.applyPredicate(kept, lastInner); err != nil {
		return nil, err
	}
	return c.applyPredicate(kept, last)
}

// applyPredicate reads one predicate over the whole of candidates.
func (c *xpEvalCtx) applyPredicate(candidates []xpNodeRef, pred xpExpr) ([]xpNodeRef, error) {
	return c.applyPredicateRange(candidates, pred, 1, int(^uint(0)>>1))
}

// applyPredicateRange reads one predicate as `xmlXPathNodeSetFilter()` applies it: each node with
// its position in the whole of candidates, keeping the passing nodes from the min-th to the max-th
// only, and stopping after the max-th. Nothing is evaluated when there are fewer than min nodes.
func (c *xpEvalCtx) applyPredicateRange(candidates []xpNodeRef, pred xpExpr, min, max int) ([]xpNodeRef, error) {
	size := len(candidates)
	if size == 0 || size < min {
		return nil, nil
	}
	var kept []xpNodeRef
	passing := 1
	for idx, candidate := range candidates {
		value, err := c.evalExpr(pred, candidate, idx+1, size)
		if err != nil {
			return nil, err
		}
		if c.predicateHolds(value, idx+1) {
			if passing >= min && passing <= max {
				kept = append(kept, candidate)
			}
			if passing == max {
				break
			}
			passing++
		}
	}
	return kept, nil
}

func (c *xpEvalCtx) selectAxis(ctx xpNodeRef, axis xpAxis, test xpNodeTest) ([]xpNodeRef, error) {
	var out []xpNodeRef
	switch axis {
	case axisCurrent:
		if c.matchesNodeTest(ctx, axis, test) {
			out = append(out, ctx)
		}
	case axisAttribute:
		if ctx.kind == refNode && ctx.node.Type == ElementNode {
			for i := range ctx.node.Attrs {
				ref := xpNodeRef{kind: refAttribute, node: ctx.node, index: i}
				if c.matchesNodeTest(ref, axis, test) {
					out = append(out, ref)
				}
			}
		}
	case axisNamespace:
		// Only an element has namespaces; a namespace node lies between it and its attributes.
		if ctx.kind == refNode && ctx.node.Type == ElementNode {
			for index := range ctx.node.namespacesInScope() {
				ref := xpNodeRef{kind: refNamespace, node: ctx.node, index: index}
				if c.matchesNodeTest(ref, axis, test) {
					out = append(out, ref)
				}
			}
		}
	case axisParent:
		var parent *Node
		if ctx.kind == refNode {
			parent = ctx.node.Parent
		} else {
			parent = ctx.node
		}
		if parent != nil {
			ref := xpNodeRef{kind: refNode, node: parent}
			if c.matchesNodeTest(ref, axis, test) {
				out = append(out, ref)
			}
		}
	case axisAncestor, axisAncestorOrSelf:
		// An attribute or a namespace comes after its owner, which is where its ancestors start;
		// `ancestor-or-self` has the node itself at the end.
		var cur *Node
		itselfLast := false
		if ctx.kind == refNode {
			if axis == axisAncestorOrSelf {
				cur = ctx.node
			} else {
				cur = ctx.node.Parent
			}
		} else {
			cur, itselfLast = ctx.node, axis == axisAncestorOrSelf
		}
		var reverse []xpNodeRef
		for ; cur != nil; cur = cur.Parent {
			ref := xpNodeRef{kind: refNode, node: cur}
			if c.matchesNodeTest(ref, axis, test) {
				reverse = append(reverse, ref)
			}
		}
		// Document order.
		for l, r := 0, len(reverse)-1; l < r; l, r = l+1, r-1 {
			reverse[l], reverse[r] = reverse[r], reverse[l]
		}
		out = reverse
		if itselfLast && c.matchesNodeTest(ctx, axis, test) {
			out = append(out, ctx)
		}
	case axisChild:
		if ctx.kind == refNode {
			for child := ctx.node.FirstChild; child != nil; child = child.NextSibling {
				ref := xpNodeRef{kind: refNode, node: child}
				if c.matchesNodeTest(ref, axis, test) {
					out = append(out, ref)
				}
			}
		}
	case axisDescendant, axisDescendantOrSelf:
		// An attribute or a namespace has no descendants: it is its own `descendant-or-self`.
		if ctx.kind != refNode {
			if axis == axisDescendantOrSelf && c.matchesNodeTest(ctx, axis, test) {
				out = append(out, ctx)
			}
			break
		}
		var stack []*Node
		if axis == axisDescendantOrSelf {
			stack = append(stack, ctx.node)
		} else {
			for child := ctx.node.LastChild; child != nil; child = child.PrevSibling {
				stack = append(stack, child)
			}
		}
		for len(stack) > 0 {
			curr := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if err := c.tick(); err != nil {
				return nil, err
			}
			ref := xpNodeRef{kind: refNode, node: curr}
			if c.matchesNodeTest(ref, axis, test) {
				out = append(out, ref)
			}
			for child := curr.LastChild; child != nil; child = child.PrevSibling {
				stack = append(stack, child)
			}
		}
	case axisFollowingSibling:
		if ctx.kind != refNode {
			break
		}
		for sibling := ctx.node.NextSibling; sibling != nil; sibling = sibling.NextSibling {
			ref := xpNodeRef{kind: refNode, node: sibling}
			if c.matchesNodeTest(ref, axis, test) {
				out = append(out, ref)
			}
		}
	case axisPrecedingSibling:
		if ctx.kind != refNode {
			break
		}
		var reverse []xpNodeRef
		for sibling := ctx.node.PrevSibling; sibling != nil; sibling = sibling.PrevSibling {
			ref := xpNodeRef{kind: refNode, node: sibling}
			if c.matchesNodeTest(ref, axis, test) {
				reverse = append(reverse, ref)
			}
		}
		// Document order.
		for l, r := 0, len(reverse)-1; l < r; l, r = l+1, r-1 {
			reverse[l], reverse[r] = reverse[r], reverse[l]
		}
		out = reverse
	case axisFollowing, axisPreceding:
		// From an attribute or a namespace, PHP takes what follows or precedes its owner.
		if ctx.kind != refNode {
			ctx = xpNodeRef{kind: refNode, node: ctx.node}
		}
		if err := c.selectDocumentOrderAxis(ctx, axis, test, &out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// selectDocumentOrderAxis reads the `following` and `preceding` axes of a document node.
func (c *xpEvalCtx) selectDocumentOrderAxis(ctx xpNodeRef, axis xpAxis, test xpNodeTest, out *[]xpNodeRef) error {
	if ctx.kind != refNode {
		return nil
	}
	switch axis {
	case axisFollowing:
		for cur := ctx.node; cur != nil; cur = cur.Parent {
			for sibling := cur.NextSibling; sibling != nil; sibling = sibling.NextSibling {
				if err := c.collectSubtree(sibling, axis, test, out); err != nil {
					return err
				}
			}
		}
	case axisPreceding:
		ancestors := map[*Node]bool{}
		for cur := ctx.node; cur != nil; cur = cur.Parent {
			ancestors[cur] = true
		}
		myRank := c.order(ctx).rank
		stack := []*Node{rootNodeOf(ctx.node)}
		for len(stack) > 0 {
			curr := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if err := c.tick(); err != nil {
				return err
			}
			if c.order(xpNodeRef{kind: refNode, node: curr}).rank >= myRank {
				continue
			}
			if !ancestors[curr] {
				ref := xpNodeRef{kind: refNode, node: curr}
				if c.matchesNodeTest(ref, axis, test) {
					*out = append(*out, ref)
				}
			}
			for child := curr.LastChild; child != nil; child = child.PrevSibling {
				stack = append(stack, child)
			}
		}
	}
	return nil
}

func (c *xpEvalCtx) collectSubtree(start *Node, axis xpAxis, test xpNodeTest, out *[]xpNodeRef) error {
	stack := []*Node{start}
	for len(stack) > 0 {
		curr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if err := c.tick(); err != nil {
			return err
		}
		ref := xpNodeRef{kind: refNode, node: curr}
		if c.matchesNodeTest(ref, axis, test) {
			*out = append(*out, ref)
		}
		for child := curr.LastChild; child != nil; child = child.PrevSibling {
			stack = append(stack, child)
		}
	}
	return nil
}

func (c *xpEvalCtx) validateNodeTestPrefix(test xpNodeTest) error {
	if test.prefix == nil || *test.prefix == "xml" {
		return nil
	}
	if _, known := c.namespaces[*test.prefix]; !known {
		return unknownNamespacePrefix(*test.prefix)
	}
	return nil
}

// matchesNodeTest tells whether the node test of a step on axis takes the node.
func (c *xpEvalCtx) matchesNodeTest(node xpNodeRef, axis xpAxis, test xpNodeTest) bool {
	switch node.kind {
	case refNamespace:
		// A namespace node's name is its prefix. Only the `namespace` axis has it as its
		// principal node type, so `*` and a name match it there only; any axis takes `node()`.
		switch test.kind {
		case nodeTestNode:
			return true
		case nodeTestAny:
			return axis == axisNamespace
		case nodeTestName:
			if axis != axisNamespace || test.prefix != nil {
				return false
			}
			list := node.node.namespacesInScope()
			return node.index >= 0 && node.index < len(list) && list[node.index].Prefix == test.local
		}
		return false
	case refAttribute:
		if node.index < 0 || node.index >= len(node.node.Attrs) {
			return false
		}
		attr := &node.node.Attrs[node.index]
		// As for a namespace: `*`, `ns:*` and a name match an attribute on the `attribute`
		// axis only.
		switch test.kind {
		case nodeTestNode:
			return true
		case nodeTestAny:
			return axis == axisAttribute
		case nodeTestPrefixWildcard:
			expected, known := c.resolvePrefix(*test.prefix)
			return axis == axisAttribute && known && attr.NamespaceURI == expected
		case nodeTestName:
			if axis != axisAttribute {
				return false
			}
			if test.prefix == nil {
				return attr.NamespaceURI == "" && attr.Name == test.local
			}
			expected, known := c.resolvePrefix(*test.prefix)
			return attr.LocalName == test.local &&
				(attr.NamespaceURI == expected && known || attr.NamespaceURI == "" && attr.Prefix == *test.prefix)
		}
		return false
	}
	if axis == axisAttribute {
		return false
	}
	switch test.kind {
	case nodeTestNode:
		return true
	case nodeTestText:
		return node.node.Type == TextNode || node.node.Type == CDATASectionNode
	case nodeTestComment:
		return node.node.Type == CommentNode
	case nodeTestPI:
		if node.node.Type != ProcessingInstructionNode {
			return false
		}
		return !test.hasTarget || test.local == node.node.Name
	case nodeTestAny:
		return node.node.Type == ElementNode
	case nodeTestPrefixWildcard:
		if node.node.Type != ElementNode {
			return false
		}
		expected, known := c.resolvePrefix(*test.prefix)
		return known && node.node.NamespaceURI == expected
	case nodeTestName:
		if node.node.Type != ElementNode {
			return false
		}
		if test.prefix == nil {
			return node.node.NamespaceURI == "" && node.node.Name == test.local
		}
		expected, known := c.resolvePrefix(*test.prefix)
		return node.node.LocalName == test.local && known && node.node.NamespaceURI == expected
	}
	return false
}

// resolvePrefix is the namespace URI the context binds the prefix to.
func (c *xpEvalCtx) resolvePrefix(prefix string) (string, bool) {
	if prefix == "xml" {
		return xmlNamespaceURI, true
	}
	uri, known := c.namespaces[prefix]
	return uri, known
}

// string-value of a node: the text of a document node, the value of an attribute, the URI of a
// namespace.
func (c *xpEvalCtx) stringValueOf(node xpNodeRef) string {
	switch node.kind {
	case refNamespace:
		list := node.node.namespacesInScope()
		if node.index >= 0 && node.index < len(list) {
			return list[node.index].URI
		}
		return ""
	case refAttribute:
		if node.index >= 0 && node.index < len(node.node.Attrs) {
			return node.node.Attrs[node.index].Value
		}
		return ""
	}
	return node.node.TextContent()
}

// namespacePrefix is the prefix a namespace node declares, empty for the default namespace.
func namespacePrefix(node xpNodeRef) string {
	list := node.node.namespacesInScope()
	if node.index >= 0 && node.index < len(list) {
		return list[node.index].Prefix
	}
	return ""
}

func (c *xpEvalCtx) toString(value xpVal) string {
	switch value.kind {
	case xpValString:
		return value.str
	case xpValBool:
		if value.b {
			return "true"
		}
		return "false"
	case xpValNumber:
		return formatXPathNumber(value.num)
	case xpValNodeSet:
		if len(value.nodes) > 0 {
			return c.stringValueOf(value.nodes[0])
		}
	}
	return ""
}

func (c *xpEvalCtx) toBool(value xpVal) bool {
	switch value.kind {
	case xpValBool:
		return value.b
	case xpValNumber:
		return !math.IsNaN(value.num) && value.num != 0
	case xpValString:
		return value.str != ""
	case xpValNodeSet:
		return len(value.nodes) > 0
	}
	return false
}

func (c *xpEvalCtx) toNumber(value xpVal) float64 {
	switch value.kind {
	case xpValNumber:
		return value.num
	case xpValBool:
		if value.b {
			return 1
		}
	case xpValString:
		return parseXPathNumber(value.str)
	case xpValNodeSet:
		return parseXPathNumber(c.toString(value))
	}
	return 0
}

func (c *xpEvalCtx) compareEq(left, right xpVal, negate bool) bool {
	eq := func(a, b string) bool { return (a == b) != negate }
	eqNum := func(a, b float64) bool { return (a == b) != negate }
	eqBool := func(a, b bool) bool { return (a == b) != negate }

	switch {
	case left.kind == xpValNodeSet && right.kind == xpValNodeSet:
		return c.nodeSetsEqual(left.nodes, right.nodes, negate)
	case left.kind == xpValNodeSet || right.kind == xpValNodeSet:
		set, other := left, right
		if left.kind != xpValNodeSet {
			set, other = right, left
		}
		switch other.kind {
		case xpValBool:
			return eqBool(len(set.nodes) > 0, other.b)
		case xpValNumber:
			for _, node := range set.nodes {
				if eqNum(parseXPathNumber(c.stringValueOf(node)), other.num) {
					return true
				}
			}
		default:
			for _, node := range set.nodes {
				if eq(c.stringValueOf(node), other.str) {
					return true
				}
			}
		}
		return false
	case left.kind == xpValBool || right.kind == xpValBool:
		return eqBool(c.toBool(left), c.toBool(right))
	case left.kind == xpValNumber || right.kind == xpValNumber:
		return eqNum(c.toNumber(left), c.toNumber(right))
	}
	return eq(c.toString(left), c.toString(right))
}

// nodeSetsEqual tells whether the string value of a node of one set equals that of a node of the
// other, or differs from it with differ. Each value is read once: the sets are not read pair by
// pair.
func (c *xpEvalCtx) nodeSetsEqual(left, right []xpNodeRef, differ bool) bool {
	if len(left) == 0 || len(right) == 0 {
		return false
	}
	first := c.stringValueOf(left[0])
	oneValue := func(nodes []xpNodeRef) bool {
		for _, node := range nodes {
			if c.stringValueOf(node) != first {
				return false
			}
		}
		return true
	}
	// Two values differ unless every value of both sets is the same one.
	if differ {
		return !(oneValue(left) && oneValue(right))
	}
	values := map[string]bool{first: true}
	for _, node := range left[1:] {
		values[c.stringValueOf(node)] = true
	}
	for _, node := range right {
		if values[c.stringValueOf(node)] {
			return true
		}
	}
	return false
}

// nodeSetsOrdered tells whether the number of a node of one set compares with that of a node of
// the other set: `<` and `<=` ask whether the least of the left is below the greatest of the
// right, `>` and `>=` the other way round. A value that is not a number compares with nothing,
// and so does a set that holds no number: its bounds are not the infinities a number can be.
func (c *xpEvalCtx) nodeSetsOrdered(left, right []xpNodeRef, op xpBinaryOp) bool {
	leastAndMost := func(nodes []xpNodeRef) (least, most float64, any bool) {
		least, most = math.Inf(1), math.Inf(-1)
		for _, node := range nodes {
			if value := parseXPathNumber(c.stringValueOf(node)); !math.IsNaN(value) {
				least, most, any = math.Min(least, value), math.Max(most, value), true
			}
		}
		return least, most, any
	}
	lLeast, lMost, leftAny := leastAndMost(left)
	rLeast, rMost, rightAny := leastAndMost(right)
	if !leftAny || !rightAny {
		return false
	}
	switch op {
	case xpOpLt:
		return lLeast < rMost
	case xpOpLe:
		return lLeast <= rMost
	case xpOpGt:
		return lMost > rLeast
	case xpOpGe:
		return lMost >= rLeast
	}
	return false
}

// compareRel compares two values with `<`, `<=`, `>` or `>=`.
func (c *xpEvalCtx) compareRel(left, right xpVal, op xpBinaryOp) bool {
	cmp := func(a, b float64) bool {
		switch op {
		case xpOpLt:
			return a < b
		case xpOpLe:
			return a <= b
		case xpOpGt:
			return a > b
		case xpOpGe:
			return a >= b
		}
		return false
	}
	cmpBool := func(a, b bool) bool {
		switch op {
		case xpOpLt:
			return !a && b
		case xpOpLe:
			// XPath compares booleans as the numbers 0 and 1.
			return !a || b
		case xpOpGt:
			return a && !b
		case xpOpGe:
			return a || !b
		}
		return false
	}
	switch {
	case left.kind == xpValNodeSet && right.kind == xpValNodeSet:
		return c.nodeSetsOrdered(left.nodes, right.nodes, op)
	// Next to a node-set a boolean stays one: both sides are compared as booleans.
	case left.kind == xpValNodeSet && right.kind == xpValBool, left.kind == xpValBool && right.kind == xpValNodeSet:
		return cmpBool(c.toBool(left), c.toBool(right))
	case left.kind == xpValNodeSet:
		nr := c.toNumber(right)
		for _, a := range left.nodes {
			if cmp(parseXPathNumber(c.stringValueOf(a)), nr) {
				return true
			}
		}
		return false
	case right.kind == xpValNodeSet:
		nl := c.toNumber(left)
		for _, b := range right.nodes {
			if cmp(nl, parseXPathNumber(c.stringValueOf(b))) {
				return true
			}
		}
		return false
	}
	return cmp(c.toNumber(left), c.toNumber(right))
}

func (c *xpEvalCtx) evalFunction(name string, args []xpExpr, node xpNodeRef, pos, size int) (xpVal, error) {
	// libxml2 counts the arguments before it evaluates any of them.
	minArgs, maxArgs, known := 0, -1, true
	switch name {
	case "last", "position", "true", "false":
	case "count", "id", "boolean", "not", "lang", "sum", "floor", "ceiling", "round":
		minArgs, maxArgs = 1, 1
	case "local-name", "namespace-uri", "name", "string", "string-length", "normalize-space", "number":
		maxArgs = 1
	case "starts-with", "contains", "substring-before", "substring-after":
		minArgs, maxArgs = 2, 2
	case "translate":
		minArgs, maxArgs = 3, 3
	case "substring":
		minArgs, maxArgs = 2, 3
	case "concat":
		minArgs = 2
	default:
		known = false
	}
	if !known {
		return xpVal{}, xpathSyntax("Unknown XPath function '%s()'.", name)
	}
	if len(args) < minArgs || maxArgs >= 0 && len(args) > maxArgs {
		return xpVal{}, xpathSyntax("%s", xpInvalidArity)
	}

	evaluated := make([]xpVal, 0, len(args))
	for _, arg := range args {
		value, err := c.evalExpr(arg, node, pos, size)
		if err != nil {
			return xpVal{}, err
		}
		evaluated = append(evaluated, value)
	}

	first := func() (xpVal, bool) {
		if len(evaluated) > 0 {
			return evaluated[0], true
		}
		return xpVal{}, false
	}

	switch name {
	case "last":
		if size == 0 {
			return xpVal{}, xpathSyntax("%s", xpInvalidContextSize)
		}
		return xpVal{kind: xpValNumber, num: float64(size)}, nil
	case "position":
		if pos == 0 {
			return xpVal{}, xpathSyntax("%s", xpInvalidContextPosition)
		}
		return xpVal{kind: xpValNumber, num: float64(pos)}, nil
	case "count":
		if value, ok := first(); ok && value.kind == xpValNodeSet {
			return xpVal{kind: xpValNumber, num: float64(len(value.nodes))}, nil
		}
		return xpVal{}, xpInvalidXPath
	case "id":
		// Only the attributes libxml2 registered as IDs are found, which without a DTD are the
		// `xml:id` attributes: PHP 8.5 answers 0 for `count(id('b'))` on `<p id="b">` in an HTML
		// document too.
		var idrefs []string
		if value, ok := first(); ok && value.kind == xpValNodeSet {
			for _, ref := range value.nodes {
				idrefs = append(idrefs, c.stringValueOf(ref))
			}
		} else if ok {
			idrefs = []string{c.toString(value)}
		}
		var found []xpNodeRef
		for _, value := range idrefs {
			ids := strings.FieldsFunc(value, isXMLBlankChar)
			// libxml2 2.9 drops the first ID when the value starts with a blank.
			if len(ids) > 0 && isXMLBlankChar(rune(value[0])) {
				ids = ids[1:]
			}
			for _, id := range ids {
				if element := c.doc.getElementByXmlID(id); element != nil {
					found = append(found, xpNodeRef{kind: refNode, node: element})
				}
			}
		}
		return xpVal{kind: xpValNodeSet, nodes: c.sortAndDedup(found)}, nil
	case "local-name", "name":
		target, err := c.firstArgOrContext(evaluated, node)
		if err != nil {
			return xpVal{}, err
		}
		result := ""
		if target != nil {
			if target.kind == refNode {
				switch target.node.Type {
				case ElementNode:
					if name == "name" {
						result = target.node.Name
					} else {
						result = target.node.LocalName
					}
				case ProcessingInstructionNode:
					result = target.node.Name
				}
			} else if target.kind == refAttribute {
				attr := &target.node.Attrs[target.index]
				if name == "name" {
					result = attr.Name
				} else {
					result = attr.LocalName
				}
			} else {
				// A namespace node's name and local name are its prefix.
				result = namespacePrefix(*target)
			}
		}
		return xpVal{kind: xpValString, str: result}, nil
	case "namespace-uri":
		target, err := c.firstArgOrContext(evaluated, node)
		if err != nil {
			return xpVal{}, err
		}
		result := ""
		if target != nil {
			switch target.kind {
			case refNode:
				if target.node.Type == ElementNode {
					result = target.node.NamespaceURI
				}
			case refAttribute:
				result = target.node.Attrs[target.index].NamespaceURI
			}
		}
		return xpVal{kind: xpValString, str: result}, nil
	case "string":
		if value, ok := first(); ok {
			return xpVal{kind: xpValString, str: c.toString(value)}, nil
		}
		return xpVal{kind: xpValString, str: c.stringValueOf(node)}, nil
	case "concat":
		var out strings.Builder
		for _, value := range evaluated {
			out.WriteString(c.toString(value))
		}
		return xpVal{kind: xpValString, str: out.String()}, nil
	case "starts-with", "contains", "substring-before", "substring-after":
		a, b := c.toString(evaluated[0]), c.toString(evaluated[1])
		result := ""
		boolean := false
		switch name {
		case "starts-with":
			boolean = strings.HasPrefix(a, b)
		case "contains":
			boolean = strings.Contains(a, b)
		case "substring-before":
			if idx := strings.Index(a, b); idx >= 0 {
				result = a[:idx]
			}
		case "substring-after":
			if idx := strings.Index(a, b); idx >= 0 {
				result = a[idx+len(b):]
			}
		}
		if name == "starts-with" || name == "contains" {
			return xpVal{kind: xpValBool, b: boolean}, nil
		}
		return xpVal{kind: xpValString, str: result}, nil
	case "substring":
		s := c.toString(evaluated[0])
		start := c.toNumber(evaluated[1])
		hasLen, length := false, 0.0
		if len(evaluated) > 2 {
			hasLen, length = true, c.toNumber(evaluated[2])
		}
		return xpVal{kind: xpValString, str: xpathSubstring(s, start, hasLen, length)}, nil
	case "string-length":
		s := c.stringValueOf(node)
		if value, ok := first(); ok {
			s = c.toString(value)
		}
		return xpVal{kind: xpValNumber, num: float64(utf8.RuneCountInString(s))}, nil
	case "normalize-space":
		s := c.stringValueOf(node)
		if value, ok := first(); ok {
			s = c.toString(value)
		}
		return xpVal{kind: xpValString, str: strings.Join(strings.FieldsFunc(s, isXMLBlankChar), " ")}, nil
	case "translate":
		s := c.toString(evaluated[0])
		from := []rune(c.toString(evaluated[1]))
		to := []rune(c.toString(evaluated[2]))
		var out strings.Builder
		for _, ch := range s {
			replaced := false
			for idx, candidate := range from {
				if candidate == ch {
					if idx < len(to) {
						out.WriteRune(to[idx])
					}
					replaced = true
					break
				}
			}
			if !replaced {
				out.WriteRune(ch)
			}
		}
		return xpVal{kind: xpValString, str: out.String()}, nil
	case "boolean":
		return xpVal{kind: xpValBool, b: len(evaluated) > 0 && c.toBool(evaluated[0])}, nil
	case "not":
		return xpVal{kind: xpValBool, b: !(len(evaluated) > 0 && c.toBool(evaluated[0]))}, nil
	case "true":
		return xpVal{kind: xpValBool, b: true}, nil
	case "false":
		return xpVal{kind: xpValBool, b: false}, nil
	case "lang":
		needle := asciiLowercase(c.toString(evaluated[0]))
		// PHP looks for `xml:lang` from the element that owns an attribute node, and finds
		// nothing from a namespace node.
		var cur *Node
		if node.kind == refNode {
			cur = node.node
		} else if node.kind == refAttribute {
			cur = node.node
		}
		matched := false
		for ; cur != nil; cur = cur.Parent {
			// XPath reads the `xml:lang` attribute only.
			if cur.Type == ElementNode {
				if lang, has := cur.attr("xml:lang"); has {
					langLower := asciiLowercase(lang)
					matched = langLower == needle || strings.HasPrefix(langLower, needle+"-")
					break
				}
			}
		}
		return xpVal{kind: xpValBool, b: matched}, nil
	case "number":
		if value, ok := first(); ok {
			return xpVal{kind: xpValNumber, num: c.toNumber(value)}, nil
		}
		return xpVal{kind: xpValNumber, num: parseXPathNumber(c.stringValueOf(node))}, nil
	case "sum":
		value, _ := first()
		if value.kind != xpValNodeSet {
			return xpVal{}, xpInvalidXPath
		}
		total := 0.0
		for _, ref := range value.nodes {
			total += parseXPathNumber(c.stringValueOf(ref))
		}
		return xpVal{kind: xpValNumber, num: total}, nil
	case "floor", "ceiling", "round":
		n := c.toNumber(evaluated[0])
		switch name {
		case "floor":
			n = math.Floor(n)
		case "ceiling":
			n = math.Ceil(n)
		default:
			n = xpathRound(n)
		}
		return xpVal{kind: xpValNumber, num: n}, nil
	}
	return xpVal{}, xpathSyntax("Unknown XPath function '%s()'.", name)
}

func (c *xpEvalCtx) firstArgOrContext(args []xpVal, context xpNodeRef) (target *xpNodeRef, err error) {
	if len(args) == 0 {
		return &context, nil
	}
	if args[0].kind != xpValNodeSet {
		return nil, xpInvalidXPath
	}
	if len(args[0].nodes) == 0 {
		return nil, nil
	}
	first := args[0].nodes[0]
	return &first, nil
}

// xpathRound is XPath 1.0 `round()`: it rounds towards +infinity on ties.
func xpathRound(n float64) float64 {
	if math.IsNaN(n) || math.IsInf(n, 0) || n == 0 {
		return n
	}
	return math.Floor(n + 0.5)
}

func xpathSubstring(s string, start float64, hasLen bool, length float64) string {
	if math.IsNaN(start) {
		return ""
	}
	startRounded := xpathRound(start)
	endRounded := math.Inf(1)
	if hasLen {
		if math.IsNaN(length) {
			return ""
		}
		endRounded = startRounded + xpathRound(length)
	}
	var out strings.Builder
	for idx, ch := range s {
		pos := float64(idx + 1)
		if pos >= startRounded && pos < endRounded {
			out.WriteRune(ch)
		}
	}
	return out.String()
}

// parseXPathNumber reads a string as an XPath number the way libxml2 does
// (`xmlXPathStringEvalNumber`), which is what `number()`, a comparison with a number and
// arithmetic on a string rely on.
//
// The grammar is optional blanks, an optional `-`, digits, an optional fraction, an optional
// exponent and optional blanks; anything else is NaN. The value is built the way libxml2 builds
// it, which is not always the nearest double: the integer part as an `int` when it has fewer than
// eight digits and digit by digit in double arithmetic otherwise, the first 20 fraction digits as
// a whole divided by a power of ten, and the exponent as a final multiplication by a power of
// ten. This is how results agree with PHP's.
func parseXPathNumber(s string) float64 {
	b := s
	length := len(b)
	blank := func(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }
	i := 0
	for i < length && blank(b[i]) {
		i++
	}
	if i == length || b[i] != '.' && !isASCIIDigit(b[i]) && b[i] != '-' {
		return math.NaN()
	}
	negative := b[i] == '-'
	if negative {
		i++
	}

	digitsStart := i
	integer := int32(0)
	for i < length && isASCIIDigit(b[i]) {
		// libxml2 sums the digits in an `int` and lets long numbers wrap.
		integer = integer*10 + int32(b[i]-'0')
		i++
	}
	digits := i - digitsStart
	ret := float64(integer)
	// Eight digits or more are read again as a double, digit by digit.
	if digits >= 8 {
		ret = 0
		for _, digit := range b[digitsStart:i] {
			ret = ret*10 + float64(digit-'0')
		}
	}

	if i < length && b[i] == '.' {
		i++
		// A point with neither integer digits nor a digit after it is not a number.
		if digits == 0 && (i == length || !isASCIIDigit(b[i])) {
			return math.NaN()
		}
		frac := 0
		fraction := 0.0
		for i < length && b[i] == '0' {
			frac++
			i++
		}
		// Only the first 20 digits after the leading zeros count.
		max := frac + 20
		for i < length && isASCIIDigit(b[i]) && frac < max {
			fraction = fraction*10 + float64(b[i]-'0')
			frac++
			i++
		}
		fraction /= pow10(frac)
		ret += fraction
		for i < length && isASCIIDigit(b[i]) {
			i++
		}
	}

	exponent := int32(0)
	exponentNegative := false
	if i < length && (b[i] == 'e' || b[i] == 'E') {
		i++
		if i < length && b[i] == '-' {
			exponentNegative = true
			i++
		} else if i < length && b[i] == '+' {
			i++
		}
		for i < length && isASCIIDigit(b[i]) {
			if exponent < 1_000_000 {
				exponent = exponent*10 + int32(b[i]-'0')
			}
			i++
		}
	}

	for i < length && blank(b[i]) {
		i++
	}
	if i != length {
		return math.NaN()
	}
	if negative {
		ret = -ret
	}
	if exponentNegative {
		exponent = -exponent
	}
	return ret * pow10(int(exponent))
}

// pow10 is 10 to the n, as libxml2's `pow()` gives it.
func pow10(n int) float64 {
	switch {
	case n >= 0 && n <= 22:
		return [...]float64{1e0, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11, 1e12,
			1e13, 1e14, 1e15, 1e16, 1e17, 1e18, 1e19, 1e20, 1e21, 1e22}[n]
	case n >= -22 && n < 0:
		return 1 / pow10(-n)
	}
	value, _ := strconv.ParseFloat("1e"+strconv.Itoa(n), 64)
	return value
}

// formatXPathNumber writes a number as an XPath string the way libxml2 does
// (`xmlXPathFormatNumber`), which is what `string()`, comparisons with strings and the string
// value of a result rely on.
//
// An integer that fits a 32-bit `int` is written plainly. Otherwise libxml2 keeps 15 significant
// digits: in scientific notation above `1e9` and below `1e-5`, with at least two exponent digits,
// and in plain notation in between, with trailing zeros dropped in both.
func formatXPathNumber(n float64) string {
	switch {
	case n == 0:
		return "0"
	case math.IsNaN(n):
		return "NaN"
	case math.IsInf(n, 1):
		return "Infinity"
	case math.IsInf(n, -1):
		return "-Infinity"
	case n > math.MinInt32 && n < math.MaxInt32 && n == float64(int32(n)):
		return strconv.FormatInt(int64(int32(n)), 10)
	}

	abs := math.Abs(n)
	if abs > 1e9 || abs < 1e-5 {
		// `"%*.*e"` with 14 digits after the point: 1.23456789012346e+09, zeros dropped.
		mantissa, exponentText, _ := strings.Cut(strconv.FormatFloat(n, 'e', 14, 64), "e")
		mantissa = strings.TrimSuffix(strings.TrimRight(mantissa, "0"), ".")
		exponent, _ := strconv.Atoi(exponentText)
		sign := "+"
		if exponent < 0 {
			sign = "-"
		}
		absExponent := exponent
		if absExponent < 0 {
			absExponent = -absExponent
		}
		digits := strconv.Itoa(absExponent)
		if len(digits) < 2 {
			digits = "0" + digits
		}
		return mantissa + "e" + sign + digits
	}

	// `"%0.*f"`: 14 significant digits above 9, one more per missing leading digit below 1.
	integerPlace := int32(math.Log10(abs))
	fractionPlace := 15 - integerPlace
	if integerPlace > 0 {
		fractionPlace = 14 - integerPlace
	}
	if fractionPlace < 0 {
		fractionPlace = 0
	}
	plain := strconv.FormatFloat(n, 'f', int(fractionPlace), 64)
	return strings.TrimSuffix(strings.TrimRight(plain, "0"), ".")
}

// isXMLBlankChar tells whether c is a blank for libxml2 (`IS_BLANK_CH`).
func isXMLBlankChar(c rune) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

func asciiLowercase(s string) string {
	hasLower := false
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			hasLower = true
			break
		}
	}
	if !hasLower {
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

// rootNodeOf is the topmost ancestor of a node: the document root unless it is detached.
func rootNodeOf(n *Node) *Node {
	for n != nil && n.Parent != nil {
		n = n.Parent
	}
	return n
}
