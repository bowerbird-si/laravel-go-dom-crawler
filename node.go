// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT); the document it reads is laid out as
// the DOMDocument Symfony copies HTML into. See NOTICE.

package domcrawler

import (
	"strings"
	"unicode"
	"unicode/utf8"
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

// xmlNamespaceURI is the namespace of the `xml` prefix, which an XML document and
// `DOMDocument::setAttribute()` bind without a declaration.
const xmlNamespaceURI = "http://www.w3.org/XML/1998/namespace"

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

// NsDecl is a namespace declaration an element writes: `xmlns="URI"`, where Prefix is empty, or
// `xmlns:prefix="URI"`. In an XML document only `xmlns` and `xmlns:prefix` declare one; in an HTML
// document a default `xmlns` is a declaration and `xmlns:prefix` an ordinary attribute, as PHP's
// `DOMDocument` keeps them.
type NsDecl struct {
	// Prefix is the prefix the declaration binds, or empty for the default namespace.
	Prefix string
	// URI is the namespace URI.
	URI string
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

	// ids holds the first element of each `id` attribute value, and xmlIDs the first of each
	// `xml:id`.
	ids    map[string]*Node
	xmlIDs map[string]*Node
	// numericCharRefs makes the serializer write characters beyond ASCII as `&#xHH;`: libxml2
	// does so for an XML document whose declaration names no encoding.
	numericCharRefs bool
	// firstLegends holds the first `legend` element of each element that has one, as the tree
	// is linked and unlinked: where the `disabled` of a fieldset ends.
	firstLegends map[*Node]*Node
	limits       Limits
}

// Limits returns the safety limits this document was parsed under.
func (d *Document) Limits() Limits { return d.limits }

// GetElementByID returns the first element in document order whose `id` attribute is id, as PHP's
// `DOMDocument::getElementById()` finds one in a document Symfony copied, or nil.
func (d *Document) GetElementByID(id string) *Node {
	if d == nil || id == "" {
		return nil
	}
	return d.ids[id]
}

// getElementByXmlID returns the first element in document order whose `xml:id` attribute is id:
// the only attribute libxml2 treats as an ID in a document without a DTD, so the only one XPath's
// `id()` finds there.
func (d *Document) getElementByXmlID(id string) *Node {
	if d == nil || id == "" {
		return nil
	}
	return d.xmlIDs[id]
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

// collectIDs fills the id tables: the first element in document order for each value. An empty
// value matches nothing.
func (d *Document) collectIDs() {
	d.ids = nil
	d.xmlIDs = nil
	if d.Root == nil {
		return
	}
	stack := []*Node{d.Root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n.Type == ElementNode {
			for i := range n.Attrs {
				if value := n.Attrs[i].Value; value != "" {
					switch n.Attrs[i].Name {
					case "id":
						if d.ids == nil {
							d.ids = map[string]*Node{}
						}
						if _, seen := d.ids[value]; !seen {
							d.ids[value] = n
						}
					case "xml:id":
						if d.xmlIDs == nil {
							d.xmlIDs = map[string]*Node{}
						}
						if _, seen := d.xmlIDs[value]; !seen {
							d.xmlIDs[value] = n
						}
					}
				}
			}
		}
		for c := n.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, c)
		}
	}
}

// finalize sets DocumentElement to the first element child of Root and numbers the nodes in
// document order. It fails when a node lies deeper than the document's nesting limit.
func (d *Document) finalize() error {
	d.DocumentElement = nil
	if d.Root != nil {
		for c := d.Root.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == ElementNode {
				d.DocumentElement = c
				break
			}
		}
	}
	d.collectIDs()
	order := 0
	type frame struct {
		node  *Node
		depth int
	}
	var stack []frame
	if d.Root != nil {
		stack = append(stack, frame{d.Root, 0})
	}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.depth > d.limits.MaxNestingDepth {
			return limitExceeded("max_nesting_depth", d.limits.MaxNestingDepth)
		}
		order++
		f.node.docOrder = order
		for c := f.node.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, frame{c, f.depth + 1})
		}
	}
	return nil
}

// Node represents a node in an HTML or XML DOM tree.
type Node struct {
	OwnerDocument *Document
	Type          NodeType
	// Name is the qualified tag name of an element, or the target of a processing instruction.
	Name string
	// Prefix is the namespace prefix of an element's name, or empty.
	Prefix string
	// LocalName is the tag name without its prefix.
	LocalName string
	// NamespaceURI is the namespace URI of an element, or empty when it has none.
	NamespaceURI string
	// Data is the text of a text, CDATA or comment node, or the data of a processing instruction.
	Data string
	// Attrs holds the attributes in document order: namespace declarations are not among them.
	Attrs []Attr
	// NsDecls holds the namespace declarations the element writes, in the order of its start tag.
	NsDecls []NsDecl

	// unbound holds the prefixes the element declares with no URI, `xmlns:p=""`: the XML reader
	// takes those for a namespace of no name, which binds the prefix here and below it.
	unbound []string
	// declaredURIs is what the element declares for each of its prefixes when it declares many:
	// the URI, an empty one for a prefix bound to no namespace.
	declaredURIs map[string]string

	Parent      *Node
	FirstChild  *Node
	LastChild   *Node
	PrevSibling *Node
	NextSibling *Node

	docOrder int
}

// AppendChild appends child to n, detaching it from its parent first, and updates the sibling
// pointers.
func (n *Node) AppendChild(child *Node) {
	if child.Parent != nil {
		child.Parent.removeChild(child)
	}
	child.Parent = n
	child.PrevSibling = n.LastChild
	child.NextSibling = nil
	if n.LastChild != nil {
		n.LastChild.NextSibling = child
	} else {
		n.FirstChild = child
	}
	n.LastChild = child
	if child.Type == ElementNode && child.Name == "legend" {
		n.noteLegend(child)
	}
}

func (n *Node) removeChild(child *Node) {
	if child.PrevSibling != nil {
		child.PrevSibling.NextSibling = child.NextSibling
	} else {
		n.FirstChild = child.NextSibling
	}
	if child.NextSibling != nil {
		child.NextSibling.PrevSibling = child.PrevSibling
	} else {
		n.LastChild = child.PrevSibling
	}
	child.Parent = nil
	child.PrevSibling = nil
	child.NextSibling = nil
	if child.Type == ElementNode && child.Name == "legend" {
		n.forgetLegend(child)
	}
}

// detach takes n out of its parent's list of children, if it has one.
func (n *Node) detach() {
	if n.Parent != nil {
		n.Parent.removeChild(n)
	}
}

// ChildNodes returns the direct child nodes in document order.
func (n *Node) ChildNodes() []*Node {
	var children []*Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		children = append(children, c)
	}
	return children
}

// IsSameNode reports whether n and other are the same DOM node.
func (n *Node) IsSameNode(other *Node) bool {
	return n != nil && n == other
}

// NodeName returns the DOM nodeName: "#document", "#text", "#comment", "#cdata-section", the
// processing instruction's target, or the element's tag name.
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

// phpNodeType is the class PHP's `get_debug_type()` reports for n.
func (n *Node) phpNodeType() string {
	switch n.Type {
	case DocumentNode:
		return "DOMDocument"
	case ElementNode:
		return "DOMElement"
	case TextNode:
		return "DOMText"
	case CDATASectionNode:
		return "DOMCdataSection"
	case CommentNode:
		return "DOMComment"
	case ProcessingInstructionNode:
		return "DOMProcessingInstruction"
	default:
		return "null"
	}
}

// NodeValue returns the node's text value: the data of a text, CDATA, comment or processing
// instruction node, and for an element or the document the text of all its descendants, as PHP's
// `DOMNode::$nodeValue` and `$textContent`.
func (n *Node) NodeValue() string {
	return n.TextContent()
}

// TextContent returns the text of a text, CDATA or comment node, and for an element or the
// document the concatenated text of all descendant text and CDATA nodes in document order.
func (n *Node) TextContent() string {
	switch n.Type {
	case TextNode, CDATASectionNode, CommentNode:
		return n.Data
	case ProcessingInstructionNode:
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
		case ElementNode, DocumentNode:
			for c := cur.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, c)
			}
		}
	}
	return b.String()
}

// HasAttribute reports whether an element has the named attribute.
//
// As PHP's `DOMElement::hasAttribute()`, it answers for a namespace declaration too: `xmlns` is
// the default namespace declared on the element, and `xmlns:prefix` the one under that prefix.
func (n *Node) HasAttribute(name string) bool {
	_, ok := n.attr(name)
	return ok
}

// GetAttribute returns the value of the named attribute, or "" when the element has none.
//
// As PHP's `DOMElement::getAttribute()`, it answers for a namespace declaration too: `xmlns`
// gives the URI of a default namespace declared on the element, and `xmlns:prefix` the URI
// declared under that prefix. The XPath attribute axis does not see declarations; in an HTML
// document `xmlns:prefix` is an ordinary attribute there.
func (n *Node) GetAttribute(name string) string {
	value, _ := n.attr(name)
	return value
}

// attr is the value PHP's `DOMElement::getAttribute()` gives for name.
func (n *Node) attr(name string) (string, bool) {
	if n == nil || n.Type != ElementNode {
		return "", false
	}
	if name == "xmlns" || strings.HasPrefix(name, "xmlns:") {
		prefix := strings.TrimPrefix(name, "xmlns")
		prefix = strings.TrimPrefix(prefix, ":")
		for i := range n.NsDecls {
			if n.NsDecls[i].Prefix == prefix {
				return n.NsDecls[i].URI, true
			}
		}
		return "", false
	}
	for i := range n.Attrs {
		if n.Attrs[i].Name == name {
			return n.Attrs[i].Value, true
		}
	}
	return "", false
}

// SetAttribute sets the value of the named attribute, adding it at the end when the element has
// none, as PHP's `DOMElement::setAttribute()`: the name `xmlns` declares the default namespace
// instead of setting an attribute, and a name that starts with `xml:` gives an attribute of the
// XML namespace.
func (n *Node) SetAttribute(name, value string) {
	if n == nil || n.Type != ElementNode {
		return
	}
	if name == "xmlns" {
		for i := len(n.NsDecls) - 1; i >= 0; i-- {
			if n.NsDecls[i].Prefix == "" {
				n.NsDecls[i].URI = value
				return
			}
		}
		n.NsDecls = append(n.NsDecls, NsDecl{URI: value})
		return
	}
	copied := copyHTMLAttr(name, value)
	for i := range n.Attrs {
		if n.Attrs[i].Name == name {
			n.Attrs[i].Value = value
			n.rememberID(name, value)
			return
		}
	}
	n.Attrs = append(n.Attrs, copied)
	n.rememberID(name, value)
}

// rememberID keeps the id tables of the document current for an attribute that was just set.
func (n *Node) rememberID(name, value string) {
	doc := n.OwnerDocument
	if doc == nil || value == "" {
		return
	}
	table := &doc.ids
	if name == "xml:id" {
		table = &doc.xmlIDs
	}
	if *table == nil {
		*table = map[string]*Node{}
	}
	if _, seen := (*table)[value]; !seen {
		(*table)[value] = n
	}
}

// LookupNamespaceURI returns the namespace URI in scope for prefix on n or its ancestors, as
// PHP's `DOMNode::lookupNamespaceURI()`. A declaration with an empty URI binds nothing.
func (n *Node) LookupNamespaceURI(prefix string) (string, bool) {
	for cur := n; cur != nil; cur = cur.Parent {
		if cur.Type != ElementNode {
			continue
		}
		if uri, declared := cur.ownDeclaration(prefix); declared && uri != "" {
			return uri, true
		}
		if cur.Prefix == prefix && cur.NamespaceURI != "" {
			return cur.NamespaceURI, true
		}
	}
	return "", false
}

// namespacesInScope lists the namespaces in scope on n as libxml2's `xmlGetNsList()` lists them
// for the XPath `namespace` axis: the prefix (empty for the default namespace) and its URI.
//
// The `xml` prefix comes first; then what the ancestors declare, from the outermost in, and the
// element itself last, each one's declarations from the last to the first. A declaration that
// takes the place of an earlier one for its prefix moves to the end.
func (n *Node) namespacesInScope() []NsDecl {
	var chain []*Node
	for cur := n; cur != nil; cur = cur.Parent {
		chain = append(chain, cur)
	}
	// found holds the last declaration of each prefix, by that prefix's first declaration, and
	// last where among the declarations it stands: the list is by that, as moving a declaration
	// to the end leaves it.
	places := map[string]int{}
	var found []NsDecl
	var last []int
	count := 0
	for i := len(chain) - 1; i >= 0; i-- {
		declarations := chain[i].NsDecls
		for j := len(declarations) - 1; j >= 0; j-- {
			decl := declarations[j]
			if decl.Prefix == "xml" {
				continue
			}
			if at, seen := places[decl.Prefix]; seen {
				found[at], last[at] = decl, count
			} else {
				places[decl.Prefix] = len(found)
				found = append(found, decl)
				last = append(last, count)
			}
			count++
		}
	}
	list := make([]NsDecl, 0, count+1)
	list = append(list, NsDecl{Prefix: "xml", URI: xmlNamespaceURI})
	byLast := make([]int, count)
	for index := range byLast {
		byLast[index] = -1
	}
	for at, place := range last {
		byLast[place] = at
	}
	for _, at := range byLast {
		if at >= 0 {
			list = append(list, found[at])
		}
	}
	return list
}

// discoverNamespace returns the namespace URI of prefix anywhere in the document, as PHP's
// `Crawler::discoverNamespace()`: the last declaration in document order wins, and one with an
// empty URI counts as none.
func (d *Document) discoverNamespace(prefix, defaultPrefix string) (string, bool) {
	wantDefault := prefix == defaultPrefix
	if d == nil || d.DocumentElement == nil {
		return "", false
	}
	found := ""
	hasFound := false
	stack := []*Node{d.DocumentElement}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n.Type == ElementNode {
			for i := range n.NsDecls {
				decl := n.NsDecls[i]
				if (wantDefault && decl.Prefix == "") || (!wantDefault && decl.Prefix == prefix) {
					found, hasFound = decl.URI, decl.URI != ""
				}
			}
		}
		for c := n.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, c)
		}
	}
	return found, hasFound
}

// InnerHTML returns the node's children as HTML, as PHP's `Crawler::html()` writes them
// (`DOMDocument::saveHTML()` of each child).
func (n *Node) InnerHTML() string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		n.serialize(c, &b)
	}
	return b.String()
}

// OuterHTML returns the node itself as HTML, as PHP's `Crawler::outerHtml()` writes it
// (`DOMDocument::saveHTML()` of the node).
func (n *Node) OuterHTML() string {
	var b strings.Builder
	n.serialize(n, &b)
	return b.String()
}

func (n *Node) numericCharRefs() bool {
	return n.OwnerDocument != nil && n.OwnerDocument.numericCharRefs
}

func (n *Node) isHTMLDocument() bool {
	return n.OwnerDocument != nil && n.OwnerDocument.IsHTML
}

// serialize writes start as libxml2's `htmlNodeDumpFormatOutput()` writes it for
// `DOMDocument::saveHTML()`.
func (n *Node) serialize(start *Node, out *strings.Builder) {
	type action struct {
		node  *Node
		close string
	}
	stack := []action{{node: start}}
	for len(stack) > 0 {
		a := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if a.close != "" {
			out.WriteString("</")
			out.WriteString(a.close)
			out.WriteByte('>')
			continue
		}
		switch a.node.Type {
		case DocumentNode:
			for c := a.node.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, action{node: c})
			}
		case TextNode:
			// The text of a script or style element is written as it is.
			if parent := a.node.Parent; parent != nil && parent.Type == ElementNode &&
				(asciiEqualFoldString(parent.Name, "script") || asciiEqualFoldString(parent.Name, "style")) {
				out.WriteString(a.node.Data)
			} else {
				escapeText(a.node.Data, a.node.numericCharRefs(), out)
			}
		case CDATASectionNode:
			out.WriteString(a.node.Data)
		case CommentNode:
			out.WriteString("<!--")
			out.WriteString(a.node.Data)
			out.WriteString("-->")
		case ProcessingInstructionNode:
			out.WriteString("<?")
			out.WriteString(a.node.Name)
			if a.node.Data != "" {
				out.WriteByte(' ')
				out.WriteString(a.node.Data)
			}
			out.WriteByte('>')
		case ElementNode:
			el := a.node
			out.WriteByte('<')
			out.WriteString(el.Name)
			for _, decl := range el.NsDecls {
				out.WriteString(" xmlns")
				if decl.Prefix != "" {
					out.WriteByte(':')
					out.WriteString(decl.Prefix)
				}
				writeQuoted(decl.URI, el.isHTMLDocument(), out)
			}
			for i := range el.Attrs {
				attr := &el.Attrs[i]
				out.WriteByte(' ')
				out.WriteString(attr.Name)
				if isBooleanAttribute(attr.Name) {
					continue
				}
				writeAttributeValue(attr.Value, isURLAttribute(attr.Name, el.Name), el.numericCharRefs(), out)
			}
			out.WriteByte('>')
			// A void element has no end tag, and an empty `li` loses its own.
			hasEndTag := !isVoidElement(el.Name) &&
				!(el.FirstChild == nil && asciiEqualFoldString(el.Name, "li"))
			if hasEndTag {
				stack = append(stack, action{close: el.Name})
			}
			for c := el.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, action{node: c})
			}
		}
	}
}

// attributeHTML is the HTML of an attribute node, as `Crawler::html()` shows it: its value,
// escaped as text.
func attributeHTML(owner *Node, index int) string {
	var out strings.Builder
	if index >= 0 && index < len(owner.Attrs) {
		escapeText(owner.Attrs[index].Value, owner.numericCharRefs(), &out)
	}
	return out.String()
}

// attributeOuterHTML is the outer HTML of an attribute node, as `Crawler::outerHtml()` shows it:
// a space, the qualified name and the quoted value.
func attributeOuterHTML(owner *Node, index int) string {
	if index < 0 || index >= len(owner.Attrs) {
		return ""
	}
	attr := &owner.Attrs[index]
	var out strings.Builder
	out.WriteByte(' ')
	out.WriteString(attr.Name)
	if !isBooleanAttribute(attr.Name) {
		writeAttributeValue(attr.Value, isURLAttribute(attr.Name, owner.Name), owner.numericCharRefs(), &out)
	}
	return out.String()
}

// normalizeWhitespace normalizes HTML5 ASCII whitespace (` `, newline, return, tab and form
// feed), leaving other whitespace untouched, as PHP's `Crawler::normalizeWhitespace()`.
func normalizeWhitespace(input string) string {
	trimmed := strings.Trim(input, " \n\r\t\f")
	var out strings.Builder
	out.Grow(len(trimmed))
	inSpace := false
	for _, ch := range trimmed {
		if ch == ' ' || ch == '\n' || ch == '\r' || ch == '\t' || ch == '\f' {
			if !inSpace {
				out.WriteByte(' ')
				inSpace = true
			}
		} else {
			out.WriteRune(ch)
			inSpace = false
		}
	}
	return out.String()
}

// voidElements are the element names libxml2's HTML 4.0 table declares without an end tag.
var voidElements = map[string]bool{
	"area": true, "base": true, "basefont": true, "br": true, "col": true, "frame": true,
	"hr": true, "img": true, "input": true, "isindex": true, "link": true, "meta": true,
	"param": true,
}

// booleanAttributes are the attribute names `htmlIsBooleanAttr()` knows: libxml2 writes them
// without a value.
var booleanAttributes = map[string]bool{
	"checked": true, "compact": true, "declare": true, "defer": true, "disabled": true,
	"ismap": true, "multiple": true, "nohref": true, "noresize": true, "noshade": true,
	"nowrap": true, "readonly": true, "selected": true,
}

func isVoidElement(name string) bool {
	return voidElements[asciiLowercase(name)]
}

func isBooleanAttribute(name string) bool {
	return booleanAttributes[asciiLowercase(name)]
}

// isURLAttribute tells whether libxml2 percent-escapes the value of this attribute of element as
// a URI: that of `href`, `src` and `action`, and the `name` of an `a` element.
func isURLAttribute(name, element string) bool {
	if lower := asciiLowercase(name); lower == "href" || lower == "src" || lower == "action" {
		return true
	}
	return asciiEqualFoldString(element, "a") && asciiLowercase(name) == "name"
}

// writeQuoted writes `=` and value in quotes, as PHP writes the URI of a namespace declaration:
// `saveHTML()` writes the URI as it is, `saveXML()` escapes `&`, as `&#38;`. As for an attribute
// value, one with double quotes but no single quote goes in single quotes.
func writeQuoted(value string, isHTML bool, out *strings.Builder) {
	quote := byte('"')
	if strings.Contains(value, "\"") && !strings.Contains(value, "'") {
		quote = '\''
	}
	out.WriteByte('=')
	out.WriteByte(quote)
	for _, ch := range value {
		switch {
		case ch == '&' && !isHTML:
			out.WriteString("&#38;")
		case ch == '"' && quote == '"':
			out.WriteString("&quot;")
		default:
			out.WriteRune(ch)
		}
	}
	out.WriteByte(quote)
}

// writeAttributeValue writes `=` and value in quotes, as libxml2's `htmlAttrDumpOutput()` writes
// an attribute value.
//
// `<`, `>` and `&` become entities, a carriage return `&#13;`, and a C0 control character other
// than tab, line feed and carriage return nothing. A value with double quotes but no single quote
// goes in single quotes, so its double quotes stay as they are; any other value goes in double
// quotes, with `&quot;`. A URI attribute loses its leading blanks and is percent-escaped like a
// URI, characters beyond ASCII included unless numericCharRefs makes them `&#xHH;`.
func writeAttributeValue(value string, isURL, numericCharRefs bool, out *strings.Builder) {
	quote := byte('"')
	if !isURL && strings.Contains(value, "\"") && !strings.Contains(value, "'") {
		quote = '\''
	}
	out.WriteByte('=')
	out.WriteByte(quote)
	if isURL {
		value = strings.TrimLeft(value, " \t\n\r")
	}
	for _, ch := range value {
		switch {
		case ch == '&':
			out.WriteString("&amp;")
		case ch == '<':
			out.WriteString("&lt;")
		case ch == '>':
			out.WriteString("&gt;")
		case ch == '\r':
			out.WriteString("&#13;")
		case isDroppedControl(ch):
		case ch >= utf8.RuneSelf && numericCharRefs:
			pushCharRef(ch, out)
		case isURL && isURIEscaped(ch):
			percentEncode(ch, out)
		case ch == '"' && quote == '"':
			out.WriteString("&quot;")
		default:
			out.WriteRune(ch)
		}
	}
	out.WriteByte(quote)
}

// isDroppedControl tells whether libxml2's `xmlEncodeEntitiesInternal()` leaves ch out of what it
// writes: a C0 control character other than the tab, the line feed and the carriage return. The
// content of `script` and `style` elements is written as it is, and keeps them.
func isDroppedControl(ch rune) bool {
	return ch >= 0x01 && ch <= 0x08 || ch == 0x0B || ch == 0x0C || ch >= 0x0E && ch <= 0x1F
}

// isURIEscaped tells whether `xmlURIEscapeStr()` percent-escapes ch in a URI attribute: controls,
// the characters that have no place in a URI, and everything beyond ASCII.
func isURIEscaped(ch rune) bool {
	return unicode.IsControl(ch) || ch >= utf8.RuneSelf ||
		strings.ContainsRune(" \"[$\\]^`{|}", ch)
}

// hexDigits are the hexadecimal digits libxml2 writes: uppercase.
const hexDigits = "0123456789ABCDEF"

func percentEncode(ch rune, out *strings.Builder) {
	var buffer [utf8.UTFMax]byte
	n := utf8.EncodeRune(buffer[:], ch)
	for _, c := range buffer[:n] {
		out.WriteByte('%')
		out.WriteByte(hexDigits[c>>4])
		out.WriteByte(hexDigits[c&0xF])
	}
}

// pushCharRef writes `&#xHH;` for a character, without leading zeros.
func pushCharRef(ch rune, out *strings.Builder) {
	var digits [6]byte
	count := 0
	for value := uint32(ch); value > 0; value >>= 4 {
		digits[count] = hexDigits[value&0xF]
		count++
	}
	out.WriteString("&#x")
	for i := count - 1; i >= 0; i-- {
		out.WriteByte(digits[i])
	}
	out.WriteByte(';')
}

// escapeText writes text as libxml2's `xmlEncodeEntitiesInternal()` escapes it: `<`, `>` and `&`
// as entities, a carriage return as `&#13;`, a C0 control character other than tab, line feed and
// carriage return left out, and characters beyond ASCII as `&#xHH;` when numericCharRefs.
func escapeText(text string, numericCharRefs bool, out *strings.Builder) {
	for _, ch := range text {
		switch {
		case ch == '&':
			out.WriteString("&amp;")
		case ch == '<':
			out.WriteString("&lt;")
		case ch == '>':
			out.WriteString("&gt;")
		case ch == '\r':
			out.WriteString("&#13;")
		case isDroppedControl(ch):
		case ch >= utf8.RuneSelf && numericCharRefs:
			pushCharRef(ch, out)
		default:
			out.WriteRune(ch)
		}
	}
}

func splitQName(name string) (prefix, local string) {
	if idx := strings.IndexByte(name, ':'); idx >= 0 {
		return name[:idx], name[idx+1:]
	}
	return "", name
}
