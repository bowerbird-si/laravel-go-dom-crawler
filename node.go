// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT). See NOTICE.

package domcrawler

import (
	"strings"
)

// NodeType identifies the kind of DOM node.
type NodeType int

const (
	// DocumentNode represents the root document container.
	DocumentNode NodeType = iota + 1
	// ElementNode represents an HTML or XML element.
	ElementNode
	// TextNode represents character data text.
	TextNode
	// CDATASectionNode represents an XML CDATA section.
	CDATASectionNode
	// CommentNode represents an HTML or XML comment.
	CommentNode
	// ProcessingInstructionNode represents an XML processing instruction.
	ProcessingInstructionNode
)

// Attr represents an attribute on an [ElementNode].
type Attr struct {
	// Name is the qualified attribute name (for example "href" or "xml:lang").
	Name string
	// Prefix is the namespace prefix if present (for example "xml").
	Prefix string
	// LocalName is the attribute name without namespace prefix.
	LocalName string
	// NamespaceURI is the resolved namespace URI, or empty for unnamespaced attributes.
	NamespaceURI string
	// Value is the attribute value.
	Value string
}

// Document represents a parsed HTML or XML document tree.
type Document struct {
	// Root is the DocumentNode root.
	Root *Node
	// DocumentElement is the top-level ElementNode, or nil for an empty document.
	DocumentElement *Node
	// IsHTML reports whether this document was parsed as HTML (true) or XML (false).
	IsHTML bool
	// Encoding records the document's resolved character encoding.
	Encoding string

	ids       map[string]*Node
	nextOrder int
}

// GetElementByID returns the first element with the given id attribute, or nil.
func (d *Document) GetElementByID(id string) *Node {
	if d == nil || id == "" {
		return nil
	}
	if d.ids != nil {
		if n, ok := d.ids[id]; ok {
			return n
		}
	}
	return nil
}

// CreateElement creates a detached ElementNode owned by d.
func (d *Document) CreateElement(name string) *Node {
	prefix, local := splitQName(name)
	return &Node{
		OwnerDocument: d,
		Type:          ElementNode,
		Name:          name,
		Prefix:        prefix,
		LocalName:     local,
	}
}

func (d *Document) assignOrder() {
	if d == nil || d.Root == nil {
		return
	}
	d.nextOrder = 0
	d.ids = make(map[string]*Node)
	// Iterative pre-order walk so deeply nested documents never overflow the stack.
	stack := []*Node{d.Root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		d.nextOrder++
		n.docOrder = d.nextOrder
		if n.Type == ElementNode {
			for _, a := range n.Attrs {
				if (a.Name == "id" || a.Name == "xml:id") && a.Value != "" {
					if _, exists := d.ids[a.Value]; !exists {
						d.ids[a.Value] = n
					}
				}
			}
		}
		// Push children in reverse so FirstChild is visited first.
		for c := n.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, c)
		}
	}
}

// Node represents a node in an HTML or XML DOM tree.
type Node struct {
	OwnerDocument *Document
	Type          NodeType
	Name          string
	Prefix        string
	LocalName     string
	NamespaceURI  string
	Data          string
	Attrs         []Attr

	Parent      *Node
	FirstChild  *Node
	LastChild   *Node
	PrevSibling *Node
	NextSibling *Node

	docOrder int
}

// AppendChild appends child to n and updates sibling/parent pointers.
func (n *Node) AppendChild(child *Node) {
	child.Parent = n
	child.PrevSibling = n.LastChild
	child.NextSibling = nil
	if n.LastChild != nil {
		n.LastChild.NextSibling = child
	} else {
		n.FirstChild = child
	}
	n.LastChild = child
}

// NodeName returns the DOM nodeName ("#document", "#text", "#comment",
// "#cdata-section", the PI target, or the element tag name).
func (n *Node) NodeName() string {
	switch n.Type {
	case DocumentNode:
		return "#document"
	case TextNode:
		return "#text"
	case CommentNode:
		return "#comment"
	case CDATASectionNode:
		return "#cdata-section"
	default:
		return n.Name
	}
}

// NodeValue returns the node's text value (for elements and documents, the
// concatenated text content of all descendant text and CDATA nodes, matching
// PHP's DOMNode::$nodeValue / $textContent).
func (n *Node) NodeValue() string {
	switch n.Type {
	case TextNode, CDATASectionNode, CommentNode, ProcessingInstructionNode:
		return n.Data
	case DocumentNode, ElementNode:
		return n.TextContent()
	default:
		return ""
	}
}

// TextContent returns the concatenated text of all descendant text and CDATA
// nodes in document order.
func (n *Node) TextContent() string {
	switch n.Type {
	case TextNode, CDATASectionNode:
		return n.Data
	case CommentNode, ProcessingInstructionNode:
		return n.Data
	}
	var b strings.Builder
	stack := []*Node{}
	for c := n.LastChild; c != nil; c = c.PrevSibling {
		stack = append(stack, c)
	}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		switch cur.Type {
		case TextNode, CDATASectionNode:
			b.WriteString(cur.Data)
		case ElementNode:
			for c := cur.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, c)
			}
		}
	}
	return b.String()
}

// HasAttribute reports whether an element has the named attribute.
func (n *Node) HasAttribute(name string) bool {
	if n == nil || n.Type != ElementNode {
		return false
	}
	for _, a := range n.Attrs {
		if a.Name == name {
			return true
		}
	}
	return false
}

// GetAttribute returns the value of the named attribute, or "" if absent.
func (n *Node) GetAttribute(name string) string {
	if n == nil || n.Type != ElementNode {
		return ""
	}
	for _, a := range n.Attrs {
		if a.Name == name {
			return a.Value
		}
	}
	return ""
}

// SetAttribute sets or replaces the named attribute on an element.
func (n *Node) SetAttribute(name, value string) {
	if n == nil || n.Type != ElementNode {
		return
	}
	for i := range n.Attrs {
		if n.Attrs[i].Name == name {
			n.Attrs[i].Value = value
			if (name == "id" || name == "xml:id") && n.OwnerDocument != nil {
				if n.OwnerDocument.ids == nil {
					n.OwnerDocument.ids = make(map[string]*Node)
				}
				if value != "" {
					n.OwnerDocument.ids[value] = n
				}
			}
			return
		}
	}
	prefix, local := splitQName(name)
	n.Attrs = append(n.Attrs, Attr{
		Name:      name,
		Prefix:    prefix,
		LocalName: local,
		Value:     value,
	})
	if (name == "id" || name == "xml:id") && n.OwnerDocument != nil && value != "" {
		if n.OwnerDocument.ids == nil {
			n.OwnerDocument.ids = make(map[string]*Node)
		}
		if _, exists := n.OwnerDocument.ids[value]; !exists {
			n.OwnerDocument.ids[value] = n
		}
	}
}

// LookupNamespaceURI resolves prefix in the scope of n and its ancestors,
// matching DOMNode::lookupNamespaceURI().
func (n *Node) LookupNamespaceURI(prefix string) (string, bool) {
	if prefix == "xml" {
		return xmlNamespaceURI, true
	}
	cur := n
	if cur != nil && cur.Type == DocumentNode {
		cur = cur.OwnerDocument.DocumentElement
	}
	declName := "xmlns"
	if prefix != "" {
		declName = "xmlns:" + prefix
	}
	for cur != nil {
		if cur.Type == ElementNode {
			for _, a := range cur.Attrs {
				if a.Name == declName {
					if a.Value == "" {
						return "", false
					}
					return a.Value, true
				}
			}
			if cur.Prefix == prefix && cur.NamespaceURI != "" {
				return cur.NamespaceURI, true
			}
		}
		cur = cur.Parent
	}
	return "", false
}

// IsSameNode reports whether n and other point to the same DOM node.
func (n *Node) IsSameNode(other *Node) bool {
	return n != nil && n == other
}

// ChildNodes returns a slice of direct child nodes in document order.
func (n *Node) ChildNodes() []*Node {
	var children []*Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		children = append(children, c)
	}
	return children
}

// InnerHTML serializes the node's children as HTML, matching PHP's
// Crawler::html() (looping $owner->saveHTML($child)).
func (n *Node) InnerHTML() string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		serializeHTML(&b, c)
	}
	return b.String()
}

// OuterHTML serializes the node itself as HTML, matching PHP's
// Crawler::outerHtml() ($owner->saveHTML($node)).
func (n *Node) OuterHTML() string {
	var b strings.Builder
	serializeHTML(&b, n)
	return b.String()
}

var htmlVoidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

var htmlRawTextElements = map[string]bool{
	"script": true, "style": true,
}

// serializeHTML serializes a node in the style of libxml2's DOMDocument::saveHTML().
func serializeHTML(b *strings.Builder, root *Node) {
	type frame struct {
		node    *Node
		closing bool
	}
	stack := []frame{{node: root}}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := f.node

		if f.closing {
			b.WriteString("</")
			b.WriteString(n.Name)
			b.WriteByte('>')
			continue
		}

		switch n.Type {
		case DocumentNode:
			for c := n.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, frame{node: c})
			}
		case TextNode:
			if n.Parent != nil && n.Parent.Type == ElementNode && htmlRawTextElements[strings.ToLower(n.Parent.Name)] {
				b.WriteString(n.Data)
			} else {
				writeEscapedHTMLText(b, n.Data)
			}
		case CDATASectionNode:
			b.WriteString("<![CDATA[")
			b.WriteString(n.Data)
			b.WriteString("]]>")
		case CommentNode:
			b.WriteString("<!--")
			b.WriteString(n.Data)
			b.WriteString("-->")
		case ProcessingInstructionNode:
			b.WriteString("<?")
			b.WriteString(n.Name)
			if n.Data != "" {
				b.WriteByte(' ')
				b.WriteString(n.Data)
			}
			b.WriteString("?>")
		case ElementNode:
			b.WriteByte('<')
			b.WriteString(n.Name)
			for _, a := range n.Attrs {
				b.WriteByte(' ')
				b.WriteString(a.Name)
				b.WriteString(`="`)
				writeEscapedHTMLAttr(b, a.Value)
				b.WriteByte('"')
			}
			b.WriteByte('>')
			isVoid := htmlVoidElements[strings.ToLower(n.Name)] && n.FirstChild == nil
			if isVoid {
				continue
			}
			stack = append(stack, frame{node: n, closing: true})
			for c := n.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, frame{node: c})
			}
		}
	}
}

func writeEscapedHTMLText(b *strings.Builder, s string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteByte(s[i])
		}
	}
}

func writeEscapedHTMLAttr(b *strings.Builder, s string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '"':
			b.WriteString("&quot;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteByte(s[i])
		}
	}
}

func splitQName(name string) (prefix, local string) {
	if idx := strings.IndexByte(name, ':'); idx >= 0 {
		return name[:idx], name[idx+1:]
	}
	return "", name
}
