// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT); the tree is read as the DOMDocument
// Symfony copies an HTML5 tree into. See NOTICE.

package domcrawler

import (
	"strings"

	"golang.org/x/net/html"
)

// parseHTMLBytes decodes raw HTML bytes with the charset and parses them into a [Document].
func parseHTMLBytes(bytes []byte, charset string, limits Limits) (*Document, error) {
	if len(bytes) > limits.MaxDocumentBytes {
		return nil, limitExceeded("max_document_bytes", limits.MaxDocumentBytes)
	}
	return parseHTMLString(decodeHTML(bytes, charset), limits)
}

// markerLeak tells whether a text node of the tree holds the marker: the document holds it
// nowhere, so a start tag the pass wrote is character data to the parser.
func markerLeak(root *html.Node, marker string) bool {
	found := false
	walkHTML(root, func(node *html.Node) {
		if node.Type == html.TextNode && strings.Contains(node.Data, marker) {
			found = true
		}
	})
	return found
}

// parseHTMLString parses decoded UTF-8 HTML into a [Document]: the HTML5 tree, read as Symfony's
// `copyFromHtml5ToDom()` reads it into a `DOMDocument`.
func parseHTMLString(text string, limits Limits) (*Document, error) {
	if len(text) > limits.MaxDocumentBytes {
		return nil, limitExceeded("max_document_bytes", limits.MaxDocumentBytes)
	}
	// The HTML parser reads the whole document before anything can be refused, so its work is
	// bounded first; the node count itself is checked on the tree.
	parsed, scan, err := parseHTMLTree(text, true, 2*limits.MaxNodes)
	if overParserDepth(err) {
		depth := min(limits.MaxNestingDepth, htmlDepthLimit)
		return nil, limitExceeded("max_nesting_depth", depth)
	}
	if err != nil {
		return nil, err
	}
	if scan.exceeded {
		return nil, limitExceeded("max_nodes", limits.MaxNodes)
	}
	if (scan.ranked || scan.cells) && markerLeak(parsed, scan.marker) {
		// A start tag the pass wrote ended in a text node, where the parser read it as
		// characters: markup that is no markup was rewritten. Without a pass that writes
		// anything the parser sorts the attributes of the formatting elements instead.
		if parsed, scan, err = parseHTMLTree(text, false, 2*limits.MaxNodes); err != nil {
			return nil, err
		}
	}
	scan.restore(parsed)
	doc := newDocument(true, limits)

	// Copy the document element and what is below it, as `copyFromHtml5ToDom()` does: a doctype
	// and whatever stands beside the document element are not copied.
	var htmlElement *html.Node
	for c := parsed.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			htmlElement = c
			break
		}
	}
	if htmlElement == nil {
		return doc, nil
	}
	nodes := 1
	type frame struct {
		src    *html.Node
		parent *Node
	}
	stack := []frame{{htmlElement, doc.Root}}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		var dst *Node
		switch f.src.Type {
		case html.ElementNode:
			if nodes >= limits.MaxNodes {
				return nil, limitExceeded("max_nodes", limits.MaxNodes)
			}
			nodes++
			dst = copyHTMLElement(doc, f.src)
		case html.TextNode:
			if nodes >= limits.MaxNodes {
				return nil, limitExceeded("max_nodes", limits.MaxNodes)
			}
			nodes++
			dst = &Node{OwnerDocument: doc, Type: TextNode, Name: "#text", Data: f.src.Data}
		case html.CommentNode:
			if nodes >= limits.MaxNodes {
				return nil, limitExceeded("max_nodes", limits.MaxNodes)
			}
			nodes++
			dst = &Node{OwnerDocument: doc, Type: CommentNode, Name: "#comment", Data: f.src.Data}
		default:
			// No doctype, no template contents of its own.
			continue
		}
		f.parent.AppendChild(dst)
		for c := f.src.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, frame{c, dst})
		}
	}

	doc.dropInvalidNames()
	doc.dropRedeclaredDefaultNamespaces()
	if err := doc.finalize(); err != nil {
		return nil, err
	}
	return doc, nil
}

// htmlDepthLimit is how many elements the HTML parser keeps open at once: an HTML document
// nested deeper than that is over the nesting limit, whatever `Limits.MaxNestingDepth` says.
const htmlDepthLimit = 512

// overParserDepth tells whether err is the HTML parser refusing a document nested deeper than
// [htmlDepthLimit]: it gives that up as an error of its own.
func overParserDepth(err error) bool {
	return err != nil && strings.Contains(err.Error(), "open stack of elements exceeds")
}

// parseHTMLTree is the HTML5 tree of text, parsed as PHP's `\Dom\HTMLDocument` does it: with
// scripting disabled, so the content of `<noscript>` is markup, not text, and a U+FEFF a
// character like any other. One pass over the tokens runs first; with rewrite it writes the
// document the parser is given, and its scan says what to put right on the tree. The pass stops
// once text holds more tokens that could become nodes than bound, before the parser reads on.
func parseHTMLTree(text string, rewrite bool, bound int) (parsed *html.Node, scan *htmlScan, err error) {
	scan = scanHTML(text, rewrite, bound)
	if scan.exceeded {
		return nil, scan, nil
	}
	parsed, err = html.ParseWithOptions(strings.NewReader(scan.source), html.ParseOptionEnableScripting(false))
	return parsed, scan, err
}

// copyHTMLElement is the element PHP's `copyFromHtml5ToDom()` makes of an HTML5 element:
// `createElement()` with its tag name, then `setAttribute()` for each attribute, in their order.
// An element has no namespace, whatever the HTML5 parser found for it.
func copyHTMLElement(doc *Document, src *html.Node) *Node {
	el := &Node{OwnerDocument: doc, Type: ElementNode, Name: src.Data, LocalName: src.Data}
	for _, a := range src.Attr {
		name := a.Key
		// In SVG and MathML the parser splits `xlink:href` into a prefix and a local name; PHP's
		// parser keeps the name.
		if a.Namespace != "" {
			name = a.Namespace + ":" + a.Key
		}
		if name == "xmlns" {
			// `setAttribute()` turns a default `xmlns` into a namespace declaration.
			el.NsDecls = append(el.NsDecls, NsDecl{URI: a.Val})
			continue
		}
		el.Attrs = append(el.Attrs, copyHTMLAttr(name, a.Val))
	}
	return el
}

// copyHTMLAttr is an attribute as `DOMElement::setAttribute()` stores it, with which the crawler
// copies the tree: it splits a name that starts with `xml:` at the colon into an attribute of the
// XML namespace, the one prefix `DOMDocument` has bound on its own; and it leaves any other
// attribute an attribute without a namespace and without a prefix, whatever its name looks like.
func copyHTMLAttr(name, value string) Attr {
	if local, ok := strings.CutPrefix(name, "xml:"); ok {
		return Attr{Name: name, LocalName: local, Prefix: "xml", NamespaceURI: xmlNamespaceURI, Value: value}
	}
	return Attr{Name: name, LocalName: name, Value: value}
}

// dropInvalidNames drops what PHP's `DOMDocument` refuses to hold when Symfony copies an HTML5
// tree into it with `createElement()` and `setAttribute()`: an element whose tag name is not an
// XML name (with its whole subtree), and an attribute whose name is not.
func (doc *Document) dropInvalidNames() {
	stack := []*Node{doc.Root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n.Type == ElementNode {
			kept := n.Attrs[:0]
			for _, attr := range n.Attrs {
				if isXMLName(attr.Name) {
					kept = append(kept, attr)
				}
			}
			n.Attrs = kept
		}
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == ElementNode && !isXMLName(c.Name) {
				// Its subtree goes with it.
				c.detach()
			} else {
				stack = append(stack, c)
			}
			c = next
		}
	}
}

// dropRedeclaredDefaultNamespaces keeps a default `xmlns` declaration only where it changes the
// default namespace in scope.
//
// This is what happens when Symfony copies an HTML5 tree into a `DOMDocument`: on an element
// whose ancestors already declare that URI as the default namespace, `xmlns="…"` is left out,
// neither a declaration nor an attribute. A declaration with a prefix is an attribute there and
// stays.
func (doc *Document) dropRedeclaredDefaultNamespaces() {
	type frame struct {
		node         *Node
		inherited    string
		hasInherited bool
	}
	var stack []frame
	for c := doc.Root.LastChild; c != nil; c = c.PrevSibling {
		stack = append(stack, frame{node: c})
	}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		el := f.node
		if el.Type != ElementNode {
			continue
		}
		if f.hasInherited {
			kept := el.NsDecls[:0]
			for _, decl := range el.NsDecls {
				if decl.Prefix != "" || decl.URI != f.inherited {
					kept = append(kept, decl)
				}
			}
			el.NsDecls = kept
		}
		defaultURI, hasDefault := f.inherited, f.hasInherited
		for _, decl := range el.NsDecls {
			if decl.Prefix == "" {
				defaultURI, hasDefault = decl.URI, true
			}
		}
		for c := el.LastChild; c != nil; c = c.PrevSibling {
			stack = append(stack, frame{c, defaultURI, hasDefault})
		}
	}
}
