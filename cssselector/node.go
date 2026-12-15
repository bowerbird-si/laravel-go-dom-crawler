// Provenance: ported from symfony/css-selector v8.2.1 (MIT), derived from
// cssselect v0.7.1 (BSD-3-Clause). See NOTICE and LICENSES/BSD-3-Clause.txt.

package cssselector

import (
	"fmt"
	"strings"
)

// Specificity represents the (a, b, c) specificity of a CSS selector, matching
// Symfony's Node\Specificity.
type Specificity struct {
	A int
	B int
	C int
}

const (
	specificityAFactor = 100
	specificityBFactor = 10
	specificityCFactor = 1
)

// Plus returns the sum of two specificities.
func (s Specificity) Plus(other Specificity) Specificity {
	return Specificity{A: s.A + other.A, B: s.B + other.B, C: s.C + other.C}
}

// Value returns the single integer weight (A*100 + B*10 + C).
func (s Specificity) Value() int {
	return s.A*specificityAFactor + s.B*specificityBFactor + s.C*specificityCFactor
}

// Compare returns 1 if s > other, -1 if s < other, or 0 if equal.
func (s Specificity) Compare(other Specificity) int {
	if s.A != other.A {
		if s.A > other.A {
			return 1
		}
		return -1
	}
	if s.B != other.B {
		if s.B > other.B {
			return 1
		}
		return -1
	}
	if s.C != other.C {
		if s.C > other.C {
			return 1
		}
		return -1
	}
	return 0
}

// Node is implemented by every parsed CSS selector AST node.
type Node interface {
	NodeName() string
	Specificity() Specificity
	String() string
}

// SelectorNode wraps a selector AST and an optional pseudo-element name.
type SelectorNode struct {
	Tree          Node
	PseudoElement string
}

func newSelectorNode(tree Node, pseudoElement string) *SelectorNode {
	return &SelectorNode{
		Tree:          tree,
		PseudoElement: strings.ToLower(pseudoElement),
	}
}

func (n *SelectorNode) NodeName() string { return "Selector" }

func (n *SelectorNode) Specificity() Specificity {
	c := 0
	if n.PseudoElement != "" {
		c = 1
	}
	return n.Tree.Specificity().Plus(Specificity{C: c})
}

func (n *SelectorNode) String() string {
	if n.PseudoElement != "" {
		return fmt.Sprintf("Selector[%s::%s]", n.Tree, n.PseudoElement)
	}
	return fmt.Sprintf("Selector[%s]", n.Tree)
}

// ElementNode represents an element selector with optional namespace.
type ElementNode struct {
	Namespace string
	Element   string
}

func (n *ElementNode) NodeName() string { return "Element" }

func (n *ElementNode) Specificity() Specificity {
	if n.Element != "" {
		return Specificity{C: 1}
	}
	return Specificity{}
}

func (n *ElementNode) String() string {
	el := n.Element
	if el == "" {
		el = "*"
	}
	if n.Namespace != "" {
		return fmt.Sprintf("Element[%s|%s]", n.Namespace, el)
	}
	return fmt.Sprintf("Element[%s]", el)
}

// ClassNode represents a "<selector>.<name>" node.
type ClassNode struct {
	Selector Node
	Name     string
}

func (n *ClassNode) NodeName() string { return "Class" }

func (n *ClassNode) Specificity() Specificity {
	return n.Selector.Specificity().Plus(Specificity{B: 1})
}

func (n *ClassNode) String() string {
	return fmt.Sprintf("Class[%s.%s]", n.Selector, n.Name)
}

// HashNode represents a "<selector>#<id>" node.
type HashNode struct {
	Selector Node
	ID       string
}

func (n *HashNode) NodeName() string { return "Hash" }

func (n *HashNode) Specificity() Specificity {
	return n.Selector.Specificity().Plus(Specificity{A: 1})
}

func (n *HashNode) String() string {
	return fmt.Sprintf("Hash[%s#%s]", n.Selector, n.ID)
}

// AttributeNode represents a "<selector>[<attr> <op> '<val>']" node.
type AttributeNode struct {
	Selector  Node
	Namespace string
	Attribute string
	Operator  string
	Value     string
	HasValue  bool
}

func (n *AttributeNode) NodeName() string { return "Attribute" }

func (n *AttributeNode) Specificity() Specificity {
	return n.Selector.Specificity().Plus(Specificity{B: 1})
}

func (n *AttributeNode) String() string {
	attr := n.Attribute
	if n.Namespace != "" {
		attr = n.Namespace + "|" + attr
	}
	if n.Operator == "exists" {
		return fmt.Sprintf("Attribute[%s[%s]]", n.Selector, attr)
	}
	return fmt.Sprintf("Attribute[%s[%s %s '%s']]", n.Selector, attr, n.Operator, n.Value)
}

// PseudoNode represents a "<selector>:<identifier>" node.
type PseudoNode struct {
	Selector   Node
	Identifier string
}

func newPseudoNode(selector Node, identifier string) *PseudoNode {
	return &PseudoNode{
		Selector:   selector,
		Identifier: strings.ToLower(identifier),
	}
}

func (n *PseudoNode) NodeName() string { return "Pseudo" }

func (n *PseudoNode) Specificity() Specificity {
	return n.Selector.Specificity().Plus(Specificity{B: 1})
}

func (n *PseudoNode) String() string {
	return fmt.Sprintf("Pseudo[%s:%s]", n.Selector, n.Identifier)
}

// FunctionNode represents a "<selector>:<name>(<arguments>)" node.
type FunctionNode struct {
	Selector  Node
	Name      string
	Arguments []Token
}

func newFunctionNode(selector Node, name string, args []Token) *FunctionNode {
	return &FunctionNode{
		Selector:  selector,
		Name:      strings.ToLower(name),
		Arguments: args,
	}
}

func (n *FunctionNode) NodeName() string { return "Function" }

func (n *FunctionNode) Specificity() Specificity {
	return n.Selector.Specificity().Plus(Specificity{B: 1})
}

func (n *FunctionNode) String() string {
	if len(n.Arguments) == 0 {
		return fmt.Sprintf("Function[%s:%s()]", n.Selector, n.Name)
	}
	parts := make([]string, len(n.Arguments))
	for i, tok := range n.Arguments {
		parts[i] = "'" + tok.Value + "'"
	}
	return fmt.Sprintf("Function[%s:%s([%s])]", n.Selector, n.Name, strings.Join(parts, ", "))
}

// NegationNode represents a "<selector>:not(<subSelector>)" node.
type NegationNode struct {
	Selector    Node
	SubSelector Node
}

func (n *NegationNode) NodeName() string { return "Negation" }

func (n *NegationNode) Specificity() Specificity {
	return n.Selector.Specificity().Plus(n.SubSelector.Specificity())
}

func (n *NegationNode) String() string {
	return fmt.Sprintf("Negation[%s:not(%s)]", n.Selector, n.SubSelector)
}

// MatchingNode represents a "<selector>:is(<arguments>)" node.
type MatchingNode struct {
	Selector  Node
	Arguments []*SelectorNode
}

func (n *MatchingNode) NodeName() string { return "Matching" }

func (n *MatchingNode) Specificity() Specificity {
	var best Specificity
	for _, arg := range n.Arguments {
		s := arg.Specificity()
		if s.Compare(best) == 1 {
			best = s
		}
	}
	return n.Selector.Specificity().Plus(best)
}

func (n *MatchingNode) String() string {
	parts := make([]string, len(n.Arguments))
	for i, arg := range n.Arguments {
		parts[i] = strings.TrimLeft(arg.String(), "*")
	}
	return fmt.Sprintf("Matching[%s:is(%s)]", n.Selector, strings.Join(parts, ", "))
}

// SpecificityAdjustmentNode represents a "<selector>:where(<arguments>)" node.
type SpecificityAdjustmentNode struct {
	Selector  Node
	Arguments []*SelectorNode
}

func (n *SpecificityAdjustmentNode) NodeName() string { return "SpecificityAdjustment" }

func (n *SpecificityAdjustmentNode) Specificity() Specificity {
	return n.Selector.Specificity()
}

func (n *SpecificityAdjustmentNode) String() string {
	parts := make([]string, len(n.Arguments))
	for i, arg := range n.Arguments {
		parts[i] = strings.TrimLeft(arg.String(), "*")
	}
	return fmt.Sprintf("SpecificityAdjustment[%s:where(%s)]", n.Selector, strings.Join(parts, ", "))
}

// RelativeSelector holds one combinator + selector pair inside :has().
type RelativeSelector struct {
	Combinator string
	Selector   *SelectorNode
}

// RelationNode represents a "<selector>:has(<relativeSelectors>)" node.
type RelationNode struct {
	Selector  Node
	Arguments []RelativeSelector
}

func (n *RelationNode) NodeName() string { return "Relation" }

func (n *RelationNode) Specificity() Specificity {
	var best Specificity
	for _, arg := range n.Arguments {
		s := arg.Selector.Specificity()
		if s.Compare(best) == 1 {
			best = s
		}
	}
	return n.Selector.Specificity().Plus(best)
}

func (n *RelationNode) String() string {
	parts := make([]string, len(n.Arguments))
	for i, arg := range n.Arguments {
		if arg.Combinator == " " {
			parts[i] = arg.Selector.String()
		} else {
			parts[i] = arg.Combinator + " " + arg.Selector.String()
		}
	}
	return fmt.Sprintf("Relation[%s:has(%s)]", n.Selector, strings.Join(parts, ", "))
}

// CombinedSelectorNode represents "<selector> <combinator> <subSelector>".
type CombinedSelectorNode struct {
	Selector    Node
	Combinator  string
	SubSelector Node
}

func (n *CombinedSelectorNode) NodeName() string { return "CombinedSelector" }

func (n *CombinedSelectorNode) Specificity() Specificity {
	return n.Selector.Specificity().Plus(n.SubSelector.Specificity())
}

func (n *CombinedSelectorNode) String() string {
	comb := n.Combinator
	if comb == " " {
		comb = "<followed>"
	}
	return fmt.Sprintf("CombinedSelector[%s %s %s]", n.Selector, comb, n.SubSelector)
}
