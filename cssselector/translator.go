// Provenance: ported from symfony/css-selector v8.2.1 (MIT), derived from
// cssselect v0.7.1 (BSD-3-Clause). See NOTICE and LICENSES/BSD-3-Clause.txt.

package cssselector

import (
	"fmt"
	"regexp"
	"strings"
)

const disablingFieldsetXPath = "count(ancestor::fieldset[@disabled]) > count(ancestor-or-self::legend[not(preceding-sibling::legend)][parent::fieldset[@disabled]])"

var (
	safeNameRe       = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_.-]*$`)
	positionOrLastRe = regexp.MustCompile(`\b(?:position|last)\(\)`)
)

type translator struct {
	html   bool
	limits Limits
}

func newTranslator(html bool, limits Limits) *translator {
	return &translator{html: html, limits: limits}
}

func (t *translator) cssToXPath(cssExpr, prefix string) (string, error) {
	if len(cssExpr) > t.limits.MaxSelectorBytes {
		return "", limitError("selector length %d exceeds limit %d", len(cssExpr), t.limits.MaxSelectorBytes)
	}

	selectors := parseShortcut(cssExpr)
	if selectors == nil {
		var err error
		selectors, err = newParser(t.limits).parse(cssExpr)
		if err != nil {
			return "", err
		}
	}

	results := make([]string, len(selectors))
	for i, sel := range selectors {
		if sel.PseudoElement != "" {
			return "", expressionError("pseudo-elements are not supported")
		}
		expr, err := t.nodeToXPath(sel)
		if err != nil {
			return "", err
		}
		results[i] = prefix + expr.String()
	}

	return strings.Join(results, " | "), nil
}

func (t *translator) nodeToXPath(node Node) (*xpathExpr, error) {
	switch n := node.(type) {
	case *SelectorNode:
		return t.nodeToXPath(n.Tree)
	case *CombinedSelectorNode:
		return t.addCombination(n.Combinator, n.Selector, n.SubSelector)
	case *NegationNode:
		return t.translateNegation(n)
	case *MatchingNode:
		return t.translateMatchingOrWhere(n.Selector, n.Arguments)
	case *SpecificityAdjustmentNode:
		return t.translateMatchingOrWhere(n.Selector, n.Arguments)
	case *FunctionNode:
		return t.translateFunction(n)
	case *PseudoNode:
		return t.translatePseudo(n)
	case *AttributeNode:
		return t.translateAttribute(n)
	case *ClassNode:
		return t.translateClass(n)
	case *HashNode:
		return t.translateHash(n)
	case *ElementNode:
		return t.translateElement(n), nil
	case *RelationNode:
		return t.translateRelation(n)
	default:
		return nil, expressionError("node %q not supported", node.NodeName())
	}
}

func (t *translator) translateElement(node *ElementNode) *xpathExpr {
	element := node.Element
	if element != "" && t.html {
		element = strings.ToLower(element)
	}

	safe := true
	if element != "" {
		safe = safeNameRe.MatchString(element)
	} else {
		element = "*"
	}

	if node.Namespace != "" {
		element = node.Namespace + ":" + element
		safe = safe && safeNameRe.MatchString(node.Namespace)
	}

	if !safe && element != "*" {
		return newXPathExpr("", "*", "name() = "+XPathLiteral(element), false)
	}
	return newXPathExpr("", element, "", false)
}

func (t *translator) translateClass(node *ClassNode) (*xpathExpr, error) {
	xpath, err := t.nodeToXPath(node.Selector)
	if err != nil {
		return nil, err
	}
	return t.addAttributeMatching(xpath, "~=", "@class", node.Name)
}

func (t *translator) translateHash(node *HashNode) (*xpathExpr, error) {
	xpath, err := t.nodeToXPath(node.Selector)
	if err != nil {
		return nil, err
	}
	return t.addAttributeMatching(xpath, "=", "@id", node.ID)
}

func (t *translator) translateAttribute(node *AttributeNode) (*xpathExpr, error) {
	name := node.Attribute
	safe := safeNameRe.MatchString(name)
	if t.html {
		name = strings.ToLower(name)
	}
	if node.Namespace != "" {
		name = node.Namespace + ":" + name
		safe = safe && safeNameRe.MatchString(node.Namespace)
	}

	attr := "@" + name
	if !safe {
		attr = fmt.Sprintf("attribute::*[name() = %s]", XPathLiteral(name))
	}

	xpath, err := t.nodeToXPath(node.Selector)
	if err != nil {
		return nil, err
	}
	return t.addAttributeMatching(xpath, node.Operator, attr, node.Value)
}

func (t *translator) addAttributeMatching(xpath *xpathExpr, operator, attribute, value string) (*xpathExpr, error) {
	switch operator {
	case "exists":
		return xpath.addCondition(attribute), nil
	case "=":
		return xpath.addCondition(fmt.Sprintf("%s = %s", attribute, XPathLiteral(value))), nil
	case "~=":
		if value != "" && !strings.ContainsAny(value, " \t\n\r\f") {
			return xpath.addCondition(fmt.Sprintf("%[1]s and contains(concat(' ', normalize-space(%[1]s), ' '), %[2]s)", attribute, XPathLiteral(" "+value+" "))), nil
		}
		return xpath.addCondition("0"), nil
	case "|=":
		return xpath.addCondition(fmt.Sprintf("%[1]s and (%[1]s = %[2]s or starts-with(%[1]s, %[3]s))", attribute, XPathLiteral(value), XPathLiteral(value+"-"))), nil
	case "^=":
		if value != "" {
			return xpath.addCondition(fmt.Sprintf("%[1]s and starts-with(%[1]s, %[2]s)", attribute, XPathLiteral(value))), nil
		}
		return xpath.addCondition("0"), nil
	case "$=":
		if value != "" {
			return xpath.addCondition(fmt.Sprintf("%[1]s and substring(%[1]s, string-length(%[1]s) - string-length(%[2]s) + 1) = %[2]s", attribute, XPathLiteral(value))), nil
		}
		return xpath.addCondition("0"), nil
	case "*=":
		if value != "" {
			return xpath.addCondition(fmt.Sprintf("%[1]s and contains(%[1]s, %[2]s)", attribute, XPathLiteral(value))), nil
		}
		return xpath.addCondition("0"), nil
	case "!=":
		if value != "" {
			return xpath.addCondition(fmt.Sprintf("not(%[1]s) or %[1]s != %[2]s", attribute, XPathLiteral(value))), nil
		}
		return xpath.addCondition(fmt.Sprintf("%s != %s", attribute, XPathLiteral(value))), nil
	default:
		return nil, expressionError("attribute matcher operator %q not supported", operator)
	}
}

func (t *translator) translatePseudo(node *PseudoNode) (*xpathExpr, error) {
	xpath, err := t.nodeToXPath(node.Selector)
	if err != nil {
		return nil, err
	}
	return t.addPseudoClass(xpath, node.Identifier)
}

func (t *translator) addPseudoClass(xpath *xpathExpr, pseudoClass string) (*xpathExpr, error) {
	if t.html {
		switch pseudoClass {
		case "checked":
			return xpath.addCondition("(@selected and name(.) = 'option') or (@checked and (name(.) = 'input' or name(.) = 'command')and (@type = 'checkbox' or @type = 'radio'))"), nil
		case "link":
			return xpath.addCondition("@href and (name(.) = 'a' or name(.) = 'link' or name(.) = 'area')"), nil
		case "disabled":
			return xpath.addCondition(
				"(@disabled and((name(.) = 'input' and @type != 'hidden') or name(.) = 'button' or name(.) = 'select' or name(.) = 'textarea' or name(.) = 'command' or name(.) = 'fieldset' or name(.) = 'optgroup' or name(.) = 'option')) or ((name(.) = 'input' and @type != 'hidden') or name(.) = 'button' or name(.) = 'select' or name(.) = 'textarea' or name(.) = 'fieldset') and " + disablingFieldsetXPath,
			), nil
		case "enabled":
			return xpath.addCondition(
				"(@href and (name(.) = 'a' or name(.) = 'link' or name(.) = 'area')) or ((name(.) = 'command' or name(.) = 'optgroup') and not(@disabled)) or (((name(.) = 'input' and @type != 'hidden') or name(.) = 'button' or name(.) = 'select' or name(.) = 'textarea' or name(.) = 'keygen' or name(.) = 'fieldset') and not(@disabled or " + disablingFieldsetXPath + ")) or (name(.) = 'option' and not(@disabled or ancestor::optgroup[@disabled]))",
			), nil
		case "selected":
			return xpath.addCondition("(@selected and name(.) = 'option')"), nil
		case "invalid", "hover", "visited":
			return xpath.addCondition("0"), nil
		}
	}

	switch pseudoClass {
	case "root":
		return xpath.addCondition("not(parent::*)"), nil
	case "scope":
		return xpath.addCondition("1"), nil
	case "first-child":
		return xpath.addStarPrefix().addNameTest().addCondition("position() = 1"), nil
	case "last-child":
		return xpath.addStarPrefix().addNameTest().addCondition("position() = last()"), nil
	case "first-of-type":
		if xpath.element == "*" {
			return nil, expressionError("\"*:first-of-type\" is not implemented")
		}
		return xpath.addStarPrefix().addCondition("position() = 1"), nil
	case "last-of-type":
		if xpath.element == "*" {
			return nil, expressionError("\"*:last-of-type\" is not implemented")
		}
		return xpath.addStarPrefix().addCondition("position() = last()"), nil
	case "only-child":
		return xpath.addStarPrefix().addNameTest().addCondition("last() = 1"), nil
	case "only-of-type":
		el := xpath.element
		return xpath.addCondition(fmt.Sprintf("count(preceding-sibling::%s)=0 and count(following-sibling::%s)=0", el, el)), nil
	case "empty":
		return xpath.addCondition("not(*) and not(string-length())"), nil
	default:
		return nil, expressionError("pseudo-class %q not supported", pseudoClass)
	}
}

func (t *translator) translateFunction(node *FunctionNode) (*xpathExpr, error) {
	xpath, err := t.nodeToXPath(node.Selector)
	if err != nil {
		return nil, err
	}
	return t.addFunction(xpath, node)
}

func (t *translator) addFunction(xpath *xpathExpr, fn *FunctionNode) (*xpathExpr, error) {
	switch fn.Name {
	case "nth-child":
		return t.translateNthChild(xpath, fn, false, true)
	case "nth-last-child":
		return t.translateNthChild(xpath, fn, true, true)
	case "nth-of-type":
		if xpath.element == "*" {
			return nil, expressionError("\"*:nth-of-type()\" is not implemented")
		}
		return t.translateNthChild(xpath, fn, false, false)
	case "nth-last-of-type":
		if xpath.element == "*" {
			return nil, expressionError("\"*:nth-last-of-type()\" is not implemented")
		}
		return t.translateNthChild(xpath, fn, true, false)
	case "contains":
		for _, tok := range fn.Arguments {
			if !tok.isString() && !tok.isIdentifier() {
				return nil, expressionError("expected a single string or identifier for :contains()")
			}
		}
		return xpath.addCondition(fmt.Sprintf("contains(string(.), %s)", XPathLiteral(fn.Arguments[0].Value))), nil
	case "lang":
		for _, tok := range fn.Arguments {
			if !tok.isString() && !tok.isIdentifier() {
				return nil, expressionError("expected a single string or identifier for :lang()")
			}
		}
		if t.html {
			return xpath.addCondition(fmt.Sprintf(
				"ancestor-or-self::*[@lang][1][starts-with(concat(translate(@lang, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz'), '-'), %s)]",
				XPathLiteral(strings.ToLower(fn.Arguments[0].Value)+"-"),
			)), nil
		}
		return xpath.addCondition(fmt.Sprintf("lang(%s)", XPathLiteral(fn.Arguments[0].Value))), nil
	default:
		return nil, expressionError("function %q not supported", fn.Name)
	}
}

func (t *translator) translateNthChild(xpath *xpathExpr, fn *FunctionNode, last, addNameTest bool) (*xpathExpr, error) {
	a, b, err := ParseSeries(fn.Arguments)
	if err != nil {
		return nil, expressionError("invalid series: %v", err)
	}

	xpath.addStarPrefix()
	if addNameTest {
		xpath.addNameTest()
	}

	if a == 0 {
		if last {
			return xpath.addCondition(fmt.Sprintf("position() = last() - %d", b-1)), nil
		}
		return xpath.addCondition(fmt.Sprintf("position() = %d", b)), nil
	}

	sign := ">="
	if a < 0 {
		if b < 1 {
			return xpath.addCondition("false()"), nil
		}
		sign = "<="
	}

	expr := "position()"
	if last {
		expr = "last() - " + expr
		b--
	}
	if b != 0 {
		expr = fmt.Sprintf("%s - %d", expr, b)
	}

	conditions := []string{fmt.Sprintf("%s %s 0", expr, sign)}
	if a != 1 && a != -1 {
		conditions = append(conditions, fmt.Sprintf("(%s) mod %d = 0", expr, a))
	}

	return xpath.addCondition(strings.Join(conditions, " and ")), nil
}

func (t *translator) addCombination(combiner string, left, right Node) (*xpathExpr, error) {
	lx, err := t.nodeToXPath(left)
	if err != nil {
		return nil, err
	}
	rx, err := t.nodeToXPath(right)
	if err != nil {
		return nil, err
	}
	return t.combineXPath(combiner, lx, rx)
}

func (t *translator) combineXPath(combiner string, lx, rx *xpathExpr) (*xpathExpr, error) {
	switch combiner {
	case " ":
		return lx.join("/descendant-or-self::*/", rx), nil
	case ">":
		return lx.join("/", rx), nil
	case "+":
		rx = normalizeAdjacentPositions(rx)
		if positionOrLastRe.MatchString(rx.getCondition()) {
			return lx.join("/following-sibling::", rx).addNameTest().addCondition("position() = 1"), nil
		}
		return lx.join("/following-sibling::*[1]/self::", rx), nil
	case "~":
		return lx.join("/following-sibling::", normalizeAdjacentPositions(rx)), nil
	default:
		return nil, expressionError("combiner %q not supported", combiner)
	}
}

func (t *translator) combineRelativeXPath(combiner string, lx, rx *xpathExpr) (*xpathExpr, error) {
	switch combiner {
	case " ":
		return lx.join("descendant-or-self::*/", rx), nil
	case ">":
		return lx.join("./", rx), nil
	case "+":
		rx = normalizeAdjacentPositions(rx)
		if positionOrLastRe.MatchString(rx.getCondition()) {
			return lx.join("following-sibling::", rx).addNameTest().addCondition("position() = 1"), nil
		}
		return lx.join("following-sibling::*[1]/self::", rx), nil
	case "~":
		return lx.join("following-sibling::", normalizeAdjacentPositions(rx)), nil
	default:
		return nil, expressionError("combiner %q not supported", combiner)
	}
}

func normalizeAdjacentPositions(xpath *xpathExpr) *xpathExpr {
	if !strings.HasPrefix(xpath.String(), "*/") {
		return xpath
	}
	return newXPathExpr("", xpath.element, positionsToSiblings(xpath.getCondition(), xpath.element), false)
}

func (t *translator) translateNegation(node *NegationNode) (*xpathExpr, error) {
	xpath, err := t.nodeToXPath(node.Selector)
	if err != nil {
		return nil, err
	}
	subSelector := node.SubSelector
	var elem *ElementNode
	if hasUntypedOfType(subSelector) {
		elem = getElementNode(node.Selector)
	}
	ofType := elem != nil && elem.Element != ""
	if ofType {
		subSelector = withElement(subSelector, elem)
	}

	subXPath, err := t.nodeToXPath(subSelector)
	if err != nil {
		return nil, err
	}

	if strings.HasPrefix(subXPath.String(), "*/") {
		subXPath = newXPathExpr("", subXPath.element, positionsToSiblings(subXPath.getCondition(), subXPath.element), false)
	}
	if ofType {
		subXPath = newXPathExpr("", "*", subXPath.getCondition(), false)
	}

	subXPath.addNameTest()
	if cond := subXPath.getCondition(); cond != "" {
		return xpath.addCondition("not(" + cond + ")"), nil
	}
	return xpath.addCondition("0"), nil
}

func (t *translator) translateMatchingOrWhere(selector Node, arguments []*SelectorNode) (*xpathExpr, error) {
	xpath, err := t.nodeToXPath(selector)
	if err != nil {
		return nil, err
	}
	elem := getElementNode(selector)

	conditions := make([]string, 0, len(arguments))
	for _, arg := range arguments {
		cond, err := t.selectorCondition(arg, elem)
		if err != nil {
			return nil, err
		}
		if cond == "" {
			return xpath, nil
		}
		conditions = append(conditions, cond)
	}

	if len(conditions) == 0 {
		return xpath.addCondition("0"), nil
	}
	if len(conditions) == 1 {
		return xpath.addCondition(conditions[0]), nil
	}
	return xpath.addCondition("(" + strings.Join(conditions, ") or (") + ")"), nil
}

func (t *translator) selectorCondition(node Node, elem *ElementNode) (string, error) {
	if sn, ok := node.(*SelectorNode); ok {
		node = sn.Tree
	}
	if cn, ok := node.(*CombinedSelectorNode); ok {
		return t.combinedSelectorCondition(cn, elem)
	}

	ofType := elem != nil && elem.Element != "" && hasUntypedOfType(node)
	if ofType {
		node = withElement(node, elem)
	}

	xpath, err := t.nodeToXPath(node)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(xpath.String(), "*/") {
		xpath = newXPathExpr("", xpath.element, positionsToSiblings(xpath.getCondition(), xpath.element), false)
	}
	if ofType {
		xpath = newXPathExpr("", "*", xpath.getCondition(), false)
	}
	return xpath.addNameTest().getCondition(), nil
}

func (t *translator) combinedSelectorCondition(node *CombinedSelectorNode, elem *ElementNode) (string, error) {
	var steps []*CombinedSelectorNode
	var cur Node = node
	for {
		cn, ok := cur.(*CombinedSelectorNode)
		if !ok {
			break
		}
		steps = append(steps, cn)
		cur = cn.Selector
	}

	condition, err := t.selectorCondition(cur, nil)
	if err != nil {
		return "", err
	}

	conditions := make([]string, len(steps))
	for i := len(steps) - 1; i >= 0; i-- {
		var targetElem *ElementNode
		if i == 0 {
			targetElem = elem
		}
		conditions[i], err = t.selectorCondition(steps[i].SubSelector, targetElem)
		if err != nil {
			return "", err
		}
	}

	opening := make([]string, 0, len(steps))
	closing := make([]string, 0, len(steps))
	for i, step := range steps {
		predicate := i+1 < len(steps) || condition != ""
		var open, closeStr string
		switch step.Combinator {
		case ">":
			if predicate {
				open, closeStr = "parent::*[", "]"
			} else {
				open, closeStr = "parent::*", ""
			}
		case " ":
			if predicate {
				open, closeStr = "ancestor::*[", "]"
			} else {
				open, closeStr = "ancestor::*", ""
			}
		case "+":
			if predicate {
				open, closeStr = "preceding-sibling::*[1]/self::*[", "]"
			} else {
				open, closeStr = "preceding-sibling::*[1]", ""
			}
		case "~":
			if predicate {
				open, closeStr = "preceding-sibling::*[", "][1]"
			} else {
				open, closeStr = "preceding-sibling::*[1]", ""
			}
		default:
			return "", expressionError("combiner %q not supported", step.Combinator)
		}

		if conditions[i] != "" {
			open = "(" + conditions[i] + ") and (" + open
			closeStr += ")"
		}
		opening = append(opening, open)
		closing = append(closing, closeStr)
	}

	var b strings.Builder
	for _, s := range opening {
		b.WriteString(s)
	}
	b.WriteString(condition)
	for i := len(closing) - 1; i >= 0; i-- {
		b.WriteString(closing[i])
	}
	return b.String(), nil
}

func (t *translator) translateRelation(node *RelationNode) (*xpathExpr, error) {
	if len(node.Arguments) == 1 {
		arg := node.Arguments[0]
		return t.addRelativeCombination(arg.Combinator, node.Selector, arg.Selector)
	}

	conditions := make([]string, 0, len(node.Arguments))
	for _, arg := range node.Arguments {
		relXPath, err := t.addRelativeCombination(arg.Combinator, &ElementNode{}, arg.Selector)
		if err != nil {
			return nil, err
		}
		s := relXPath.String()
		// Strip leading "*[" and trailing "]"
		conditions = append(conditions, s[2:len(s)-1])
	}

	xpath, err := t.nodeToXPath(node.Selector)
	if err != nil {
		return nil, err
	}
	return xpath.addCondition("(" + strings.Join(conditions, ") or (") + ")"), nil
}

func (t *translator) addRelativeCombination(combiner string, left, right Node) (*xpathExpr, error) {
	lx, err := t.nodeToXPath(left)
	if err != nil {
		return nil, err
	}
	rx, err := t.relativeToXPath(combiner, right)
	if err != nil {
		return nil, err
	}
	return lx.addCondition(rx.String() + "[1]"), nil
}

func (t *translator) relativeToXPath(combiner string, node Node) (*xpathExpr, error) {
	if sn, ok := node.(*SelectorNode); ok {
		node = sn.Tree
	}
	if cn, ok := node.(*CombinedSelectorNode); ok {
		lx, err := t.relativeToXPath(combiner, cn.Selector)
		if err != nil {
			return nil, err
		}
		rx, err := t.nodeToXPath(cn.SubSelector)
		if err != nil {
			return nil, err
		}
		return t.combineXPath(cn.Combinator, lx, rx)
	}
	if combiner == " " && node.String() == "Pseudo[Element[*]:scope]" {
		return newXPathExpr("", "self::*", "", false), nil
	}
	rx, err := t.nodeToXPath(node)
	if err != nil {
		return nil, err
	}
	return t.combineRelativeXPath(combiner, newXPathExpr("", "", "", false), rx)
}

func hasUntypedOfType(node Node) bool {
	ofType := false
	for {
		switch n := node.(type) {
		case *FunctionNode:
			if strings.HasSuffix(n.Name, "-of-type") {
				ofType = true
			}
			node = n.Selector
		case *PseudoNode:
			if strings.HasSuffix(n.Identifier, "-of-type") {
				ofType = true
			}
			node = n.Selector
		case *ClassNode:
			node = n.Selector
		case *HashNode:
			node = n.Selector
		case *AttributeNode:
			node = n.Selector
		case *NegationNode:
			ofType = ofType || hasUntypedOfType(n.SubSelector)
			node = n.Selector
		case *MatchingNode:
			for _, arg := range n.Arguments {
				var cur Node = arg.Tree
				for {
					cn, ok := cur.(*CombinedSelectorNode)
					if !ok {
						break
					}
					cur = cn.SubSelector
				}
				ofType = ofType || hasUntypedOfType(cur)
			}
			node = n.Selector
		case *SpecificityAdjustmentNode:
			for _, arg := range n.Arguments {
				var cur Node = arg.Tree
				for {
					cn, ok := cur.(*CombinedSelectorNode)
					if !ok {
						break
					}
					cur = cn.SubSelector
				}
				ofType = ofType || hasUntypedOfType(cur)
			}
			node = n.Selector
		case *RelationNode:
			node = n.Selector
		case *ElementNode:
			return ofType && n.Element == "" && n.Namespace == ""
		default:
			return false
		}
	}
}

func getElementNode(node Node) *ElementNode {
	for {
		switch n := node.(type) {
		case *NegationNode:
			node = n.Selector
		case *FunctionNode:
			node = n.Selector
		case *PseudoNode:
			node = n.Selector
		case *ClassNode:
			node = n.Selector
		case *HashNode:
			node = n.Selector
		case *AttributeNode:
			node = n.Selector
		case *MatchingNode:
			node = n.Selector
		case *SpecificityAdjustmentNode:
			node = n.Selector
		case *RelationNode:
			node = n.Selector
		case *ElementNode:
			return n
		default:
			return nil
		}
	}
}

func withElement(node Node, elem *ElementNode) Node {
	switch n := node.(type) {
	case *FunctionNode:
		return &FunctionNode{Selector: withElement(n.Selector, elem), Name: n.Name, Arguments: n.Arguments}
	case *PseudoNode:
		return &PseudoNode{Selector: withElement(n.Selector, elem), Identifier: n.Identifier}
	case *ClassNode:
		return &ClassNode{Selector: withElement(n.Selector, elem), Name: n.Name}
	case *HashNode:
		return &HashNode{Selector: withElement(n.Selector, elem), ID: n.ID}
	case *AttributeNode:
		return &AttributeNode{Selector: withElement(n.Selector, elem), Namespace: n.Namespace, Attribute: n.Attribute, Operator: n.Operator, Value: n.Value, HasValue: n.HasValue}
	case *NegationNode:
		return &NegationNode{Selector: withElement(n.Selector, elem), SubSelector: n.SubSelector}
	case *MatchingNode:
		return &MatchingNode{Selector: withElement(n.Selector, elem), Arguments: n.Arguments}
	case *SpecificityAdjustmentNode:
		return &SpecificityAdjustmentNode{Selector: withElement(n.Selector, elem), Arguments: n.Arguments}
	case *RelationNode:
		return &RelationNode{Selector: withElement(n.Selector, elem), Arguments: n.Arguments}
	default:
		return elem
	}
}
