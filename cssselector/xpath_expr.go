// Provenance: ported from symfony/css-selector v8.2.1 (MIT), derived from
// cssselect v0.7.1 (BSD-3-Clause). See NOTICE and LICENSES/BSD-3-Clause.txt.

package cssselector

import (
	"fmt"
	"strings"
)

// XPathLiteral quotes a string as an XPath 1.0 string literal, matching
// Symfony's Translator::getXpathLiteral() and Crawler::xpathLiteral().
func XPathLiteral(s string) string {
	if !strings.Contains(s, "'") {
		return "'" + s + "'"
	}
	if !strings.Contains(s, "\"") {
		return "\"" + s + "\""
	}
	var parts []string
	rest := s
	for {
		idx := strings.IndexByte(rest, '\'')
		if idx >= 0 {
			parts = append(parts, "'"+rest[:idx]+"'", `"'`+`"`)
			rest = rest[idx+1:]
		} else {
			parts = append(parts, "'"+rest+"'")
			break
		}
	}
	return "concat(" + strings.Join(parts, ", ") + ")"
}

// xpathExpr builds an XPath expression incrementally, matching Symfony's XPath\XPathExpr.
type xpathExpr struct {
	path           string
	element        string
	condition      string
	nextConditions []string
}

func newXPathExpr(path, element, condition string, starPrefix bool) *xpathExpr {
	e := &xpathExpr{
		path:      path,
		element:   element,
		condition: condition,
	}
	if starPrefix {
		e.addStarPrefix()
	}
	return e
}

func (e *xpathExpr) addCondition(condition string) *xpathExpr {
	return e.addConditionWithOp(condition, "and")
}

func (e *xpathExpr) addConditionWithOp(condition, operator string) *xpathExpr {
	if len(e.nextConditions) > 0 || e.condition != "" {
		e.nextConditions = append(e.nextConditions, ") "+operator+" ("+condition+")")
	} else {
		e.condition = condition
	}
	return e
}

func (e *xpathExpr) getCondition() string {
	if len(e.nextConditions) == 0 {
		return e.condition
	}
	var b strings.Builder
	b.WriteString(strings.Repeat("(", len(e.nextConditions)))
	b.WriteString(e.condition)
	for _, nc := range e.nextConditions {
		b.WriteString(nc)
	}
	return b.String()
}

func (e *xpathExpr) addNameTest() *xpathExpr {
	if e.element != "*" {
		if e.path == "*/" {
			e.condition = positionsToSiblings(e.getCondition(), e.element)
			e.nextConditions = nil
		}
		if strings.Contains(e.element, ":") {
			e.addCondition("self::" + e.element)
		} else {
			e.addCondition("name() = " + XPathLiteral(e.element))
		}
		e.element = "*"
	}
	return e
}

func (e *xpathExpr) addStarPrefix() *xpathExpr {
	if e.path != "*/" {
		e.path += "*/"
	}
	return e
}

func (e *xpathExpr) join(combiner string, other *xpathExpr) *xpathExpr {
	cond := e.getCondition()
	e.path += e.element
	if cond != "" {
		e.path += "[" + cond + "]"
	}
	e.path += combiner

	if other.path != "*/" {
		e.path += other.path
	}

	e.element = other.element
	e.condition = other.condition
	e.nextConditions = append([]string(nil), other.nextConditions...)
	return e
}

func (e *xpathExpr) String() string {
	path := e.path + e.element
	cond := e.getCondition()
	if cond == "" {
		return path
	}
	return path + "[" + cond + "]"
}

// positionsToSiblings replaces top-level position() and last() expressions with
// sibling counts, matching Symfony's XPathExpr::positionsToSiblings().
func positionsToSiblings(condition, element string) string {
	first := fmt.Sprintf("not(preceding-sibling::%s[1])", element)
	last := fmt.Sprintf("not(following-sibling::%s[1])", element)

	var b strings.Builder
	b.Grow(len(condition))
	depth := 0
	n := len(condition)

	for i := 0; i < n; {
		c := condition[i]
		if c == '\'' || c == '"' {
			end := strings.IndexByte(condition[i+1:], c)
			if end < 0 {
				b.WriteString(condition[i:])
				break
			}
			b.WriteString(condition[i : i+1+end+1])
			i += 1 + end + 1
			continue
		}
		if c == '[' {
			depth++
			b.WriteByte(c)
			i++
			continue
		}
		if c == ']' {
			depth--
			b.WriteByte(c)
			i++
			continue
		}
		if depth != 0 {
			b.WriteByte(c)
			i++
			continue
		}

		rest := condition[i:]
		// Check patterns in exact priority order of Symfony's regex:
		// 1. position() = 1(?![\d-]| -)
		if strings.HasPrefix(rest, "position() = 1") && !hasTrailingDigitOrMinus(rest[len("position() = 1"):]) {
			b.WriteString(first)
			i += len("position() = 1")
			continue
		}
		// 2. position() = last() - 0(?![\d-]| -)
		if strings.HasPrefix(rest, "position() = last() - 0") && !hasTrailingDigitOrMinus(rest[len("position() = last() - 0"):]) {
			b.WriteString(last)
			i += len("position() = last() - 0")
			continue
		}
		// 3. position() = last()(?![\d-]| -)
		if strings.HasPrefix(rest, "position() = last()") && !hasTrailingDigitOrMinus(rest[len("position() = last()"):]) {
			b.WriteString(last)
			i += len("position() = last()")
			continue
		}
		// 4. last() = 1(?!\d)
		if strings.HasPrefix(rest, "last() = 1") && (len(rest) == len("last() = 1") || !isASCIIDigit(rest[len("last() = 1")])) {
			b.WriteString(first)
			b.WriteString(" and ")
			b.WriteString(last)
			i += len("last() = 1")
			continue
		}
		// 5. last() - position()
		if strings.HasPrefix(rest, "last() - position()") {
			b.WriteString(fmt.Sprintf("count(following-sibling::%s)", element))
			i += len("last() - position()")
			continue
		}
		// 6. position()
		if strings.HasPrefix(rest, "position()") {
			b.WriteString(fmt.Sprintf("(count(preceding-sibling::%s) + 1)", element))
			i += len("position()")
			continue
		}
		// 7. last()
		if strings.HasPrefix(rest, "last()") {
			b.WriteString(fmt.Sprintf("(count(preceding-sibling::%s) + count(following-sibling::%s) + 1)", element, element))
			i += len("last()")
			continue
		}

		b.WriteByte(c)
		i++
	}

	return b.String()
}

func hasTrailingDigitOrMinus(after string) bool {
	if after == "" {
		return false
	}
	if isASCIIDigit(after[0]) || after[0] == '-' {
		return true
	}
	return strings.HasPrefix(after, " -")
}
